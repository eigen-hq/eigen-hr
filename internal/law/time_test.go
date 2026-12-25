package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func worked(day string, brk int, at ...int) Worked {
	w := Worked{Day: civil.Must(day), Breaks: brk}
	for i := 0; i < len(at); i += 2 {
		w.Work = append(w.Work, Stretch{at[i], at[i+1]})
	}
	return w
}

func codes(f []Finding) string {
	s := ""
	for _, x := range f {
		s += string(x.Code) + " "
	}
	return s
}

func TestCheckDay(t *testing.T) {
	h := func(x float64) int { return int(x * 60) }
	late := worked("2027-01-12", 30, h(12), h(22))
	for _, c := range []struct {
		name   string
		w      Worked
		before *Worked
		minor  bool
		want   string
	}{
		{"an ordinary day", worked("2027-01-13", 0, h(9), h(12), h(13), h(18)), nil, false, ""},
		{"six hours without a break", worked("2027-01-13", 0, h(9), h(15)), nil, false, ""},
		{"no break at all", worked("2027-01-13", 0, h(9), h(17)), nil, false, "break-missing "},
		{"half an hour is short past nine hours", worked("2027-01-13", 30, h(8), h(17.75)), nil, false, "break-missing "},
		{"the break came too late", worked("2027-01-13", 0, h(8), h(15), h(15.5), h(16)), nil, false, "no-break-long "},
		{"eleven hours", worked("2027-01-13", 60, h(7), h(19)), nil, false, "too-long "},
		{"home at ten, back at eight", worked("2027-01-13", 0, h(8), h(12)), &late, false, "rest-short "},
		{"home at ten, back at nine", worked("2027-01-13", 0, h(9), h(12)), &late, false, ""},
		{"Sunday", worked("2027-01-17", 0, h(9), h(12)), nil, false, "sunday "},
		{"Good Friday", worked("2027-03-26", 0, h(9), h(12)), nil, false, "holiday "},
		{"two at once", worked("2027-01-13", 0, h(9), h(12), h(11), h(14)), nil, false, "overlap "},
		{"seventeen: seven hours, half an hour of break", worked("2027-01-13", 30, h(8), h(15.5)), nil, true, "break-missing "},
		{"seventeen: until nine in the evening", worked("2027-01-13", 0, h(17), h(21)), nil, true, "night "},
		{"night shift", worked("2027-01-13", 45, h(22), h(30)), nil, false, ""},
	} {
		if got := codes(CheckDay(c.w, c.before, "BE", c.minor)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckWeeks(t *testing.T) {
	today := civil.Must("2027-06-30")
	fill := func(min int) map[civil.Date]int {
		m := map[civil.Date]int{}
		for d := range (civil.Span{From: civil.Must("2027-01-04"), To: today}).Each {
			if wd := d.Weekday(); wd >= 1 && wd <= 5 {
				m[d] = min
			}
		}
		return m
	}
	if got := CheckWeeks(today, fill(9*60), nil, "BE", false); len(got) != 0 {
		t.Errorf("45 hours a week is allowed: %v", got)
	}
	if got := codes(CheckWeeks(today, fill(10*60), nil, "BE", false)); got != "average-long " {
		t.Errorf("50 hours a week for half a year: got %q", got)
	}
	if got := codes(CheckWeeks(civil.Must("2027-06-25"), fill(9*60), nil, "BE", true)); got != "week-long " {
		t.Errorf("under 18, 45 hours in a week: got %q", got)
	}
	six := map[civil.Date]int{}
	for i := range 6 {
		six[civil.Must("2027-06-21").Add(i)] = 6 * 60
	}
	if got := codes(CheckWeeks(civil.Must("2027-06-26"), six, nil, "BE", true)); got != "six-days " {
		t.Errorf("under 18, six short days in a week: got %q", got)
	}
}

// The day off in return: within two weeks after a Sunday and eight after a
// public holiday, the day itself counted (section 11 (3) ArbZG).
func TestDayInReturn(t *testing.T) {
	for day, to := range map[string]string{"2027-01-17": "2027-01-30", "2027-03-26": "2027-05-20"} {
		if got := CheckDay(worked(day, 0, 9*60, 12*60), nil, "BE", false); len(got) != 1 || got[0].Until != civil.Must(to) {
			t.Errorf("%s: %+v, want to %s", day, got, to)
		}
	}
}
