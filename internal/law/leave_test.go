package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func job(start, end string, leave float64, days int) Job {
	return Job{Start: civil.Must(start), End: civil.Must(end),
		Terms: []Terms{{From: civil.Must(start), Pattern: Even(days*480, days), LeaveDays: leave}}}
}

func TestEntitled(t *testing.T) {
	for _, c := range []struct {
		name  string
		job   Job
		year  int
		days  float64
		law   float64
		month int
	}{
		{"a whole year", job("2020-01-01", "", 30, 5), 2026, 30, 20, 12},
		{"less than the law in the contract", job("2020-01-01", "", 18, 5), 2026, 20, 20, 12},
		{"three days a week", job("2020-01-01", "", 18, 3), 2026, 18, 12, 12},
		{"starts March 1: the law gives all of its part", job("2026-03-01", "", 30, 5), 2026, 25, 20, 10},
		{"starts July 1: only a part", job("2026-07-01", "", 30, 5), 2026, 15, 10, 6},
		{"starts June 30: waited long enough", job("2026-06-30", "", 24, 5), 2026, 20, 20, 6},
		{"starts November 15: one full month", job("2026-11-15", "", 30, 5), 2026, 3, 2, 1},
		{"leaves March 31", job("2020-01-01", "2026-03-31", 30, 5), 2026, 8, 5, 3},
		{"leaves August 31: the law's leave is whole", job("2020-01-01", "2026-08-31", 24, 5), 2026, 20, 20, 8},
		{"leaves before six months", job("2026-02-01", "2026-05-31", 24, 5), 2026, 8, 7, 4},
		{"May 15 to June 20", job("2026-05-15", "2026-06-20", 24, 5), 2026, 2, 2, 1},
		{"not there yet", job("2027-02-01", "", 30, 5), 2026, 0, 0, 0},
	} {
		got := c.job.Entitled(c.year)
		if got.Days != c.days || got.Law != c.law || got.Months != c.month {
			t.Errorf("%s: got %v days, %v by law, %d months; want %v, %v, %d", c.name, got.Days, got.Law, got.Months, c.days, c.law, c.month)
		}
	}
	// Five days a week until June, three from July.
	j := job("2020-01-01", "", 30, 5)
	j.Terms = append(j.Terms, Terms{From: civil.Must("2026-07-01"), Pattern: Even(3*480, 3), LeaveDays: 18})
	if got := j.Entitled(2026); got.Days != 24 {
		t.Errorf("hours changed in July: got %v days, want 24", got.Days)
	}
	// A 16-year-old apprentice has 27 of six days.
	a := job("2026-01-01", "", 20, 5)
	a.Birth = civil.Must("2009-06-01")
	if got := a.Entitled(2026); got.Days != 23 {
		t.Errorf("under 17: got %v, want 23 (22.5 rounded)", got.Days)
	}
}

func TestWorkDays(t *testing.T) {
	j := job("2020-01-01", "", 30, 5)
	span := civil.Span{From: civil.Must("2026-12-21"), To: civil.Must("2027-01-03")}
	if got := j.WorkDays("BE", span, nil); got != 8 {
		t.Errorf("over Christmas: %v days, want 8 (25 December and 1 January are off)", got)
	}
	free := map[civil.Date]float64{civil.Must("2026-12-24"): 1, civil.Must("2026-12-31"): .5}
	if got := j.WorkDays("BE", span, free); got != 6.5 {
		t.Errorf("with days the company gives: %v, want 6.5", got)
	}
}

func TestCarry(t *testing.T) {
	if d, why := Carry(2026, false, false, civil.Date{}); !d.IsZero() || why != KeepNotTold {
		t.Error("untold leave stays")
	}
	if d, _ := Carry(2026, true, false, civil.Date{}); d != civil.Must("2027-03-31") {
		t.Errorf("told: %v", d)
	}
	if d, _ := Carry(2026, true, true, civil.Date{}); d != civil.Must("2028-03-31") {
		t.Errorf("sick: %v", d)
	}
	y := Year{Entitled: Entitled{Days: 30}, Carried: 5, Taken: 3, Lapses: civil.Must("2027-03-31")}
	if got := y.Settle(civil.Must("2027-04-01"), 3); got.Lapsed != 2 || got.Left() != 30 {
		t.Errorf("lapsed %v, left %v", got.Lapsed, got.Left())
	}
	if got := y.Settle(civil.Must("2027-03-31"), 3); got.Lapsed != 0 || got.Left() != 32 {
		t.Errorf("on the last day: lapsed %v, left %v", got.Lapsed, got.Left())
	}
}
