package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// The minimum wage by the day it starts, in cents an hour (section 1 MiLoG and
// the fourth and fifth Mindestlohnanpassungsverordnung). The commission says
// the next ones in the summer of every other year: add them here.
var minWage = []struct {
	from  civil.Date
	cents int64
}{{civil.Of(2025, 1, 1), 1282}, {civil.Of(2026, 1, 1), 1390}, {civil.Of(2027, 1, 1), 1460}}

// MinWage is the least an hour may pay on d, in cents. next is the day it
// rises, zero while none is known.
func MinWage(d civil.Date) (cents int64, next civil.Date) {
	for _, w := range minWage {
		if w.from.After(d) {
			return cents, w.from
		}
		cents = w.cents
	}
	return cents, civil.Date{}
}

// LeastPay is what somebody has to earn on d at least: for an hour, or for a
// month of so many minutes a week, which is 52 weeks over 12 months.
func LeastPay(d civil.Date, weekly int, perHour bool) int64 {
	c, _ := MinWage(d)
	if perHour {
		return c
	}
	n := c * int64(weekly) * 52
	return (n + 60*12 - 1) / (60 * 12)
}
