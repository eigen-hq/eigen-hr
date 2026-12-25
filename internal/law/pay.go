package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// MinWage is the least an hour may pay on d, in cents. next is the day it
// rises, zero while none is known.
func MinWage(d civil.Date) (cents int64, next civil.Date) {
	n, next := In(d)
	return n.MinWage, next
}

// LeastPay is what somebody has to earn on d at least: for an hour, or for a
// month of so many minutes a week. The minimum wage counts for every hour
// worked, and a year can have 261 working days, so a month is a twelfth of
// those and not of 52 weeks. A Minijob is counted the way its own limit is,
// with 13 weeks a quarter (section 8 (1a) SGB IV); else ten hours a week at
// the minimum wage would be no Minijob any more, and the law means them to be.
func LeastPay(d civil.Date, weekly int, perHour, mini bool) int64 {
	c, _ := MinWage(d)
	switch {
	case perHour:
		return c
	case mini:
		return minijobPay(c, weekly)
	}
	n := c * int64(weekly) * 261
	return (n + 60*5*12 - 1) / (60 * 5 * 12)
}

// minijobPay is what so many minutes a week bring in a month of 13/3 weeks.
func minijobPay(hour int64, weekly int) int64 { return (hour*int64(weekly)*13 + 179) / 180 }

// OverMinijob says what a Minijob brings in a month on d and whether that is
// more than it may. fits are the minutes a week that stay under the limit at
// the same pay for the hour, down to the quarter of an hour.
func OverMinijob(d civil.Date, pay int64, weekly int, perHour bool) (month, most int64, fits int, over bool) {
	n, _ := In(d)
	month, most = pay, n.Minijob()
	if perHour {
		month = minijobPay(pay, weekly)
	}
	if month <= most || month == 0 {
		return month, most, weekly, false
	}
	return month, most, int(int64(weekly)*most/month) / 15 * 15, true
}
