package law

import (
	"fmt"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestSick(t *testing.T) {
	j := job("2026-01-01", "", 30, 5)
	s := SickFrom(j, "BE", civil.Span{From: civil.Must("2026-11-02"), To: civil.Must("2026-11-04")}, 4, nil, nil)
	if !s.Doctor.IsZero() || s.PaidTo != civil.Must("2026-12-13") {
		t.Errorf("three days: doctor %v, paid to %v", s.Doctor, s.PaidTo)
	}
	// The fourth day, or the next one work goes on (section 5 (1) EntgFG).
	for first, want := range map[string]string{"2026-11-02": "2026-11-05", "2026-11-05": "2026-11-09", "2026-12-22": "2026-12-28"} {
		from := civil.Must(first)
		if s = SickFrom(j, "BE", civil.Span{From: from, To: from.Add(6)}, 4, nil, nil); s.Doctor != civil.Must(want) || s.Before != 0 {
			t.Errorf("sick from %s: doctor due %v, want %s", first, s.Doctor, want)
		}
	}
	// Who works on Saturdays hands it in on Saturday.
	baker := j
	baker.Terms = []Terms{{From: j.Start, Pattern: Pattern{0, 0, 480, 480, 480, 480, 480}}}
	if d := DoctorBy(baker, "BE", civil.Must("2026-11-04"), 4); d != civil.Must("2026-11-07") {
		t.Errorf("works on Saturdays: %v", d)
	}
	// An illness before within twelve months: the six weeks may be over sooner.
	for last, want := range map[string]struct {
		before int
		ask    bool
	}{"2026-03-10": {38, true}, "2026-03-09": {37, false}, "2025-11-01": {0, false}} {
		b := civil.Span{From: civil.Must("2026-02-01"), To: civil.Must(last)}
		if last < "2026" {
			b.From = civil.Must("2025-10-20")
		}
		if s = SickFrom(j, "BE", civil.Span{From: civil.Must("2026-11-02"), To: civil.Must("2026-11-06")}, 4, []civil.Span{b}, nil); s.Before != want.before || s.AskInsurer() != want.ask {
			t.Errorf("sick before to %s: %d days, ask %v", last, s.Before, s.AskInsurer())
		}
	}
	for _, c := range []struct {
		last, next string
		want       bool
	}{{"2026-11-06", "2026-11-09", true}, {"2026-11-05", "2026-11-09", false}, {"2026-12-24", "2026-12-28", true}} {
		if Joins(j, "BE", civil.Must(c.last), civil.Must(c.next)) != c.want {
			t.Errorf("sick to %s and from %s: one case should be %v", c.last, c.next, c.want)
		}
	}
	s = SickFrom(j, "BE", civil.Span{From: civil.Must("2026-01-12"), To: civil.Must("2026-02-10")}, 1, nil, nil)
	if s.PaidFrom != civil.Must("2026-01-29") || s.Doctor != civil.Must("2026-01-12") {
		t.Errorf("in the first four weeks: paid from %v", s.PaidFrom)
	}
	// The same illness goes on with its six weeks, until half a year without it
	// has passed or a year since it first began (section 3 (1) EntgFG).
	at := func(from, to string) civil.Span { return civil.Span{From: civil.Must(from), To: civil.Must(to)} }
	for i, c := range []struct {
		same []civil.Span
		used int
		to   string
	}{
		{[]civil.Span{at("2026-09-01", "2026-09-10")}, 10, "2026-12-03"},
		{[]civil.Span{at("2026-02-01", "2026-05-01")}, 0, "2026-12-13"},                                  // half a year without it
		{[]civil.Span{at("2026-02-01", "2026-05-02")}, 42, "2026-11-01"},                                 // a day too few: nothing is left
		{[]civil.Span{at("2025-11-02", "2025-11-20"), at("2026-05-01", "2026-05-20")}, 0, "2026-12-13"},  // a year since it began
		{[]civil.Span{at("2025-11-03", "2025-11-12"), at("2026-05-01", "2026-05-20")}, 30, "2026-11-13"}, // not quite a year
		{[]civil.Span{at("2025-02-01", "2025-03-14"), at("2026-10-01", "2026-10-05")}, 5, "2026-12-08"},  // the first one is long over
	} {
		old := j
		old.Start = civil.Must("2020-01-01")
		if s = SickFrom(old, "BE", at("2026-11-02", "2026-11-06"), 4, nil, c.same); s.Used != c.used || s.PaidTo != civil.Must(c.to) {
			t.Errorf("same illness %d: %d days used, paid to %v, want %d and %s", i, s.Used, s.PaidTo, c.used, c.to)
		}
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
		{"an apprentice on trial", "2026-09-01", Notice{ProbationTo: civil.Must("2026-12-31"), Trainee: true}, Company, "2026-12-24", "2026-12-24"},
		{"an apprentice who gives up", "2025-09-01", Notice{ProbationTo: civil.Must("2025-12-31"), Trainee: true}, Person, "2026-12-24", "2027-01-21"},
		{"the company gives an apprentice notice: it cannot", "2025-09-01", Notice{ProbationTo: civil.Must("2025-12-31"), Trainee: true}, Company, "2026-12-24", ""},
		{"arrives on the last of January", "2024-01-01", Notice{}, Company, "2027-01-31", "2027-02-28"},
	} {
		if got := LastDay(job(c.start, "", 30, 5), c.n, c.by, civil.Must(c.arrives)); got != civil.Must(c.want) {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
	}
}

func TestFixed(t *testing.T) {
	from := civil.Must("2027-01-01")
	for _, c := range []struct {
		name            string
		to              string
		times           int
		before, changed bool
		want            string
	}{
		{"two years to the day", "2028-12-31", 3, false, false, "[]"},
		{"a day longer", "2029-01-01", 0, false, false, "[too-long]"},
		{"a fourth extension", "2028-06-30", 4, false, false, "[too-often]"},
		{"was here before, and more pay with it", "2027-12-31", 1, true, true, "[before changed]"},
	} {
		if got := CheckFixed(from, civil.Must(c.to), c.times, c.before, c.changed); fmt.Sprint(got) != c.want {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		to      string
		trainee bool
		want    string
	}{
		{"", false, "2027-06-30"}, {"2028-12-31", false, "2027-06-30"}, {"2027-12-31", false, "2027-03-31"},
		{"2027-06-30", false, "2027-01-31"}, {"2027-02-28", false, "2027-01-14"}, {"2027-01-15", false, ""}, {"2029-12-31", true, "2027-04-30"},
	} {
		if got := Trial(from, civil.Must(c.to), c.trainee); got != civil.Must(c.want) {
			t.Errorf("trial for a job to %s: %v, want %s", c.to, got, c.want)
		}
	}
	for _, c := range []struct{ until, ends, want string }{
		{"", "2027-06-30", "2027-07-14"},           // six months by the rule
		{"", "2027-03-31", "2027-04-14"},           // three agreed
		{"", "2027-02-10", "2027-02-24"},           // a day of their own
		{"2027-08-31", "2027-02-28", "2027-02-14"}, // a quarter of a fixed term, which got shorter
	} {
		until, _ := civil.Parse(c.until)
		if got := MoveTrial(from, civil.Must("2027-01-15"), until, civil.Must(c.ends), false); got != civil.Must(c.want) {
			t.Errorf("a trial to %s moves to %s, not %s", c.ends, got, c.want)
		}
	}
	if got := FitTrial(from, civil.Must("2027-06-30"), true); got != civil.Must("2027-04-30") {
		t.Errorf("an apprentice's trial: %v", got)
	}
	if got := FitTrial(from, civil.Must("2027-01-10"), true); got != civil.Must("2027-01-31") {
		t.Errorf("an apprentice's shortest trial: %v", got)
	}
}
