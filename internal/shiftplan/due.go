package shiftplan

import "github.com/eigen-hq/eigen-hr/internal/civil"

// Spread lays what the contract asks of a week onto the days of the plan, in
// proportion to the length of the shifts.
//
// The rule, in one place: when a week goes out, what is due for it is fixed
// as the contract has it, without public holidays, days the company is closed
// and time off known by then. How the shifts fall changes nothing about that
// sum, only where it lies: a day with a shift carries its share, a day
// without one asks for nothing. Someone who falls ill or gets leave after the
// plan went out has the share of the shift they miss credited, no more and no
// less, and a day they had no shift on anyway takes nothing off. So nobody
// gains or loses hours by the way the plan falls; what is worked beyond the
// sum is a plus, and a shift given away is a minus until another takes its
// place.
func Spread(due int, minutes []int) []int {
	sum := 0
	for _, n := range minutes {
		sum += n
	}
	out := make([]int, len(minutes))
	if sum == 0 {
		return out
	}
	// Counting along keeps the rounding from adding up.
	seen, given := 0, 0
	for i, n := range minutes {
		seen += n
		out[i] = due*seen/sum - given
		given += out[i]
	}
	return out
}

// NoticeBy is the last day to tell people of a week that begins on this
// Monday: four whole days have to lie between (section 12 (3) TzBfG).
func NoticeBy(mon civil.Date, days int) civil.Date { return mon.Add(-days - 1) }
