package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Somebody worked on a day they had off. Leave is being free from work (section
// 1 BUrlG), so that day was none. It comes back at once where the company said
// so itself: whoever decides on it enters the day, or the plan had them in.
// Otherwise it is one question to whoever decides.

// onLeave is the finding about such a day, givenBack what became of it.
const onLeave, givenBack = "on-leave", "leave-back"

// spent are the kinds of time off that are lost with a day of work. Time in
// lieu is not: what was worked is on the account again.
const spent = `('leave', 'special', 'unpaid')`

func lost(kind string) bool { return kind == "leave" || kind == "special" || kind == "unpaid" }

func workedKey(person string, day civil.Date) string { return "worked-" + person + "-" + day.String() }

// offOn is the time off that covers a day.
func (d *Do) offOn(person string, day civil.Date) (Absence, bool, error) {
	return one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND (kind IN `+spent+` OR kind IN ('child', 'care', 'cure')) AND first <= ? AND last >= ?`, person, day, day)
}

// workedOn says that a day to give back is one the person worked on, and that
// the asker decides on it.
func (d *Do) workedOn(a Absence, b Back) (bool, error) {
	if b.First.IsZero() || !b.Last.IsZero() && b.Last != b.First || a.State != "yes" {
		return false, nil
	}
	p, err := d.person(a.Person)
	if err != nil {
		return false, err
	}
	if ok, err := d.decider(p); err != nil || !ok {
		return false, err
	}
	x, err := d.day(p.ID, b.First)
	return err == nil && slices.ContainsFunc(x.Findings, func(f Finding) bool { return f.Code == onLeave }), err
}

// giveBack makes a day off a working day again, and says so to the person.
func (d *Do) giveBack(a *Absence, day civil.Date) error {
	if err := d.cut(a, civil.Span{From: day, To: day}); err != nil || a.Person == d.By.ID {
		return err
	}
	at := short(day)
	return d.note(Note{Key: workedKey(a.Person, day), Person: a.Person, About: a.Person, Kind: "leave-back", Words: Text{"Dir den freien Tag am " + at.DE + " zurückgegeben, weil du gearbeitet hast", "Gave you back your day off on " + at.EN + ", as you worked"}})
}

// freed gives the day back right after it was told, where nobody has to be
// asked: a day for a child or a relative is their own word, and work is the
// newer one.
func (d *Do) freed(p Person, x Day) (Day, error) {
	if x.Away == "" {
		return x, nil
	}
	own := *d
	own.By = Actor{ID: p.ID} // a lead reads only that they are away
	as, err := own.day(p.ID, x.Day)
	if err != nil || !slices.ContainsFunc(as.Findings, func(f Finding) bool { return f.Code == onLeave }) {
		return x, err
	}
	if ok, err := d.decider(p); err != nil || !ok && x.Shift == nil && lost(as.Away) {
		return x, err
	}
	a, ok, err := d.offOn(p.ID, x.Day)
	if err != nil || !ok {
		return x, err
	}
	if err := d.giveBack(&a, x.Day); err != nil {
		return x, err
	}
	if x, err = d.day(p.ID, x.Day); err != nil {
		return x, err
	}
	says := Text{"Für den Tag war Urlaub eingetragen. Er ist wieder auf dem Urlaubskonto.", "Leave was entered for that day. It is back on the leave account."}
	if a.Kind != "leave" {
		says = Text{"Für den Tag war frei eingetragen. Er zählt jetzt wie jeder Arbeitstag.", "Time off was entered for that day. It counts like any working day now."}
	}
	x.Findings = append(x.Findings, Finding{law.Finding{Code: givenBack, Day: x.Day}, says})
	return x, nil
}

// onLeaveWords is what the finding says to who reads it.
func (d *Do) onLeaveWords(p Person, kind string, day civil.Date) (Text, error) {
	was := Text{"Für diesen Tag steht Urlaub.", "This day is entered as leave."}
	if kind != "leave" {
		was = Text{"Für diesen Tag steht frei.", "This day is entered as time off."}
	}
	say := func(de, en string) (Text, error) { return Text{was.DE + " " + de, was.EN + " " + en}, nil }
	if kept, _, err := one(d, count, `SELECT count(*) FROM later WHERE wait = ?`, workedKey(p.ID, day)); err != nil || kept > 0 {
		t, _ := say("Dabei bleibt es, die Stunden sind auf dem Zeitkonto.", "It stays that way, the hours are on the time account.")
		return t, err
	}
	if ok, err := d.decider(p); err != nil || ok {
		t, _ := say("Gib ihn zurück, dann zählt er wie jeder Arbeitstag.", "Give it back, and it counts like any working day.")
		return t, err
	}
	who, err := d.answersName(p)
	if err != nil {
		return Text{}, err
	}
	if who == "" {
		return say("Ob es den Tag zurückgibt, entscheidet die Personalstelle. Die Frage ist schon da.", "Who looks after people decides whether it comes back. The question is with them already.")
	}
	return say("Ob es den Tag zurückgibt, entscheidet "+who+". Die Frage ist schon da.", who+" decides whether it comes back. The question is with them already.")
}

// waitWorked asks whoever decides on somebody's leave about the days they worked on it.
func (d *Do) waitWorked() ([]Wait, error) {
	l, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE confirmed <> '' AND work <> '[]' AND day >= ? AND person <> ?
		AND EXISTS (SELECT 1 FROM absences a WHERE a.person = days.person AND a.state = 'yes' AND a.kind IN `+spent+` AND a.first <= day AND a.last >= day)
		AND NOT EXISTS (SELECT 1 FROM later WHERE wait = 'worked-' || days.person || '-' || day) ORDER BY day`, d.today().Add(-60), d.By.ID)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, x := range l {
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
		a, ok, err := d.offOn(p.ID, x.Day)
		if err != nil || !ok {
			return out, err
		}
		if x, err = d.day(p.ID, x.Day); err != nil {
			return out, err
		}
		if !slices.ContainsFunc(x.Findings, func(f Finding) bool { return f.Code == onLeave }) {
			continue
		}
		n, at, worked := first(p.Name), short(x.Day), clock(x.Minutes)
		w := Wait{ID: workedKey(p.ID, x.Day), Kind: "leave", Person: p.ID, Name: p.Name, Page: "/time?person=" + p.ID + "&day=" + x.Day.String(),
			Title: Text{n + " hat am " + at.DE + " im Urlaub gearbeitet. Den Tag zurückgeben?", n + " worked during leave on " + at.EN + ". Give the day back?"},
			Why:   Text{worked + " stehen für den Tag. Wer arbeitet, hat keinen Urlaub, also würde ich ihn zurückgeben. Sonst ist der Urlaubstag weg, und die Stunden liegen als Überstunden auf dem Zeitkonto.", worked + " are entered for that day. Who works is not on leave, so I would give it back. Otherwise the day of leave is gone, and the hours are overtime on the time account."},
			Do:    &Act{Op: "cancelAbsence", Label: Text{"Tag zurückgeben", "Give the day back"}, In: map[string]any{"id": a.ID, "first": x.Day}},
			Other: []Act{{Op: "putOff", Label: Text{"Nein, bleibt Urlaub", "No, it stays leave"}, In: map[string]any{"wait": workedKey(p.ID, x.Day)}}}}
		if a.Kind != "leave" {
			w.Title = Text{n + " hat am " + at.DE + " an einem freien Tag gearbeitet. Den Tag ändern?", n + " worked on a day off on " + at.EN + ". Change the day?"}
			w.Why = Text{worked + " stehen für den Tag, und eingetragen ist " + kindText[a.Kind].DE + ". Ich würde das für den Tag streichen, dann zählt er wie jeder Arbeitstag. Sonst liegen die Stunden als Überstunden auf dem Zeitkonto.", worked + " are entered for that day, which is entered as " + kindText[a.Kind].EN + ". I would drop that for the day, so it counts like any working day. Otherwise the hours are overtime on the time account."}
			w.Do.Label, w.Other[0].Label = Text{"Als Arbeitstag zählen", "Count it as a working day"}, Text{"Nein, bleibt so", "No, it stays"}
		}
		out = append(out, w)
	}
	return out, nil
}
