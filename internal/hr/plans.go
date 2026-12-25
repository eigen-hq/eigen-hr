package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// Plan is a week of a team as the asker may see it.
type Plan struct {
	Team   string     `json:"team"`
	Teams  []PlanTeam `json:"teams"` // the ones they may look at
	Monday civil.Date `json:"monday"`
	// State: none (nobody said yet what the team needs), draft, or out.
	State string `json:"state"`
	// Lead: the asker plans this team and sees what goes with it.
	Lead bool `json:"lead"`
	// TellBy is the last day to tell people of a draft, so that everybody has to come.
	TellBy civil.Date `json:"tellBy,omitzero"`
	// Told is when people were told last, Tell who does not know yet what changed.
	Told string   `json:"told,omitempty"`
	Tell []string `json:"tell"`
	// Says names who has shifts in a plan that is out and hears of it from nobody; the team it tells when a draft
	// comes.
	Says   *Text        `json:"says,omitempty"`
	Days   []PlanDay    `json:"days"`
	People []PlanPerson `json:"people"`
	Shifts []Shift      `json:"shifts"`
	Added  string       `json:"added,omitempty" jsonschema:"addShift: the id of the new shift"`
	Left   *Text        `json:"left,omitempty" jsonschema:"askForCover: who was named and is not asked, and why"`
	First  civil.Date   `json:"first"` // the weeks there are to look at
	Last   civil.Date   `json:"last"`
	Ahead  []PlanWeek   `json:"ahead,omitempty" jsonschema:"for who plans the team: this week and the ones to come in short, to see where it gets tight"`
}

// PlanWeek is a week in short: what is open, and who is half a day or more
// off the hours agreed.
type PlanWeek struct {
	Monday civil.Date `json:"monday"`
	State  string     `json:"state"`
	Open   int        `json:"open"`
	Gaps   []Text     `json:"gaps,omitempty" jsonschema:"when the open shifts are, the first six"`
	Off    []PlanOff  `json:"off,omitempty" jsonschema:"who is four hours or more over or under what is agreed"`
}

// PlanOff is somebody whose week is far from the hours agreed, in minutes.
type PlanOff struct {
	Name    string `json:"name"`
	Planned int    `json:"planned"`
	Due     int    `json:"due"`
}

// ahead is this week and the ones to come in short.
func (r *crew) ahead() (out []PlanWeek) {
	this := r.today().Monday()
	for mon := this; !mon.After(this.Add(7 * (planWeeks - 1))); mon = mon.Add(7) {
		w := PlanWeek{Monday: mon, State: "draft"}
		if _, isOut := r.out[mon]; isOut {
			w.State = "out"
		}
		for _, s := range r.week(mon) {
			if s.Person != "" || s.vacant() || s.Day.Before(r.today()) {
				continue
			}
			if w.Open++; w.Open <= 6 {
				w.Gaps = append(w.Gaps, s.When())
			}
		}
		for _, p := range r.people {
			if is, due := r.put.Planned(p.ID, mon), r.wants(p, mon); is-due >= 240 || due-is >= 240 {
				w.Off = append(w.Off, PlanOff{p.Name, is, due})
			}
		}
		out = append(out, w)
	}
	return out
}

// PlanTeam is a team one may look at.
type PlanTeam struct {
	Name  string `json:"name"`
	Plans bool   `json:"plans"` // it works in shifts
	Lead  bool   `json:"lead"`
	// boss leads most of the team: open shifts are theirs to see to.
	boss string
}

// PlanDay is a day of the plan.
type PlanDay struct {
	Day     civil.Date `json:"day"`
	Holiday string     `json:"holiday,omitempty"`
	Closed  bool       `json:"closed,omitempty"` // nobody is needed
}

// PlanPerson is a line of the plan. Hours and times off are for who plans.
type PlanPerson struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Title   string            `json:"title"`
	Planned *int              `json:"planned,omitempty"` // minutes
	Due     int               `json:"due,omitempty"`     // minutes the contract asks of the week
	Away    []civil.Date      `json:"away"`              // never why
	Cannot  []shiftplan.Block `json:"cannot,omitempty"`
	// NotAlone: the plan never leaves them alone in a shift.
	NotAlone bool `json:"notAlone,omitempty"`
}

// teams are the teams the asker may look at: who looks after people plans
// all, a lead the ones they lead somebody in, everyone sees their own.
func (d *Do) teams() ([]PlanTeam, error) {
	own := ""
	if d.By.ID != "" {
		p, err := d.person(d.By.ID)
		if err != nil {
			return nil, err
		}
		own = p.Team
	}
	// UNION and not UNION ALL, so a circle of leads ends.
	l, err := list(d, func(r scanner) (t PlanTeam, err error) { return t, r.Scan(&t.Name, &t.Lead, &t.Plans, &t.boss) },
		`WITH RECURSIVE led(id) AS (SELECT id FROM people WHERE lead = ?1 AND lead <> '' UNION SELECT p.id FROM people p JOIN led ON p.lead = led.id)
		SELECT team, max(?2 OR id IN (SELECT id FROM led)) AS mine, EXISTS (SELECT 1 FROM needs WHERE needs.team = people.team) OR EXISTS (SELECT 1 FROM plans WHERE plans.team = people.team),
		coalesce(`+teamLead+`, '') FROM people
		WHERE team <> '' AND start <> '' AND (end = '' OR end >= ?3) GROUP BY team HAVING mine OR team = ?4 ORDER BY 2 DESC, 3 DESC, team COLLATE NOCASE`, d.By.ID, d.By.HR, d.today(), own)
	return l, err
}

// planTeam finds the team asked for, or the one that fits best.
func (d *Do) planTeam(name string) (PlanTeam, []PlanTeam, error) {
	l, err := d.teams()
	if err != nil {
		return PlanTeam{}, l, err
	}
	if name == "" && len(l) > 0 {
		// Who looks after people begins with their own team only if it plans.
		best := slices.IndexFunc(l, func(t PlanTeam) bool { return t.Plans })
		return l[max(0, best)], l, nil
	}
	for _, t := range l {
		if strings.EqualFold(t.Name, name) {
			return t, l, nil
		}
	}
	if name == "" {
		return PlanTeam{}, l, fault(409, "no-team", Text{"Du bist noch in keinem Team.", "You are in no team yet."}, Text{"Ein Plan gehört zu einem Team.", "A plan belongs to a team."}, Text{"Sag der Personalstelle, wo du arbeitest.", "Tell who looks after people where you work."}, "")
	}
	return PlanTeam{}, l, d.notYourPlan(name)
}

// teamLead is who leads most of a team; notYourPlan names them.
const teamLead = `(SELECT q.lead FROM people q WHERE q.team = people.team AND q.lead <> '' GROUP BY q.lead ORDER BY count(*) DESC, q.lead IN (SELECT id FROM people i WHERE i.team = people.team) DESC LIMIT 1)`

func (d *Do) notYourPlan(team string) error {
	next := Text{"Frag die Leitung des Teams.", "Ask who leads the team."}
	lead, _, err := one(d, text, `SELECT coalesce(`+teamLead+`, '') FROM people WHERE team = ? COLLATE NOCASE LIMIT 1`, team)
	if err != nil {
		return err
	}
	if n := d.Name(lead); n != "" {
		next = Text{"Frag " + n + ".", "Ask " + n + "."}
	}
	return fault(403, "not-your-plan", Text{"Diesen Plan macht jemand anderes.", "Somebody else makes this plan."},
		Text{"Einen Plan ändert, wer das Team leitet. Ansehen kann ihn das Team.", "Who leads the team changes its plan. The team can look at it."}, next, "")
}

// planning opens a team's plan for who may change it.
func (d *Do) planning(team string) (*crew, error) {
	t, _, err := d.planTeam(team)
	if err != nil {
		return nil, err
	}
	if !t.Lead {
		return nil, d.notYourPlan(t.Name)
	}
	return d.crew(t.Name)
}

// Plan shows a week of a team. No week named: the one that runs, or the next
// once nobody works any more in this one.
func (d *Do) Plan(team string, day civil.Date) (Plan, error) {
	t, all, err := d.planTeam(team)
	if err != nil {
		return Plan{}, err
	}
	r, err := d.crew(t.Name)
	if err != nil {
		return Plan{}, err
	}
	this := d.today().Monday()
	if day.IsZero() {
		day = this
		_, out := r.out[this]
		if ahead := slices.ContainsFunc(r.week(this), func(s Shift) bool { return !s.Day.Before(r.today()) }); !(out && ahead) && (t.Lead || len(r.out) > 0) {
			day = this.Add(7)
		}
	}
	return r.show(t, all, day.Monday()), nil
}

func (r *crew) show(t PlanTeam, all []PlanTeam, mon civil.Date) Plan {
	this := r.today().Monday()
	week, out := r.out[mon]
	p := Plan{Team: t.Name, Teams: all, Monday: mon, State: "draft", Lead: t.Lead, Tell: []string{}, Days: []PlanDay{}, People: []PlanPerson{}, Shifts: []Shift{}, First: this.Add(-28), Last: this.Add(7 * (planWeeks - 1))}
	if out {
		p.State, p.Told = "out", week.At
	} else if len(r.needs) == 0 {
		p.State = "none"
	} else if p.TellBy = shiftplan.NoticeBy(mon, law.NoticeDays); !t.Lead {
		says := r.comes(mon, t.boss)
		p.Says = &says
	}
	for i := range 7 {
		x := PlanDay{Day: mon.Add(i), Closed: true}
		x.Holiday = r.holiday(x.Day)
		for _, n := range r.needs {
			x.Closed = x.Closed && r.must(n, x.Day) == 0
		}
		p.Days = append(p.Days, x)
	}
	if out && t.Lead {
		for _, x := range r.untold(mon) {
			p.Tell = append(p.Tell, x.Name)
		}
	}
	shifts := r.week(mon)
	if out && t.Lead {
		p.Says = r.unreached(shifts)
	}
	if t.Lead && len(r.needs) > 0 {
		p.Ahead = r.ahead()
	}
	if !out && !t.Lead {
		shifts = nil // a plan in the making is nobody's plan yet
	}
	planned := map[string]int{}
	for _, s := range shifts {
		if s.vacant() {
			continue
		}
		if s.Person != "" {
			planned[s.Person] += s.minutes(r.jobs[s.Person].MinorOn(s.Day))
		}
		p.Shifts = append(p.Shifts, r.seen(s, t.Lead))
	}
	for _, x := range r.people {
		if x.Start.After(mon.Add(6)) || !x.End.IsZero() && x.End.Before(mon) {
			continue
		}
		l := PlanPerson{ID: x.ID, Name: x.Name, Title: x.Title, Away: []civil.Date{}}
		for i := range 7 {
			if day := mon.Add(i); r.off(x, day, true) && !(r.quiet(x, day) && !r.By.HR) && r.jobs[x.ID].Due(x.state(r.set), day)+planned[x.ID] > 0 {
				l.Away = append(l.Away, day)
			}
		}
		if t.Lead {
			n := planned[x.ID]
			l.Planned, l.Due, l.Cannot, l.NotAlone = &n, r.wants(x, mon), r.cannot[x.ID], r.paired[x.ID]
			for i := range 7 {
				if day := mon.Add(i); r.quiet(x, day) && !r.By.HR {
					l.Due += r.jobs[x.ID].Due(x.state(r.set), day)
				}
			}
		}
		p.People = append(p.People, l)
	}
	return p
}

// comes tells the team when the plan of a week comes that is not out, and what
// can still be said about it.
func (r *crew) comes(mon civil.Date, boss string) Text {
	at, today, lead := short(mon), r.today(), r.Name(boss)
	if !mon.After(today) {
		return Text{"Für die Woche ab " + at.DE + " gibt es keinen Plan.", "There is no plan for the week from " + at.EN + "."}
	}
	by := shiftplan.NoticeBy(mon, law.NoticeDays)
	out := Text{"Der Plan für die Woche ab " + at.DE + " wird noch gemacht. Er soll bis " + dayText(by).DE + " da sein.", "The plan for the week from " + at.EN + " is still being made. It should be here by " + dayText(by).EN + "."}
	if by.Before(today) {
		out = Text{"Der Plan für die Woche ab " + at.DE + " wird noch gemacht. Er sollte seit " + dayText(by).DE + " da sein.", "The plan for the week from " + at.EN + " is still being made. It should have been here since " + dayText(by).EN + "."}
	}
	out = also(out, Text{"Kannst du an einem Tag nicht, sag es jetzt, dann geht der Plan darum herum.", "If you cannot work on a day, say so now, and the plan goes around it."})
	if lead != "" {
		out = also(out, Text{"Alles andere besprichst du am besten jetzt mit " + first(lead) + ".", "Anything else is best talked over with " + first(lead) + " now."})
	}
	return out
}

// unreached are the ones with shifts from today on whom neither a mail nor an
// account tells of them.
func (r *crew) unreached(shifts []Shift) *Text {
	var names []string
	for _, p := range r.people {
		if p.Sub == "" && p.Reach() == "" && slices.ContainsFunc(shifts, func(s Shift) bool { return s.Person == p.ID && !s.Day.Before(r.today()) }) {
			names = append(names, first(p.Name))
		}
	}
	if len(names) == 0 {
		return nil
	}
	return &Text{and(names, "und") + many(len(names), " hat", " haben") + " weder ein Konto noch eine Mailadresse, der Plan kommt dort nicht an. Sag die Schichten selbst, oder gib einen Ausdruck mit.",
		and(names, "and") + many(len(names), " has", " have") + " neither an account nor a mail address, so the plan does not get there. Tell them their shifts yourself, or hand them a print."}
}

// seen is a shift as the asker may see it: who does not plan learns neither
// why somebody stands there nor who is missing.
func (r *crew) seen(s Shift, lead bool) Shift {
	if p, ok := r.who(s.Person); ok {
		s.Name = p.Name
	} else if s.Person != "" {
		s.Name = r.Name(s.Person) // in another team by now
	}
	if !lead {
		x := Shift{ID: s.ID, Team: s.Team, Day: s.Day, From: s.From, To: s.To, Break: s.Break, Skill: s.Skill, Person: s.Person, Name: s.Name, Offered: s.Offered}
		if s.Wish == r.By.ID {
			x.Wish = s.Wish
		}
		if o, ok := r.other(s); ok && (s.Person == r.By.ID || o.Person == r.By.ID) {
			x.Swap = s.Swap
		}
		return x
	}
	if why := r.reason(s); why.DE != "" {
		s.Why = &why
	}
	for _, a := range r.asked[s.ID] {
		s.Asked++
		if a.no {
			s.Cannot++
		}
	}
	return s
}

// reason says in a sentence why somebody stands there, or why nobody does.
func (r *crew) reason(s Shift) Text {
	p, ok := r.who(s.Person)
	if !ok {
		if s.Person != "" || s.Day.Before(r.today()) {
			return Text{}
		}
		why, way := r.gap(s)
		if s.Hand {
			mine := Text{"Auf deinen Wunsch noch offen.", "Left open, as you wanted."}
			if way {
				mine = Text{mine.DE + " " + why.DE, mine.EN + " " + why.EN}
			}
			return mine
		}
		return why
	}
	n := first(p.Name)
	if r.put.Alone(p.ID, s.Day) {
		return Text{n + " wäre hier zeitweise allein, und das soll nicht sein.", n + " would be alone here for a while, which is not to be."}
	}
	mon := s.Day.Monday()
	is, due := r.put.Planned(p.ID, mon), r.wants(p, mon)
	sum := Text{fmt.Sprintf("In dieser Woche sind es %s, vereinbart sind %s.", clock(is), clock(due)), fmt.Sprintf("That makes %s this week, %s are agreed.", clock(is), clock(due))}
	if _, out := r.out[mon]; is > due && !out && !s.Hand {
		if even, ok := r.put.Even(p.ID, mon); ok && even == mon {
			sum.DE += " In den Wochen davor waren es zu wenig."
			sum.EN += " The weeks before had too few."
		} else if ok {
			sum.DE += " Das gleicht sich bis zum " + short(even.Add(6)).DE + " aus."
			sum.EN += " That evens out by " + short(even.Add(6)).EN + "."
		}
	}
	say := func(de, en string) Text { return Text{de + " " + sum.DE, en + " " + sum.EN} }
	switch {
	case s.Hand:
		return say("Von Hand so gesetzt.", "Set by hand.")
	case s.why == shiftplan.Only:
		return say("Außer "+n+" konnte da niemand mehr.", "Nobody but "+n+" was left who could.")
	case s.why == shiftplan.Usual:
		return say(n+" arbeitet sonst auch um diese Zeit.", n+" usually works at this time.")
	case s.why == shiftplan.Turn:
		return say("Die anderen hatten zuletzt mehr Wochenenden.", "The others had more weekends lately.")
	case s.why == shiftplan.Extra && is > due:
		if less := is - s.minutes(r.jobs[p.ID].MinorOn(s.Day)); is-due < due-less {
			return say("Mehr als nötig, sonst wären es für "+n+" nur "+clock(less)+".", "More than needed, or "+n+" would have only "+clock(less)+".")
		}
		return say("Mehr als nötig, weil es für "+n+" in den Wochen davor zu wenig war.", "More than needed, because "+n+" had too few in the weeks before.")
	case s.why == shiftplan.Extra:
		return say("Mehr als nötig, damit "+n+" auf die vereinbarten Stunden kommt.", "More than needed, so "+n+" gets the hours agreed.")
	case s.why == shiftplan.Hours:
		return say(n+" hatte in der Woche noch Stunden frei.", n+" still had hours to go that week.")
	}
	return sum
}

// and joins names the way one says them.
func and(l []string, word string) string {
	if len(l) < 2 {
		return join(l)
	}
	return join(l[:len(l)-1]) + " " + word + " " + l[len(l)-1]
}

// hitText says what speaks against somebody taking a shift. Without a name it
// speaks to them.
func hitText(h shiftplan.Hit, name string, s Shift) Text {
	me := name == ""
	v := func(third, second string) string { // the verb that fits
		if me {
			return "Du " + second
		}
		return name + " " + third
	}
	en := func(third, second string) string {
		if me {
			return "You " + second
		}
		return name + " " + third
	}
	switch h.Reason {
	case shiftplan.Away:
		return Text{v("ist", "bist") + " an dem Tag nicht da.", en("is", "are") + " away that day."}
	case shiftplan.Taken:
		return Text{v("hat", "hast") + " an dem Tag schon eine Schicht.", en("has", "have") + " a shift that day already."}
	case shiftplan.Rest:
		return Text{v("hätte", "hättest") + " nur " + clock(h.Is) + " Ruhe zwischen zwei Schichten, " + itoa(h.Must/60) + " Stunden müssen es sein.", en("would have", "would have") + " only " + clock(h.Is) + " of rest between two shifts, it takes " + itoa(h.Must/60) + " hours."}
	case shiftplan.Long:
		return Text{"Die Schicht wäre mit " + clock(h.Is) + " zu lang, mehr als " + itoa(h.Must/60) + " Stunden sind nicht erlaubt.", "At " + clock(h.Is) + " the shift would be too long, no more than " + itoa(h.Must/60) + " hours are allowed."}
	case shiftplan.Time:
		return Text{v("ist", "bist") + " unter 18 und darf nur zwischen 6 und 20 Uhr arbeiten.", en("is", "are") + " under 18 and may only work between 6 and 20 o'clock."}
	case shiftplan.Sunday:
		return Text{v("ist", "bist") + " unter 18 und hat sonntags und an Feiertagen frei.", en("is", "are") + " under 18 and off on Sundays and public holidays."}
	case shiftplan.Sundays:
		return Text{v("hat", "hast") + " in einem Jahr schon an " + itoa(h.Is) + " Sonntagen gearbeitet. Fünfzehn müssen frei bleiben.", en("has", "have") + " worked on " + itoa(h.Is) + " Sundays in a year already. Fifteen have to stay free."}
	case shiftplan.Days:
		return Text{v("ist", "bist") + " unter 18 und darf nur an fünf Tagen in der Woche arbeiten.", en("is", "are") + " under 18 and may only work five days a week."}
	case shiftplan.Week:
		return Text{v("käme", "kämst") + " auf " + clock(h.Is) + " in der Woche, mehr als " + itoa(h.Must/60) + " sollen es nicht sein.", en("would get to", "would get to") + " " + clock(h.Is) + " in the week, it should not be more than " + itoa(h.Must/60) + "."}
	case shiftplan.Row:
		return Text{v("hätte", "hättest") + " dann " + itoa(h.Is) + " Tage am Stück.", en("would have", "would have") + " " + itoa(h.Is) + " days in a row then."}
	case shiftplan.Quiet: // the same words as for everybody who said no when asked
		return Text{v("kann", "kannst") + " diesmal nicht.", en("cannot", "cannot") + " this time."}
	case shiftplan.Birth:
		return Text{v("erwartet", "erwartest") + " ein Kind: höchstens achteinhalb Stunden am Tag, zwischen 6 und 20 Uhr, nicht mehr Stunden als vereinbart, und sonntags und an Feiertagen nur, wenn " + map[bool]string{true: "du es selbst willst.", false: "sie es selbst will."}[me], en("expects", "expect") + " a child: at most eight and a half hours a day, between 6 and 20 o'clock, no more hours than agreed, and on Sundays and public holidays only if " + map[bool]string{true: "you want to.", false: "she wants to."}[me]}
	case shiftplan.Skill:
		return Text{"Für diese Schicht braucht es " + s.Skill + ".", "This shift takes " + s.Skill + "."}
	case shiftplan.Alone:
		return Text{v("soll", "sollst") + " nie allein arbeiten, und in dieser Schicht wäre nicht die ganze Zeit jemand dabei.", en("is", "are") + " never to work alone, and nobody would be there with " + map[bool]string{true: "you", false: name}[me] + " the whole time."}
	case shiftplan.Cannot:
		day := s.Day.Weekday()
		on := Text{" kann " + weekdays[day].DE, " cannot work on " + day.String() + "s"}
		if h.Once {
			if h.Is == 0 && h.Must >= 1440 {
				return Text{v("hat", "hast") + " an dem Tag frei.", en("is", "are") + " off that day."}
			}
			on = Text{" kann an dem Tag", " cannot work that day"}
		}
		at := Text{on.DE + " von " + hhmm(h.Is) + " bis " + hhmm(h.Must) + " nicht.", on.EN + " from " + hhmm(h.Is) + " to " + hhmm(h.Must) + "."}
		switch {
		case h.Is == 0 && h.Must >= 1440:
			at = Text{on.DE + " nicht.", on.EN + "."}
		case h.Must >= 1440:
			at = Text{on.DE + " ab " + hhmm(h.Is) + " nicht.", on.EN + " from " + hhmm(h.Is) + " on."}
		case h.Is == 0:
			at = Text{on.DE + " vor " + hhmm(h.Must) + " nicht.", on.EN + " before " + hhmm(h.Must) + "."}
		}
		if me {
			return Text{"Du" + strings.Replace(at.DE, " kann ", " kannst ", 1), "You" + at.EN}
		}
		return Text{name + at.DE, name + at.EN}
	}
	return Text{v("käme", "kämst") + " auf " + clock(h.Is) + " in der Woche, vereinbart sind " + clock(h.Must) + ".", en("would get to", "would get to") + " " + clock(h.Is) + " in the week, " + clock(h.Must) + " are agreed."}
}

// ShiftMove changes one shift: who works it, when, on which day.
type ShiftMove struct {
	Shift  string     `json:"shift" jsonschema:"the shift's id, from getPlan"`
	Person string     `json:"person,omitempty" jsonschema:"who shall work it. Someone who has a shift that day swaps with who had this one"`
	Fill   string     `json:"fill,omitempty" jsonschema:"for an open shift: who takes the one person leaves for it, as the swap of findCover says"`
	Open   bool       `json:"open,omitempty" jsonschema:"nobody shall work it for now. Who had it is off that day"`
	Day    civil.Date `json:"day,omitzero" jsonschema:"another day of the same week"`
	From   int        `json:"from,omitempty" jsonschema:"minutes from midnight"`
	To     int        `json:"to,omitempty" jsonschema:"minutes from midnight, past midnight more than 1440"`
	Break  int        `json:"break,omitempty" jsonschema:"minutes"`
	Anyway bool       `json:"anyway,omitempty" jsonschema:"only after a person heard what speaks against it and wants it all the same. What the law forbids stays refused"`
}

var errNoShift = notFound("Diese Schicht", "This shift")

// shift finds a shift of any team by its id, also one only the planner wrote.
func (d *Do) shift(id string) (*crew, Shift, error) {
	team, ok, err := one(d, text, `SELECT team FROM shifts WHERE id = ?`, id)
	if err == nil && !ok {
		need, _, _ := strings.Cut(id, "-")
		team, ok, err = one(d, text, `SELECT team FROM needs WHERE id = ?`, need)
	}
	if err == nil && !ok {
		err = errNoShift
	}
	if err != nil {
		return nil, Shift{}, err
	}
	r, err := d.crew(team)
	if err != nil {
		return nil, Shift{}, err
	}
	for _, s := range r.rows {
		if _, out := r.out[s.Day.Monday()]; out && s.ID == id {
			return r, s, nil
		}
	}
	for _, l := range r.drafts {
		for _, s := range l {
			if s.ID == id {
				return r, s, nil
			}
		}
	}
	return r, Shift{}, errNoShift
}

// planShift finds a shift for who may change it.
func (d *Do) planShift(id string) (*crew, Shift, error) {
	r, s, err := d.shift(id)
	if err != nil {
		return r, s, err
	}
	if t, _, err := d.planTeam(r.team); err != nil {
		return r, s, err
	} else if !t.Lead {
		return r, s, d.notYourPlan(t.Name)
	}
	if s.Day.Before(d.today()) {
		return r, s, fault(409, "past", Text{"Dieser Tag ist vorbei.", "That day is over."}, Text{"Der Plan zeigt, wie es gedacht war. Gezählt wird, was jeder als Arbeitszeit bestätigt.", "The plan shows how it was meant. What counts is the time everyone confirms."}, Text{"Ändere die Arbeitszeit des Tages.", "Change the day's working time."}, "tellDay")
	}
	return r, s, nil
}

// fits refuses what the law forbids, and asks once about what is merely not
// good. In a week that is not out only what a person decided stands in the
// way: the planner writes the rest around it.
func (r *crew) fits(p string, s Shift, anyway bool) error {
	x, ok := r.who(p)
	if !ok {
		return notFound("Diesen Menschen im Team", "This person in the team")
	}
	for _, o := range r.drafts[s.Day.Monday()] {
		if o.Person == p && !o.Hand && o.ID != s.ID {
			r.put.Take(r.plan(o))
		}
	}
	hits := r.put.Check(p, r.plan(s))
	name := first(x.Name)
	for _, h := range hits {
		if !h.Law {
			continue
		}
		title, why := Text{"Das geht mit " + name + " nicht.", "This does not work with " + name + "."}, r.against(x, h, s)
		if o, ok := r.put.Near(p, r.plan(s)); ok {
			at := Shift{From: o.From, To: o.To}.hours()
			if h.Reason == shiftplan.Quiet {
				why = Text{"Zu dieser Zeit passt es nicht.", "It does not fit at this time."}
			}
			return fault(409, "not-allowed", title, why, Text{upper(at.DE) + " ginge es. Oder nimm jemand anderen.", upper(at.EN) + " would work. Or take somebody else."}, "moveShift")
		}
		if h.Reason == shiftplan.Cannot {
			return fault(409, "not-allowed", title, why, Text{"Nimm jemand anderen. Wenn es doch geht, übernimmt " + name + " die Schicht am besten selbst.", "Take somebody else. If it works after all, " + name + " best takes the shift themselves."}, "findCover")
		}
		return fault(409, "not-allowed", title, why, Text{"Nimm jemand anderen oder eine andere Zeit.", "Take somebody else or another time."}, "findCover")
	}
	if anyway {
		return nil
	}
	if len(hits) > 0 {
		return fault(409, "better-not", Text{"Besser nicht mit " + name + ".", "Better not with " + name + "."}, hitText(hits[0], name, s), Text{"Nimm jemand anderen, oder mach es trotzdem.", "Take somebody else, or do it anyway."}, "")
	}
	if _, out := r.out[s.Day.Monday()]; out && p != r.By.ID && s.Day.Sub(r.today()) <= law.NoticeDays {
		return fault(409, "better-not", Text{"So kurzfristig muss " + name + " nicht mehr kommen.", "At such short notice " + name + " need not come."}, Text{"Wer eine Schicht nicht mindestens vier Tage vorher kennt, darf Nein sagen.", "Who does not know of a shift four days ahead may say no."}, Text{"Frag " + name + " erst, oder mach es, wenn ihr schon gesprochen habt.", "Ask " + name + " first, or do it if you have talked already."}, "askForCover")
	}
	return nil
}

// on finds the shift someone has on a day.
func (r *crew) on(person string, day civil.Date) (Shift, bool) {
	for _, s := range r.week(day.Monday()) {
		if s.Person == person && s.Day == day {
			return s, true
		}
	}
	return Shift{}, false
}

// keep writes a shift a person decided about. In a week that is not out an
// extra shift gets a name of its own, as the planner may write another.
func (r *crew) keep(s Shift) error {
	s.settle()
	if _, out := r.out[s.Day.Monday()]; !out && s.Extra {
		s.ID, s.Extra = newID("s"), false
	} else if out {
		s.Hand = false // the whole week is as people know it
		if err := r.exec(`DELETE FROM x_asks WHERE shift = ?`, s.ID); err != nil {
			return err
		}
		if s.Person != "" {
			if err := r.expect(s.Person, s.Day.Monday()); err != nil {
				return err
			}
		}
	}
	return r.saveShift(s)
}

// hold keeps the rest of a week that is not out as it stands, so one change
// does not upset the others. Only whom the change is about is planned anew,
// or they would get too many hours, or too few.
func (r *crew) hold(mon civil.Date, but string) error {
	for _, s := range r.drafts[mon] {
		var err error
		if s.Person == but && !s.Hand {
			err = r.exec(`DELETE FROM shifts WHERE id = ?`, s.ID)
		} else if s.Person != "" && !s.Hand {
			err = r.saveShift(s)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// expect fixes what the week asks of somebody who had no part in it so far.
func (r *crew) expect(person string, mon civil.Date) error {
	p, ok := r.who(person)
	if !ok {
		return nil
	}
	return r.exec(`INSERT INTO planned (`+toldCols+`) VALUES (?, ?, ?, ?, '[]') ON CONFLICT (person, monday) DO NOTHING`, person, mon, r.since(mon), r.due(p, mon))
}

// MoveShift changes a shift and answers with the week as it is then.
func (d *Do) MoveShift(m ShiftMove) (Plan, error) {
	r, s, err := d.planShift(m.Shift)
	if err != nil {
		return Plan{}, err
	}
	mon := s.Day.Monday()
	if m.Day.IsZero() {
		m.Day = s.Day
	}
	if m.Day.Monday() != mon || m.Day.Before(r.today()) {
		return Plan{}, bad("other-week", Text{"Verschieben geht nur in derselben Woche.", "A shift moves only within its week."}, Text{"Jede Woche geht für sich ans Team.", "Every week goes to the team on its own."}, Text{"Leg dort eine neue Schicht an.", "Add a new shift there."})
	}
	now := s
	now.Day, now.From, now.To, now.Break = m.Day, cmp.Or(m.From, s.From), cmp.Or(m.To, s.To), cmp.Or(m.Break, s.Break)
	if err := sound(&now); err != nil {
		return Plan{}, err
	}
	switch {
	case m.Open:
		now.Person, now.Extra = "", false
	case m.Person != "":
		now.Person = m.Person
	}
	now.Hand = m.Open || now.Person != ""
	if s.Person != "" {
		r.put.Take(r.plan(s))
	}
	var swap *Shift
	_, out := r.out[mon]
	if now.Person != "" {
		other, has := r.on(now.Person, now.Day)
		switch {
		case !has || other.ID == s.ID || s.Day != now.Day:
		case s.Person != "" && s.Person != now.Person: // each takes the other's
			r.put.Take(r.plan(other))
			other.Person, other.Hand = s.Person, true
			swap = &other
		case s.Person == "" && (other.Extra || m.Fill != ""): // over to the open one, and somebody else takes theirs
			r.put.Take(r.plan(other))
			other.Person, other.Hand = m.Fill, m.Fill != ""
			swap = &other
		}
		if err := r.fits(now.Person, now, m.Anyway); err != nil {
			return Plan{}, err
		}
		r.put.Put(r.plan(now))
	}
	if swap != nil && swap.Person != "" {
		if err := r.fits(swap.Person, *swap, m.Anyway); err != nil {
			return Plan{}, err
		}
	}
	if err := r.hold(mon, now.Person); err != nil {
		return Plan{}, err
	}
	if swap != nil && swap.Person == "" {
		err = r.exec(`DELETE FROM shifts WHERE id = ?`, swap.ID) // it was beside the need
	} else if swap != nil {
		if err = r.keep(*swap); err == nil {
			err = r.dayOff(swap.Person, swap.Day, false)
		}
	}
	if err != nil {
		return Plan{}, err
	}
	if now.Day != s.Day {
		// The place on the old day stays to be filled, unless it was only there
		// for somebody's hours. The week may have it under the same name.
		if now.ID = newID("s"); out && !s.Extra {
			left := s
			left.Person = ""
			err = r.keep(left)
		} else {
			err = r.exec(`DELETE FROM shifts WHERE id = ?`, s.ID)
		}
		if err != nil {
			return Plan{}, err
		}
	}
	if err := r.keep(now); err != nil {
		return Plan{}, err
	}
	if now.Person != "" {
		if err := r.dayOff(now.Person, now.Day, false); err != nil {
			return Plan{}, err
		}
	}
	// Whoever is taken off a day is off that day: a plan in the making would
	// give it right back to them. A shift that goes to somebody else, or is
	// dropped, says nothing about who had it: they may still step in.
	if s.Person != "" && swap == nil && (m.Open || now.Day != s.Day) {
		if err := r.dayOff(s.Person, s.Day, true); err != nil {
			return Plan{}, err
		}
	}
	return d.Plan(r.team, mon)
}

// dayOff keeps that somebody is off on a day by the word of who plans, or that
// they are not any more. What they said themselves stays.
func (r *crew) dayOff(person string, day civil.Date, off bool) error {
	l, _, err := one(r.Do, scanBlocks, `SELECT times FROM cannot WHERE person = ?`, person)
	if err != nil {
		return err
	}
	next := slices.DeleteFunc(slices.Clone(l), func(b shiftplan.Block) bool { return b.Day == day && !b.Firm })
	if off {
		next = append(next, shiftplan.Block{Weekday: day.Weekday(), To: 1440, Day: day})
	} else if len(next) == len(l) {
		return nil
	}
	return r.keepTimes(person, next)
}

// sound sees to it that a shift is one: an end after its begin, a break as
// long as the law asks for.
func sound(s *Shift) error {
	if s.From < 0 || s.From >= 1440 || s.To <= s.From || s.To > s.From+16*60 {
		return bad("hours", Text{"Diese Uhrzeiten passen nicht zusammen.", "These hours do not fit together."}, Text{"Eine Schicht hört nach ihrem Beginn auf und dauert keinen ganzen Tag.", "A shift ends after it begins and does not last a whole day."}, Text{"Schau noch einmal auf Beginn und Ende.", "Check begin and end once more."})
	}
	s.Break = min(max(s.Break, law.BreakFor(s.To-s.From, false)), s.To-s.From-15)
	return nil
}

// NewShift is one more shift beside the need.
type NewShift struct {
	Team   string     `json:"team,omitempty" jsonschema:"left out: the asker's"`
	Day    civil.Date `json:"day"`
	From   int        `json:"from" jsonschema:"minutes from midnight"`
	To     int        `json:"to" jsonschema:"minutes from midnight, past midnight more than 1440"`
	Break  int        `json:"break,omitempty"`
	Skill  string     `json:"skill,omitempty" jsonschema:"a job title, only where it takes one"`
	Person string     `json:"person,omitempty" jsonschema:"left out: open, the plan finds somebody"`
	Anyway bool       `json:"anyway,omitempty" jsonschema:"only after a person heard what speaks against it and wants it all the same"`
}

// AddShift puts one more shift into a week.
func (d *Do) AddShift(n NewShift) (Plan, error) {
	r, err := d.planning(n.Team)
	if err != nil {
		return Plan{}, err
	}
	if n.Day.Before(d.today()) || n.Day.Sub(d.today()) >= 7*(planWeeks-1) {
		return Plan{}, bad("day", Text{"An dem Tag kann ich nichts planen.", "I cannot plan on that day."}, Text{fmt.Sprintf("Ein Plan reicht von heute an %d Wochen voraus.", planWeeks-1), fmt.Sprintf("A plan reaches %d weeks ahead from today.", planWeeks-1)}, Text{"Wähle einen anderen Tag.", "Pick another day."})
	}
	s := Shift{ID: newID("s"), Team: r.team, Day: n.Day, From: n.From, To: n.To, Break: n.Break, Skill: strings.TrimSpace(n.Skill), Person: n.Person, Hand: n.Person != ""}
	if err := sound(&s); err != nil {
		return Plan{}, err
	}
	if s.Person != "" {
		if err := r.fits(s.Person, s, n.Anyway); err != nil {
			return Plan{}, err
		}
	}
	if err := r.hold(s.Day.Monday(), s.Person); err != nil {
		return Plan{}, err
	}
	if err := r.keep(s); err != nil {
		return Plan{}, err
	}
	if s.Person != "" {
		if err := r.dayOff(s.Person, s.Day, false); err != nil {
			return Plan{}, err
		}
	}
	p, err := d.Plan(r.team, s.Day)
	p.Added = s.ID
	return p, err
}

// DropShift takes a shift out: that day it takes one person less.
func (d *Do) DropShift(id string) (Plan, error) {
	r, s, err := d.planShift(id)
	if err != nil {
		return Plan{}, err
	}
	mon := s.Day.Monday()
	if err := r.hold(mon, ""); err != nil {
		return Plan{}, err
	}
	if err := d.exec(`DELETE FROM shifts WHERE id = ?`, s.ID); err != nil {
		return Plan{}, err
	}
	if _, out := r.out[mon]; out {
		if err := d.exec(`DELETE FROM x_asks WHERE shift = ?`, s.ID); err != nil {
			return Plan{}, err
		}
		return d.Plan(r.team, mon)
	}
	if s.Extra && !s.Hand {
		// The planner would write it again: this week no extra shift for them.
		s.ID, s.gone = "x-"+mon.String()+"-"+s.Person, true
		if err := d.saveShift(s); err != nil {
			return Plan{}, err
		}
	}
	for _, n := range r.needs {
		if strings.HasPrefix(s.ID, place(n.ID, s.Day)) {
			if n.Days == nil {
				n.Days = map[string]int{}
			}
			n.Days[s.Day.String()] = max(0, r.must(n, s.Day)-1)
			if err := d.exec(`UPDATE needs SET days = ? WHERE id = ?`, asJSON(n.Days), n.ID); err != nil {
				return Plan{}, err
			}
		}
	}
	return d.Plan(r.team, mon)
}

// RewritePlan forgets what was changed by hand in a week that is not out.
func (d *Do) RewritePlan(team string, day civil.Date) (Plan, error) {
	r, err := d.planning(team)
	if err != nil {
		return Plan{}, err
	}
	mon := day.Monday()
	if _, out := r.out[mon]; out {
		return Plan{}, fault(409, "out", Text{"Diese Woche kennt das Team schon.", "The team knows this week already."}, Text{"Ein neuer Plan würde alles umwerfen, womit sie rechnen.", "A new plan would upset everything they count on."}, Text{"Ändere einzelne Schichten.", "Change single shifts."}, "moveShift")
	}
	if err := d.exec(`DELETE FROM shifts WHERE team = ? AND day BETWEEN ? AND ?`, r.team, mon, mon.Add(6)); err != nil {
		return Plan{}, err
	}
	for _, n := range r.needs {
		for i := range 7 {
			delete(n.Days, mon.Add(i).String())
		}
		if err := d.exec(`UPDATE needs SET days = ? WHERE id = ?`, asJSON(n.Days), n.ID); err != nil {
			return Plan{}, err
		}
	}
	return d.Plan(r.team, mon)
}

// untold are the people whose shifts are not the ones they were told of.
func (r *crew) untold(mon civil.Date) (out []Person) {
	for _, p := range r.people {
		if now, was := r.shiftsOf(p.ID, mon); !slices.Equal(now, was) {
			out = append(out, p)
		}
	}
	return out
}

// shiftsOf are the shifts someone has from today on, and the ones they were
// told of. What they miss because they are away is no news to them.
func (r *crew) shiftsOf(person string, mon civil.Date) (now, was []string) {
	has, idle := map[string]bool{}, map[string]bool{}
	for _, s := range r.week(mon) {
		if day := s.Day.String(); !s.Day.Before(r.today()) {
			if s.Person == person {
				now, has[day] = append(now, s.said()), true
			}
			idle[day] = idle[day] || slices.Contains(s.Was, person)
		}
	}
	p, known := r.who(person)
	for _, x := range r.told[person+mon.String()].Said {
		day, _, _ := strings.Cut(x, " ")
		if day < r.today().String() {
			continue
		}
		was = append(was, x)
		if !has[day] && (idle[day] || known && r.off(p, civil.Must(day), false)) {
			now = append(now, x) // whatever became of that shift, they are off then anyway
		}
	}
	slices.Sort(now)
	return now, was
}

// PublishPlan tells the team a week: everyone their shifts, and later only
// what changed for whom. It answers with the letters to send.
func (d *Do) PublishPlan(team string, day civil.Date) (Plan, []Letter, error) {
	r, err := d.planning(team)
	if err != nil {
		return Plan{}, nil, err
	}
	mon := day.Monday()
	_, out := r.out[mon]
	shifts := r.week(mon)
	if len(shifts) == 0 {
		return Plan{}, nil, bad("empty", Text{"In dieser Woche steht noch keine Schicht.", "There is no shift in this week yet."}, Text{"Ohne Schichten gibt es nichts zu sagen.", "Without shifts there is nothing to tell."}, Text{"Sag zuerst, wie viele Leute ihr wann braucht.", "First say how many people you need when."})
	}
	if !out {
		if err := d.exec(`DELETE FROM shifts WHERE team = ? AND day BETWEEN ? AND ?`, r.team, mon, mon.Add(6)); err != nil {
			return Plan{}, nil, err
		}
		for _, s := range shifts {
			s.Hand = false
			if err := d.saveShift(s); err != nil {
				return Plan{}, nil, err
			}
		}
	}
	letters := []Letter{}
	for _, p := range r.untold(mon) {
		now, was := r.shiftsOf(p.ID, mon)
		if err := r.expect(p.ID, mon); err != nil {
			return Plan{}, nil, err
		}
		if err := r.saidNow(p.ID, mon, now); err != nil {
			return Plan{}, nil, err
		}
		if p.ID != d.By.ID {
			letters = append(letters, r.planLetter(p, mon, now, was, out))
		}
	}
	if err := d.exec(`INSERT INTO plans (team, monday, since, at) VALUES (?, ?, ?, ?) ON CONFLICT (team, monday) DO UPDATE SET at = excluded.at`, r.team, mon, r.since(mon), d.stamp()); err != nil {
		return Plan{}, nil, err
	}
	p, err := d.Plan(r.team, mon)
	return p, letters, err
}

func (d *Do) saidNow(person string, mon civil.Date, now []string) error {
	if now == nil {
		now = []string{}
	}
	return d.exec(`UPDATE planned SET said = ? WHERE person = ? AND monday = ?`, asJSON(now), person, mon)
}

// saidText turns what was told back into words: Montag, 4.1., 6:30 bis 15:00.
func saidText(x string) Text {
	day, hours, _ := strings.Cut(x, " ")
	var from, to int
	fmt.Sscanf(hours, "%d-%d", &from, &to)
	at := dayText(civil.Must(day))
	return Text{at.DE + ", " + hhmm(from) + " bis " + hhmm(to), at.EN + ", " + hhmm(from) + " to " + hhmm(to)}
}

var daysDE = [7]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}

func dayText(d civil.Date) Text {
	return Text{daysDE[d.Weekday()] + ", " + short(d).DE, d.Weekday().String() + ", " + short(d).EN}
}

func (r *crew) planLetter(p Person, mon civil.Date, now, was []string, again bool) Letter {
	at := stretch(mon, mon.Add(6))
	lines := func(l []string, but []string) (t Text) {
		for _, x := range l {
			if !slices.Contains(but, x) {
				s := saidText(x)
				t.DE += "\n" + s.DE
				t.EN += "\n" + s.EN
			}
		}
		return t
	}
	l := Letter{To: p, Page: "/plan?week=" + mon.String(), Button: Text{"Meine Schichten", "My shifts"}, Subject: Text{"Deine Schichten " + at.DE, "Your shifts " + at.EN}}
	all := lines(now, nil)
	l.Body = Text{"Hallo " + first(p.Name) + ",\n\ndein Plan steht:\n" + all.DE, "Hello " + first(p.Name) + ",\n\nyour plan is ready:\n" + all.EN}
	if again {
		l.Subject = Text{"Dein Plan " + at.DE + " hat sich geändert", "Your plan " + at.EN + " has changed"}
		l.Body = Text{"Hallo " + first(p.Name) + ",\n\nan deinem Plan ist etwas anders.", "Hello " + first(p.Name) + ",\n\nsomething in your plan is different."}
		if t := lines(now, was); t.DE != "" {
			l.Body.DE += "\n\nNeu:" + t.DE
			l.Body.EN += "\n\nNew:" + t.EN
		}
		if t := lines(was, now); t.DE != "" {
			l.Body.DE += "\n\nNicht mehr:" + t.DE
			l.Body.EN += "\n\nNo longer:" + t.EN
		}
		if all.DE == "" {
			all = Text{"\nKeine mehr in dieser Woche.", "\nNone left this week."}
		}
		l.Body.DE += "\n\nAlle deine Schichten:" + all.DE
		l.Body.EN += "\n\nAll your shifts:" + all.EN
	}
	l.Body.DE += "\n\nPasst etwas nicht? Du kannst eine Schicht dort den anderen anbieten."
	l.Body.EN += "\n\nSomething does not fit? You can offer a shift to the others there."
	return l
}

// Needs is what a team needs, or what it seems to need.
type Needs struct {
	Team  string `json:"team"`
	Needs []Need `json:"needs"`
	// Guess: nobody said this yet. It comes from the days the team told
	// lately (days), or from the contracts where there are none (contracts).
	Guess string   `json:"guess,omitempty"`
	Since int      `json:"since,omitempty"` // how many weeks it was read from
	Can   []string `json:"can"`             // job titles in the team
}

// Need shows what a team needs. Where nobody has said, it is read from how
// the team worked in the last weeks, ready to say yes to.
func (d *Do) Need(team string) (Needs, error) {
	r, err := d.planning(team)
	if err != nil {
		return Needs{}, err
	}
	out := Needs{Team: r.team, Needs: r.needs, Can: []string{}}
	for _, p := range r.people {
		if p.Title != "" && !slices.Contains(out.Can, p.Title) {
			out.Can = append(out.Can, p.Title)
		}
	}
	if len(r.needs) > 0 {
		return out, nil
	}
	leads, err := list(d, text, `SELECT DISTINCT lead FROM people`)
	if err != nil {
		return out, err
	}
	titles := map[string]string{}
	for _, p := range r.people {
		if !slices.Contains(leads, p.ID) {
			titles[p.ID] = p.Title
		}
	}
	const weeks = 6
	days, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE confirmed <> '' AND work <> '[]' AND day >= ? AND person IN (SELECT id FROM people WHERE team = ?) ORDER BY day, person`, d.today().Monday().Add(-7*weeks), r.team)
	if err != nil {
		return out, err
	}
	told := []shiftplan.Told{}
	for _, x := range days {
		if r.holiday(x.Day) != "" {
			continue
		}
		w := law.Worked{Day: x.Day, Work: x.Work, Breaks: x.Break}
		from, to := x.Work[0].From, x.Work[len(x.Work)-1].To
		told = append(told, shiftplan.Told{Person: x.Person, Title: titles[x.Person], Day: x.Day, From: from, To: to, Break: to - from - w.Minutes()})
	}
	out.Guess, out.Since = "days", weeks
	if len(told) == 0 {
		// Nobody told a day yet: the contracts say at least how many are there.
		out.Guess, out.Since = "contracts", 0
		for _, p := range r.people {
			t, ok := r.jobs[p.ID].At(civil.Max(d.today(), p.Start))
			for day := range (civil.Span{From: d.today().Monday(), To: d.today().Monday().Add(6)}).Each {
				if n := t.Pattern.On(day); ok && n > 0 {
					told = append(told, shiftplan.Told{Person: p.ID, Day: day, From: 8 * 60, To: 8*60 + n + law.NeedBreak(n, false), Break: law.NeedBreak(n, false)})
				}
			}
		}
	}
	out.Needs = []Need{}
	for _, n := range shiftplan.Learn(told) {
		out.Needs = append(out.Needs, Need{From: n.From, To: n.To, Break: n.Break, Skill: n.Skill, Week: n.Week})
	}
	return out, nil
}

// KeepNeed says what a team needs from now on. The weeks that are not out are
// written anew from it by themselves.
func (d *Do) KeepNeed(team string, needs []Need) (Needs, error) {
	r, err := d.planning(team)
	if err != nil {
		return Needs{}, err
	}
	if len(needs) > 20 {
		return Needs{}, bad("many", Text{"So viele Arten von Schichten kann ich nicht planen.", "I cannot plan that many kinds of shifts."}, Text{"Mehr als zwanzig werden unübersichtlich.", "More than twenty get hard to follow."}, Text{"Fass ähnliche Zeiten zusammen.", "Join similar times."})
	}
	stay := []string{}
	for _, n := range needs {
		s := Shift{From: n.From, To: n.To, Break: n.Break}
		if err := sound(&s); err != nil {
			return Needs{}, err
		}
		if i := slices.IndexFunc(r.needs, func(h Need) bool { return h.ID == n.ID }); i < 0 {
			n.ID = newID("n")
		} else if err := d.exec(`UPDATE shifts SET begins = ?, ends = ?, brk = ? WHERE team = ? AND substr(id, 1, ?) = ? AND begins = ? AND ends = ? AND NOT `+isOut, s.From, s.To, s.Break, r.team, len(n.ID)+1, n.ID+"-", r.needs[i].From, r.needs[i].To); err != nil {
			return Needs{}, err // whom somebody put there by hand keeps the place at its new times
		}
		for day, count := range n.Days {
			if x, err := time.Parse(time.DateOnly, day); err != nil || civil.On(x).Before(d.today()) || count < 0 {
				delete(n.Days, day)
			}
		}
		for i := range n.Week {
			n.Week[i] = min(max(n.Week[i], 0), 99)
		}
		if n.Days == nil {
			n.Days = map[string]int{}
		}
		stay = append(stay, n.ID)
		if err := d.exec(`INSERT INTO needs (id, team, begins, ends, brk, skill, week, days) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET begins = excluded.begins, ends = excluded.ends, brk = excluded.brk, skill = excluded.skill, week = excluded.week, days = excluded.days`,
			n.ID, r.team, s.From, s.To, s.Break, strings.TrimSpace(n.Skill), asJSON(n.Week), asJSON(n.Days)); err != nil {
			return Needs{}, err
		}
	}
	for _, h := range r.needs {
		if !slices.Contains(stay, h.ID) {
			if err := d.exec(`DELETE FROM needs WHERE id = ?`, h.ID); err != nil {
				return Needs{}, err
			}
			if err := d.exec(`DELETE FROM shifts WHERE team = ? AND substr(id, 1, ?) = ? AND NOT `+isOut, r.team, len(h.ID)+1, h.ID+"-"); err != nil {
				return Needs{}, err
			}
		}
	}
	// What only stood there from the plan before is planned anew.
	if err := d.exec(`DELETE FROM shifts WHERE team = ? AND NOT hand AND NOT gone AND person <> '' AND NOT `+isOut, r.team); err != nil {
		return Needs{}, err
	}
	return d.Need(r.team)
}
