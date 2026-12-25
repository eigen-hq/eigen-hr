package dayplan

import (
	"reflect"
	"strconv"
	"strings"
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
			Lines: []Line{{Project: "b", Minutes: 360}}})
	}
	events := []Event{{Title: "Abstimmung Dachsanierung", From: 600, To: 660}, {Title: "Mittag mit Jonas", From: 700, To: 720}, {Title: "Müller: Gerüst", From: 960, To: 1035}}
	p := Propose(civil.Must("2027-01-13"), 480, false, past, events, projects)
	if !p.Usual || p.Work[0].From != 450 || p.Work[1].To != 1035 {
		t.Errorf("hours: %+v", p.Work)
	}
	if w := (law.Worked{Day: civil.Must("2027-01-13"), Work: p.Work}); len(law.CheckDay(w, nil, "BE", false)) != 0 {
		t.Errorf("a proposal is never against the law: %+v", p.Work)
	}
	// Two hours of these days went on no project, and so does that share of this one.
	n := law.Worked{Work: p.Work}.Minutes() - 135
	if len(p.Lines) != 2 || p.Lines[0].Project != "a" || p.Lines[0].Minutes != 135 || p.Lines[1].Project != "b" || p.Lines[1].Name != "Webseite" || p.Lines[1].Minutes != round(n*3/4) {
		t.Errorf("lines: %+v of %d", p.Lines, n)
	}
}

// Somebody may be billed for a project, so it is proposed only where the days usually go there: on more than half of
// the last five days of work, and on two at least.
func TestUsually(t *testing.T) {
	for said, want := range map[string]int{
		"":                        0,
		"60":                      0, // the first day here
		"60 0 0 0 0":              0, // an hour once
		"480 480 0 0 0":           0,
		"480 480 480 0 0 480 480": 285, // on three of five days: that share of the time
		"60 60 60 60 60":          60,
		"480 480":                 480,
		"465 480 480 480 480":     480, // less than half an hour short of it is only rounding
		"0 0 0 0 0 480 480 480":   0,
	} {
		past := []Past{}
		for i, n := range strings.Fields(said) {
			x := Past{Day: civil.Must("2027-01-13").Add(-i - 1), Work: []law.Stretch{{From: 450, To: 720}, {From: 765, To: 975}}}
			if n, _ := strconv.Atoi(n); n > 0 {
				x.Lines = []Line{{Project: "b", Minutes: n}}
			}
			past = append(past, x, Past{Day: x.Day}) // a day off tells nothing
		}
		got := 0
		for _, l := range Propose(civil.Must("2027-01-13"), 480, false, past, nil, projects).Lines {
			got += l.Minutes
		}
		if got != want {
			t.Errorf("%q: %d minutes are proposed, not %d", said, got, want)
		}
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
