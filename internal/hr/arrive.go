package hr

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/roster"
)

// What a lead has to know when somebody comes, and who takes a team over when
// its lead goes.

// ahead are the asker's own steps before somebody's first day, each with its
// day, and the briefings they hold before the first work (section 12 (1)
// ArbSchG).
func (d *Do) ahead(p Person, steps []Step, but string) (out []Text, err error) {
	for _, s := range steps {
		if s.Plan != "in" || s.Done != "" || !s.Yours || s.Key == but && but != "" || s.Due.After(p.Start) {
			continue
		}
		at := Text{" (bis " + short(s.Due).DE + ")", " (by " + short(s.Due).EN + ")"}
		switch {
		case s.Due.IsZero():
			at = Text{}
		case s.State == "late":
			at = Text{" (überfällig seit " + short(s.Due).DE + ")", " (due since " + short(s.Due).EN + ")"}
		case s.Key == "contract":
			at = Text{" (muss am ersten Tag da sein)", " (has to be there on the first day)"}
		case s.Due == p.Start:
			at = Text{" (am ersten Tag)", " (on the first day)"}
		}
		out = append(out, Text{s.Title.DE + at.DE, s.Title.EN + at.EN})
	}
	if p.Lead != d.By.ID && (p.Lead != "" || !d.By.HR) || d.By.ID == "" {
		return out, nil
	}
	s, err := d.shelf(p.ID)
	if err != nil {
		return out, err
	}
	for _, n := range s.told(p) {
		if n.Sort == "held" && n.due() && n.State != "said" {
			out = append(out, Text{"„" + n.Title.DE + "“ durchgehen (vor der ersten Arbeit)", "Go through “" + n.Title.EN + "” (before the first work)"})
		}
	}
	return out, nil
}

// arrival says what is still to do before somebody's first day: the asker's own
// part, what is missing with others, and whether who leads them is there.
func (d *Do) arrival(f *File) error {
	p := f.Person
	own, name, at := p.ID == d.By.ID, first(p.Name), OnDay(p.Start)
	out := Text{name + " fängt " + at.DE + " an.", name + " starts " + at.EN + "."}
	if own {
		out = Text{"Du fängst " + at.DE + " an.", "You start " + at.EN + "."}
	}
	mine, err := d.ahead(p, f.Steps, "")
	if err != nil {
		return err
	}
	if len(mine) > 0 {
		out = also(out, Text{"Von dir fehlt noch: " + listed(mine).DE + ".", "Still yours to do: " + listed(mine).EN + "."})
	} else {
		out = also(out, Text{"Für dich ist bis dahin nichts offen.", "Until then nothing is open for you."})
	}
	if own {
		f.Says = out
		return nil
	}
	who := map[string]Text{"people": {"Personalstelle", "who looks after people"}, "it": {"IT", "IT"}, "person": {name, name}, "lead": {first(d.Name(p.Lead)), first(d.Name(p.Lead))}}
	var late []Text
	for _, s := range f.Steps {
		if s.State == "sent" {
			out = also(out, Text{s.Title.DE + ", seit dem " + long(s.Since).DE + ".", s.Title.EN + ", since " + long(s.Since).EN + "."})
			continue
		}
		if s.Plan == "in" && (s.State == "late" || s.Key == "contract" && s.Done == "" && p.Start.Sub(d.today()) < 4) && !s.Yours && s.Who != "app" {
			late = append(late, Text{s.Title.DE + " (" + who[s.Who].DE + ")", s.Title.EN + " (" + who[s.Who].EN + ")"})
		}
	}
	if len(late) > 0 {
		out = also(out, Text{"Bei anderen fehlt noch: " + listed(late).DE + ".", "Still missing with others: " + listed(late).EN + "."})
	}
	f.Says = out
	if d.By.HR {
		f.Says = also(f.Says, lacking(f.Missing))
	}
	why, _, err := d.missed(p)
	if why.DE != "" {
		f.Away = &why
	}
	return err
}

// lacking names what a contract cannot go out without.
func lacking(l []string) Text {
	l = slices.DeleteFunc(slices.Clone(l), func(x string) bool { return !slices.Contains([]string{"title", "address", "pay", "until"}, x) })
	if len(l) == 0 {
		return Text{}
	}
	m := Missing(l)
	return Text{"Für den Vertrag fehlt noch: " + m.DE + ".", "The contract still lacks: " + m.EN + "."}
}

// heed is what is easily overlooked about somebody who is to start: that the name works here already, what holds under
// 18, what an apprenticeship needs from the beginning, pay below the minimum wage, and a first day on which nobody works.
func (d *Do) heed(p Person, t Terms) (says Text, err error) {
	name := cmp.Or(first(p.Name), "die neue Person")
	nameEN := cmp.Or(first(p.Name), "the new person")
	if p.Name != "" {
		people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id <> ? AND start <> ''`, p.ID)
		if err != nil {
			return says, err
		}
		if i := slices.IndexFunc(people, func(x Person) bool {
			return roster.Fold(x.Name) == roster.Fold(p.Name) && x.Stage(d.today()) != "left"
		}); i >= 0 {
			x := people[i].Name
			if people[i].Title != "" {
				x += " (" + people[i].Title + ")"
			}
			says = Text{x + " arbeitet schon hier. Ist es derselbe Mensch, ändere dort den Vertrag, statt neu einzustellen.", x + " works here already. If it is the same person, change the terms there instead of hiring anew."}
		}
	}
	if young(p, t) {
		// The parents agree and sign (sections 107 and 108 BGB, 11 (2) BBiG), a doctor sees them first (section 32
		// JArbSchG), and the hours are fewer (sections 8 and 15 JArbSchG).
		says = also(says, Text{upper(name) + " ist dann noch keine 18: Die Eltern unterschreiben den Vertrag mit, auf Papier.", upper(nameEN) + " is not 18 by then: the parents sign the contract too, on paper."})
		if !slices.Contains(light, t.Kind) {
			says = also(says, Text{"Vor dem ersten Tag muss die Bescheinigung über die erste Untersuchung beim Arzt da sein.", "The certificate of the first examination by a doctor has to be there before the first day."})
		}
		says = also(says, Text{"Erlaubt sind höchstens acht Stunden am Tag und 40 in der Woche, an fünf Tagen.", "Eight hours a day and 40 a week on five days are the most."})
	}
	if t.Kind == "trainee" { // both belong into the contract from the first day on (section 11 (1) BBiG)
		if t.Until.IsZero() {
			end := long(t.Since.AddMonths(36).Add(-1))
			says = also(says, Text{"Die meisten Ausbildungen dauern drei Jahre, das wäre bis zum " + end.DE + ".", "Most apprenticeships take three years, which would be until " + end.EN + "."})
		}
		if t.Pay == 0 {
			least := roundMoney(law.LeastTrainee(t.Since, t.Since))
			says = also(says, Text{"Im ersten Jahr sind mindestens " + least.DE + " im Monat nötig.", "The first year takes at least " + least.EN + " a month."})
		}
	}
	if t.Pay > 0 && !learns(t) && !(law.Job{Birth: p.Born}).MinorOn(t.Since) {
		if least := law.LeastPay(t.Since, t.Week.Weekly(), t.PayPer == "hour", t.Kind == "mini"); t.Pay < least {
			is, need, per, at := roundMoney(t.Pay), roundMoney(least), Text{" im Monat", " a month"}, long(t.Since)
			if t.PayPer == "hour" {
				per = Text{" die Stunde", " an hour"}
			}
			says = also(says, Text{is.DE + per.DE + " sind zu wenig. Mit dem Mindestlohn, der am " + at.DE + " gilt, sind es mindestens " + need.DE + ".", is.EN + per.EN + " is too little. By the minimum wage that holds on " + at.EN + " it is at least " + need.EN + "."})
		}
	}
	s, err := d.Settings()
	if err != nil {
		return says, err
	}
	if at := firstWork(p.Start, t, p.state(s)); at != p.Start {
		what := Text{"ein " + daysDE[p.Start.Weekday()], "a " + p.Start.Weekday().String()}
		if civil.Holiday(p.state(s), p.Start) != "" {
			what = Text{"ein Feiertag", "a public holiday"}
		}
		says = also(says, Text{"Der " + long(p.Start).DE + " ist " + what.DE + ". Der Vertrag kann da beginnen, zum ersten Mal da ist " + name + " wohl " + OnDay(at).DE + ".",
			long(p.Start).EN + " is " + what.EN + ". The contract can begin then, " + nameEN + " will probably come for the first time " + OnDay(at).EN + "."})
	}
	return says, nil
}

// firstWork is the first day of a job that is no holiday and has hours by the contract.
func firstWork(start civil.Date, t Terms, state civil.State) civil.Date {
	if n := t.Week.Days(); n < 5 && t.Week == law.Even(t.Week.Weekly(), n) { // how many days is known, not which
		t.Week = law.Even(5*60, 5)
	}
	for at := start; at.Before(start.Add(14)); at = at.Add(1) {
		if t.Week.On(at) > 0 && civil.Holiday(state, at) == "" {
			return at
		}
	}
	return start
}

func listed(l []Text) (out Text) {
	de, en := []string{}, []string{}
	for _, x := range l {
		de, en = append(de, x.DE), append(en, x.EN)
	}
	return Text{join(de), join(en)}
}

// missed says that who leads somebody is not there when they come for the first
// time, and with a plan the page where it can be changed. The shift plan
// decides, where they have one, else the contract.
func (d *Do) missed(p Person) (why Text, page string, err error) {
	if p.Lead == "" {
		return why, "", nil
	}
	lead, err := d.person(p.Lead)
	if err != nil {
		return why, "", err
	}
	day, begin := p.Start, Shift{}
	r, err := d.staffed(p)
	if err != nil {
		return why, "", err
	}
	for at := day; r != nil && begin.ID == "" && at.Monday() == p.Start.Monday(); at = at.Add(1) {
		if s, ok := r.on(p.ID, at); ok {
			day, begin = at, s
		}
	}
	if begin.ID == "" { // no shift yet: a job can begin on a Sunday, the work does not
		t, err := d.terms(p.ID)
		if err != nil {
			return why, "", err
		}
		set, err := d.Settings()
		if err != nil {
			return why, "", err
		}
		if len(t) > 0 {
			day = firstWork(p.Start, t[0], p.state(set))
		}
	}
	reason, way := Text{}, Text{"Bitte jemanden aus dem Team, " + first(p.Name) + " in Empfang zu nehmen.", "Ask somebody of the team to welcome " + first(p.Name) + "."}
	if n, _, err := one(d, count, `SELECT count(*) FROM absences WHERE person = ?1 AND state = 'yes' AND half = 0 AND first <= ?2 AND (last = '' OR last >= ?2)`, lead.ID, day); err != nil {
		return why, "", err
	} else if n > 0 {
		reason = Text{"bist du nicht da", "you are away"}
	} else {
		if r == nil || lead.Team != p.Team {
			if r, err = d.staffed(lead); err != nil {
				return why, "", err
			}
		}
		planned := false
		if r != nil {
			planned = slices.ContainsFunc(r.week(day.Monday()), func(s Shift) bool { return s.Person == lead.ID })
		}
		if planned {
			s, on := r.on(lead.ID, day)
			switch {
			case !on:
				reason = Text{"bist du nicht eingeteilt", "you have no shift"}
			case begin.ID != "" && (s.From >= begin.To || s.To <= begin.From):
				reason = Text{"überschneiden sich eure Schichten nicht", "your shifts do not overlap"}
			default:
				return why, "", nil
			}
			page = "/plan?team=" + url.QueryEscape(r.team) + "&week=" + day.Monday().String()
			way = Text{"Teil dich da ein, am einfachsten statt an einem anderen Tag, oder bitte jemanden, " + first(p.Name) + " in Empfang zu nehmen.", "Put yourself on that day, easiest instead of another one, or ask somebody to welcome " + first(p.Name) + "."}
		} else {
			c, err := d.calendar(lead)
			if err != nil || c.due(day) > 0 {
				return why, "", err
			}
			reason = Text{"arbeitest du nicht", "you do not work"}
		}
	}
	at := Text{"Am ersten Tag", "On the first day"}
	if day != p.Start {
		on := OnDay(day)
		what := Text{"Die erste Schicht", "The first shift"}
		if begin.ID == "" {
			what = Text{"Der erste Arbeitstag", "The first day of work"}
		}
		at = Text{what.DE + " ist " + on.DE + ". An dem Tag", what.EN + " is " + on.EN + ". On that day"}
	}
	if lead.ID != d.By.ID {
		return Text{at.DE + " ist " + lead.Name + " nicht da.", at.EN + " " + lead.Name + " is not there."}, page, nil
	}
	return Text{at.DE + " " + reason.DE + ". " + way.DE, at.EN + " " + reason.EN + ". " + way.EN}, page, nil
}

// welcome puts onto the step of a first day what else the lead has to do for
// it, and that they are not there.
func (d *Do) welcome(w *Wait, p Person) error {
	steps, err := d.stepsOf(p)
	if err != nil {
		return err
	}
	at := OnDay(p.Start)
	w.Why = Text{first(p.Name) + " fängt " + at.DE + " an. Wer holt " + first(p.Name) + " ab, wer zeigt alles, was gibt es zu tun?", first(p.Name) + " starts " + at.EN + ". Who picks " + first(p.Name) + " up, who shows them around, what is there to do?"}
	more, err := d.ahead(p, steps, "firstday")
	if err != nil {
		return err
	}
	if len(more) > 0 {
		w.Why = also(w.Why, Text{"Auch von dir: " + listed(more).DE + ".", "Also yours: " + listed(more).EN + "."})
	}
	why, page, err := d.missed(p)
	if w.Why = also(w.Why, why); page != "" && p.Lead == d.By.ID {
		w.Other, w.Do = []Act{*w.Do}, &Act{Label: Text{"Zum Plan", "To the plan"}, Page: page}
	}
	return err
}

// waitTeamless asks who leads a team once its lead has left, with a name to
// say yes to. It is not asked when nobody is led any more.
func (d *Do) waitTeamless(w *Wait, p Person) (bool, error) {
	led, err := d.ledBy(p)
	if err != nil || len(led) == 0 {
		return false, err
	}
	var l []string
	for _, x := range led {
		l = append(l, first(x.Name))
	}
	who, name, from, page := names(l), first(p.Name), long(p.End.Add(1)), "/people/"+p.ID+"/team"
	w.Title = Text{"Wer leitet ab dem " + from.DE + " " + who.DE + "?", "Who leads " + who.EN + " from " + from.EN + " on?"}
	w.Why = Text{name + " geht am " + long(p.End).DE + ".", name + " leaves on " + long(p.End).EN + "."}
	open := Text{"Bis das feststeht, kommen ihre Fragen danach zur Personalstelle.", "Until that is settled, their questions then come to who looks after people."}
	x, err := d.heir(p)
	if err != nil {
		return false, err
	}
	if x.ID != "" {
		w.Why = also(w.Why, Text{"Ich schlage " + x.Name + " vor: " + first(x.Name) + " leitet auch " + name + ". Ohne Antwort mache ich es so.", "I suggest " + x.Name + ": " + first(x.Name) + " leads " + name + " too. Without an answer I do it like that."})
	} else if x, _, err = one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = (SELECT standin FROM standins WHERE person = ?) AND active = 1 AND sub <> '' AND (end = '' OR end > ?)`, p.ID, p.End); err != nil {
		return false, err
	} else if x.ID != "" {
		w.Why = also(also(w.Why, Text{"Ich schlage " + x.Name + " vor, die Vertretung von " + name + ".", "I suggest " + x.Name + ", who stands in for " + name + "."}), open)
	} else {
		w.Why, w.Do = also(w.Why, open), &Act{Label: Text{"Jemanden wählen", "Pick somebody"}, Page: page}
		return true, nil
	}
	w.Do = &Act{Op: "keepStandIn", Label: Text{"Ja, " + first(x.Name), "Yes, " + first(x.Name)}, In: map[string]any{"person": p.ID, "standIn": x.ID}}
	w.Other = []Act{{Label: Text{"Jemand anderes", "Somebody else"}, Page: page}}
	return true, nil
}

// settled ticks the step once nobody is led any more by who leaves.
func (d *Do) settled(lead string) error {
	p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ? AND end <> ''`, lead)
	if err != nil || !ok {
		return err
	}
	if led, err := d.ledBy(p); err != nil || len(led) > 0 {
		return err
	}
	return d.stepDone(p.ID, "team", d.By.ID, "")
}

// heirs gives a team to who leads it from now on, the day after its lead left,
// and tells everybody it is about.
func (r *round) heirs() error {
	l, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people p WHERE end <> '' AND end < ?1 AND EXISTS (SELECT 1 FROM people WHERE lead = p.id AND (end = '' OR end >= ?1))`, r.day)
	if err != nil {
		return err
	}
	for _, p := range l {
		x, err := r.heir(p)
		if err != nil {
			return err
		}
		led, err := r.ledBy(p)
		if err != nil {
			return err
		}
		if x.ID == "" || p.Lead != "" && r.checkLead(x.ID, p.Lead) != nil {
			continue // nobody to give it to, and the step says so
		}
		var team []Person
		for _, q := range led {
			if q.ID == x.ID { // one of them leads the others now
				if q.Lead = p.Lead; q.Lead == q.ID {
					q.Lead = ""
				}
				if err := r.savePerson(q); err != nil {
					return err
				}
				continue
			}
			team = append(team, q)
		}
		var moved []Person
		for _, q := range team {
			q.Lead = x.ID
			if err := r.checkLead(q.ID, x.ID); err != nil {
				continue
			}
			if err := r.savePerson(q); err != nil {
				return err
			}
			moved = append(moved, q)
		}
		r.answer = nil
		if len(moved) == 0 {
			continue
		}
		if err := r.newLead("heir-"+p.ID, x, moved, Text{p.Name + " ist nicht mehr bei uns.", p.Name + " is not with us any more."}); err != nil {
			return err
		}
		if err := r.stepDone(p.ID, "team", "rule", x.ID); err != nil {
			return err
		}
	}
	return nil
}

// goes says when somebody leaves, or left.
func (d *Do) goes(p Person) Text {
	n, at := first(p.Name), Text{fmt.Sprintf("%d. %s", p.End.Day(), monthName(p.End).DE), p.End.Time().Format("2 January")}
	if p.End.Before(d.today()) {
		return Text{n + " war bis zum " + at.DE + " hier.", n + " was here until " + at.EN + "."}
	}
	return Text{n + " geht am " + at.DE + ".", n + " leaves on " + at.EN + "."}
}

// leaveToTake is what somebody who goes can still take before the last day. Less than a day is paid out.
func (d *Do) leaveToTake(p Person) (LeaveYear, bool, error) {
	if p.End.IsZero() || p.End.Before(d.today()) {
		return LeaveYear{}, false, nil
	}
	y, err := d.leaveAtEnd(p)
	return y, y.Unsure || y.Left >= 1, err
}

// waitLastLeave recommends the last days before somebody goes for the leave that is left: it is to be taken, and paid
// out only where that is no longer possible (section 7 (4) BUrlG). False: there is nothing to plan.
func (d *Do) waitLastLeave(w *Wait, p Person) (bool, error) {
	y, some, err := d.leaveToTake(p)
	if err != nil || !some {
		return false, err
	}
	goes, name := d.goes(p), first(p.Name)
	if y.Unsure {
		w.Title = Text{strings.TrimSuffix(goes.DE, ".") + ": Resturlaub planen", strings.TrimSuffix(goes.EN, ".") + ": plan the leave that is left"}
		w.Do = &Act{Label: Text{"Zur Akte", "To the file"}, Page: w.Page}
		return true, nil
	}
	left := daysText(y.Left)
	w.Title = Text{strings.TrimSuffix(goes.DE, ".") + " und hat noch " + left.DE + " Urlaub", strings.TrimSuffix(goes.EN, ".") + " and has " + left.EN + " of leave left"}
	c, err := d.calendar(p)
	if err != nil {
		return false, err
	}
	off, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND (last = '' OR last >= ?)`, p.ID, d.today())
	if err != nil {
		return false, err
	}
	is := func(day civil.Date) bool {
		return slices.ContainsFunc(off, func(a Absence) bool { return a.span(d.today()).Has(day) })
	}
	to := p.End
	for to.After(d.today()) && (is(to) || c.job.WorkDays(c.state, civil.Span{From: to, To: to}, c.free) == 0) {
		to = to.Add(-1)
	}
	from, n := civil.Date{}, 0.0
	for day := to; day.After(d.today()) && !is(day); day = day.Add(-1) {
		one := c.job.WorkDays(c.state, civil.Span{From: day, To: day}, c.free)
		if n+one > y.Left {
			break
		}
		if one > 0 {
			from, n = day, n+one
		}
	}
	if from.IsZero() {
		w.Do = &Act{Label: Text{"Zur Akte", "To the file"}, Page: w.Page}
		return true, nil
	}
	at := stretch(from, to)
	w.Why = also(w.Why, Text{"Am besten sind die letzten Tage " + at.DE + " frei. Frag " + name + ", ob das passt. Danach zeigt dir der Plan, welche Schichten frei werden.", "Best are the last days off, " + at.EN + ". Ask " + name + " whether that suits. Then the plan shows you which shifts open."})
	w.Do = &Act{Op: "askLeave", Label: Text{"Passt, eintragen", "It suits, enter it"}, In: map[string]any{"person": p.ID, "kind": "leave", "first": from, "last": to}}
	return true, nil
}
