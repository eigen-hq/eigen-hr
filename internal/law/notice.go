package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// Who ends the job.
type Who string

const (
	Company Who = "company"
	Person  Who = "person"
)

// Notice is what the contract says about ending it.
type Notice struct {
	ProbationTo civil.Date // zero: none agreed on
	Months      int        // agreed notice to the end of a month; 0: as the law says
	Same        bool       // the law's longer notice for the company holds for the person too
}

// years is the law's notice of the company in months to the end of a month,
// by how long the job has lasted (section 622 (2) BGB).
var years = []struct{ after, months int }{{20, 7}, {15, 6}, {12, 5}, {10, 4}, {8, 3}, {5, 2}, {2, 1}}

func companyMonths(start, on civil.Date) int {
	for _, y := range years {
		if !start.AddMonths(12 * y.after).After(on) {
			return y.months
		}
	}
	return 0
}

// LastDay is the last day of a job when notice arrives on a day (section 622
// BGB). A notice needs paper and a signature by hand (section 623 BGB).
func LastDay(j Job, n Notice, by Who, arrives civil.Date) civil.Date {
	// Two weeks to any day in an agreed trial period of six months at most.
	if !n.ProbationTo.IsZero() && !arrives.After(n.ProbationTo) && !arrives.After(j.Start.AddMonths(6).Add(-1)) {
		return arrives.Add(14)
	}
	months := n.Months
	if by == Company || n.Same {
		months = max(months, companyMonths(j.Start, arrives))
	}
	if months > 0 {
		return arrives.AddMonths(months).MonthEnd()
	}
	// Four weeks to the 15th or to the end of a month.
	d := arrives.Add(28)
	if d.Day() <= 15 {
		return civil.Of(d.Year(), d.Month(), 15)
	}
	return d.MonthEnd()
}

// Court is the last day to go to court about a notice: three weeks after it
// arrived (section 4 KSchG). The proof of terms has to name it.
func Court(arrives civil.Date) civil.Date { return arrives.Add(21) }

// Fixed is what may be wrong with a fixed term.
type Fixed string

const (
	FixedTooLong  Fixed = "too-long"  // over two years without a reason (section 14 (2) TzBfG)
	FixedTooOften Fixed = "too-often" // more than three extensions
	FixedBefore   Fixed = "before"    // the person has worked here before
	FixedPaper    Fixed = "paper"     // needs both signatures on paper before work begins (section 14 (4) TzBfG)
)

// CheckFixed holds a fixed term without a reason against the law.
func CheckFixed(start, end civil.Date, extensions int, workedHereBefore, signedOnPaper bool) (out []Fixed) {
	if end.After(start.AddMonths(24).Add(-1)) {
		out = append(out, FixedTooLong)
	}
	if extensions > 3 {
		out = append(out, FixedTooOften)
	}
	if workedHereBefore {
		out = append(out, FixedBefore)
	}
	if !signedOnPaper {
		out = append(out, FixedPaper)
	}
	return out
}

// Keep-until dates for what the company holds about people.

// ApplicationTo is when a declined application goes: two months to claim
// discrimination, three to go to court and time for the post (section 15 (4)
// AGG, section 61b ArbGG).
func ApplicationTo(declined civil.Date) civil.Date { return declined.AddMonths(6) }

// TimeTo is when a day's working time goes: two years (section 16 (2) ArbZG),
// from the end of its year because pay may still rest on it.
func TimeTo(d civil.Date) civil.Date { return civil.YearEnd(d.Year() + 2) }

// FileTo is when the file of someone who left goes: claims lapse three years
// after the end of the year (sections 195 and 199 BGB).
func FileTo(left civil.Date) civil.Date { return civil.YearEnd(left.Year() + 3) }

// PayTo is when what the payroll rests on goes: six years after the year
// (section 41 (1) EStG).
func PayTo(left civil.Date) civil.Date { return civil.YearEnd(left.Year() + 6) }
