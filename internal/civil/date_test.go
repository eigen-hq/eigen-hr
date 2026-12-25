package civil

import (
	"testing"
	"time"
)

func TestDate(t *testing.T) {
	d := Must("2026-12-24")
	if d.Weekday() != time.Thursday || d.String() != "2026-12-24" || d.Monday() != Must("2026-12-21") {
		t.Errorf("got %v %v %v", d.Weekday(), d, d.Monday())
	}
	if got := Must("2027-01-31").AddMonths(1); got != Must("2027-02-28") {
		t.Errorf("a month after January 31 is %v", got)
	}
	if got := Must("2026-07-01").AddMonths(6); got != Must("2027-01-01") {
		t.Errorf("six months after July 1 is %v", got)
	}
	if !Must("1970-01-01").Before(Must("1970-01-02")) || Must("1970-01-01").IsZero() || Must("1965-03-02").Weekday() != time.Tuesday {
		t.Error("days before and at 1970")
	}
	if Must("2026-05-24").Monday() != Must("2026-05-18") {
		t.Error("a Sunday belongs to the week before it")
	}
}

func TestHolidays(t *testing.T) {
	for _, c := range []struct {
		state State
		day   string
		want  string
	}{
		{"BE", "2027-03-26", "Karfreitag"},
		{"BE", "2027-03-29", "Ostermontag"},
		{"BE", "2027-03-08", "Frauentag"},
		{"BY", "2027-03-08", ""},
		{"NW", "2027-05-06", "Christi Himmelfahrt"},
		{"NW", "2027-05-27", "Fronleichnam"},
		{"HH", "2027-05-27", ""},
		{"SN", "2027-11-17", "Buß- und Bettag"},
		{"TH", "2027-09-20", "Weltkindertag"},
		{"BW", "2027-01-06", "Heilige Drei Könige"},
		{"NW", "2026-12-24", ""},
		{"BY", "2027-08-15", ""},
		{State("BY").In("80331 München", true), "2027-08-15", "Mariä Himmelfahrt"},
		{State("BY").In("80331 München", true), "2027-08-08", ""},
		{State("BY").In("86150 Augsburg", false), "2027-08-08", "Friedensfest"},
		{State("BY").In("86150 Augsburg", false), "2027-06-01", ""},
		{State("BY").In("80331 München", true), "2027-01-06", "Heilige Drei Könige"},
		{State("NW").In("50667 Köln", true), "2027-08-15", ""},
	} {
		if got := Holiday(c.state, Must(c.day)); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.state, c.day, got, c.want)
		}
	}
	// How many holidays each state has: nine everywhere, more in some.
	want := map[State]int{"BW": 12, "BY": 12, "BE": 10, "BB": 12, "HB": 10, "HH": 10, "HE": 10, "MV": 11, "NI": 10, "NW": 11, "RP": 11, "SL": 12, "SN": 11, "ST": 11, "SH": 10, "TH": 11}
	for s, n := range want {
		got := 0
		for d := range (Span{YearStart(2027), YearEnd(2027)}).Each {
			if Holiday(s, d) != "" {
				got++
			}
		}
		if got != n {
			t.Errorf("%s has %d holidays, want %d", s, got, n)
		}
	}
}
