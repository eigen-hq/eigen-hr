package hr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Agreed leave holds, for the company too. If it needs somebody after all, there
// is only one way: to ask them. They may say no.

// AskBack is a question for days of an agreed leave.
type AskBack struct {
	ID    string     `json:"id" jsonschema:"the time off's id"`
	First civil.Date `json:"first,omitzero" jsonschema:"the first day needed; left out: all that is still to come"`
	Last  civil.Date `json:"last,omitzero" jsonschema:"the last day needed; left out with first: only that day"`
	Why   string     `json:"why" jsonschema:"why they are needed, a sentence the person reads"`
}

// AskForDaysBack asks somebody whether they give days of an agreed leave back.
// It answers with the letter to send.
func (d *Do) AskForDaysBack(q AskBack) (Absence, Letter, error) {
	a, err := d.absence(q.ID)
	if err != nil {
		return a, Letter{}, err
	}
	p, err := d.may(a.Person)
	if err != nil {
		return a, Letter{}, err
	}
	if p.ID == d.By.ID {
		return a, Letter{}, fault(409, "own", Text{"Das ist dein eigener Urlaub.", "This is your own leave."}, Text{"Den kannst du selbst zurückgeben.", "You can give it back yourself."}, Text{"Wähle die Tage.", "Pick the days."}, "cancelAbsence")
	}
	today := d.today()
	if a.State != "yes" || a.Closing != "" || !slices.Contains(timeOff, a.Kind) || a.Last.Before(today) {
		return a, Letter{}, fault(409, "nothing-to-ask", Text{"Danach lässt sich nicht fragen.", "This cannot be asked for."}, Text{"Zurückgeben kann " + first(p.Name) + " nur zugesagte freie Tage, die noch kommen.", first(p.Name) + " can only give back agreed days off that are still to come."}, Text{"Such die Tage in der Akte aus.", "Pick the days in the file."}, "getPerson")
	}
	if q.Why = strings.TrimSpace(q.Why); q.Why == "" {
		return a, Letter{}, bad("why", Text{"Warum brauchst du die Tage?", "Why do you need the days?"}, Text{first(p.Name) + " gibt freie Tage nur her, wenn klar ist, wofür.", first(p.Name) + " only gives days off back when it is clear what for."}, Text{"Schreib einen Satz dazu.", "Add a sentence."})
	}
	if q.Last.IsZero() {
		q.Last = q.First
	}
	if q.First.IsZero() {
		q.First, q.Last = a.First, a.Last
	}
	cut, ok := (civil.Span{From: civil.Max(a.First, today), To: a.Last}).Cut(civil.Span{From: q.First, To: q.Last})
	if !ok || cut.To.Before(cut.From) {
		return a, Letter{}, bad("days", Text{"Diese Tage gehören nicht dazu.", "These days are not part of it."}, Text{"Frei ist " + noStop(stretch(a.First, a.Last).DE) + ".", "The time off is " + stretch(a.First, a.Last).EN + "."}, Text{"Wähle Tage daraus.", "Pick days from it."})
	}
	a.Wanted = &Wanted{First: cut.From, Last: cut.To, Why: q.Why, By: d.By.ID}
	w := d.wantedWait(a)
	n := first(d.By.Name)
	return a, Letter{To: p, Page: "/?wait=" + w.ID, Button: Text{"Antworten", "Answer"}, Subject: w.Title,
		Body: Text{fmt.Sprintf("Hallo %s,\n\n%s.\n\n%s\n\nDas ist zugesagt, und es gilt. Passt es dir nicht, sag einfach Nein, hier oder %s selbst.", first(p.Name), w.Title.DE, n+" schreibt: „"+q.Why+"“", n),
			fmt.Sprintf("Hello %s,\n\n%s.\n\n%s\n\nIt is agreed on, and that holds. If it does not suit you, just say no, here or to %s.", first(p.Name), w.Title.EN, n+" writes: “"+q.Why+"”", n)}}, d.saveAbsence(a)
}

func (d *Do) wantedWait(a Absence) Wait {
	w, by := a.Wanted, d.Name(a.Wanted.By)
	at := stretch(w.First, w.Last)
	key := "back-" + a.ID
	return Wait{ID: key, Kind: "leave", Person: a.Person, Page: "/leave", Due: w.First,
		Title: Text{by + " fragt, ob du " + at.DE + " doch arbeiten kannst", by + " asks whether you can work " + at.EN + " after all"},
		Why:   Text{first(by) + " schreibt: „" + w.Why + "“ Das ist zugesagt, und es gilt. Passt es dir nicht, sag einfach Nein. Mit einem Ja bekommst du die Tage zurück.", first(by) + " writes: “" + w.Why + "” It is agreed on, and that holds. If it does not suit you, just say no. With a yes you get the days back."},
		Other: []Act{{Op: "cancelAbsence", Label: Text{"Ja, ich arbeite", "Yes, I work"}, In: map[string]any{"id": a.ID, "first": w.First, "last": w.Last}},
			{Op: "putOff", Label: Text{"Nein, ich habe frei", "No, I am off"}, In: map[string]any{"wait": key}}}}
}

// waitWanted asks the person for days somebody would like back.
func (d *Do) waitWanted() ([]Wait, error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND wanted <> '' AND state = 'yes' AND last >= ? ORDER BY first`, d.By.ID, d.today())
	out := []Wait{}
	for _, a := range l {
		if !a.Wanted.Last.Before(d.today()) {
			out = append(out, d.wantedWait(a))
		}
	}
	return out, err
}

// keepsDays is the person's no: the leave stays as it is, and who asked reads it.
func (d *Do) keepsDays(id string) error {
	a, err := d.absence(id)
	if err != nil {
		return err
	}
	if a.Person != d.By.ID || a.Wanted == nil {
		return errNotYours
	}
	w := a.Wanted
	a.Wanted = nil
	if err := d.answered(w, a, Text{" behält die freien Tage ", " keeps the days off "}); err != nil {
		return err
	}
	return d.saveAbsence(a)
}

// gaveBack settles the question once the person gives days back.
func (d *Do) gaveBack(a *Absence, back civil.Span) error {
	w := a.Wanted
	if a.Wanted = nil; w == nil || a.Person != d.By.ID {
		return nil
	}
	return d.answered(&Wanted{First: back.From, Last: back.To, By: w.By}, *a, Text{" arbeitet doch ", " works after all "})
}

func (d *Do) answered(w *Wanted, a Absence, what Text) error {
	n, at := first(d.Name(a.Person)), stretch(w.First, w.Last)
	return d.note(Note{Key: "back-" + a.ID + "-" + d.stamp(), Person: w.By, About: a.Person, Kind: "leave-back", Words: Text{n + what.DE + at.DE, n + what.EN + at.EN}})
}
