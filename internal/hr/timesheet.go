package hr

import (
	"math"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-kit/table"
)

// AskHours is whose hours go into a table, and from when to when.
type AskHours struct {
	Person string     `json:"person,omitempty" jsonschema:"left out: the person asking, unless all or kind is given"`
	All    bool       `json:"all,omitempty" jsonschema:"of everyone, also of who has left; only for who looks after people"`
	Kind   string     `json:"kind,omitempty" jsonschema:"only days under this kind of contract, of everyone unless person is given: open, fixed, mini (Minijob), student, trainee or intern"`
	From   civil.Date `json:"from,omitzero" jsonschema:"left out: two years before to"`
	To     civil.Date `json:"to,omitzero" jsonschema:"left out: today"`
}

// HoursTable is working time to hand over: of every day its beginning, end and length. Customs asks for that where
// somebody has a Minijob or works in one of the trades that owe it, for two years back (section 17 (1) and (2) MiLoG).
// What was planned, guessed or kept someone away is not in it; a day still open says so.
func (d *Do) HoursTable(in AskHours, lang string) (table.Sheet, error) {
	none := table.Sheet{}
	today := d.today()
	if in.To.IsZero() || in.To.After(today) {
		in.To = today
	}
	if in.From.IsZero() {
		in.From = in.To.AddMonths(-24).Add(1)
	}
	switch span := (civil.Span{From: in.From, To: in.To}); {
	case in.To.Before(in.From):
		return none, bad("span", Text{"In dieser Zeit liegt kein Tag.", "There is no day in that time."}, Text{"Der letzte Tag liegt vor dem ersten, oder alles liegt noch vor uns.", "The last day is before the first, or all of it is still ahead."}, Text{"Wähle einen anderen Zeitraum.", "Pick another span."})
	case span.Days() > 3*366: // longer than the hours are kept, see law.TimeTo
		return none, bad("span", Text{"Das ist zu lang.", "That is too long."}, Text{"Arbeitszeiten bleiben zwei bis drei Jahre hier, danach werden sie gelöscht.", "Working time stays here for two to three years, then it is deleted."}, Text{"Wähle höchstens drei Jahre.", "Pick three years at most."})
	case in.Kind != "" && !slices.Contains(termKinds, in.Kind):
		return none, bad("kind", Text{"Diese Art Vertrag gibt es hier nicht.", "There is no such kind of contract here."}, Text{"Möglich sind unbefristet, befristet, Minijob, Werkstudent, Ausbildung und Praktikum.", "It can be open ended, for a fixed term, a mini job, a student's, an apprenticeship or an internship."}, Text{"Wähle eines davon.", "Pick one."})
	}
	var people []Person
	of := Text{"aller", "of everyone"}
	if in.All || in.Kind != "" && in.Person == "" {
		if !d.By.HR {
			return none, errNotYours
		}
		l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE, id`, in.To, in.From)
		if err != nil {
			return none, err
		}
		people = l
	} else {
		p, err := d.theirs(in.Person)
		if err != nil {
			return none, err
		}
		people, of = []Person{p}, Text{"von " + p.Name, "of " + p.Name}
	}
	if in.Kind != "" {
		k := jobKinds[in.Kind]
		of = Text{of.DE + " (" + k.DE + ")", of.EN + " (" + k.EN + ")"}
	}
	out := table.Sheet{
		Name: Text{"Arbeitszeiten " + of.DE + ", " + long(in.From).DE + " bis " + long(in.To).DE, "Working time " + of.EN + ", " + long(in.From).EN + " to " + long(in.To).EN}.In(lang),
		Head: []string{"Name", Text{"Tag", "Day"}.In(lang), Text{"Beginn", "Begin"}.In(lang), Text{"Ende", "End"}.In(lang), Text{"Pause in Minuten", "Break in minutes"}.In(lang),
			Text{"Dauer in Stunden", "Length in hours"}.In(lang), Text{"Vertrag", "Contract"}.In(lang), Text{"Hinweis", "Note"}.In(lang)},
		Rows: [][]any{},
	}
	for _, p := range people {
		terms, err := d.terms(p.ID)
		if err != nil {
			return none, err
		}
		s, err := d.sheet(p, civil.Span{From: in.From, To: in.To}, nil)
		if err != nil {
			return none, err
		}
		before := false
		for _, x := range s.Days {
			kind := ""
			for _, t := range terms {
				if !t.Since.After(x.Day) {
					kind = t.Kind
				}
			}
			if in.Kind != "" && kind != in.Kind {
				continue
			}
			job := jobKinds[kind].In(lang)
			switch {
			case len(x.Work) > 0:
				first, last := x.Work[0].From, x.Work[len(x.Work)-1].To
				row := []any{p.Name, table.Date(x.Day.String()), hhmm(first), hhmm(last), last - first - x.Minutes, math.Round(float64(x.Minutes)/60*100) / 100, job, nil}
				switch {
				case x.Running && x.State == "running":
					row[3], row[4], row[5], row[7] = nil, nil, nil, Text{"läuft noch", "still going on"}.In(lang)
				case x.Running:
					row[3], row[4], row[5], row[7] = nil, nil, nil, Text{"Ende fehlt noch", "end is still missing"}.In(lang)
				case x.Confirmed == "":
					row[7] = Text{"noch nicht bestätigt", "not confirmed yet"}.In(lang)
				}
				out.Rows = append(out.Rows, row)
			case x.State == "before" && !before:
				before = true
				from := long(civil.Max(p.TimeFrom, p.Start))
				out.Rows = append(out.Rows, []any{p.Name, nil, nil, nil, nil, nil, job, Text{"Zeiten vor dem " + from.DE + " stehen nicht in dieser App", "Times before " + from.EN + " are not in this app"}.In(lang)})
			case x.State == "open" && x.Day.Before(today):
				out.Rows = append(out.Rows, []any{p.Name, table.Date(x.Day.String()), nil, nil, nil, nil, job, Text{"noch nicht eingetragen", "not entered yet"}.In(lang)})
			}
		}
	}
	if len(out.Rows) == 0 {
		return none, fault(404, "no-hours", Text{"In dieser Zeit gibt es keine Arbeitszeiten.", "There is no working time in that span."}, Text{"Niemand, den du ausgewählt hast, hat da gearbeitet.", "Nobody you picked worked then."}, Text{"Wähle einen anderen Zeitraum oder andere Leute.", "Pick another span or other people."}, "")
	}
	return out, nil
}
