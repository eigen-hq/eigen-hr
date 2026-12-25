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
	Trainee     bool       // an apprenticeship, which has rules of its own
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
//
// An apprenticeship can end any day during its trial period. After it the
// company can give no notice at all, only end it for a grave reason: the
// answer is no day then. The apprentice has four weeks, to give the trade up
// or to learn another one (section 22 BBiG).
func LastDay(j Job, n Notice, by Who, arrives civil.Date) civil.Date {
	if n.Trainee {
		switch {
		case !n.ProbationTo.IsZero() && !arrives.After(n.ProbationTo):
			return arrives
		case by == Company:
			return civil.Date{}
		}
		return arrives.Add(28)
	}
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

// Trial is the usual trial period of a job from its first day to its last:
// six months (section 622 (3) BGB). An apprenticeship has to have one, of one
// to four months (section 20 BBiG). In a fixed term it has to fit the length
// (section 15 (3) TzBfG). No court knows a fixed share (BAG 2 AZR 160/24), so
// this takes a cautious one: a quarter of the months, rounded down.
func Trial(from, to civil.Date, trainee bool) civil.Date {
	if trainee {
		return from.AddMonths(4).Add(-1)
	}
	if to.IsZero() {
		return from.AddMonths(6).Add(-1)
	}
	if m := fullMonths(civil.Span{From: from, To: to}); m >= 4 {
		return from.AddMonths(min(6, m/4)).Add(-1)
	}
	if n := to.Sub(from) / 4; n >= 7 {
		return from.Add(n - 1)
	}
	return civil.Date{}
}

// MoveTrial takes a trial period along when the first day moves: one by the rule follows the rule, an agreed one keeps
// its months, or its days.
func MoveTrial(from, to, until, ends civil.Date, trainee bool) civil.Date {
	if ends.IsZero() {
		return ends
	}
	if ends == Trial(from, until, trainee) {
		return Trial(to, until, trainee)
	}
	moved := to.Add(ends.Sub(from))
	for m := 1; m <= 6; m++ {
		if from.AddMonths(m).Add(-1) == ends {
			moved = to.AddMonths(m).Add(-1)
		}
	}
	return FitTrial(to, moved, trainee)
}

// FitTrial keeps an agreed trial period inside what the law allows.
func FitTrial(from, agreed civil.Date, trainee bool) civil.Date {
	if trainee {
		return civil.Max(from.AddMonths(1).Add(-1), civil.Min(agreed, from.AddMonths(4).Add(-1)))
	}
	return civil.Min(agreed, from.AddMonths(6).Add(-1))
}

// Fixed is what is wrong with a fixed term that has no reason named (section
// 14 (2) TzBfG). Where one of these holds, the term does not, and the job has
// no end.
type Fixed string

const (
	FixedTooLong  Fixed = "too-long"  // over two years in all
	FixedTooOften Fixed = "too-often" // more than three extensions
	FixedBefore   Fixed = "before"    // the person has worked here before
	// FixedChanged: an extension that changes anything else is no extension but
	// a new contract, after a job here (BAG 7 AZR 12/06).
	FixedChanged Fixed = "changed"
)

// CheckFixed holds a fixed term against the law: from the first day of the
// first one to the last day of the latest, and how often it was extended.
func CheckFixed(start, end civil.Date, extensions int, before, changed bool) (out []Fixed) {
	if before {
		out = append(out, FixedBefore)
	}
	if end.After(start.AddMonths(24).Add(-1)) {
		out = append(out, FixedTooLong)
	}
	if extensions > 3 {
		out = append(out, FixedTooOften)
	}
	if changed {
		out = append(out, FixedChanged)
	}
	return out
}

// Keep-until dates for what the company holds about people.

// ApplicationTo is when a declined application goes: the time to claim
// discrimination, three months to go to court with it (section 61b ArbGG) and
// some for the post. The time to claim is two months (section 15 (4) AGG); the
// Bundestag made it four in December 2026, without a rule for the change-over,
// so every no from now on is counted with four.
func ApplicationTo(declined civil.Date) civil.Date { return declined.AddMonths(8) }

// TimeTo is when a day's working time goes: two years (section 16 (2) ArbZG),
// from the end of its year because pay may still rest on it.
func TimeTo(d civil.Date) civil.Date { return civil.YearEnd(d.Year() + 2) }

// FileTo is when the file of someone who left goes: claims lapse three years
// after the end of the year (sections 195 and 199 BGB), and an apprentice's
// contract has to stay as long (section 11 (2) BBiG).
func FileTo(left civil.Date) civil.Date { return civil.YearEnd(left.Year() + 3) }

// PayTo is when what the payroll rests on goes: six years after the year
// (section 41 (1) EStG, section 147 (3) AO).
func PayTo(d civil.Date) civil.Date { return civil.YearEnd(d.Year() + 6) }
