package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// What the law gives around a birth, for time with a child, for a sick child
// and for a relative who needs care, and when someone may work other hours.
//
// A notice "seven weeks before" has the seven weeks between the day it comes
// and the day it is about: neither of the two counts (sections 187 and 188
// BGB). So for parental leave right after the protection there is a week from
// the birth on to ask for it.

// Protection is when a mother does not work: from six weeks before the birth
// to eight weeks after it. Longer are twelve, for twins, a child that came
// early or has a disability. Days lost before the birth come on after it
// (section 3 (1) and (2) MuSchG).
func Protection(due, born civil.Date, longer bool) civil.Span {
	after := 56
	if longer {
		after = 84
	}
	first := due.Add(-42)
	if born.IsZero() {
		return civil.Span{From: first, To: due.Add(after)}
	}
	return civil.Span{From: civil.Min(first, born), To: born.Add(after + lostDays(due, born))}
}

func lostDays(due, on civil.Date) int { return min(42, max(0, due.Sub(on))) }

// PregnantWeek is the week of a pregnancy on a day: the birth is expected
// after forty of them.
func PregnantWeek(due, on civil.Date) int { return (280-due.Sub(on))/7 + 1 }

// AfterLoss is what a woman may take when a pregnancy ends too soon: rest to a
// day, and no notice until another. Both are zero before the thirteenth week
// (sections 3 (2), 3 (5) and 17 (1) MuSchG; from the 24th week on it is a birth
// in the eyes of the law).
func AfterLoss(due, on civil.Date) (rest, safe civil.Date) {
	switch week := PregnantWeek(due, on); {
	case week < 13:
		return
	case week < 17:
		rest = on.Add(14)
	case week < 20:
		rest = on.Add(42)
	case week < 24:
		rest = on.Add(56)
	default:
		rest = on.Add(56 + lostDays(due, on))
	}
	return rest, civil.Max(rest, on.AddMonths(4))
}

// SafeAfterBirth is the last day the company may not give a mother notice
// (section 17 (1) MuSchG).
func SafeAfterBirth(born civil.Date, p civil.Span) civil.Date {
	return civil.Max(p.To, born.AddMonths(4))
}

// Parental leave (sections 15, 16 and 18 BEEG).

// parentalWeeks is how long before it starts it has to be asked for.
func parentalWeeks(born, from civil.Date) int {
	if from.Before(born.AddMonths(36)) {
		return 7
	}
	return 13
}

// ParentalBy is the last day to ask for parental leave from a day on.
func ParentalBy(born, from civil.Date) civil.Date { return from.Add(-7*parentalWeeks(born, from) - 1) }

// ParentalFrom is the first day it holds when somebody asks today: the day
// they want, or a later one.
func ParentalFrom(asked, born, from civil.Date) civil.Date {
	return civil.Max(from, asked.Add(1+7*parentalWeeks(born, from)))
}

// ParentalBest are the days to ask for parental leave from a day on: the asking
// protects from a notice from eight weeks before it on, fourteen after the third
// birthday (section 18 (1) BEEG), and a week later it is too late for all of it.
func ParentalBest(born, from civil.Date) civil.Span {
	by := ParentalBy(born, from)
	return civil.Span{From: by.Add(-6), To: by}
}

// ParentalSafeFrom is the first day without a notice before parental leave.
func ParentalSafeFrom(asked, born, from civil.Date) civil.Date {
	return civil.Max(asked, ParentalBest(born, from).From)
}

// What may be wrong with a wish for parental leave.
const (
	ParentalOver     = "over"      // more than three years in all
	ParentalLateHalf = "late-half" // more than two of them after the third birthday
	ParentalEight    = "eight"     // after the eighth birthday
	ParentalFourth   = "fourth"    // more than three sections need a yes
)

// CheckParental holds all sections of one parent against the law. The days of
// protection after the birth count for the mother.
func CheckParental(born civil.Date, protected int, l []civil.Span) (out []string) {
	third, eighth := born.AddMonths(36), born.AddMonths(96)
	all, late, eight := protected, 0, false
	for _, s := range l {
		all += s.Days()
		if cut, ok := s.Cut(civil.Span{From: third, To: civil.Max(third, s.To)}); ok {
			late += cut.Days()
		}
		eight = eight || !s.To.Before(eighth)
	}
	// Three years have 1096 days at most and two have 731: a leap day never
	// makes a wish too long.
	if all > 1096 {
		out = append(out, ParentalOver)
	}
	if late > 731 {
		out = append(out, ParentalLateHalf)
	}
	if eight {
		out = append(out, ParentalEight)
	}
	if len(l) > 3 {
		out = append(out, ParentalFourth)
	}
	return out
}

// Hours is a wish to work other hours, and what decides which right it is.
type Hours struct {
	Asked civil.Date
	Since civil.Date
	Until civil.Date // zero: for good
	Start civil.Date // of the job
	Was   int        // minutes a week
	Want  int
	Heads int // people who work here, without apprentices
	// Child is the birthday of the child whose parental leave they are on
	// then, zero: none.
	Child civil.Date
	// Before is when a wish like this was last decided on, zero: never.
	Before civil.Date
}

// The rights to other hours, by where they stand.
const (
	HoursGood     = "tzbfg-8"   // fewer hours for good
	HoursTime     = "tzbfg-9a"  // fewer for one to five years
	HoursParental = "beeg-15"   // part-time during parental leave
	HoursTalk     = "beeg-15-5" // the same in a small company: both have to agree
	HoursWish     = "tzbfg-7"   // a wish the company answers with a reason
	HoursNew      = "new"       // the same in the first six months: only good manners
)

// HoursRight is what somebody may ask for.
type HoursRight struct {
	Rule string
	// From is the day it holds from; a wish without a right has the day they
	// named.
	From civil.Date
	// AnswerBy is the last day for an answer.
	AnswerBy civil.Date
	// Silence: without an answer by then it counts as a yes.
	Silence bool
}

// Right finds the right behind a wish for other hours (sections 7 to 9a
// TzBfG, section 15 (5) to (7) BEEG).
func (h Hours) Right() HoursRight {
	settled := !h.Asked.Before(h.Start.AddMonths(6))
	if !h.Child.IsZero() {
		if h.Heads > 15 && settled && h.Want >= 15*60 && h.Want <= 32*60 && !h.Until.Before(h.Since.AddMonths(2).Add(-1)) {
			weeks := 4
			if parentalWeeks(h.Child, h.Since) > 7 {
				weeks = 8
			}
			return HoursRight{HoursParental, ParentalFrom(h.Asked, h.Child, h.Since), h.Asked.Add(7 * weeks), true}
		}
		return HoursRight{HoursTalk, h.Since, h.Asked.Add(28), false}
	}
	fresh := h.Before.IsZero() || !h.Asked.Before(h.Before.AddMonths(24))
	rule := ""
	if settled && fresh && h.Want < h.Was {
		switch {
		case h.Until.IsZero() && h.Heads > 15:
			rule = HoursGood
		case !h.Until.IsZero() && h.Heads > 45 && !h.Until.Before(h.Since.AddMonths(12).Add(-1)) && !h.Until.After(h.Since.AddMonths(60).Add(-1)):
			rule = HoursTime
		}
	}
	if rule != "" {
		from := civil.Max(h.Since, h.Asked.Add(1).AddMonths(3))
		return HoursRight{rule, from, from.AddMonths(-1).Add(-1), true}
	}
	if rule = HoursWish; !settled {
		rule = HoursNew
	}
	return HoursRight{rule, h.Since, h.Asked.AddMonths(1), false}
}

// BridgeMost is how many people may work fewer hours for a time before the
// company may say no to one more: one for every fifteen begun. Zero: no limit
// (section 9a (2) TzBfG).
func BridgeMost(heads int) int {
	if heads > 200 {
		return 0
	}
	return (heads + 14) / 15
}

// ChildSickDays is how many days a year the health insurer pays a parent at
// home with a sick child: for one child, and for all together.
func ChildSickDays(year int) (one, all int) {
	n, _ := In(civil.YearStart(year))
	return n.Child, n.ChildMost
}

// Care for a close relative (sections 2 to 5 PflegeZG).
const (
	CareDays   = 10 // working days at once, when it comes suddenly
	CareWarn   = 10 // working days before a longer time
	CareMonths = 6
	CareHeads  = 15 // a longer time is a right with more people than this
)

// CareSafeFrom is the first day without a notice before care leave.
func CareSafeFrom(asked, from civil.Date) civil.Date { return civil.Max(asked, from.Add(-84)) }
