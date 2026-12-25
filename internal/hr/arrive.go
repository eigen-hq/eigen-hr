package hr

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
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
		case s.Due == p.Start && s.Key != "contract": // it is there on the first day, so it goes out before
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
		if s.Plan == "in" && (s.State == "late" || s.Key == "contract" && s.Done == "" && p.Start.Sub(d.today()) < 4) && !s.Yours && s.Who != "app" {
			late = append(late, Text{s.Title.DE + " (" + who[s.Who].DE + ")", s.Title.EN + " (" + who[s.Who].EN + ")"})
		}
	}
	if len(late) > 0 {
		out = also(out, Text{"Bei anderen fehlt noch: " + listed(late).DE + ".", "Still missing with others: " + listed(late).EN + "."})
	}
	f.Says = out
	why, _, err := d.missed(p)
	if why.DE != "" {
		f.Away = &why
	}
	return err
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
		at = Text{"Die erste Schicht ist " + on.DE + ". An dem Tag", "The first shift is " + on.EN + ". On that day"}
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
		var l []string
		for _, q := range team {
			q.Lead = x.ID
			if err := r.checkLead(q.ID, x.ID); err != nil {
				continue
			}
			if err := r.savePerson(q); err != nil {
				return err
			}
			l = append(l, first(q.Name))
			if err := r.once(Note{Key: "heir-" + p.ID + "-" + q.ID, Person: q.ID, About: q.ID, Kind: "team", Words: Text{"Deine Leitung ist jetzt " + x.Name, x.Name + " leads you now"}},
				&Letter{To: q, Page: "/people", Button: Text{"Wer ist wer", "Who is who"}, Subject: Text{first(x.Name) + " ist jetzt deine Leitung", first(x.Name) + " leads you now"},
					Body: Text{"Hallo " + first(q.Name) + ",\n\n" + p.Name + " ist nicht mehr bei uns. Ab heute ist " + x.Name + " deine Leitung. Urlaub, Zeiten und Fragen gehen von selbst dorthin.", "Hello " + first(q.Name) + ",\n\n" + p.Name + " is not with us any more. From today on " + x.Name + " leads you. Leave, hours and questions go there by themselves."}}); err != nil {
				return err
			}
		}
		r.answer = nil
		if len(l) == 0 {
			continue
		}
		who := names(l)
		if err := r.once(Note{Key: "heir-" + p.ID, Person: x.ID, About: x.ID, Kind: "team", Words: Text{"Du leitest jetzt " + who.DE, "You lead " + who.EN + " now"}},
			&Letter{To: x, Page: "/", Button: Text{"Ansehen", "Have a look"}, Subject: Text{"Du leitest jetzt " + who.DE, "You lead " + who.EN + " now"},
				Body: Text{"Hallo " + first(x.Name) + ",\n\n" + p.Name + " ist nicht mehr bei uns. Ab heute leitest du " + who.DE + ": Urlaub, Zeiten und Fragen kommen zu dir.\n\nPasst das nicht, sag der Personalstelle kurz Bescheid.", "Hello " + first(x.Name) + ",\n\n" + p.Name + " is not with us any more. From today on you lead " + who.EN + ": leave, hours and questions come to you.\n\nIf that does not fit, tell who looks after people."}}); err != nil {
			return err
		}
		if err := r.note(Note{Key: "heir-" + p.ID + "-hr", About: p.ID, Kind: "team", Words: Text{who.DE + ": die Leitung ist jetzt " + x.Name, who.EN + ": led by " + x.Name + " now"}}); err != nil {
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
