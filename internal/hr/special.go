package hr

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Occasion is something the company gives paid days off for. The law names no
// number, only a time that does not matter much (section 616 BGB); the usual
// ones are here to begin with and the company changes them.
type Occasion struct {
	ID   string  `json:"id"`
	Name string  `json:"name,omitempty"` // in the company's words; the four below have theirs in the app
	Days float64 `json:"days"`           // how many days at a time; none: a person decides
}

func occasions() []Occasion {
	return []Occasion{{ID: "wedding", Days: 1}, {ID: "birth", Days: 1}, {ID: "death", Days: 2}, {ID: "move", Days: 1}}
}

// tidy keeps the list in order: every occasion of the company's own has a name
// and an id by which a wish finds it, also once it is called something else.
func tidy(l []Occasion) []Occasion {
	out := []Occasion{}
	for _, o := range l {
		o.Name, o.Days = strings.TrimSpace(o.Name), min(max(o.Days, 0), 30)
		usual := slices.ContainsFunc(occasions(), func(u Occasion) bool { return u.ID == o.ID })
		if !usual && o.Name == "" || slices.ContainsFunc(out, func(x Occasion) bool { return o.ID != "" && x.ID == o.ID }) {
			continue
		}
		if o.ID == "" {
			o.ID = newID("o")
		}
		out = append(out, o)
	}
	return out
}

// fits says whether a wish keeps to the days the company gives for its
// occasion, together with what the person had for the same one close by.
func (d *Do) fits(p Person, c calendar, s Settings, k Ask) (bool, error) {
	i := slices.IndexFunc(s.Special, func(o Occasion) bool { return o.ID == k.Occasion })
	if k.Kind != "special" || k.Occasion == "" || i < 0 || s.Special[i].Days == 0 {
		return false, nil
	}
	near, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'special' AND occasion = ? AND state = 'yes' AND id <> ? AND first >= ? AND first <= ?`,
		p.ID, k.Occasion, k.again.ID, k.First.Add(-60), k.Last.Add(60))
	if err != nil {
		return false, err
	}
	n := c.days(Absence{Half: k.Half}, civil.Span{From: k.First, To: k.Last})
	for _, a := range near {
		n += c.days(a, a.span(d.today()))
	}
	return n <= s.Special[i].Days, nil
}
