package dayplan

import (
	"reflect"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

var projects = []Project{
	{ID: "a", Name: "Dachsanierung", Customer: "Müller Bau GmbH", Number: "P-14"},
	{ID: "b", Name: "Webseite", Customer: "Bäckerei Krume"},
}

func TestProposeFromNothing(t *testing.T) {
	p := Propose(civil.Must("2027-01-13"), 480, false, nil, nil, projects)
	want := []law.Stretch{{From: 540, To: 750}, {From: 780, To: 1050}}
	if !reflect.DeepEqual(p.Work, want) || p.Usual || len(p.Lines) != 0 {
		t.Errorf("a first day: %+v", p)
	}
	if p := Propose(civil.Must("2027-01-16"), 0, false, nil, nil, projects); len(p.Work) != 0 {
		t.Errorf("a free day is empty: %+v", p)
	}
}

func TestPropose(t *testing.T) {
	past := []Past{}
	for i := 1; i <= 10; i++ {
		d := civil.Must("2027-01-13").Add(-i)
		if d.Weekday() == 0 || d.Weekday() == 6 {
			continue
		}
		past = append(past, Past{Day: d, Work: []law.Stretch{{From: 450, To: 720}, {From: 765, To: 975}},
			Lines: []Line{{Project: "b", Minutes: 360}, {Project: "", Minutes: 120}}})
	}
	events := []Event{{Title: "Abstimmung Dachsanierung", From: 600, To: 660}, {Title: "Mittag mit Jonas", From: 700, To: 720}, {Title: "Müller: Gerüst", From: 960, To: 1035}}
	p := Propose(civil.Must("2027-01-13"), 480, false, past, events, projects)
	if !p.Usual || p.Work[0].From != 450 || p.Work[1].To != 1035 {
		t.Errorf("hours: %+v", p.Work)
	}
	if w := (law.Worked{Day: civil.Must("2027-01-13"), Work: p.Work}); len(law.CheckDay(w, nil, "BE", false)) != 0 {
		t.Errorf("a proposal is never against the law: %+v", p.Work)
	}
	sum := 0
	for _, l := range p.Lines {
		sum += l.Minutes
	}
	if len(p.Lines) != 3 || p.Lines[0].Project != "a" || p.Lines[0].Minutes != 135 || p.Lines[1].Project != "b" {
		t.Errorf("lines: %+v", p.Lines)
	}
	if n := (law.Worked{Work: p.Work}).Minutes(); sum != n {
		t.Errorf("lines hold %d minutes of %d", sum, n)
	}
}

func TestMatch(t *testing.T) {
	for title, want := range map[string]string{
		"P-14 Aufmaß": "a", "Krume Webseite": "b", "Bäckerei Krume": "b", "Zahnarzt": "", "Meeting mit Team": "",
	} {
		if got := match(title, projects); got != want {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
}
