package hr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// far looks once a day whose account went far.
func (r *round) far() error {
	l, err := r.here()
	if err != nil {
		return err
	}
	if err := r.exec(`DELETE FROM x_far`); err != nil {
		return err
	}
	for _, p := range l {
		a, err := r.HoursAccount(p.ID)
		if err != nil {
			return err
		}
		if a.Advice != nil {
			if err := r.exec(`INSERT INTO x_far (person) VALUES (?)`, p.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// waitHours is what to do about accounts that went far: the person's own, and
// of those the asker decides on. Hours are paid out by who looks after people.
func (d *Do) waitHours() ([]Wait, error) {
	if d.By.ID == "" {
		return nil, nil
	}
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND (id = ?1 OR id IN (SELECT person FROM x_far) AND (lead = ?1 OR ?2))
		AND 'hours-' || id NOT IN (SELECT wait FROM later WHERE person = ?1 AND until > ?3) ORDER BY id <> ?1, name COLLATE NOCASE`, d.By.ID, d.By.HR, d.today())
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, p := range l {
		if p.Stage(d.today()) != "here" {
			continue
		}
		a, err := d.HoursAccount(p.ID)
		if err != nil {
			return out, err
		}
		if a.Advice == nil {
			continue
		}
		pay := a.Advice.Kind == "pay"
		decides := pay && d.By.HR || !pay && p.Lead == d.By.ID || p.Lead == "" && d.By.HR
		if p.ID == d.By.ID && !pay || p.ID != d.By.ID && decides {
			out = append(out, adviceWait(a, p.ID == d.By.ID, d.By.HR))
		}
	}
	return out, nil
}

// ShowHours is someone's account for a page: with the one step that is best,
// ready to press for who may, and told to everyone else.
func (d *Do) ShowHours(person string) (HoursAccount, error) {
	a, err := d.HoursAccount(person)
	if err != nil {
		return a, err
	}
	mine := a.Person == d.By.ID
	if a.Advice != nil {
		w := adviceWait(a, mine, d.By.HR && !mine)
		if w.Page, w.Other = "", nil; w.Do != nil && w.Do.Op == "" {
			w.Do = nil // the page it leads to is this one
		}
		a.Suggest = &w
	}
	if d.By.HR && !mine {
		a.PayMonth, err = d.payMonth()
	}
	return a, err
}

func adviceWait(a HoursAccount, mine, pays bool) Wait {
	v, name := a.Advice, first(a.Name)
	w := Wait{ID: "hours-" + a.Person, Kind: "hours", Later: true, Person: a.Person, Page: "/time?account=1&person=" + a.Person,
		Other: []Act{{Op: "putOff", Label: Text{"Jetzt nicht", "Not now"}, In: map[string]any{"wait": "hours-" + a.Person}}}}
	if !mine {
		w.Name = a.Name
	}
	have := inHours(a.Balance)
	w.Title = Text{"Auf dem Zeitkonto von " + name + " liegen " + have.DE, name + " has " + have.EN + " on the time account"}
	if mine {
		w.Title = Text{"Auf deinem Zeitkonto liegen " + have.DE, "You have " + have.EN + " on your time account"}
	}
	switch v.Kind {
	case "off":
		days, left := twoDays(*v.Days), inHours(a.Balance-a.Planned-v.Minutes)
		in := map[string]any{"kind": "comp", "first": v.Days.From, "last": v.Days.To}
		if mine {
			w.Why = Text{days.DE + " passen gut für freie Tage: " + v.Why.DE + " Danach sind es noch " + left.DE + ". Ohne freie Tage wächst das Konto weiter.",
				days.EN + " work well for days off. " + v.Why.EN + " That leaves " + left.EN + ". Without days off the account keeps growing."}
			w.Do = &Act{Op: "askLeave", Label: Text{"Tage nehmen", "Take the days"}, In: in}
		} else {
			in["person"] = a.Person
			w.Why = Text{days.DE + " passen für freie Tage: " + v.Why.DE + " " + name + " sieht denselben Vorschlag. Sprecht kurz darüber, dann trag es ein.",
				days.EN + " work for days off. " + v.Why.EN + " " + name + " sees the same suggestion. Have a word, then enter it."}
			w.Do = &Act{Op: "askLeave", Label: Text{"Für " + name + " eintragen", "Enter it for " + name}, In: in}
		}
	case "pay":
		month, n := monthName(v.Month), inHours(v.Minutes)
		if !pays {
			w.Why = Text{v.Why.DE + " Wer sich um Personal kümmert, hat den Vorschlag, " + n.DE + " mit dem Lohn für " + month.DE + " auszuzahlen.",
				v.Why.EN + " Who looks after people has the suggestion to pay out " + n.EN + " with the pay for " + month.EN + "."}
			break
		}
		w.Why = Text{v.Why.DE + " Am besten zahlst du " + n.DE + " mit dem Lohn für " + month.DE + " aus. Sonst wächst das Konto weiter.",
			v.Why.EN + " Best pay out " + n.EN + " with the pay for " + month.EN + ". Otherwise the account keeps growing."}
		w.Do = &Act{Op: "keepExtra", Label: Text{"Auszahlen", "Pay out"}, In: map[string]any{"person": a.Person, "month": v.Month.String()[:7], "title": "Überstunden", "minutes": v.Minutes}}
	case "more":
		short, until := inHours(-a.Balance), v.Until.Time().Format("2.1.2006")
		w.Title = Text{"Auf dem Zeitkonto von " + name + " fehlen " + short.DE, name + "'s time account is short by " + short.EN}
		if mine {
			w.Title = Text{"Auf deinem Zeitkonto fehlen " + short.DE, "Your time account is short by " + short.EN}
		}
		why := v.Why
		if pays && !mine {
			why = Text{"Gab es an manchen Tagen nichts zu tun, sind das keine Minusstunden. Dann stell das Konto richtig.", "If there was nothing to do on some days, those are no missing hours. Then put the account right."}
		}
		w.Why = Text{"Mit einer halben Stunde mehr am Tag ist es bis zum " + until + " ausgeglichen. " + why.DE, "With half an hour more a day it is even by " + v.Until.Time().Format("2 January 2006") + ". " + why.EN}
		w.Do = &Act{Label: Text{"Konto ansehen", "See the account"}, Page: w.Page}
	}
	return w
}

// inHours says a length of time the way people do, and always exactly: it
// stands beside the account.
func inHours(min int) Text {
	switch {
	case min == 60:
		return Text{"eine Stunde", "an hour"}
	case min%60 != 0:
		return Text{clock(min), clock(min)}
	}
	return Text{fmt.Sprintf("%d Stunden", min/60), fmt.Sprintf("%d hours", min/60)}
}

// twoDays names two days in a row: Donnerstag und Freitag, 14. und 15. Januar.
func twoDays(s civil.Span) Text {
	a, b := s.From, s.To
	de, en := fmt.Sprintf("%d. und %d. %s", a.Day(), b.Day(), monthName(b).DE), fmt.Sprintf("%d and %d %s", a.Day(), b.Day(), monthName(b).EN)
	if a.Month() != b.Month() {
		de, en = fmt.Sprintf("%d. %s und %d. %s", a.Day(), monthName(a).DE, b.Day(), monthName(b).DE), fmt.Sprintf("%d %s and %d %s", a.Day(), monthName(a).EN, b.Day(), monthName(b).EN)
	}
	return Text{daysDE[a.Weekday()] + " und " + daysDE[b.Weekday()] + ", " + de + ",", a.Weekday().String() + " and " + b.Weekday().String() + ", " + en + ","}
}

// waitChanged asks the person to look at days someone else entered for them.
func (d *Do) waitChanged() ([]Wait, error) {
	if d.By.ID == "" {
		return nil, nil
	}
	l, err := d.unseen(d.By.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	x, who := l[0], ""
	for i, y := range l {
		if i == 0 || y.ByName == who {
			who = y.ByName
		} else {
			who = ""
		}
	}
	if who = first(who); who == "" {
		who = "Jemand"
	}
	en := who
	if en == "Jemand" {
		en = "Someone"
	}
	w := Wait{ID: "changed", Kind: "changed", Person: d.By.ID, Page: "/time?week=" + x.Day.Monday().String(),
		Do: &Act{Op: "agreeDays", Label: Text{"Passt so", "That is right"}}, Other: []Act{{Label: Text{"Ändern", "Change it"}, Page: "/time?day=" + x.Day.String()}}}
	if len(l) > 1 {
		w.Title = Text{fmt.Sprintf("%s hat %d Tage für dich eingetragen", who, len(l)), fmt.Sprintf("%s entered %d days for you", en, len(l))}
		is := daysWorked(l)
		w.Why = Text{is.DE + ". So zählen sie auch. Stimmt etwas nicht, ändere den Tag.", is.EN + ". That is how they count. If something is not right, change the day."}
		w.Do.Label = Text{"Passt alles so", "All of it is right"}
		return []Wait{w}, nil
	}
	day := Text{daysDE[x.Day.Weekday()] + ", " + short(x.Day).DE, x.Day.Weekday().String() + ", " + short(x.Day).EN}
	now := Text{"Jetzt steht dort " + withBreak(x).DE + ".", "Now it says " + withBreak(x).EN + "."}
	w.Title = Text{who + " hat deinen Tag eingetragen: " + day.DE, en + " entered your day: " + day.EN}
	if x.Was != nil {
		w.Title = Text{who + " hat deinen Tag geändert: " + day.DE, en + " changed your day: " + day.EN}
		was := workText(Day{Work: x.Was.Work})
		now.DE, now.EN = "Du hattest "+was.DE+". "+now.DE, "You had "+was.EN+". "+now.EN
	}
	w.Why = Text{now.DE + " So zählt er auch. Stimmt etwas nicht, ändere ihn.", now.EN + " That is how it counts. If something is not right, change it."}
	return []Wait{w}, nil
}

func workText(x Day) Text {
	n := len(x.Work)
	if n == 0 {
		return Text{"nicht gearbeitet", "not worked"}
	}
	a, b := hhmm(x.Work[0].From), hhmm(x.Work[n-1].To)
	return Text{a + " bis " + b + " Uhr", a + " to " + b}
}

// withBreak is workText with what of it was no work.
func withBreak(x Day) Text {
	is := workText(x)
	if len(x.Work) == 0 {
		return is
	}
	worked := law.Worked{Day: x.Day, Work: x.Work, Breaks: x.Break}.Minutes()
	switch rest := x.Work[len(x.Work)-1].To - x.Work[0].From - worked; {
	case rest == 60:
		return Text{is.DE + " mit einer Stunde Pause", is.EN + " with a break of an hour"}
	case rest > 60:
		return Text{is.DE + " mit " + clock(rest) + " Pause", is.EN + " with a break of " + clock(rest)}
	case rest > 0:
		return Text{is.DE + " mit " + itoa(rest) + " Minuten Pause", is.EN + " with a break of " + itoa(rest) + " minutes"}
	}
	return is
}

// daysWorked names days with their times: days in a row that are alike once,
// and never more than four lots. Who is asked whether days are right has to
// see them, not only how many there are.
func daysWorked(l []Day) Text {
	de, en := []string{}, []string{}
	for i, n := 0, 0; i < len(l); i = n {
		if len(de) == 4 && len(l)-i > 1 {
			de, en = append(de, fmt.Sprintf("dazu %d weitere Tage", len(l)-i)), append(en, fmt.Sprintf("and %d more days", len(l)-i))
			break
		}
		is, a := withBreak(l[i]), l[i]
		for n = i + 1; n < len(l) && l[n].Day == l[n-1].Day.Add(1) && withBreak(l[n]) == is; n++ {
		}
		at, each := Text{daysDE[a.Day.Weekday()] + ", " + short(a.Day).DE, a.Day.Weekday().String() + ", " + short(a.Day).EN}, ""
		if z := l[n-1].Day; n-i > 1 {
			to := Text{" bis ", " to "}
			if n-i == 2 {
				to = Text{" und ", " and "}
			}
			at = Text{daysDE[a.Day.Weekday()] + to.DE + daysDE[z.Weekday()] + ", " + short(a.Day).DE + to.DE + short(z).DE, a.Day.Weekday().String() + to.EN + z.Weekday().String() + ", " + short(a.Day).EN + to.EN + short(z).EN}
			each = "je "
			is.EN += " each"
		}
		de, en = append(de, at.DE+": "+each+is.DE), append(en, at.EN+": "+is.EN)
	}
	return Text{strings.Join(de, "; "), strings.Join(en, "; ")}
}

// forgotWait asks when the person went, if a clock nobody stopped is all that
// is open.
func forgotWait(s Sheet) *Wait {
	for _, x := range s.Days {
		if s.Open != 1 || x.State != "open" || !x.Running {
			continue
		}
		p := x.Proposed
		end := hhmm(p.Work[len(p.Work)-1].To)
		why := Text{"Die Uhr lief weiter. Sonst gehst du gegen " + end + " Uhr, also habe ich das eingesetzt. Sag kurz ja, dann zählt der Tag.", "The clock ran on. You usually go around " + end + ", so I put that in. Say yes and the day counts."}
		if !p.Usual {
			why = Text{"Die Uhr lief weiter. Nach deinem Vertrag wäre um " + end + " Uhr Schluss gewesen, also habe ich das eingesetzt. Sag kurz ja, dann zählt der Tag.", "The clock ran on. By your contract the day would have ended at " + end + ", so I put that in. Say yes and the day counts."}
		}
		return &Wait{ID: "days", Kind: "days", Person: s.Person, Title: Text{"Am " + daysDE[x.Day.Weekday()] + " hast du dich nicht abgemeldet", "You did not clock out on " + x.Day.Weekday().String()}, Why: why,
			Do:    &Act{Op: "tellDay", Label: Text{"Ja, bis " + end + " Uhr", "Yes, until " + end}, In: map[string]any{"day": x.Day, "work": p.Work, "break": p.Break}},
			Other: []Act{{Label: Text{"Andere Zeit", "Another time"}, Page: "/time?day=" + x.Day.String()}}, Page: "/time"}
	}
	return nil
}

// waitClocks tells whoever answers for somebody that their clock has been
// running since a day before: the person may be off, and a day nobody ends
// counts for nothing.
func (d *Do) waitClocks() ([]Wait, error) {
	l, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE running = 1 AND day < ? AND day >= ? AND person <> ? ORDER BY day`, d.today(), d.today().Add(-60), d.By.ID)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, x := range l {
		if !d.forgot(x) {
			continue
		}
		p, err := d.person(x.Person)
		if err != nil {
			return out, err
		}
		who, err := d.answers(p)
		if err != nil {
			return out, err
		}
		if who != d.By.ID && (who != "" || !d.By.HR) {
			continue
		}
		if x, err = d.day(p.ID, x.Day); err != nil {
			return out, err
		}
		if x.Proposed == nil {
			continue
		}
		n, on, work := first(p.Name), Text{daysDE[x.Day.Weekday()] + ", " + short(x.Day).DE, x.Day.Weekday().String() + ", " + short(x.Day).EN}, x.Proposed.Work
		from, end := hhmm(work[len(work)-1].From), hhmm(work[len(work)-1].To)
		why := Text{"Die Uhr läuft seit " + from + " Uhr weiter. Sonst geht " + n + " gegen " + end + " Uhr.", "The clock has been running since " + from + ". " + n + " usually goes around " + end + "."}
		if !x.Proposed.Usual {
			why = Text{"Die Uhr läuft seit " + from + " Uhr weiter. Nach dem Vertrag wäre um " + end + " Uhr Schluss gewesen.", "The clock has been running since " + from + ". By the contract the day would have ended at " + end + "."}
		}
		page := "/time?person=" + p.ID + "&day=" + x.Day.String()
		out = append(out, Wait{ID: "clock-" + p.ID + "-" + x.Day.String(), Kind: "days", Person: p.ID, Name: p.Name, Page: page,
			Title: Text{n + " hat sich am " + on.DE + " nicht abgemeldet", n + " did not clock out on " + on.EN},
			Why:   Text{why.DE + " Weißt du, wann es war, trag es ein. " + n + " ist auch gefragt und sieht, was du einträgst.", why.EN + " If you know when it was, enter it. " + n + " is asked too and sees what you enter."},
			Do:    &Act{Op: "tellDay", Label: Text{"Ja, bis " + end + " Uhr", "Yes, until " + end}, In: map[string]any{"person": p.ID, "day": x.Day, "work": work, "break": x.Proposed.Break}},
			Other: []Act{{Label: Text{"Andere Zeit", "Another time"}, Page: page}}})
	}
	return out, nil
}

// PutOff lets something on the start page rest for four weeks. A day worked
// during leave is answered with it, it stays leave, and so is the question for
// days of a leave: the person keeps them.
func (d *Do) PutOff(wait string) error {
	if d.By.ID == "" {
		return errNotYours
	}
	at, id, _ := strings.Cut(wait, "-")
	if at == "back" {
		return d.keepsDays(id)
	}
	until := d.today().Add(28)
	if at == "worked" {
		l, err := d.waitWorked()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(l, func(w Wait) bool { return w.ID == wait }) {
			return errNotYours
		}
		until = d.today().AddMonths(12 * 3) // as long as days are kept
	} else if !slices.Contains([]string{"hours", "talk", "point"}, at) {
		return bad("no-later", Text{"Das kann nicht warten.", "This cannot wait."}, Text{"Verschieben lassen sich nur Vorschläge zum Zeitkonto und rund um ein Gespräch.", "Only suggestions about a time account and around a talk can be put off."}, Text{"Schau es dir jetzt an.", "Have a look at it now."})
	}
	return d.exec(`INSERT INTO later (person, wait, until) VALUES (?, ?, ?) ON CONFLICT (person, wait) DO UPDATE SET until = excluded.until`, d.By.ID, wait, until)
}
