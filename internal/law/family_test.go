package law

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func d(s string) civil.Date { return civil.Must(s) }

func TestProtection(t *testing.T) {
	for _, c := range []struct {
		due, born   string
		longer      bool
		first, last string
	}{
		{"2027-06-15", "", false, "2027-05-04", "2027-08-10"},
		{"2027-06-15", "2027-06-15", false, "2027-05-04", "2027-08-10"},
		{"2027-06-15", "2027-06-20", false, "2027-05-04", "2027-08-15"}, // late: the eight weeks stay whole
		{"2027-06-15", "2027-06-05", false, "2027-05-04", "2027-08-10"}, // ten days early come on after
		{"2027-06-15", "2027-06-15", true, "2027-05-04", "2027-09-07"},
		{"2027-06-15", "2027-04-20", true, "2027-04-20", "2027-08-24"}, // before the six weeks: all of them come on
	} {
		if s := Protection(d(c.due), d(c.born), c.longer); s.From != d(c.first) || s.To != d(c.last) {
			t.Errorf("%+v: %v to %v", c, s.From, s.To)
		}
	}
	if s := SafeAfterBirth(d("2027-06-15"), Protection(d("2027-06-15"), d("2027-06-15"), false)); s != d("2027-10-15") {
		t.Error(s)
	}
}

func TestAfterLoss(t *testing.T) {
	due := d("2027-10-08") // the first day counted is 2027-01-01
	for _, c := range []struct{ on, rest, safe string }{
		{"2027-03-25", "", ""}, // the last day of week 12
		{"2027-03-26", "2027-04-09", "2027-07-26"},
		{"2027-04-23", "2027-06-04", "2027-08-23"}, // week 17
		{"2027-05-14", "2027-07-09", "2027-09-14"}, // week 20
		{"2027-06-11", "2027-09-17", "2027-10-11"}, // week 24: a birth, and the six weeks before it come on
	} {
		if rest, safe := AfterLoss(due, d(c.on)); rest != d(c.rest) || safe != d(c.safe) {
			t.Errorf("%s in week %d: %v, %v", c.on, PregnantWeek(due, d(c.on)), rest, safe)
		}
	}
}

func TestParental(t *testing.T) {
	born := d("2027-01-04")
	// Right after eight weeks of protection: a week to say so.
	if by := ParentalBy(born, d("2027-03-02")); by != d("2027-01-11") {
		t.Error(by)
	}
	// Eight weeks before at the earliest, fourteen after the third birthday (section 18 (1) BEEG).
	for from, since := range map[string]string{"2027-03-02": "2027-01-05", "2030-01-10": "2029-10-04"} {
		if s := ParentalBest(born, d(from)); s.From != d(since) || s.Days() != 7 || ParentalFrom(s.To, born, d(from)) != d(from) || ParentalSafeFrom(s.From.Add(-30), born, d(from)) != s.From {
			t.Errorf("the best week to ask for %s: %v", from, s)
		}
	}
	for _, c := range []struct{ asked, from, holds string }{
		{"2027-01-11", "2027-03-02", "2027-03-02"},
		{"2027-01-12", "2027-03-02", "2027-03-03"},
		{"2029-12-01", "2030-01-10", "2030-03-03"}, // after the third birthday: thirteen weeks
	} {
		if got := ParentalFrom(d(c.asked), born, d(c.from)); got != d(c.holds) {
			t.Errorf("%+v: %v", c, got)
		}
	}
	span := func(l ...string) (out []civil.Span) {
		for i := 0; i < len(l); i += 2 {
			out = append(out, civil.Span{From: d(l[i]), To: d(l[i+1])})
		}
		return
	}
	for _, c := range []struct {
		protected int
		l         []civil.Span
		want      string
	}{
		{56, span("2027-03-02", "2030-01-03"), ""}, // to the day before the third birthday
		{0, span("2027-01-04", "2028-01-03", "2031-01-04", "2033-01-03"), ""},
		{0, span("2027-01-04", "2027-02-03", "2031-01-04", "2033-01-10"), "late-half"},
		{0, span("2027-01-04", "2030-01-03", "2031-01-04", "2031-02-03"), "over"},
		{0, span("2035-01-01", "2035-01-10"), "eight"},
		{0, span("2027-02-04", "2027-03-03", "2027-06-04", "2027-07-03", "2027-09-04", "2027-10-03", "2028-02-04", "2028-03-03"), "fourth"},
	} {
		if got := strings.Join(CheckParental(born, c.protected, c.l), " "); got != c.want {
			t.Errorf("%v: %q instead of %q", c.l, got, c.want)
		}
	}
}

func TestOtherHours(t *testing.T) {
	base := Hours{Asked: d("2027-01-13"), Since: d("2027-05-01"), Start: d("2022-01-01"), Was: 2400, Want: 1800, Heads: 16}
	with := func(f func(*Hours)) Hours { h := base; f(&h); return h }
	for name, c := range map[string]struct {
		h        Hours
		rule     string
		from, by string
		silence  bool
	}{
		"sixteen people":       {base, HoursGood, "2027-05-01", "2027-03-31", true},
		"too late":             {with(func(h *Hours) { h.Since = d("2027-03-01") }), HoursGood, "2027-04-14", "2027-03-13", true},
		"fifteen people":       {with(func(h *Hours) { h.Heads = 15 }), HoursWish, "2027-05-01", "2027-02-13", false},
		"more hours":           {with(func(h *Hours) { h.Want = 2700 }), HoursWish, "2027-05-01", "2027-02-13", false},
		"in the first months":  {with(func(h *Hours) { h.Start = d("2026-09-01") }), HoursNew, "2027-05-01", "2027-02-13", false},
		"asked last year":      {with(func(h *Hours) { h.Before = d("2026-01-13") }), HoursWish, "2027-05-01", "2027-02-13", false},
		"for two years":        {with(func(h *Hours) { h.Heads, h.Until = 46, d("2029-04-30") }), HoursTime, "2027-05-01", "2027-03-31", true},
		"for half a year":      {with(func(h *Hours) { h.Heads, h.Until = 46, d("2027-10-31") }), HoursWish, "2027-05-01", "2027-02-13", false},
		"during parental":      {with(func(h *Hours) { h.Child, h.Until = d("2026-12-01"), d("2027-11-30") }), HoursParental, "2027-05-01", "2027-02-10", true},
		"parental, a few here": {with(func(h *Hours) { h.Child, h.Until, h.Heads = d("2026-12-01"), d("2027-11-30"), 9 }), HoursTalk, "2027-05-01", "2027-02-10", false},
		"parental, 35 hours":   {with(func(h *Hours) { h.Child, h.Until, h.Want = d("2026-12-01"), d("2027-11-30"), 2100 }), HoursTalk, "2027-05-01", "2027-02-10", false},
	} {
		if r := c.h.Right(); r.Rule != c.rule || r.From != d(c.from) || r.AnswerBy != d(c.by) || r.Silence != c.silence {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for heads, most := range map[int]int{46: 4, 60: 4, 61: 5, 195: 13, 196: 14, 200: 14, 201: 0} {
		if n := BridgeMost(heads); n != most {
			t.Errorf("%d people: %d", heads, n)
		}
	}
}

func TestChildSickDays(t *testing.T) {
	for year, want := range map[int][2]int{2026: {15, 35}, 2027: {10, 25}, 2030: {10, 25}} {
		if one, all := ChildSickDays(year); one != want[0] || all != want[1] {
			t.Errorf("%d: %d, %d", year, one, all)
		}
	}
}
