package law

import (
	"math"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Entitled is the leave someone has for one calendar year.
type Entitled struct {
	Days float64 // what they have, in days of their week
	Law  float64 // how much of it the law gives whatever the contract says
	Full bool    // the whole year's leave, not a part of it
	// Months are the full months of employment a part was counted from.
	Months int
	// Extra is the part of Days and Law that a severe disability gives.
	Extra float64
}

// LeastLeave is the law's yearly leave for a week of n days, by the age at the
// start of the year; -1 where that is not known. It is what a contract may not
// go below, up to the next half day.
func LeastLeave(n, ageAtNewYear int) float64 { return math.Ceil(statutory(n, ageAtNewYear)*2) / 2 }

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
func (j Job) fullMonths(year int) int {
	return fullMonths(civil.Span{From: civil.Max(j.Start, civil.YearStart(year)), To: civil.Min(j.End, civil.YearEnd(year))})
}

func fullMonths(s civil.Span) (n int) {
	for !s.From.AddMonths(n + 1).Add(-1).After(s.To) {
		n++
	}
	return n
}

// Entitled works out the year's leave: whole after six months of employment,
// a twelfth per full month when someone comes in the second half or leaves in
// the first (sections 4 and 5 BUrlG). Somebody with a severe disability has a
// week more (section 208 SGB IX). What the contract gives beyond the law
// comes on top, in the first and the last year as a share of the time worked:
// that is what our contracts say. When the hours change within the year, each
// stretch counts with its own week.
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
	var contract, law, days, extra float64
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
		extra += n * float64(weekdaysPerWeek(t))
		days += n
	}
	if days == 0 {
		return Entitled{}
	}
	contract, law, extra = contract/days, law/days, extra/days

	m := j.fullMonths(year)
	// Whole only after six months, so not for a job of exactly six (BAG 9 AZR
	// 179/15).
	waited := !j.Start.AddMonths(6).After(civil.Min(last, j.End))
	leavesEarly := !j.End.IsZero() && j.End.Before(civil.Of(year, 7, 1)) && j.End.Year() == year
	share := float64(m) / 12
	out := Entitled{Months: m, Full: in.From == first && in.To == last}
	of := func(v float64) float64 { return v * share }
	if out.Full || waited && !leavesEarly {
		of = func(v float64) float64 { return v }
	}
	out.Law = roundUp(of(law))
	if out.Full {
		out.Days = roundUp(contract)
	} else {
		out.Days = roundUp(of(law) + (contract-law)*share)
	}
	if s, ok := j.Severe.Cut(in); ok && !j.Severe.From.IsZero() {
		if j.Severe.From.After(first) || !j.Severe.To.IsZero() && j.Severe.To.Before(last) {
			// Not all year: a twelfth for each full month of it in the job.
			extra = extra * float64(fullMonths(s)) / 12
		} else {
			extra = of(extra)
		}
		out.Extra = roundUp(extra)
		out.Days, out.Law = out.Days+out.Extra, out.Law+out.Extra
	}
	return out
}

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
	// KeepFamily: maternity protection or parental leave kept the person from
	// taking it, so it stays to the end of the year after the one that ended in
	// (section 24 MuSchG, section 17 (2) BEEG).
	KeepFamily Keep = "family"
)

// Facts are what decides how long the leave left over from a year stays.
type Facts struct {
	Told      bool // the company told the person in that year what they have left and that it lapses
	SickAtEnd bool // sick at the end of the year
	// SickAll: sick every day from the start of the year on until now, or until
	// March 31 of the year after next.
	SickAll bool
	// Family is the last day of the maternity protection or parental leave that
	// began before the leave would have lapsed; zero: none.
	Family civil.Date
	// March is the day in the following year the company lets it lapse; zero is
	// March 31.
	March civil.Date
}

// Carry says until when the leave left over from a year stays; no day: it
// does not lapse.
func Carry(year int, f Facts) (lapses civil.Date, why Keep) {
	late := civil.Of(year+2, 3, 31)
	switch {
	case f.SickAll:
		// Nobody could have taken it, so telling them would have changed nothing
		// (BAG 9 AZR 245/19).
		return late, KeepSick
	case !f.Told:
		return civil.Date{}, KeepNotTold
	case f.SickAtEnd:
		lapses, why = late, KeepSick
	case !f.March.IsZero():
		lapses, why = f.March, KeepMarch
	default:
		lapses, why = civil.Of(year+1, 3, 31), KeepMarch
	}
	if !f.Family.IsZero() {
		if to := civil.YearEnd(f.Family.Year() + 1); to.After(lapses) {
			return to, KeepFamily
		}
	}
	return lapses, why
}

// Rest is what is left over from a year, and until when.
type Rest struct {
	Days   float64
	Lapses civil.Date // zero: it does not
	Why    Keep
}

// Year is one person's leave account for a calendar year.
type Year struct {
	Year int
	Entitled
	// Carried is what came over from the years before, below zero if more was
	// taken than there was.
	Carried float64
	Taken   float64 // days off up to today
	Planned float64 // days off agreed on and still ahead
	Asked   float64 // days off nobody has decided on yet
	Lapsed  float64 // carried days that are gone
	// Lapses is when the next of the carried days go, Going how many if they
	// are not taken, and Why. With nothing left to go it is the day the last
	// ones went. Zero: they stay.
	Lapses civil.Date
	Going  float64
	Why    Keep
	// Rests is what goes over into the next year.
	Rests []Rest
}

// Left is what can still be taken.
func (y Year) Left() float64 { return y.Days + y.Carried - y.Lapsed - y.Taken - y.Planned }

// Settle brings the rests of the years before into a year, lets go what
// lapses in it, and hands on what is left. used says how many days of leave
// fall between two days of the year. What goes first is taken first. own says
// how long what is left of the year itself stays.
func (y Year) Settle(today civil.Date, rests []Rest, used func(civil.Span) float64, own Rest) Year {
	rests = slices.Clone(rests)
	slices.SortStableFunc(rests, func(a, b Rest) int {
		if a.Lapses.IsZero() != b.Lapses.IsZero() {
			return map[bool]int{true: 1, false: -1}[a.Lapses.IsZero()]
		}
		return a.Lapses.Sub(b.Lapses)
	})
	own.Days = y.Days
	from, end := civil.YearStart(y.Year), civil.YearEnd(y.Year)
	take := func(to civil.Date) {
		if to.Before(from) {
			return
		}
		n := used(civil.Span{From: from, To: to})
		for i := range rests {
			part := max(0, min(n, rests[i].Days))
			rests[i].Days, n = rests[i].Days-part, n-part
		}
		own.Days, from = own.Days-n, to.Add(1)
	}
	next := func(r Rest) {
		if r.Days > 0 && y.Going == 0 {
			y.Lapses, y.Going, y.Why = r.Lapses, r.Days, r.Why
		} else if r.Days > 0 && r.Lapses == y.Lapses { // of two years, on one day
			y.Going += r.Days
		}
	}
	for i, r := range rests {
		y.Carried += r.Days
		if r.Days < 0 { // taken in advance: this year has less
			own.Days, rests[i].Days = own.Days+r.Days, 0
		}
	}
	for i := range rests {
		at := rests[i].Lapses
		if at.IsZero() || at.After(end) {
			break
		}
		take(at)
		if !today.After(at) {
			next(rests[i])
		} else if rests[i].Days > 0 {
			y.Lapsed += rests[i].Days
			y.Lapses, y.Why = at, rests[i].Why
		}
		rests[i].Days = 0
	}
	take(end)
	for _, r := range rests {
		next(r)
	}
	y.Rests = slices.DeleteFunc(append(rests, own), func(r Rest) bool { return r.Days == 0 })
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
