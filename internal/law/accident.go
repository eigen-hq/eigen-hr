package law

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// UnableDays are the days somebody could not work because of an accident:
// calendar days, so weekends and holidays count, and the day it happened does
// not (section 193 (1) SGB VII; the accident insurers' notes to the report
// form say "Kalendertage").
func UnableDays(day civil.Date, away []civil.Span) int {
	n, _ := unable(day, away)
	return n
}

// UnableLong is the day on which it became more than three days, the fourth
// one; zero: it did not.
func UnableLong(day civil.Date, away []civil.Span) civil.Date {
	_, at := unable(day, away)
	return at
}

func unable(day civil.Date, away []civil.Span) (n int, fourth civil.Date) {
	away = slices.Clone(away)
	slices.SortFunc(away, func(a, b civil.Span) int { return a.From.Sub(b.From) })
	next := day.Add(1)
	for _, s := range away {
		s.From = civil.Max(s.From, next)
		if s.To.Before(s.From) {
			continue
		}
		k := s.To.Sub(s.From) + 1
		if n <= 3 && n+k > 3 {
			fourth = s.From.Add(3 - n)
		}
		n, next = n+k, s.To.Add(1)
	}
	return n, fourth
}

// ReportBy is the last day to tell the accident insurer: three days after the
// company knew of the accident and that it takes more than three days (section
// 193 (4) SGB VII; the day it learns of it does not count, section 187 (1)
// BGB). Whether a deadline that ends on a weekend moves to the next working day
// (section 26 (3) SGB X) the commentaries do not agree on for this one, so the
// earlier day stands here.
func ReportBy(known, long civil.Date) civil.Date { return civil.Max(known, long).Add(3) }

// AidTo is the last day the record of a first aid has to be there: five years
// (section 24 (6) DGUV Vorschrift 1).
func AidTo(day civil.Date) civil.Date { return day.AddMonths(60) }

// Insurers are the accident insurers a trade may belong to, the likely one
// first. Sure: every company of the trade belongs there. In a company with
// more than one trade the main one decides for all of it (section 131 SGB
// VII), and which that is the app does not know.
func Insurers(trades []string) (l []string, sure bool) {
	by := map[string]struct {
		who  string
		sure bool
	}{
		"food": {"BGN", true}, "hospitality": {"BGN", true}, "beauty": {"BGW", true}, "security": {"VBG", true},
		"cleaning": {"BG BAU", true}, "building": {"BG BAU", false}, "shop": {"BGHW", false}, "care": {"BGW", false},
		"logistics": {"BG Verkehr", false}, "craft": {"BGHM", false}, "events": {"BGN", false}, "office": {"VBG", false},
	}
	sure = len(trades) > 0
	for _, t := range trades {
		x := by[t]
		sure = sure && x.sure
		if x.who != "" && !slices.Contains(l, x.who) {
			l = append(l, x.who)
		}
	}
	return l, sure && len(l) == 1
}
