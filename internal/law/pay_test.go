package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestLeastPay(t *testing.T) {
	c, next := MinWage(civil.Of(2026, 12, 31))
	if c != 1390 || next != civil.Of(2027, 1, 1) {
		t.Errorf("%d until %s", c, next)
	}
	if c, next = MinWage(civil.Of(2027, 1, 1)); c != 1460 || !next.IsZero() {
		t.Errorf("%d until %s", c, next)
	}
	for _, c := range []struct {
		name       string
		weekly     int
		hour, mini bool
		want       int64
	}{
		{"40 hours on 261 days are 174 a month", 2400, false, false, 254040},
		{"by the hour", 600, true, false, 1460},
		{"ten hours in a Minijob stay one", 600, false, true, 63267},
	} {
		if got := LeastPay(civil.Of(2027, 1, 1), c.weekly, c.hour, c.mini); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestNumbers(t *testing.T) {
	for y, most := range map[int]int64{2025: 55600, 2026: 60300, 2027: 63300} {
		if n, _ := In(civil.Of(y, 6, 1)); n.Minijob() != most {
			t.Errorf("a Minijob in %d: %d, want %d", y, n.Minijob(), most)
		}
	}
	for _, c := range []struct {
		pay, weekly int64
		month, over int64
		fits        int
	}{{1460, 600, 63267, 0, 600}, {1500, 600, 65000, 1, 570}, {1460, 660, 69594, 1, 600}} {
		month, _, fits, over := OverMinijob(civil.Of(2027, 1, 1), c.pay, int(c.weekly), true)
		if month != c.month || over != (c.over == 1) || fits != c.fits {
			t.Errorf("%d cents for %d minutes: %d a month, over %v, %d minutes fit", c.pay, c.weekly, month, over, fits)
		}
	}
	// The table of the ministry for apprenticeships begun in 2026 and 2027.
	for start, want := range map[string][4]int64{"2026-09-01": {72400, 85400, 97700, 101400}, "2027-08-01": {76400, 90200, 103100, 107000}} {
		for i, w := range want {
			from := civil.Must(start)
			if got := LeastTrainee(from, from.AddMonths(12*i)); got != w {
				t.Errorf("begun %s, year %d: %d, want %d", start, i+1, got, w)
			}
		}
	}
	for born, want := range map[string]string{"1960-03-10": "2026-07-10", "1961-03-10": "2027-09-10", "1964-03-10": "2031-03-10"} {
		if got := Retires(civil.Must(born)); got != civil.Must(want) {
			t.Errorf("born %s: %v, want %s", born, got, want)
		}
	}
}
