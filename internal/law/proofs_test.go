package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestTrades(t *testing.T) {
	// Section 2a (1) SchwarzArbG as of 30 December 2025.
	at := map[string]bool{"building": true, "hospitality": true, "logistics": true, "events": true, "cleaning": true, "security": true, "beauty": true}
	for _, x := range Trades {
		if x.AtOnce != at[x.Key] {
			t.Errorf("%s registers at once: %v", x.Key, x.AtOnce)
		}
		for _, k := range x.Proofs {
			if ProofOf(k).Key != k {
				t.Errorf("%s asks for %s, which nobody knows", x.Key, k)
			}
		}
	}
}

func TestProofDays(t *testing.T) {
	d := civil.Must
	if !FreshInstruction(d("2026-10-05"), d("2027-01-05")) || FreshInstruction(d("2026-10-04"), d("2027-01-05")) {
		t.Error("three months to the day")
	}
	for _, c := range []struct{ name, birth, start, seen, want string }{
		{"the first one holds a year", "2010-09-01", "2026-08-01", "2026-06-20", "2027-08-01"},
		{"the second one for good", "2010-09-01", "2026-08-01", "2027-05-02", ""},
		{"grown up within the year", "2009-07-31", "2026-08-01", "2026-06-20", ""},
		{"nobody knows how old", "", "2026-08-01", "2026-06-20", ""},
	} {
		if got := YouthTo(day(c.birth), day(c.start), day(c.seen)); got != day(c.want) {
			t.Errorf("%s: %s", c.name, got)
		}
	}
	if Again("safety", 12, true) != 6 || Again("safety", 12, false) != 12 || Again("hygiene", 24, true) != 24 || Again("own", 0, true) != 0 {
		t.Error("yearly, half-yearly under 18, every two years for food")
	}
	if Tell(d("2027-01-04")) != d("2027-02-01") || NotedBy(d("2027-01-04")) != d("2027-01-11") {
		t.Error("four weeks, seven days")
	}
}

func day(s string) civil.Date {
	if s == "" {
		return civil.Date{}
	}
	return civil.Must(s)
}

func TestFirstAiders(t *testing.T) {
	for _, c := range []struct {
		people int
		trades []string
		want   int
	}{{1, nil, 0}, {2, nil, 1}, {20, []string{"food"}, 1}, {21, []string{"food"}, 3}, {21, []string{"shop", "office"}, 2}, {40, []string{"shop"}, 2}, {40, []string{"shop", "food"}, 4}} {
		if got := FirstAiders(c.people, c.trades); got != c.want {
			t.Errorf("%d in %v: %d", c.people, c.trades, got)
		}
	}
}

func TestLines(t *testing.T) {
	crew := func(full, part30, part20, mini, trainee int) (l []Head) {
		for range full {
			l = append(l, Head{Weekly: 2400})
		}
		for range part30 {
			l = append(l, Head{Weekly: 1800})
		}
		for range part20 {
			l = append(l, Head{Weekly: 1200})
		}
		for range mini {
			l = append(l, Head{Weekly: 600})
		}
		for range trainee {
			l = append(l, Head{Weekly: 2400, Trainee: true})
		}
		return l
	}
	at := func(l []Head, key string) Line {
		for _, x := range Lines(l) {
			if x.Key == key {
				return x
			}
		}
		t.Fatal(key)
		return Line{}
	}
	for _, c := range []struct {
		name  string
		staff []Head
		key   string
		count float64
		over  bool
		near  bool
	}{
		{"ten full and no more", crew(10, 0, 0, 0, 3), "dismissal", 10, false, true},
		{"ten and one of thirty hours", crew(10, 1, 0, 0, 0), "dismissal", 10.75, true, true},
		{"halves add up", crew(8, 0, 2, 3, 0), "dismissal", 10.5, true, true},
		{"far above is old news", crew(13, 0, 0, 0, 0), "dismissal", 13, true, false},
		{"fifteen", crew(12, 0, 0, 3, 2), "parttime", 15, false, true},
		{"sixteen", crew(13, 0, 0, 3, 2), "parttime", 16, true, true},
		{"jobs under 18 hours do not count", crew(19, 0, 0, 8, 1), "disabled", 19, false, true},
		{"twenty jobs", crew(18, 0, 2, 0, 0), "disabled", 20, true, true},
		{"forty-five", crew(45, 0, 0, 0, 0), "bridge", 45, false, true},
		{"fifty with who learns", crew(40, 0, 0, 5, 5), "report", 50, true, true},
		{"said from forty-five on", crew(44, 0, 0, 0, 0), "report", 44, false, false},
	} {
		x := at(c.staff, c.key)
		if x.Count != c.count || x.Over() != c.over || x.Near() != c.near {
			t.Errorf("%s: %+v over %v near %v", c.name, x, x.Over(), x.Near())
		}
	}
}
