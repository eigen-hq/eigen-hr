package ops

import (
	"bytes"
	"context"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/letter"
	"github.com/eigen-hq/eigen-kit/who"
)

// demoGrowth is a year of talks in the bakery: everybody had theirs but Carla,
// Tom and Lena still have something open, and Klara would like to go on a course.
func (h *HR) demoGrowth(ctx context.Context) error {
	paper, err := letter.PDF(letter.Sheet{Lang: "de", Company: "Beispielverwaltung", Title: "Anerkennung als Bildungszeit", Made: h.Clock(), Words: "Die Veranstaltung **Englisch für den Verkauf** ist nach dem Berliner Bildungszeitgesetz anerkannt.\n\n- Dauer: fünf Tage\n- Anbieter: Volkshochschule Musterbezirk\n\nDies ist ein Beispiel."})
	if err != nil {
		return err
	}
	f, err := h.k.Files.Put(who.With(ctx, who.Person{Sub: "klara", Name: "Klara Busch"}), "Anerkennung Englisch.pdf", bytes.NewReader(paper))
	if err != nil {
		return err
	}
	_, err = Work(ctx, h, func(d *hr.Do) (none, error) {
		x := &example{Do: d, id: map[string]string{}, now: h.Clock().UTC()}
		for _, p := range bakery {
			w, _, err := d.Who(p.Sub)
			if err != nil {
				return none{}, err
			}
			x.id[p.Sub] = w.ID
		}
		x.growth(d.Day(), f.ID)
		return none{}, x.err
	})
	return err
}

func (x *example) growth(today civil.Date, paper int64) {
	talk := func(sub string, ago int, points ...hr.Point) hr.Talk {
		lead := crewOf(sub).lead
		on := today.Add(-ago)
		for wd := on.Weekday(); wd == 0 || wd == 6; wd = on.Weekday() {
			on = on.Add(-1)
		}
		t := did[hr.Talk](x)(x.as(lead, ago+12).ProposeTalk(hr.NewTalk{Person: x.id[sub], Yearly: true, Day: on}))
		if x.err != nil {
			return t
		}
		did[hr.Talk](x)(x.as(lead, ago-1).KeepAgreements(t.ID, points))
		if len(points) > 0 {
			t = did[hr.Talk](x)(x.as(sub, ago-3).ConfirmAgreements(t.ID))
		}
		return t
	}
	for i, sub := range []string{"rita", "lena", "sofia", "yusuf", "ali", "mia", "oskar", "paul", "klara", "ben", "hana"} {
		if !civil.Must(crewOf(sub).start).After(today.Add(-(60 + 22*i) - 12)) {
			talk(sub, 60+22*i)
		}
	}
	if x.err != nil {
		return
	}
	t := talk("tom", 285,
		hr.Point{Words: "Lena zeigt Tom, wie sie die Woche in der Backstube plant", Who: "lead", Day: today.Add(-200)},
		hr.Point{Words: "Tom schreibt das Rezept für das Walnussbrot auf, damit es auch ohne ihn gelingt", Who: "person", Day: today.Add(2)})
	if x.err == nil {
		did[hr.Point](x)(x.as("lena", 210).TickAgreement(t.Points[0].ID, true))
	}
	talk("carla", 392, hr.Point{Words: "Carla fragt bei drei Brautpaaren nach, was gefehlt hat", Who: "person"})
	first := today.Monday().Add(63)
	did[hr.Absence](x)(x.as("klara", 2).AskLeave(hr.Ask{Kind: "education", First: first, Last: first.Add(4), Course: "Englisch für den Verkauf", File: paper}))
}

// scriptAgreed sorts what was said the way the example can: a sentence that
// names who does something is a point.
func scriptAgreed(q string) map[string]any {
	line := func(key string) string {
		_, s, _ := strings.Cut(q, key+": ")
		s, _, _ = strings.Cut(s, "\n")
		return s
	}
	_, words, _ := strings.Cut(q, "<said>")
	words, _, _ = strings.Cut(words, "</said>")
	var out []map[string]any
	for _, p := range splitPoints(words, hr.First(line("person")), hr.First(line("lead")), line("said by") == line("person")) {
		out = append(out, map[string]any{"quote": p.Words, "who": p.Who})
	}
	return map[string]any{"points": out}
}
