package hr

import (
	"fmt"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// isOut holds for a shift the team knows of.
const isOut = `EXISTS (SELECT 1 FROM plans WHERE plans.team = shifts.team AND shifts.day BETWEEN plans.since AND date(plans.monday, '+6 days'))`

// ask is one question whether somebody can step in, and at most a no.
type ask struct {
	shift, person, at string
	no                bool
}

func scanAsk(r scanner) (a ask, err error) { return a, r.Scan(&a.shift, &a.person, &a.at, &a.no) }

// sweep lets the plan follow who is there: the shifts of somebody away are
// open, and come back to them when they are there after all and nobody has
// taken them. The hours of a shift missed that way stay theirs. expects says
// that a mother just told: from then on a Sunday is only hers if she takes it.
func (d *Do) sweep(person string, expects bool) error {
	rows, err := list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE (person = ?1 OR was LIKE '%"' || ?1 || '"%') AND day >= ?2 AND `+isOut, person, d.today())
	if err != nil || len(rows) == 0 {
		return err
	}
	p, err := d.person(person)
	if err != nil {
		return err
	}
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND (last = '' OR last >= ?)`, person, d.today())
	if err != nil {
		return err
	}
	r := &crew{Do: d, away: map[string][]Absence{person: away}}
	c, ok, err := d.child(person)
	if err != nil {
		return err
	}
	early := ok && c.Role == "mother" && c.Born.IsZero()
	l := law.Limits{Day: 1440, End: 2 * 1440}.BeforeBirth(false)
	set, err := d.Settings()
	if err != nil {
		return err
	}
	for _, s := range rows {
		off, last := r.off(p, s.Day, false), len(s.Was)-1
		if early && (s.minutes(false) > l.Day || s.From < l.Begin || s.To > l.End) {
			off = true // not before a birth, and the hours stay theirs (section 18 MuSchG)
		}
		if early && (expects || s.Person == "") && (s.Day.Weekday() == time.Sunday || civil.Holiday(p.state(set), s.Day) != "") {
			off = true // only if she wants to, and that she says by taking it (section 6 (1) MuSchG)
		}
		switch {
		case s.Person == person && off:
			if !s.Extra {
				if s.Extra, err = d.stepUp(s); err != nil {
					return err
				}
			}
			s.Person, s.Was, s.Offered, s.Wish, s.why = "", append(s.Was, person), false, "", ""
		case s.Person == "" && !off && last >= 0 && s.Was[last] == person:
			s.Person, s.Was, s.askedAt, s.Wish = person, s.Was[:last], "", ""
			if err := d.exec(`DELETE FROM x_asks WHERE shift = ?`, s.ID); err != nil {
				return err
			}
		default:
			continue
		}
		if err := d.saveShift(s); err != nil {
			return err
		}
	}
	return nil
}

// stepUp makes a colleague who is there beside the need in the same hours the
// one the team needs, so nobody has to be found.
func (d *Do) stepUp(s Shift) (bool, error) {
	id, ok, err := one(d, text, `SELECT id FROM shifts WHERE extra = 1 AND person <> '' AND id <> ? AND team = ? AND day = ? AND begins = ? AND ends = ? AND skill = ? LIMIT 1`, s.ID, s.Team, s.Day, s.From, s.To, s.Skill)
	if err != nil || !ok {
		return false, err
	}
	return true, d.exec(`UPDATE shifts SET extra = 0 WHERE id = ?`, id)
}

// shifts is the plan's part of the daily round: an open sickness goes on for
// another day, and nobody works beyond their last one.
func (r *round) shifts() error {
	l, err := list(r.Do, text, `SELECT person FROM absences WHERE state = 'yes' AND last = '' UNION SELECT id FROM people WHERE end >= ?`, r.day)
	for _, id := range l {
		if err == nil {
			err = r.sweep(id, false)
		}
	}
	return err
}

// ForgetAsks deletes who could not step in, once the day is over.
func (d *Do) ForgetAsks() error {
	return d.exec(`DELETE FROM x_asks WHERE no = 1 AND at < ? OR shift NOT IN (SELECT id FROM shifts WHERE day >= ?)`, d.today(), d.today())
}

// planDay is what a plan that is out says about one day of somebody.
type planDay struct {
	due   int
	shift *Shift
}

// onPlan is what is due on the days of the weeks that are out, and the shift:
// see shiftplan.Spread. Weeks without any shift for them are not in it, there
// the contract says it.
func (d *Do) onPlan(p Person, minor func(civil.Date) bool, from civil.Date) (map[civil.Date]planDay, error) {
	weeks, err := list(d, scanTold, `SELECT `+toldCols+` FROM planned WHERE person = ? AND monday >= ?`, p.ID, from.Monday())
	if err != nil || len(weeks) == 0 {
		return nil, err
	}
	rows, err := list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE (person = ?1 OR was LIKE '%"' || ?1 || '"%') AND day >= ?2 AND `+isOut+` ORDER BY day`, p.ID, from.Monday())
	if err != nil {
		return nil, err
	}
	// Whoever got another shift that day misses none.
	has := map[civil.Date]bool{}
	for _, s := range rows {
		has[s.Day] = has[s.Day] || s.Person == p.ID
	}
	rows = slices.DeleteFunc(rows, func(s Shift) bool { return s.Person != p.ID && has[s.Day] })
	out := map[civil.Date]planDay{}
	for _, w := range weeks {
		var in []Shift
		var minutes []int
		for _, s := range rows {
			if s.Day.Monday() == w.Monday {
				in = append(in, s)
				minutes = append(minutes, s.minutes(minor(s.Day)))
			}
		}
		if len(in) == 0 {
			continue
		}
		for day := w.Since; day.Monday() == w.Monday; day = day.Add(1) {
			out[day] = planDay{}
		}
		for i, share := range shiftplan.Spread(w.Due, minutes) {
			if in[i].Person == p.ID {
				out[in[i].Day] = planDay{share, &in[i]}
			}
		}
	}
	return out, nil
}

func (s Shift) minutes(minor bool) int {
	return shiftplan.Shift{From: s.From, To: s.To, Break: s.Break}.Minutes(minor)
}

// propose makes the shift the proposal for its day: the plan says when it
// was. The break lies where this person usually has it.
func (s Shift) propose(p dayplan.Plan, minor bool) dayplan.Plan {
	gap := max(s.Break, law.BreakFor(s.To-s.From, minor))
	p.Work, p.Break, p.Usual = []law.Stretch{{From: s.From, To: s.To}}, 0, true
	if gap > 0 {
		noon := (s.From + (s.To-s.From-gap)/2) / 15 * 15
		p.Work = []law.Stretch{{From: s.From, To: noon}, {From: noon + gap, To: s.To}}
	}
	return p
}

// Cover is who can take a shift.
type Cover struct {
	Shift  Shift         `json:"shift"`
	People []CoverPerson `json:"people"` // who can comes first, who fits best before the others
	// Ask are the ones to ask now: the best three, or everybody who can when
	// it is less than a day away.
	Ask []string `json:"ask"`
}

// CoverPerson is one of the team, and whether they can.
type CoverPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Can   bool   `json:"can"`
	Asked bool   `json:"asked,omitempty"`
	Says  Text   `json:"says"`
}

// begins says how many minutes there are until a shift.
func (d *Do) begins(s Shift) int { return s.Day.Sub(d.today())*1440 + s.From - d.minute() }

func (r *crew) cover(s Shift) Cover {
	c := Cover{Shift: r.seen(s, true), People: []CoverPerson{}, Ask: []string{}}
	x := r.plan(s)
	if s.Person != "" {
		r.put.Take(x)
		defer r.put.Put(x)
		x.Person = ""
	}
	most := 3
	if r.begins(s) < 1440 {
		most = len(r.people)
	}
	for _, k := range r.put.Cover(x) {
		p, _ := r.who(k.Person)
		if p.ID == s.Person {
			continue
		}
		n := CoverPerson{ID: p.ID, Name: p.Name, Can: k.Free()}
		is := r.put.Planned(p.ID, s.Day.Monday()) + x.Minutes(r.jobs[p.ID].MinorOn(s.Day))
		n.Says = Text{"Kann. Es wären dann " + clock(is) + " in der Woche, vereinbart sind " + clock(r.due(p, s.Day.Monday())) + ".", "Can. That would make " + clock(is) + " in the week, " + clock(r.due(p, s.Day.Monday())) + " are agreed."}
		if !n.Can {
			i := slices.IndexFunc(k.Hits, func(h shiftplan.Hit) bool { return h.Reason != shiftplan.OverTime || h.Firm })
			n.Says = hitText(k.Hits[i], first(p.Name), s)
		}
		for _, a := range r.asked[s.ID] {
			if a.person != p.ID {
				continue
			}
			if n.Asked = true; a.no {
				n.Can, n.Says = false, Text{first(p.Name) + " kann diesmal nicht.", first(p.Name) + " cannot this time."}
			} else if n.Can {
				n.Says = Text{"Gefragt, noch keine Antwort.", "Asked, no answer yet."}
			}
		}
		if n.Can && !n.Asked && p.ID != r.By.ID && len(c.Ask) < most {
			c.Ask = append(c.Ask, p.ID)
		}
		c.People = append(c.People, n)
	}
	slices.SortStableFunc(c.People, func(a, b CoverPerson) int {
		if a.Can == b.Can {
			return 0
		} else if a.Can {
			return -1
		}
		return 1
	})
	return c
}

// FindCover lists who can take a shift by the rules, and why the others
// cannot.
func (d *Do) FindCover(id string) (Cover, error) {
	r, s, err := d.planShift(id)
	if err != nil {
		return Cover{}, err
	}
	return r.cover(s), nil
}

// When says the shift: Montag, 28. Dezember, 4:00 bis 12:30.
func (s Shift) When() Text {
	d := dayText(s.Day)
	return Text{d.DE + ", " + hhmm(s.From) + " bis " + hhmm(s.To), d.EN + ", " + hhmm(s.From) + " to " + hhmm(s.To)}
}

// AskForCover asks people of the team whether they can take open shifts. With
// nobody named it asks who fits best. It answers with the letters to send.
func (d *Do) AskForCover(ids, people []string) (Plan, []Letter, error) {
	var r *crew
	lines, asked := map[string][]Shift{}, []Person{}
	var first1 Shift
	for _, id := range ids {
		x, s, err := d.planShift(id)
		if err != nil {
			return Plan{}, nil, err
		}
		if _, out := x.out[s.Day.Monday()]; !out {
			return Plan{}, nil, fault(409, "not-out", Text{"Diese Woche kennt das Team noch nicht.", "The team does not know this week yet."}, Text{"Solange der Plan nicht draußen ist, suche ich selbst, wer passt.", "As long as the plan is not out I look for who fits myself."}, Text{"Schick zuerst den Plan ans Team.", "Send the plan to the team first."}, "publishPlan")
		}
		if s.Person != "" && !s.Offered {
			continue // somebody was faster
		}
		if r == nil {
			r, first1 = x, s
		}
		c := x.cover(s)
		ask := c.Ask
		if len(people) > 0 {
			ask = []string{}
			for _, p := range c.People {
				if p.Can && slices.Contains(people, p.ID) {
					ask = append(ask, p.ID)
				}
			}
		}
		for _, p := range ask {
			if err := d.exec(`INSERT INTO x_asks (shift, person, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, s.ID, p, d.stamp()); err != nil {
				return Plan{}, nil, err
			}
			if q, _ := x.who(p); lines[p] == nil {
				asked = append(asked, q)
			}
			lines[p] = append(lines[p], s)
		}
		if len(ask) > 0 {
			s.askedAt = d.stamp()
			if err := d.saveShift(s); err != nil {
				return Plan{}, nil, err
			}
		}
	}
	if len(lines) == 0 {
		return Plan{}, nil, fault(409, "nobody", Text{"Es ist niemand übrig, den ich fragen könnte.", "There is nobody left I could ask."}, Text{"Wer kann, ist schon gefragt. Bei den anderen spricht etwas dagegen.", "Who can has been asked already. Something speaks against the others."}, Text{"Schau, woran es liegt, oder streich die Schicht.", "See what it is, or take the shift out."}, "findCover")
	}
	letters := []Letter{}
	for _, p := range asked {
		at, l := Text{}, lines[p.ID]
		for _, s := range l {
			at.DE += "\n" + s.When().DE
			at.EN += "\n" + s.When().EN
		}
		letters = append(letters, Letter{To: p, Page: "/", Button: Text{"Antworten", "Answer"}, Subject: Text{"Kannst du einspringen? " + l[0].When().DE, "Can you step in? " + l[0].When().EN},
			Body: Text{"Hallo " + first(p.Name) + ",\n\nim Plan ist etwas frei geworden:\n" + at.DE + "\n\nKannst du? Wer zuerst zusagt, hat die Schicht. Geht es nicht, genügt ein Nein, einen Grund brauchst du nicht.",
				"Hello " + first(p.Name) + ",\n\nsomething has become free in the plan:\n" + at.EN + "\n\nCan you? The first yes gets the shift. If it does not work, a no is enough, you need no reason."}})
	}
	p, err := d.Plan(r.team, first1.Day)
	return p, letters, err
}

// ownPlan finds a shift in the plan of the asker's team.
func (d *Do) ownPlan(id string) (*crew, Shift, Person, error) {
	r, s, err := d.shift(id)
	if err != nil {
		return r, s, Person{}, err
	}
	me, ok := r.who(d.By.ID)
	if _, out := r.out[s.Day.Monday()]; !ok || !out {
		return r, s, me, errNoShift
	}
	if d.begins(s) < 0 {
		return r, s, me, fault(409, "past", Text{"Diese Schicht hat schon begonnen.", "This shift has begun already."}, Text{"Daran lässt sich hier nichts mehr ändern.", "Nothing about it can be changed here any more."}, Text{"Ruf deine Leitung an.", "Call who leads you."}, "")
	}
	return r, s, me, nil
}

// learn keeps what somebody knows of their week after they took a shift or
// gave one away themselves: that is no news to tell them.
func (r *crew) learn(person string, s Shift, has bool) error {
	mon := s.Day.Monday()
	if err := r.expect(person, mon); err != nil {
		return err
	}
	said := slices.DeleteFunc(slices.Clone(r.told[person+mon.String()].Said), func(x string) bool { return x == s.said() })
	if has {
		said = append(said, s.said())
		slices.Sort(said)
	}
	return r.saidNow(person, mon, said)
}

// TakeShift is a yes: the first one gets an open shift, or one a colleague
// offers. The rules are checked again at that moment.
func (d *Do) TakeShift(id string) (Shift, []Letter, error) {
	r, s, me, err := d.ownPlan(id)
	if err != nil {
		return s, nil, err
	}
	asked := slices.ContainsFunc(r.asked[s.ID], func(a ask) bool { return a.person == me.ID })
	if s.Person != "" && !s.Offered || s.Person == me.ID || s.Wish != "" && s.Wish != me.ID && !asked {
		return s, nil, fault(409, "settled", Text{"Die Schicht ist schon vergeben.", "The shift is taken already."}, Text{"Jemand war schneller.", "Somebody was faster."}, Text{"Danke, dass du geholfen hättest. Du musst nichts weiter tun.", "Thank you for offering. There is nothing left to do."}, "")
	}
	for _, h := range r.put.Check(me.ID, r.plan(s)) {
		own := h.Reason == shiftplan.OverTime || h.Reason == shiftplan.Cannot || h.Reason == shiftplan.Birth && !h.Law
		if !own { // more hours, a time they do not like, a Sunday before a birth: their word counts
			return s, nil, fault(409, "not-allowed", Text{"Diese Schicht geht bei dir leider nicht.", "This shift does not work for you, sadly."}, hitText(h, "", s), Text{"Sag deiner Leitung Bescheid, dass du sonst gekonnt hättest.", "Tell who leads you that you could have otherwise."}, "")
		}
	}
	if _, _, no := d.planShift(id); r.set.Swaps == "lead" && !asked && no != nil {
		s.Wish = me.ID
		letters := []Letter{}
		if lead, err := d.person(me.Lead); err == nil && me.Lead != "" {
			letters = append(letters, Letter{To: lead, Page: "/", Button: Text{"Antworten", "Answer"}, Subject: Text{first(me.Name) + " möchte eine Schicht übernehmen", first(me.Name) + " would like to take a shift"},
				Body: Text{"Hallo " + first(lead.Name) + ",\n\n" + me.Name + " möchte diese Schicht übernehmen: " + s.When().DE + ". Nach den Regeln passt es. Sagst du Ja?", "Hello " + first(lead.Name) + ",\n\n" + me.Name + " would like to take this shift: " + s.When().EN + ". By the rules it works. Do you say yes?"}})
		}
		return r.seen(s, false), letters, d.saveShift(s)
	}
	letters, err := r.hand(s, me)
	s.Person, s.Offered = me.ID, false
	return r.seen(s, false), letters, err
}

// hand gives a shift to somebody who said yes, and tells who has to know.
func (r *crew) hand(s Shift, to Person) ([]Letter, error) {
	giver, given := r.who(s.Person)
	if given {
		if err := r.learn(giver.ID, s, false); err != nil {
			return nil, err
		}
	}
	s.Person, s.Offered, s.Wish, s.askedAt, s.why = to.ID, false, "", "", ""
	if err := r.learn(to.ID, s, true); err != nil {
		return nil, err
	}
	if err := r.saveShift(s); err != nil {
		return nil, err
	}
	if err := r.exec(`DELETE FROM x_asks WHERE shift = ?`, s.ID); err != nil {
		return nil, err
	}
	at, n := s.When(), first(to.Name)
	letters := []Letter{}
	say := func(p Person, body Text) {
		if p.ID != "" && p.ID != r.By.ID && p.ID != to.ID {
			letters = append(letters, Letter{To: p, Page: "/plan?week=" + s.Day.Monday().String(), Button: Text{"Zum Plan", "To the plan"}, Subject: Text{n + " übernimmt: " + at.DE, n + " takes it: " + at.EN},
				Body: Text{"Hallo " + first(p.Name) + ",\n\n" + body.DE, "Hello " + first(p.Name) + ",\n\n" + body.EN}})
		}
	}
	for _, a := range r.asked[s.ID] {
		if p, ok := r.who(a.person); ok && !a.no {
			say(p, Text{"die Schicht ist vergeben, " + n + " übernimmt sie. Danke, dass wir dich fragen durften.", "the shift is taken, " + n + " has it. Thank you for letting us ask."})
		}
	}
	if given {
		say(giver, Text{n + " übernimmt deine Schicht: " + at.DE + ". Du hast dann frei.", n + " takes your shift: " + at.EN + ". You are off then."})
	}
	if lead, err := r.person(to.Lead); err == nil && to.Lead != "" && lead.ID != giver.ID {
		body := Text{"die offene Schicht ist besetzt: " + at.DE + ". " + to.Name + " kommt.", "the open shift is filled: " + at.EN + ". " + to.Name + " comes."}
		if given {
			body = Text{to.Name + " übernimmt eine Schicht von " + giver.Name + ": " + at.DE + ". Nach den Regeln passt es, der Plan ist schon angepasst.", to.Name + " takes a shift from " + giver.Name + ": " + at.EN + ". By the rules it works, the plan has it already."}
		}
		say(lead, body)
	}
	return letters, nil
}

// PassShift is a no, or takes a wish back. It needs no reason, and tomorrow
// nobody knows of it.
func (d *Do) PassShift(id string) error {
	_, s, me, err := d.ownPlan(id)
	if err != nil {
		return err
	}
	if s.Wish == me.ID {
		s.Wish = ""
		return d.saveShift(s)
	}
	return d.exec(`INSERT INTO x_asks (shift, person, at, no) VALUES (?, ?, ?, 1) ON CONFLICT (shift, person) DO UPDATE SET no = 1, at = excluded.at`, s.ID, d.By.ID, d.stamp())
}

// OfferShift offers one's own shift to the others, or takes that back. Until
// somebody takes it, it stays one's own.
func (d *Do) OfferShift(id string, back bool) (Shift, []Letter, error) {
	r, s, me, err := d.ownPlan(id)
	if err != nil {
		return s, nil, err
	}
	if s.Person != me.ID {
		return s, nil, fault(409, "not-yours", Text{"Das ist nicht deine Schicht.", "This is not your shift."}, Text{"Anbieten kann sie nur, wer sie hat.", "Only who has it can offer it."}, Text{"Schau in deine eigenen Schichten.", "Look at your own shifts."}, "getShifts")
	}
	s.Offered, s.Wish = !back, ""
	letters := []Letter{}
	if !back {
		c := r.cover(s)
		for _, k := range c.People {
			if p, ok := r.who(k.ID); ok && k.Can {
				letters = append(letters, Letter{To: p, Page: "/", Button: Text{"Ansehen", "Look"}, Subject: Text{first(me.Name) + " gibt eine Schicht ab: " + s.When().DE, first(me.Name) + " gives a shift away: " + s.When().EN},
					Body: Text{"Hallo " + first(p.Name) + ",\n\n" + first(me.Name) + " kann nicht und sucht jemanden für diese Schicht: " + s.When().DE + ". Du könntest sie nehmen. Wenn nicht, musst du nichts tun.", "Hello " + first(p.Name) + ",\n\n" + first(me.Name) + " cannot make it and is looking for somebody for this shift: " + s.When().EN + ". You could take it. If not, there is nothing to do."}})
			}
		}
	} else if err := d.exec(`DELETE FROM x_asks WHERE shift = ?`, s.ID); err != nil {
		return s, nil, err
	}
	return r.seen(s, false), letters, d.saveShift(s)
}

// DecideShift says yes or no to who would like to take a shift, where the
// lead decides on that.
func (d *Do) DecideShift(id string, yes bool) (Plan, []Letter, error) {
	r, s, err := d.planShift(id)
	if err != nil {
		return Plan{}, nil, err
	}
	p, ok := r.who(s.Wish)
	if !ok {
		return Plan{}, nil, fault(409, "decided", Text{"Das ist schon entschieden.", "This is decided already."}, Text{"Jemand war schneller, oder der Wunsch wurde zurückgenommen.", "Somebody was faster, or the wish was taken back."}, Text{"Lade die Seite neu.", "Load the page again."}, "")
	}
	var letters []Letter
	if yes {
		if err := r.fits(p.ID, s, true); err != nil {
			return Plan{}, nil, err // something came up since they said so
		}
		if letters, err = r.hand(s, p); err != nil {
			return Plan{}, nil, err
		}
		letters = append(letters, Letter{To: p, Page: "/plan?week=" + s.Day.Monday().String(), Button: Text{"Meine Schichten", "My shifts"}, Subject: Text{"Ja, du übernimmst: " + s.When().DE, "Yes, you take it: " + s.When().EN},
			Body: Text{"Hallo " + first(p.Name) + ",\n\n" + d.By.Name + " hat zugesagt: Die Schicht " + s.When().DE + " ist jetzt deine.", "Hello " + first(p.Name) + ",\n\n" + d.By.Name + " said yes: the shift " + s.When().EN + " is yours now."}})
	} else {
		s.Wish = ""
		letters = append(letters, Letter{To: p, Page: "/plan", Button: Text{"Zum Plan", "To the plan"}, Subject: Text{"Die Schicht bleibt, wie sie ist: " + s.When().DE, "The shift stays as it is: " + s.When().EN},
			Body: Text{"Hallo " + first(p.Name) + ",\n\n" + d.By.Name + " möchte den Plan an der Stelle nicht ändern. Danke, dass du einspringen wolltest.", "Hello " + first(p.Name) + ",\n\n" + d.By.Name + " would rather not change the plan there. Thank you for wanting to step in."}})
		if err := d.saveShift(s); err != nil {
			return Plan{}, nil, err
		}
	}
	plan, err := d.Plan(r.team, s.Day)
	return plan, letters, err
}

// MyShift is a shift with who else is there.
type MyShift struct {
	Shift
	With []string `json:"with"`
}

// MyShifts is what somebody has to know of the plan.
type MyShifts struct {
	Shifts []MyShift         `json:"shifts"` // from today on
	Free   []Shift           `json:"free"`   // open or offered, and they could take it, or wish to and wait for a yes
	Cannot []shiftplan.Block `json:"cannot"` // the times they said they cannot
	To     civil.Date        `json:"to,omitzero"`
	Swaps  string            `json:"swaps"`
}

// Shifts are somebody's own shifts of the weeks that are out.
func (d *Do) Shifts(person string) (MyShifts, error) {
	p, err := d.may(person)
	out := MyShifts{Shifts: []MyShift{}, Free: []Shift{}, Cannot: []shiftplan.Block{}}
	if err != nil {
		return out, err
	}
	r, err := d.crew(p.Team)
	if err != nil {
		return out, err
	}
	out.Swaps = r.set.Swaps
	if l := r.cannot[p.ID]; l != nil {
		out.Cannot = l
	}
	for mon := range r.out {
		out.To = civil.Max(out.To, mon.Add(6))
	}
	for _, s := range r.rows {
		if _, ok := r.out[s.Day.Monday()]; !ok || s.Day.Before(d.today()) {
			continue
		}
		if s.Person == p.ID {
			x := MyShift{Shift: r.seen(s, false), With: []string{}}
			for _, o := range r.week(s.Day.Monday()) {
				if q, ok := r.who(o.Person); ok && o.Day == s.Day && q.ID != p.ID && o.From < s.To && o.To > s.From {
					x.With = append(x.With, first(q.Name))
				}
			}
			slices.Sort(x.With)
			out.Shifts = append(out.Shifts, x)
		} else if s.Wish == p.ID || r.could(p.ID, s) {
			out.Free = append(out.Free, r.seen(s, false))
		}
	}
	return out, nil
}

// could says whether somebody can take a shift that is to be had: the rules
// allow it, and they have not said no.
func (r *crew) could(person string, s Shift) bool {
	if s.Person != "" && !s.Offered || s.Person == person || s.vacant() || s.Wish != "" || r.begins(s) < 0 {
		return false
	}
	if slices.ContainsFunc(r.asked[s.ID], func(a ask) bool { return a.person == person && a.no }) {
		return false
	}
	return !slices.ContainsFunc(r.put.Check(person, r.plan(s)), func(h shiftplan.Hit) bool { return h.Reason != shiftplan.OverTime })
}

// KeepTimes keeps when in the week somebody cannot work. The plan goes around
// it; why is nobody's business.
func (d *Do) KeepTimes(person string, times []shiftplan.Block) (MyShifts, error) {
	p, err := d.may(person)
	if err == nil {
		err = d.leftBy(p, d.today(), Text{}, "")
	}
	if err != nil {
		return MyShifts{}, err
	}
	for _, b := range times {
		if b.Weekday < 0 || b.Weekday > 6 || b.From < 0 || b.To <= b.From || b.To > 1440 {
			return MyShifts{}, bad("times", Text{"Diese Uhrzeiten passen nicht zusammen.", "These hours do not fit together."}, Text{"Es braucht einen Wochentag und ein Ende nach dem Beginn.", "It takes a weekday and an end after the begin."}, Text{"Schau noch einmal auf Beginn und Ende.", "Check begin and end once more."})
		}
	}
	slices.SortFunc(times, func(a, b shiftplan.Block) int {
		return (int(a.Weekday)+6)%7*1440 + a.From - (int(b.Weekday)+6)%7*1440 - b.From
	})
	if len(times) == 0 {
		err = d.exec(`DELETE FROM cannot WHERE person = ?`, p.ID)
	} else {
		err = d.exec(`INSERT INTO cannot (person, times) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET times = excluded.times`, p.ID, asJSON(times))
	}
	if err != nil {
		return MyShifts{}, err
	}
	return d.Shifts(p.ID)
}

// Plans says whether the asker has anything to do with a plan: they make one,
// or one is out for their team.
func (d *Do) Plans() (bool, error) {
	l, err := d.teams()
	if err != nil || slices.ContainsFunc(l, func(t PlanTeam) bool { return t.Lead }) {
		return err == nil, err
	}
	for _, t := range l {
		_, ok, err := one(d, text, `SELECT team FROM plans WHERE team = ? AND monday >= ? LIMIT 1`, t.Name, d.today().Add(-28))
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

// NextShift is the one that runs or comes next.
func (d *Do) nextShift(p Person) (*MyShift, error) {
	_, any, err := one(d, text, `SELECT id FROM shifts WHERE person = ? AND day >= ? AND `+isOut+` LIMIT 1`, p.ID, d.today())
	if err != nil || !any {
		return nil, err
	}
	l, err := d.Shifts(p.ID)
	for _, s := range l.Shifts {
		if d.begins(s.Shift)+s.To-s.From > 0 {
			return &s, err
		}
	}
	return nil, err
}

// soon says when a day is, seen from today.
func (d *Do) soon(day civil.Date) Text {
	switch day.Sub(d.today()) {
	case 0:
		return Text{"heute", "today"}
	case 1:
		return Text{"morgen", "tomorrow"}
	}
	return Text{"am " + dayText(day).DE, "on " + dayText(day).EN}
}

// waitShifts is what a plan needs from the asker: a yes or no to stepping in,
// and for who leads a team the open shifts and the plan to send.
func (d *Do) waitShifts() ([]Wait, error) {
	out := []Wait{}
	teams, err := d.teams()
	if err != nil {
		return out, err
	}
	var me Person
	if d.By.ID != "" {
		if me, err = d.person(d.By.ID); err != nil {
			return out, err
		}
	}
	for _, t := range teams {
		if !t.Plans {
			continue
		}
		lead := t.boss == d.By.ID && t.Lead
		if d.By.HR && !lead {
			// Who looks after people steps in where nobody leads, or they are away.
			_, away, err := one(d, text, `SELECT id FROM absences WHERE person = ? AND state = 'yes' AND first <= ? AND (last = '' OR last >= ?)`, t.boss, d.today(), d.today())
			if err != nil {
				return out, err
			}
			lead = t.boss == "" || away
		}
		if !lead && t.Name != me.Team {
			continue
		}
		r, err := d.crew(t.Name)
		if err != nil {
			return out, err
		}
		if t.Name == me.Team {
			out = append(out, r.waitAsked(me)...)
		}
		if lead {
			out = append(out, r.waitLead()...)
		}
	}
	return out, nil
}

func (r *crew) waitAsked(me Person) (out []Wait) {
	for _, s := range r.rows {
		if _, ok := r.out[s.Day.Monday()]; !ok || s.Day.Before(r.today()) || !r.could(me.ID, s) {
			continue
		}
		asked := slices.ContainsFunc(r.asked[s.ID], func(a ask) bool { return a.person == me.ID })
		giver, given := r.who(s.Person)
		if !asked && !given {
			continue
		}
		at, h := r.soon(s.Day), Text{"von " + hhmm(s.From) + " bis " + hhmm(s.To), "from " + hhmm(s.From) + " to " + hhmm(s.To)}
		w := Wait{ID: "ask-" + s.ID, Kind: "shift", Due: s.Day, Urgent: s.Day.Sub(r.today()) < 2, Title: Text{"Kannst du " + at.DE + " " + h.DE + " einspringen?", "Can you step in " + at.EN + " " + h.EN + "?"},
			Why: Text{"Wer zuerst zusagt, hat die Schicht. Geht es nicht, genügt ein Nein ohne Grund.", "The first yes gets the shift. If it does not work, a no without a reason is enough."}, Page: "/plan?week=" + s.Day.Monday().String(),
			Do: &Act{Op: "takeShift", Label: Text{"Ja, ich komme", "Yes, I will come"}, In: map[string]any{"shift": s.ID}}, Other: []Act{{Op: "passShift", Label: Text{"Geht nicht", "I cannot"}, In: map[string]any{"shift": s.ID}}}}
		if given {
			w.Person, w.Name = giver.ID, giver.Name
			w.Title = Text{first(giver.Name) + " gibt " + at.DE + " die Schicht " + h.DE + " ab", first(giver.Name) + " gives away the shift " + at.EN + " " + h.EN}
			w.Why = Text{"Du könntest sie nehmen: Ruhezeit und Stunden passen.", "You could take it: rest and hours fit."}
			w.Do.Label = Text{"Ich übernehme", "I take it"}
		}
		out = append(out, w)
	}
	return out
}

// waitLead is the open shifts of the next two weeks by who is missing, the
// wishes to take one, and the plan that should go out.
func (r *crew) waitLead() (out []Wait) {
	today := r.today()
	open, order := map[string][]Shift{}, []string{}
	for _, s := range r.rows {
		if _, ok := r.out[s.Day.Monday()]; !ok || s.Day.Sub(today) > 14 || r.begins(s) < 0 {
			continue
		}
		if p, ok := r.who(s.Wish); ok {
			at := r.soon(s.Day)
			w := Wait{ID: "wish-" + s.ID, Kind: "shift", Person: p.ID, Name: p.Name, Page: "/plan?week=" + s.Day.Monday().String(), Title: Text{first(p.Name) + " möchte " + at.DE + " eine Schicht übernehmen", first(p.Name) + " would like to take a shift " + at.EN},
				Why: Text{s.When().DE + ". Ruhezeit, Stunden und Können passen.", s.When().EN + ". Rest, hours and skills fit."},
				Do:  &Act{Op: "decideShift", Label: Text{"Ja, gern", "Yes, please"}, In: map[string]any{"shift": s.ID, "yes": true}}, Other: []Act{{Op: "decideShift", Label: Text{"Lieber nicht", "Rather not"}, In: map[string]any{"shift": s.ID, "yes": false}}}}
			if g, ok := r.who(s.Person); ok {
				w.Title = Text{first(p.Name) + " möchte " + at.DE + " für " + first(g.Name) + " kommen", first(p.Name) + " would like to come for " + first(g.Name) + " " + at.EN}
			}
			out = append(out, w)
			continue
		}
		if s.Person != "" || s.vacant() {
			continue
		}
		who := ""
		if n := len(s.Was); n > 0 {
			who = s.Was[n-1]
		}
		if _, ok := open[who]; !ok {
			order = append(order, who)
		}
		open[who] = append(open[who], s)
	}
	for _, who := range order {
		if w, ok := r.waitOpen(who, open[who]); ok {
			out = append(out, w)
		}
	}
	this := today.Monday()
	for mon := this; mon.Sub(today) <= 14; mon = mon.Add(7) {
		at := stretch(mon, mon.Add(6))
		page := "/plan?team=" + r.team + "&week=" + mon.String()
		send := Act{Op: "publishPlan", In: map[string]any{"team": r.team, "week": mon}}
		if _, ok := r.out[mon]; ok {
			var names []string
			for _, p := range r.untold(mon) {
				names = append(names, first(p.Name))
			}
			if len(names) > 0 {
				send.Label = Text{"Jetzt sagen", "Tell them now"}
				k := Text{" weiß", " does not know"}
				if len(names) > 1 {
					k = Text{" wissen", " do not know"}
				}
				out = append(out, Wait{ID: "told-" + r.team + mon.String(), Kind: "plan", Page: page, Title: Text{and(names, "und") + k.DE + " noch nicht, was sich im Plan geändert hat", and(names, "and") + k.EN + " yet what changed in the plan"},
					Why: Text{"Jeder bekommt eine Mail mit dem, was neu ist. Bis dahin rechnet niemand damit.", "Everyone gets a mail with what is new. Until then nobody counts on it."}, Do: &send})
			}
			continue
		}
		// The week that runs only matters where there was a plan before it.
		if len(r.drafts[mon]) == 0 || mon == this && len(r.out) == 0 {
			continue
		}
		gaps := 0
		for _, s := range r.drafts[mon] {
			if s.Person == "" {
				gaps++
			}
		}
		by := shiftplan.NoticeBy(mon, law.NoticeDays)
		look := Act{Label: Text{"Ansehen", "Look at it"}, Page: page}
		send.Label = Text{"Dem Team schicken", "Send to the team"}
		w := Wait{ID: "plan-" + r.team + mon.String(), Kind: "plan", Due: by, later: by.Sub(today) > 1, Title: Text{"Der Plan " + at.DE + " ist fertig", "The plan " + at.EN + " is ready"}, Do: &send, Other: []Act{look},
			Why: Text{"Alles ist besetzt.", "Everything is filled."}}
		if gaps > 0 {
			open := Text{fmt.Sprintf("sind %d Schichten", gaps), fmt.Sprintf("%d shifts are", gaps)}
			if gaps == 1 {
				open = Text{"ist eine Schicht", "one shift is"}
			}
			w.Title = Text{"Im Plan " + at.DE + " " + open.DE + " noch offen", "In the plan " + at.EN + " " + open.EN + " still open"}
			w.Why = Text{"Nach den Regeln kann dort niemand. Woran es liegt, steht an der Lücke.", "By the rules nobody can be there. The gap says why."}
			look.Label, send.Label = Text{"Lücken ansehen", "Look at the gaps"}, Text{"So schicken", "Send as it is"}
			w.Do, w.Other = &look, []Act{send}
		}
		if by.Before(today) {
			w.Why.DE += " Es ist schon knapp: Wer weniger als vier Tage vorher davon erfährt, darf Nein sagen."
			w.Why.EN += " It is tight already: who hears of it less than four days ahead may say no."
		} else {
			w.Why.DE += " Schick ihn bis " + dayText(by).DE + ", danach muss nicht mehr jeder kommen."
			w.Why.EN += " Send it by " + dayText(by).EN + ", after that not everybody has to come."
		}
		out = append(out, w)
		break // one week at a time
	}
	return out
}

// laterLast puts what has days to spare behind everything else.
func laterLast(a, b Wait) int {
	switch {
	case a.later == b.later:
		return 0
	case a.later:
		return 1
	}
	return -1
}

// waitOpen is one card for the open shifts of one person, or of nobody. While
// people think about it there is nothing to do, unless it takes too long.
func (r *crew) waitOpen(who string, l []Shift) (Wait, bool) {
	ids, names, mine, late := []string{}, []string{}, []string{}, false
	l = slices.DeleteFunc(l, func(s Shift) bool {
		thinks := slices.ContainsFunc(r.asked[s.ID], func(a ask) bool { return !a.no })
		slow := s.askedAt < r.Now.UTC().Add(-4*time.Hour).Format(time.RFC3339)
		late = late || thinks && slow
		return thinks && !slow
	})
	if len(l) == 0 {
		return Wait{}, false
	}
	for _, s := range l {
		c := r.cover(s)
		if len(c.Ask) > 0 {
			ids = append(ids, s.ID)
		}
		if slices.ContainsFunc(c.People, func(p CoverPerson) bool { return p.Can && p.ID == r.By.ID }) {
			mine = append(mine, s.ID)
		}
		for _, id := range c.Ask {
			if p, _ := r.who(id); !slices.Contains(names, first(p.Name)) {
				names = append(names, first(p.Name))
			}
		}
	}
	s, p := l[0], Person{}
	look := Act{Label: Text{"Im Plan ansehen", "See it in the plan"}, Page: "/plan?team=" + r.team + "&week=" + s.Day.Monday().String()}
	w := Wait{ID: "open-" + r.team + who + s.ID, Kind: "shift", Due: s.Day, Urgent: s.Day.Sub(r.today()) < 2, Do: &look}
	at, h := r.soon(s.Day), Text{" von " + hhmm(s.From) + " bis " + hhmm(s.To), " from " + hhmm(s.From) + " to " + hhmm(s.To)}
	w.Title = Text{"Für die Schicht " + at.DE + h.DE + " fehlt noch jemand", "Somebody is missing for the shift " + at.EN + h.EN}
	if who != "" {
		p, _ = r.who(who)
		w.Person, w.Name = p.ID, p.Name
		w.Title = Text{first(p.Name) + " fehlt " + at.DE + h.DE, first(p.Name) + " is missing " + at.EN + h.EN}
	}
	if len(l) > 1 {
		w.Title = Text{fmt.Sprintf("%d Schichten sind offen", len(l)), fmt.Sprintf("%d shifts are open", len(l))}
		if who != "" {
			w.Title = Text{first(p.Name) + " fehlt: " + w.Title.DE, first(p.Name) + " is missing: " + w.Title.EN}
		}
		for i, s := range l[:min(3, len(l))] {
			if i > 0 {
				w.Why = Text{w.Why.DE + ". ", w.Why.EN + ". "}
			}
			w.Why = Text{w.Why.DE + s.When().DE, w.Why.EN + s.When().EN}
		}
		w.Why = Text{w.Why.DE + ". ", w.Why.EN + ". "}
	}
	switch {
	case len(names) > 0:
		can := Text{and(names, "und") + " können.", and(names, "and") + " can."}
		label := Text{and(names, "und") + " fragen", "Ask " + and(names, "and")}
		if len(names) == 1 {
			can.DE = names[0] + " kann."
		} else if len(names) > 3 {
			label = Text{fmt.Sprintf("Alle %d fragen, die können", len(names)), fmt.Sprintf("Ask all %d who can", len(names))}
		}
		if late {
			w.Why = Text{w.Why.DE + "Bisher hat niemand zugesagt. ", w.Why.EN + "Nobody has said yes so far. "}
		}
		if first := (Text{" Wer zuerst zusagt, hat die Schicht.", " The first yes gets the shift."}); len(names) > 1 {
			can = Text{can.DE + first.DE, can.EN + first.EN}
		}
		w.Why = Text{w.Why.DE + can.DE + " Fragst du nicht, bleibt sie offen.", w.Why.EN + can.EN + " If you do not ask, it stays open."}
		w.Do, w.Other = &Act{Op: "askForCover", Label: label, In: map[string]any{"shifts": ids}}, []Act{look}
	case late:
		w.Why = Text{w.Why.DE + "Gefragt sind alle, die können, aber niemand hat geantwortet. Ruf am besten kurz an.", w.Why.EN + "Everybody who can has been asked, but nobody has answered. Best give them a call."}
	case len(mine) > 0:
		w.Why = Text{w.Why.DE + "Von den anderen kann gerade niemand, du könntest aber selbst.", w.Why.EN + "None of the others can right now, but you could yourself."}
		w.Do, w.Other = &Act{Op: "takeShift", Label: Text{"Selbst übernehmen", "Take it myself"}, In: map[string]any{"shift": mine[0]}}, []Act{look}
	default:
		w.Why = Text{w.Why.DE + "Von den anderen kann gerade niemand. Bei wem was dagegen spricht, steht an der Schicht.", w.Why.EN + "None of the others can right now. The shift says what speaks against whom."}
	}
	if r.By.HR {
		w.Title = Text{r.team + ": " + w.Title.DE, r.team + ": " + w.Title.EN}
	}
	return w, true
}
