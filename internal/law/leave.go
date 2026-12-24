package law

import (
	"math"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Entitled is the leave someone has for one calendar year.
type Entitled struct {
	Days float64 // what they have, in days of their week
	Law  float64 // how much of it the law gives whatever the contract says
	Full bool    // the whole year's leave, not a part of it
	// Months are the full months of employment a part was counted from.
	Months int
}

// statutory is the law's yearly leave for a week of n days: 24 working days
// in a week of six (section 3 BUrlG); someone under 18 has more (section 19
// JArbSchG), by their age at the start of the year.
func statutory(n, ageAtNewYear int) float64 {
	six := 24.0
	switch {
	case ageAtNewYear < 0: // not known
	case ageAtNewYear < 16:
		six = 30
	case ageAtNewYear < 17:
		six = 27
	case ageAtNewYear < 18:
		six = 25
	}
	return six / 6 * float64(n)
}

// roundUp gives a fraction from half a day on the whole day (section 5 (2)
// BUrlG). Less than half may not be dropped, so it becomes the half day.
func roundUp(v float64) float64 {
	whole := math.Floor(v + 1e-9)
	switch rest := v - whole; {
	case rest < 1e-6:
		return whole
	case rest >= 0.5-1e-9:
		return whole + 1
	default:
		return whole + 0.5
	}
}

// fullMonths counts the full months of employment inside the year, from the
// first day of work on and not by the calendar.
func (j Job) fullMonths(year int) (n int) {
	from := civil.Max(j.Start, civil.YearStart(year))
	to := civil.Min(j.End, civil.YearEnd(year))
	for !from.AddMonths(n + 1).Add(-1).After(to) {
		n++
	}
	return n
}

// Entitled works out the year's leave: whole after six months of employment,
// a twelfth per full month when someone comes in the second half or leaves in
// the first (sections 4 and 5 BUrlG). What the contract gives beyond the law
// is always a share of the time worked, but the sum never falls below what
// the law gives. When the hours change within the year, each stretch counts
// with its own week.
func (j Job) Entitled(year int) Entitled {
	first, last := civil.YearStart(year), civil.YearEnd(year)
	in, ok := (civil.Span{From: j.Start, To: j.End}).Cut(civil.Span{From: first, To: last})
	if !ok {
		return Entitled{}
	}
	age := -1
	if !j.Birth.IsZero() {
		age = Age(j.Birth, first)
	}
	// A year's leave at the weeks of this year, weighted by how long each held.
	var contract, law, days float64
	for i, t := range j.Terms {
		s := civil.Span{From: t.From, To: in.To}
		if i+1 < len(j.Terms) {
			s.To = j.Terms[i+1].From.Add(-1)
		}
		cut, ok := s.Cut(in)
		if !ok {
			continue
		}
		n := float64(cut.Days())
		l := statutory(weekdaysPerWeek(t), age)
		contract += n * max(t.LeaveDays, l)
		law += n * l
		days += n
	}
	if days == 0 {
		return Entitled{}
	}
	contract, law = contract/days, law/days

	m := j.fullMonths(year)
	waited := !j.Start.AddMonths(6).After(last) && (j.End.IsZero() || !j.Start.AddMonths(6).After(j.End.Add(1)))
	leavesEarly := !j.End.IsZero() && j.End.Before(civil.Of(year, 7, 1)) && j.End.Year() == year
	out := Entitled{Months: m}
	lawPart := law * float64(m) / 12
	if waited && !leavesEarly {
		lawPart = law
	}
	whole := in.From == first && in.To == last
	out.Full = whole
	if whole {
		out.Days, out.Law = roundUp(contract), roundUp(law)
		return out
	}
	out.Law = roundUp(lawPart)
	out.Days = max(out.Law, roundUp(contract*float64(m)/12))
	return out
}

// Year is one person's leave account for a calendar year.
type Year struct {
	Year int
	Entitled
	Carried float64 // left over from the year before
	Taken   float64 // days off up to today
	Planned float64 // days off agreed on and still ahead
	Asked   float64 // days off nobody has decided on yet
	// Lapses is when what was carried over is gone, zero if it stays.
	Lapses civil.Date
	Lapsed float64 // carried days that are gone
	Why    Keep
}

// Left is what can still be taken.
func (y Year) Left() float64 { return y.Days + y.Carried - y.Lapsed - y.Taken - y.Planned }

// Keep says why leave of a past year is still there, or when it goes.
type Keep string

const (
	// KeepMarch: the person was told in time, so it lapses on March 31 (or the
	// later day the company gives).
	KeepMarch Keep = "march"
	// KeepNotTold: nobody told the person what they have left and that it
	// lapses, so it does not (BAG 9 AZR 541/15, EuGH C-684/16).
	KeepNotTold Keep = "not-told"
	// KeepSick: the person was sick to the end of the year and beyond, so it
	// stays 15 months (EuGH C-214/10, BAG 9 AZR 353/10).
	KeepSick Keep = "sick"
)

// Carry says until when the leave left over from a year stays.
//   - told: the company told the person in that year, in text form, what they
//     have left and that it lapses.
//   - sickAtEnd: the person was sick at the end of the year.
//   - march: the day in the following year the company lets it lapse; zero is
//     March 31.
func Carry(year int, told, sickAtEnd bool, march civil.Date) (lapses civil.Date, why Keep) {
	switch {
	case !told:
		return civil.Date{}, KeepNotTold
	case sickAtEnd:
		return civil.Of(year+2, 3, 31), KeepSick
	case !march.IsZero():
		return march, KeepMarch
	}
	return civil.Of(year+1, 3, 31), KeepMarch
}

// Settle takes what lapsed out of a year's account. usedBefore are the days
// taken in the year up to the day it lapses: carried leave goes first.
func (y Year) Settle(today civil.Date, usedBefore float64) Year {
	if !y.Lapses.IsZero() && today.After(y.Lapses) {
		y.Lapsed = max(0, y.Carried-usedBefore)
	}
	return y
}

// PayOut is what a day of leave is worth when someone leaves and cannot take
// it any more (sections 7 (4) and 11 BUrlG): the pay of the last 13 weeks by
// the days worked in them, in cents.
func PayOut(monthlyCents int64, daysPerWeek int) int64 {
	if daysPerWeek == 0 {
		return 0
	}
	return (monthlyCents*3 + int64(13*daysPerWeek)/2) / int64(13*daysPerWeek)
}
