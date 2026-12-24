package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// Sick is what follows from one stretch of sickness.
type Sick struct {
	Days int // calendar days so far
	// Doctor is the day a doctor's word is due: from the fourth calendar day
	// on (section 5 EFZG), or earlier if the company asks for it. Zero while
	// none is needed.
	Doctor civil.Date
	// PaidTo is the last day the company goes on paying: six weeks (section 3
	// (1) EFZG). Unpaid days before PaidFrom fall in the first four weeks of
	// the job (section 3 (3) EFZG); the health insurance pays then.
	PaidFrom, PaidTo civil.Date
}

// SickFrom works out what a sickness from its first day means. needDoctorOn
// is the calendar day a doctor's word is asked for, 4 in law.
func SickFrom(j Job, s civil.Span, needDoctorOn int) Sick {
	if needDoctorOn < 1 || needDoctorOn > 4 {
		needDoctorOn = 4
	}
	out := Sick{Days: s.Days(), PaidFrom: civil.Max(s.From, j.Start.Add(28))}
	out.PaidTo = out.PaidFrom.Add(41)
	if out.Days >= needDoctorOn {
		out.Doctor = s.From.Add(needDoctorOn - 1)
	}
	return out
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
