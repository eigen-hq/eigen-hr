package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// Numbers are what the law sets anew from a year on. They live here and
// nowhere else: a new year is a new line.
type Numbers struct {
	From civil.Date
	// MinWage is the least an hour may pay, in cents (section 1 MiLoG and the
	// fourth and fifth Mindestlohnanpassungsverordnung). The commission says
	// the next ones in the summer of every other year.
	MinWage int64
	// Midijob is the most somebody earns a month who still pays less into the
	// insurances, in cents (section 20 (2) SGB IV).
	Midijob int64
	// Trainee is the least a month of the first year pays in an apprenticeship
	// that begins in this year, in cents (section 17 (2) BBiG, announced in
	// the Bundesgesetzblatt by November 1).
	Trainee int64
	// Child are the days off a year for a sick child that the health insurance
	// pays for: for each child and at most, the same for who raises them alone
	// (section 45 (2) and (2a) SGB V).
	Child, ChildMost, ChildAlone, ChildAloneMost int
}

var numbers = []Numbers{
	{civil.Of(2024, 1, 1), 1241, 200000, 64900, 15, 35, 30, 70},
	{civil.Of(2025, 1, 1), 1282, 200000, 68200, 15, 35, 30, 70},
	{civil.Of(2026, 1, 1), 1390, 200000, 72400, 15, 35, 30, 70},
	{civil.Of(2027, 1, 1), 1460, 200000, 76400, 10, 25, 20, 50},
}

// In is what holds on d. next is the day the numbers change, zero while
// nothing newer is known.
func In(d civil.Date) (n Numbers, next civil.Date) {
	n = numbers[0]
	for _, x := range numbers {
		if x.From.After(d) {
			return n, x.From
		}
		n = x
	}
	return n, next
}

// Minijob is the most a Minijob may pay a month, in cents: ten hours a week at
// the minimum wage, times 130 by three, up to the next euro (section 8 (1a)
// SGB IV).
func (n Numbers) Minijob() int64 { return (n.MinWage*130 + 299) / 300 * 100 }

// LeastTrainee is the least a month pays on d in an apprenticeship that began
// on start: 18, 35 and 40 percent more in the second, third and fourth year,
// to the full euro (section 17 (2) BBiG).
func LeastTrainee(start, d civil.Date) int64 {
	n, _ := In(start)
	percent := int64(100)
	for i, more := range []int64{118, 135, 140} {
		if !start.AddMonths(12 * (i + 1)).After(d) {
			percent = more
		}
	}
	return (n.Trainee*percent/100 + 50) / 100 * 100
}

// Retires is the first day somebody has reached the age for a full pension
// (sections 35 and 235 SGB VI): 65 and a month more for each year born after
// 1946, two from 1959 on, and 67 for everyone born from 1964 on.
func Retires(birth civil.Date) civil.Date {
	months := 24
	switch y := birth.Year(); {
	case y < 1947:
		months = 0
	case y < 1959:
		months = y - 1946
	case y < 1964:
		months = 12 + 2*(y-1958)
	}
	return birth.AddMonths(65*12 + months)
}
