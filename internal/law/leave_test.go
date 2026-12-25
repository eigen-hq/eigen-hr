package law

import (
	"fmt"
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
		{"starts March 1: 20 by law and 10 twelfths of the other 10", job("2026-03-01", "", 30, 5), 2026, 28.5, 20, 10},
		{"starts July 1: only a part", job("2026-07-01", "", 30, 5), 2026, 15, 10, 6},
		{"starts June 30: waited long enough", job("2026-06-30", "", 24, 5), 2026, 22, 20, 6},
		{"starts November 15: one full month", job("2026-11-15", "", 30, 5), 2026, 3, 2, 1},
		{"leaves March 31", job("2020-01-01", "2026-03-31", 30, 5), 2026, 8, 5, 3},
		{"leaves August 31: 20 by law and 8 twelfths of the other 10", job("2020-01-01", "2026-08-31", 30, 5), 2026, 27, 20, 8},
		{"six months to the day: only a part", job("2026-02-01", "2026-07-31", 20, 5), 2026, 10, 10, 6},
		{"six months and a day: all of it", job("2026-02-01", "2026-08-01", 20, 5), 2026, 20, 20, 6},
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

// A severe disability gives a week more (section 208 SGB IX).
func TestSevere(t *testing.T) {
	for _, c := range []struct {
		name     string
		job      Job
		from, to string
		extra    float64
	}{
		{"all year", job("2020-01-01", "", 30, 5), "2019-05-01", "", 5},
		{"three days a week", job("2020-01-01", "", 18, 3), "2019-05-01", "", 3},
		{"from September 10: three full months, 1.25 days", job("2020-01-01", "", 30, 5), "2026-09-10", "", 1.5},
		{"to July 31: seven months, 2.92 days", job("2020-01-01", "", 30, 5), "2019-05-01", "2026-07-31", 3},
		{"here from October 1: a part like the leave itself", job("2026-10-01", "", 30, 5), "2019-05-01", "", 1.5},
		{"leaves in August: whole like the leave itself", job("2020-01-01", "2026-08-31", 30, 5), "2019-05-01", "", 5},
		{"over before the year", job("2020-01-01", "", 30, 5), "2019-05-01", "2025-12-31", 0},
	} {
		plain := c.job.Entitled(2026)
		c.job.Severe = civil.Span{From: civil.Must(c.from), To: civil.Must(c.to)}
		if got := c.job.Entitled(2026); got.Extra != c.extra || got.Days != plain.Days+c.extra || got.Law != plain.Law+c.extra {
			t.Errorf("%s: %v more, %v in all, want %v", c.name, got.Extra, got.Days, c.extra)
		}
	}
}

func TestCarry(t *testing.T) {
	for _, c := range []struct {
		name string
		f    Facts
		to   string
		why  Keep
	}{
		{"nobody was told", Facts{}, "", KeepNotTold},
		{"told", Facts{Told: true}, "2027-03-31", KeepMarch},
		{"the company gives more time", Facts{Told: true, March: civil.Must("2027-06-30")}, "2027-06-30", KeepMarch},
		{"sick at the end of the year", Facts{Told: true, SickAtEnd: true}, "2028-03-31", KeepSick},
		{"sick all along and never told", Facts{SickAll: true, SickAtEnd: true}, "2028-03-31", KeepSick},
		{"a baby in summer", Facts{Told: true, Family: civil.Must("2026-08-20")}, "2027-12-31", KeepFamily},
		{"two years of parental leave", Facts{Told: true, Family: civil.Must("2028-08-20")}, "2029-12-31", KeepFamily},
	} {
		if to, why := Carry(2026, c.f); to != civil.Must(c.to) || why != c.why {
			t.Errorf("%s: to %v, %s", c.name, to, why)
		}
	}
}

func TestSettle(t *testing.T) {
	rests := []Rest{{Days: 4, Why: KeepNotTold}, {Days: 5, Lapses: civil.Must("2027-03-31"), Why: KeepMarch}, {Days: 6, Lapses: civil.Must("2028-03-31"), Why: KeepSick}}
	// Three days off in February and four in May.
	used := func(s civil.Span) (n float64) {
		for d, v := range map[string]float64{"2027-02-10": 3, "2027-05-10": 4} {
			if s.Has(civil.Must(d)) {
				n += v
			}
		}
		return n
	}
	y := Year{Year: 2027, Entitled: Entitled{Days: 30}, Taken: 7}
	own := Rest{Lapses: civil.Must("2028-03-31"), Why: KeepMarch}
	for _, c := range []struct {
		name, today         string
		rests               []Rest
		lapsed, left, going float64
		lapses, over        string
	}{
		{"on the last day two may still go", "2027-03-31", rests, 0, 38, 2, "2027-03-31", "[2028-03-31 2][ 4][2028-03-31 30]"},
		{"after it they are gone, and May came out of what goes next", "2027-06-01", rests, 2, 36, 2, "2028-03-31", "[2028-03-31 2][ 4][2028-03-31 30]"},
		{"nothing left but what lapsed", "2027-06-01", rests[1:2], 2, 26, 0, "2027-03-31", "[2028-03-31 26]"},
		{"taken in advance: the year has less, and that is settled with it", "2027-06-01", []Rest{{Days: -2}}, 0, 21, 0, "", "[2028-03-31 21]"},
	} {
		got := y.Settle(civil.Must(c.today), c.rests, used, own)
		over := ""
		for _, r := range got.Rests {
			over += fmt.Sprintf("[%v %v]", r.Lapses, r.Days)
		}
		if got.Lapsed != c.lapsed || got.Left() != c.left || got.Going != c.going || got.Lapses != civil.Must(c.lapses) || over != c.over {
			t.Errorf("%s: lapsed %v, left %v, %v go on %v, over goes %s", c.name, got.Lapsed, got.Left(), got.Going, got.Lapses, over)
		}
	}
}
