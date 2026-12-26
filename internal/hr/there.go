package hr

import (
	"cmp"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// There is how many are at work on a day: "are there enough of us?" wants a
// number per day, not bars to count. Who does not work that day anyway, by the
// plan or by the contract, is neither here nor missing.
type There struct {
	Day   civil.Date `json:"day"`
	Of    int        `json:"of" jsonschema:"how many work that day by plan or contract"`
	Here  int        `json:"here" jsonschema:"how many of them are here if nothing else comes up"`
	Least int        `json:"least" jsonschema:"how many are here for certain: without who asked for the day or is sick with no end in sight"`
	Away  []Absent   `json:"away" jsonschema:"who of them is not, or not for certain"`
}

// Absent is somebody who would work that day and is away.
type Absent struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	Part   string `json:"part,omitempty" jsonschema:"only the morning or the afternoon is off"`
	Asked  bool   `json:"asked,omitempty" jsonschema:"not agreed yet"`
	Open   bool   `json:"open,omitempty" jsonschema:"sick, and nobody knows until when"`
}

// Strength counts the days of a span: everyone who works here, with an account
// or without. It knows no more than the bars the asker may see.
func (d *Do) Strength(span civil.Span, bars []Bar) ([]There, error) {
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name`, span.To, span.From)
	if err != nil {
		return nil, err
	}
	out := []There{}
	for day := range span.Each {
		out = append(out, There{Day: day, Away: []Absent{}})
	}
	for _, p := range l {
		c, err := d.calendar(p)
		if err != nil {
			return nil, err
		}
		plan, err := d.onPlan(p, c.job.MinorOn, span.From)
		if err != nil {
			return nil, err
		}
		for i := range out {
			x := &out[i]
			works := c.due(x.Day) > 0
			if len(c.terms) == 0 { // nobody entered their days yet
				works = x.Day.Weekday()%6 != 0 && civil.Holiday(c.state, x.Day) == ""
			}
			if on, ok := plan[x.Day]; ok {
				works = on.shift != nil
			}
			if !works || x.Day.Before(p.Start) || !p.End.IsZero() && x.Day.After(p.End) {
				continue
			}
			x.Of++
			x.Here++
			x.Least++
			b, ok := barOn(bars, p.ID, x.Day, d.today())
			if !ok {
				continue
			}
			m := Absent{Person: p.ID, Name: p.Name, Part: b.Part, Asked: b.State == "asked", Open: b.Open && x.Day.After(d.today())}
			x.Away = append(x.Away, m)
			if b.Half {
				continue
			}
			if x.Least--; !m.Asked && !m.Open {
				x.Here--
			}
		}
	}
	return out, nil
}

// barOn is why somebody is away on a day; what is certain comes first.
func barOn(l []Bar, person string, day, today civil.Date) (Bar, bool) {
	rank := func(b Bar) int {
		switch {
		case b.State == "asked":
			return 2
		case b.Half || b.Open && day.After(today):
			return 1
		}
		return 0
	}
	in := slices.DeleteFunc(slices.Clone(l), func(b Bar) bool {
		return b.Person != person || day.Before(b.First) || day.After(b.Last) && !b.Open
	})
	if len(in) == 0 {
		return Bar{}, false
	}
	return slices.MinFunc(in, func(a, b Bar) int { return cmp.Compare(rank(a), rank(b)) }), true
}
