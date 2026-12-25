package law

import (
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestAccident(t *testing.T) {
	d := civil.Must
	span := func(a, b string) civil.Span { return civil.Span{From: d(a), To: d(b)} }
	for _, c := range []struct {
		what   string
		day    string
		away   []civil.Span
		n      int
		fourth string
	}{
		{"nobody away", "2027-01-05", nil, 0, ""},
		{"the day itself does not count", "2027-01-05", []civil.Span{span("2027-01-05", "2027-01-05")}, 0, ""},
		{"three days are not more than three", "2027-01-05", []civil.Span{span("2027-01-05", "2027-01-08")}, 3, ""},
		{"four are", "2027-01-05", []civil.Span{span("2027-01-05", "2027-01-09")}, 4, "2027-01-09"},
		{"a weekend counts", "2027-01-08", []civil.Span{span("2027-01-09", "2027-01-12")}, 4, "2027-01-12"},
		{"ill only some days later", "2027-01-05", []civil.Span{span("2027-01-11", "2027-01-14")}, 4, "2027-01-14"},
		{"two times away add up", "2027-01-05", []civil.Span{span("2027-01-11", "2027-01-13"), span("2027-01-06", "2027-01-07")}, 5, "2027-01-12"},
		{"no day counts twice", "2027-01-05", []civil.Span{span("2027-01-06", "2027-01-08"), span("2027-01-07", "2027-01-08")}, 3, ""},
	} {
		at := UnableLong(d(c.day), c.away)
		if n := UnableDays(d(c.day), c.away); n != c.n || c.fourth == "" && !at.IsZero() || c.fourth != "" && at != d(c.fourth) {
			t.Errorf("%s: %d days, the fourth on %s", c.what, n, at)
		}
	}
	for _, c := range []struct{ known, long, want string }{
		{"2027-01-05", "2027-01-05", "2027-01-08"}, // both on the day it happened
		{"2027-01-05", "2027-01-09", "2027-01-12"}, // it turned out to take longer
		{"2027-01-20", "2027-01-09", "2027-01-23"}, // told late: a Saturday stays one
	} {
		if by := ReportBy(d(c.known), d(c.long)); by != d(c.want) {
			t.Errorf("known %s, long %s: by %s, not %s", c.known, c.long, by, c.want)
		}
	}
	if to := AidTo(d("2027-01-05")); to != d("2032-01-05") {
		t.Errorf("a record stays until %s", to)
	}
	for _, c := range []struct {
		trades, want []string
		sure         bool
	}{
		{[]string{"food"}, []string{"BGN"}, true}, {[]string{"food", "hospitality"}, []string{"BGN"}, true},
		{[]string{"food", "shop"}, []string{"BGN", "BGHW"}, false}, {[]string{"craft"}, []string{"BGHM"}, false},
		{[]string{"food", "other"}, []string{"BGN"}, false}, {nil, nil, false},
	} {
		if l, sure := Insurers(c.trades); !slices.Equal(l, c.want) || sure != c.sure {
			t.Errorf("%v: %v, sure %v", c.trades, l, sure)
		}
	}
}
