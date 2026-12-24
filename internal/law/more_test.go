package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestSick(t *testing.T) {
	j := job("2026-01-01", "", 30, 5)
	s := SickFrom(j, civil.Span{From: civil.Must("2026-11-02"), To: civil.Must("2026-11-04")}, 4)
	if !s.Doctor.IsZero() || s.PaidTo != civil.Must("2026-12-13") {
		t.Errorf("three days: doctor %v, paid to %v", s.Doctor, s.PaidTo)
	}
	s = SickFrom(j, civil.Span{From: civil.Must("2026-11-02"), To: civil.Must("2026-11-06")}, 4)
	if s.Doctor != civil.Must("2026-11-05") {
		t.Errorf("five days: doctor due %v", s.Doctor)
	}
	s = SickFrom(j, civil.Span{From: civil.Must("2026-01-12"), To: civil.Must("2026-02-10")}, 1)
	if s.PaidFrom != civil.Must("2026-01-29") || s.Doctor != civil.Must("2026-01-12") {
		t.Errorf("in the first four weeks: paid from %v", s.PaidFrom)
	}
	days, since := Return(civil.Must("2026-12-24"), []civil.Span{
		{From: civil.Must("2025-12-01"), To: civil.Must("2025-12-26")}, // 25 and 26 December count
		{From: civil.Must("2026-03-01"), To: civil.Must("2026-03-31")},
		{From: civil.Must("2026-11-01"), To: civil.Must("2026-11-12")},
	})
	if days != 45 || since != civil.Must("2026-11-10") {
		t.Errorf("sick %d days in twelve months, line crossed %v", days, since)
	}
}

func TestLastDay(t *testing.T) {
	for _, c := range []struct {
		name, start string
		n           Notice
		by          Who
		arrives     string
		want        string
	}{
		{"on trial", "2026-09-01", Notice{ProbationTo: civil.Must("2027-02-28")}, Company, "2026-12-24", "2027-01-07"},
		{"four weeks to the 15th", "2026-01-01", Notice{}, Person, "2026-12-15", "2027-01-15"},
		{"four weeks to the end", "2026-01-01", Notice{}, Person, "2026-12-24", "2027-01-31"},
		{"the company after five years", "2021-06-01", Notice{}, Company, "2026-12-24", "2027-02-28"},
		{"the person after five years", "2021-06-01", Notice{}, Person, "2026-12-24", "2027-01-31"},
		{"the same for both", "2021-06-01", Notice{Same: true}, Person, "2026-12-24", "2027-02-28"},
		{"three months agreed", "2026-01-01", Notice{Months: 3}, Person, "2026-12-24", "2027-03-31"},
		{"arrives on the last of January", "2024-01-01", Notice{}, Company, "2027-01-31", "2027-02-28"},
	} {
		if got := LastDay(job(c.start, "", 30, 5), c.n, c.by, civil.Must(c.arrives)); got != civil.Must(c.want) {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
	}
	if got := CheckFixed(civil.Must("2027-01-01"), civil.Must("2028-12-31"), 0, false, true); len(got) != 0 {
		t.Errorf("two years to the day: %v", got)
	}
	if got := CheckFixed(civil.Must("2027-01-01"), civil.Must("2029-01-01"), 0, false, false); len(got) != 2 {
		t.Errorf("a day longer, not on paper: %v", got)
	}
}
