package law

import (
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Every state with the numbers of its law, for someone with five days a week,
// two years in the job, in a company of fourteen, who asks early.
func TestStudyByState(t *testing.T) {
	for _, c := range []struct {
		state   string
		days    float64
		by      string // the last day to ask for a course on 7 June 2027
		answer  string // asked on 1 March 2027
		silence bool
	}{
		{"BW", 5, "2027-04-04", "2027-03-29", true},
		{"BE", 5, "2027-04-25", "2027-03-15", true},
		{"BB", 10, "2027-04-25", "2027-03-15", true},
		{"HB", 10, "2027-05-09", "2027-03-08", false},
		{"HH", 10, "2027-04-25", "", false},
		{"HE", 5, "2027-04-25", "2027-03-22", true},
		{"MV", 10, "2027-04-11", "2027-05-09", false},
		{"NW", 5, "2027-04-25", "2027-03-22", true},
		{"RP", 10, "2027-04-25", "2027-05-16", false},
		{"SN", 3, "2027-03-14", "2027-03-29", true},
		{"SH", 5, "2027-04-25", "", false},
		{"TH", 5, "2027-04-11", "2027-03-29", true},
	} {
		s, ok := StudyIn(civil.State(c.state), d("2027-06-07"))
		if !ok {
			t.Fatal(c.state, "has no law")
		}
		r := s.Right(Course{Asked: d("2027-03-01"), First: d("2027-06-07"), Start: d("2025-01-01"), Days: 3, Week: 5, Staff: staff(14, 40), Proof: true})
		if r.Days != c.days || r.By.String() != c.by || r.AnswerBy.String() != c.answer || r.Silence != c.silence || len(r.Lacks) > 0 {
			t.Errorf("%s: %+v", c.state, r)
		}
	}
	// Being written anew, or not read at the source: known, but never counted.
	for _, state := range []civil.State{"NI", "SL", "ST"} {
		s, _ := StudyIn(state, d("2027-06-07"))
		if r := s.Right(Course{Asked: d("2027-03-01"), First: d("2027-06-07"), Start: d("2025-01-01"), Days: 3, Week: 5, Staff: staff(14, 40), Proof: true}); r.Silence || !slices.Contains(r.Lacks, StudyOpen) {
			t.Errorf("%s: %+v", state, r)
		}
	}
	if _, ok := StudyIn("BY/assumption", d("2027-06-07")); ok {
		t.Error("Bavaria has none")
	}
	if _, ok := StudyIn("SN", d("2026-12-31")); ok {
		t.Error("Saxony begins with 2027")
	}
}

func staff(n, hours int) []Head {
	return slices.Repeat([]Head{{Weekly: hours * 60}}, n)
}

func TestStudyLacks(t *testing.T) {
	good := Course{Asked: d("2027-03-01"), First: d("2027-06-07"), Start: d("2025-01-01"), Days: 5, Week: 5, Staff: staff(14, 40), Proof: true}
	for name, c := range map[string]struct {
		state civil.State
		with  func(*Course)
		want  []string
	}{
		"nothing":                       {"BE", func(c *Course) {}, nil},
		"six months to the day":         {"BE", func(c *Course) { c.Start = d("2026-12-07") }, nil},
		"a day too new":                 {"BE", func(c *Course) { c.Start = d("2026-12-08") }, []string{StudyNew}},
		"twelve months in BW":           {"BW", func(c *Course) { c.Start = d("2026-06-08") }, []string{StudyNew}},
		"the last day to ask":           {"BE", func(c *Course) { c.Asked = d("2027-04-25") }, nil},
		"a day too late":                {"BE", func(c *Course) { c.Asked = d("2027-04-26") }, []string{StudyLate}},
		"no proof":                      {"BE", func(c *Course) { c.Proof = false }, []string{StudyProof}},
		"three days a week":             {"BE", func(c *Course) { c.Week, c.Days = 3, 3 }, nil},
		"nine people in NW":             {"NW", func(c *Course) { c.Staff = staff(9, 40) }, []string{StudySmall}},
		"nineteen halves in BW":         {"BW", func(c *Course) { c.Staff = staff(19, 20) }, []string{StudySmall}},
		"twenty halves in BW":           {"BW", func(c *Course) { c.Staff = staff(20, 20) }, nil},
		"five people in RP":             {"RP", func(c *Course) { c.Staff = staff(5, 40) }, []string{StudySmall}},
		"next year's too, in Berlin":    {"BE", func(c *Course) { c.Days = 10 }, nil},
		"not in Hesse":                  {"HE", func(c *Course) { c.Days = 6 }, []string{StudyFew}},
		"had them":                      {"HE", func(c *Course) { c.Had = 1 }, []string{StudyFew}},
		"a tenth of 70 days in Berlin":  {"BE", func(c *Course) { c.Others.Days = 7 }, []string{StudyFull}},
		"not yet a tenth":               {"BE", func(c *Course) { c.Others.Days = 6 }, nil},
		"over twenty people no tenth":   {"BE", func(c *Course) { c.Staff, c.Others.Days = staff(21, 40), 60 }, nil},
		"a tenth of the people in NW":   {"NW", func(c *Course) { c.Others.People = 2 }, []string{StudyFull}},
		"one of fourteen is less":       {"NW", func(c *Course) { c.Others.People = 1 }, nil},
		"small ones in TH give five":    {"TH", func(c *Course) { c.Others.Days = 5 }, []string{StudyFull}},
		"one and a half each in BB":     {"BB", func(c *Course) { c.Others.Days = 21 }, []string{StudyFull}},
		"an apprentice in Berlin":       {"BE", func(c *Course) { c.Trainee = true }, nil},
		"an apprentice in Hesse":        {"HE", func(c *Course) { c.Trainee = true }, []string{StudyInside}},
		"an apprentice in TH has three": {"TH", func(c *Course) { c.Trainee, c.Days = true, 4 }, []string{StudyFew}},
	} {
		x := good
		c.with(&x)
		s, _ := StudyIn(c.state, x.First)
		if r := s.Right(x); !slices.Equal(r.Lacks, c.want) || r.Silence != (s.Silence && c.want == nil) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// Parts of a day count as a whole one; six days a week give more, but not in
	// Saxony.
	be, _ := StudyIn("BE", good.First)
	sn, _ := StudyIn("SN", good.First)
	for week, want := range map[int][2]float64{4: {4, 3}, 6: {6, 3}, 1: {1, 1}} {
		if r, s := be.Right(Course{Week: week}), sn.Right(Course{Week: week}); r.Days != want[0] || s.Days != want[1] {
			t.Errorf("%d days a week: %v and %v", week, r.Days, s.Days)
		}
	}
	// The two years of Mecklenburg begin with an odd one.
	mv, _ := StudyIn("MV", good.First)
	if a, b := mv.Span(d("2027-06-07")), mv.Span(d("2028-06-07")); a != b || a.From != d("2027-01-01") || a.To != d("2028-12-31") {
		t.Error(a, b)
	}
}
