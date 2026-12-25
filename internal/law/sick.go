package law

import (
	"slices"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Sick is what follows from one stretch of sickness.
type Sick struct {
	Days int // calendar days so far
	// Doctor is the day a doctor's word is due: the working day after the third
	// calendar day (section 5 EntgFG), or earlier if the company asks for it.
	// Zero while none is needed.
	Doctor civil.Date
	// PaidTo is the last day the company goes on paying: six weeks (section 3
	// (1) EntgFG). Unpaid days before PaidFrom fall in the first four weeks of
	// the job (section 3 (3) EntgFG); the health insurance pays then.
	PaidFrom, PaidTo civil.Date
	// Used is how many days of the six weeks went to the same illness before.
	Used int
	// Before is how many days the person was sick in the twelve months before
	// with no word whether it was the same illness. For the same one the six
	// weeks go on counting, so with any of them PaidTo may be too late. What
	// they have stays between them and the insurer.
	Before int
}

// AskInsurer says whether the six weeks may be used up already, if it is the
// same illness each time.
func (s Sick) AskInsurer() bool { return s.Before > 0 && s.Before+s.Used+s.Days > 42 }

// SickFrom works out what a sickness from its first day means. needDoctorOn
// is the calendar day a doctor's word is asked for, 4 in law. same are the
// earlier times of the same illness, the first one first, and before the
// person's other sicknesses.
func SickFrom(j Job, state civil.State, s civil.Span, needDoctorOn int, before, same []civil.Span) Sick {
	if needDoctorOn < 1 || needDoctorOn > 4 {
		needDoctorOn = 4
	}
	out := Sick{Days: s.Days(), PaidFrom: civil.Max(s.From, j.Start.Add(28))}
	out.Used = used(j, s, same)
	out.PaidTo = out.PaidFrom.Add(41 - out.Used)
	if out.Days >= needDoctorOn {
		out.Doctor = DoctorBy(j, state, s.From, needDoctorOn)
	}
	for _, b := range before {
		if x, ok := b.Cut(civil.Span{From: s.From.AddMonths(-12), To: s.From.Add(-1)}); ok {
			out.Before += x.Days()
		}
	}
	return out
}

// used counts the days of the six weeks that the same illness took before. They
// begin anew once somebody was half a year without it, or fell ill again when a
// year had gone since it first began (section 3 (1) EntgFG).
func used(j Job, s civil.Span, same []civil.Span) (n int) {
	var began, last civil.Date
	for i, x := range append(slices.Clone(same), s) {
		if i == 0 || x.From.After(last.AddMonths(6)) || !x.From.Before(began.AddMonths(12)) {
			began, n = x.From, 0
		}
		if last = x.To; i == len(same) {
			break
		}
		if paid, ok := x.Cut(civil.Span{From: j.Start.Add(28), To: x.To}); ok {
			n = min(42, n+paid.Days())
		}
	}
	return n
}

// DoctorBy is the working day a doctor's word is due for a sickness from
// first on. It counts whether people work here on the day, not whether this
// one would: an ordinary weekday, or a day off for others that is theirs.
func DoctorBy(j Job, state civil.State, first civil.Date, on int) civil.Date {
	d := first.Add(on - 1)
	for j.Due(state, d) == 0 && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || civil.Holiday(state, d) != "") {
		d = d.Add(1)
	}
	return d
}

// Joins says whether a sickness that begins on next goes on from one that
// ended on last: right away, or with nothing but days off between. It is one
// case then, with six weeks once (BAG 5 AZR 505/18).
func Joins(j Job, state civil.State, last, next civil.Date) bool {
	for d := last.Add(1); d.Before(next); d = d.Add(1) {
		if j.Due(state, d) > 0 || d.Sub(last) > 7 {
			return false
		}
	}
	return true
}

// Return says whether the company has to offer the person help with coming
// back (BEM, section 167 (2) SGB IX): more than six weeks sick within twelve
// months, at a stretch or not. since is the day that line was crossed.
func Return(today civil.Date, sick []civil.Span) (days int, since civil.Date) {
	year := civil.Span{From: today.AddMonths(-12).Add(1), To: today}
	seen := map[civil.Date]bool{}
	for _, s := range sick {
		c, ok := s.Cut(year)
		if !ok {
			continue
		}
		for d := range c.Each {
			seen[d] = true
		}
	}
	for d := range year.Each {
		if seen[d] {
			if days++; days == 43 {
				since = d
			}
		}
	}
	return days, since
}

// GivenBack is what a sickness gives back of a leave: days with a
// doctor's word do not count as leave (section 9 BUrlG).
func GivenBack(leave, sick civil.Span, doctor bool) (civil.Span, bool) {
	if !doctor {
		return civil.Span{}, false
	}
	return leave.Cut(sick)
}
