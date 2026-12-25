package law

// Limits is what a plan has to keep for one person, in minutes.
type Limits struct {
	Day   int // longest working day, breaks not counted
	Rest  int // least time off between two shifts
	Week  int // longest week; Strict: not even by hand
	Days  int // days with work in a calendar week, 0: no limit of its own
	Begin int // the day may not begin before
	End   int // nor end after
	// FreeSundays: no work on Sundays and public holidays.
	FreeSundays bool
	Minor       bool
	// Expecting: the limits before a birth. Told: who plans knows of it.
	Expecting, Told bool
}

// LimitsOf are the limits of the working time act: ten hours a day and 48 a
// week, the average it asks for (section 3 ArbZG), and eleven hours of rest
// (section 5 (1)). Under 18: eight hours, forty a week, five days, twelve
// hours of rest, between six and twenty o'clock, no Sundays and holidays
// (sections 8, 13 to 18 JArbSchG). Bakeries, restaurants and care may do a
// little more with some of them; a plan that writes itself does not go there.
func LimitsOf(minor bool) Limits {
	if minor {
		return Limits{Day: 8 * 60, Rest: 12 * 60, Week: 40 * 60, Days: 5, Begin: 6 * 60, End: 20 * 60, FreeSundays: true, Minor: true}
	}
	return Limits{Day: 10 * 60, Rest: 11 * 60, Week: 48 * 60, End: 2 * 1440}
}

// BeforeBirth narrows the limits for someone who expects a child: eight and a
// half hours a day, under 18 eight, and ninety in two weeks (section 4 (1)
// MuSchG), between six and twenty o'clock (section 5 (1)), not on Sundays and
// holidays unless she says herself that she wants to (section 6 (1)), and eleven
// hours of rest (section 4 (2)). told says whether who plans knows of it.
func (l Limits) BeforeBirth(told bool) Limits {
	l.Expecting, l.Told = true, told
	l.Day, l.Week = min(l.Day, 8*60+30), min(l.Week, 45*60)
	l.Begin, l.End = max(l.Begin, 6*60), min(l.End, 20*60)
	return l
}

const (
	// DaysInARow a plan gives nobody more of. A Sunday worked needs a day off
	// within two weeks (section 11 (3) ArbZG); this gives it sooner.
	DaysInARow = 6
	// SundaysAYear anybody may work: fifteen stay free (section 11 (1) ArbZG).
	SundaysAYear = 52 - 15
	// StudentWeek is what a student may work next to their studies and still
	// count as one for the social insurance (section 6 (1) no. 3 SGB V, twenty
	// hours as the courts read it).
	StudentWeek = 20 * 60
	// NoticeDays before a shift someone has to be told of it, or they need not
	// come (section 12 (3) TzBfG, for work on call).
	NoticeDays = 4
)

// BreakFor is the shortest break that a stretch from begin to end needs,
// taken out of it (section 4 ArbZG, section 11 JArbSchG).
func BreakFor(length int, minor bool) int {
	for _, b := range []int{0, 30, 45, 60} {
		if NeedBreak(length-b, minor) <= b {
			return b
		}
	}
	return 60
}
