package hr

import (
	"cmp"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
)

// When to meet an applicant: a rule looks for the times, so nobody has to
// lay two calendars side by side.

const (
	offerAhead = 24 * time.Hour // nothing is proposed sooner
	pickAhead  = 12 * time.Hour // an offered time can be picked until then
	moveAhead  = 2 * time.Hour  // and a picked one moved
	between    = 15             // minutes between two talks
	offers     = 4              // how many times are proposed
	lookAhead  = 10             // among how many working days
)

// free is the stretch of a day somebody can meet an applicant in, in minutes
// from midnight where the company works.
type free struct {
	day      civil.Date
	from, to int
}

type slot struct {
	day  civil.Date
	from int
}

// good are the hours to begin at, the best first: nobody should have to be
// anywhere before eight. A trial day needs its morning.
func good(part string, minutes int) []int {
	switch {
	case part == "evening":
		return []int{17*60 + 30, 18 * 60, 17 * 60, 18*60 + 30, 19 * 60}
	case part == "morning" && minutes >= 180:
		return []int{8 * 60, 8*60 + 30, 9 * 60, 10 * 60}
	case part == "morning":
		return []int{10 * 60, 9 * 60, 11 * 60, 9*60 + 30, 10*60 + 30, 8*60 + 30, 11*60 + 30, 8 * 60}
	case minutes >= 180:
		return []int{13 * 60, 12 * 60, 14 * 60}
	}
	return []int{14 * 60, 15 * 60, 16 * 60, 14*60 + 30, 15*60 + 30, 13*60 + 30, 16*60 + 30, 13 * 60, 17 * 60, 12*60 + 30, 12 * 60}
}

// findTimes picks up to n times out of what is free: each on another day,
// morning and afternoon in turn, at another hour. Only with too few days left
// a day comes twice. more are the next best, to add one with a press. Both
// come in the order of time.
func findTimes(days []free, minutes, n int, part string, hit func(slot) bool) (out, more []slot) {
	halves := []string{"morning", "afternoon"}
	if part != "" {
		halves = []string{part}
	}
	used := map[int]bool{}
	best := func(f free, half string, taken []slot) (slot, bool) {
		for _, again := range []bool{false, true} { // another hour than before, if there is one
			for _, from := range good(half, minutes) {
				s := slot{f.day, from}
				if used[from] == again && from >= f.from && from+minutes <= f.to && !hit(s) &&
					!slices.ContainsFunc(taken, func(x slot) bool {
						return x.day == s.day && x.from < from+minutes+between && from < x.from+minutes+between
					}) {
					return s, true
				}
			}
		}
		return slot{}, false
	}
	has := map[slot]bool{} // a day and which half of it is taken
	for range 2 {
		for _, f := range days {
			for k := range halves {
				k = (len(out) + k) % len(halves)
				if len(out) == n || has[slot{f.day, k}] && len(halves) > 1 {
					continue
				}
				if s, ok := best(f, halves[k], out); ok {
					out, used[s.from], has[slot{f.day, k}] = append(out, s), true, true
					break
				}
			}
		}
	}
	for _, f := range days {
		for _, half := range halves {
			if s, ok := best(f, half, append(slices.Clone(out), more...)); ok && len(more) < 2*n {
				more = append(more, s)
			}
		}
	}
	order := func(a, b slot) int { return cmp.Or(a.day.Sub(b.day), a.from-b.from) }
	slices.SortFunc(out, order)
	slices.SortFunc(more, order)
	return out, more
}

// meetDays are the next working days of who meets an applicant, with the
// hours they are there: their shift where the plan is out, else their usual
// day, and nine to five for who has no terms here. late takes the hours of the
// wish instead: an applicant asked for them, and they lie outside that day.
func (d *Do) meetDays(p Person, minutes int, part string, from civil.Date, late bool) ([]free, error) {
	c, err := d.calendar(p)
	if err != nil {
		return nil, err
	}
	today := d.today()
	plan, err := d.onPlan(p, c.job.MinorOn, today)
	if err != nil {
		return nil, err
	}
	told, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND confirmed <> '' AND day >= ? ORDER BY day DESC`, p.ID, today.Add(-60))
	if err != nil {
		return nil, err
	}
	past := make([]dayplan.Past, len(told))
	for i, x := range told {
		past[i] = dayplan.Past{Day: x.Day, Work: x.Work, Break: x.Break}
	}
	out := []free{}
	first := civil.Max(today.Add(1), from)
	for day := first; len(out) < lookAhead && day.Before(first.Add(60)); day = day.Add(1) {
		if civil.Holiday(c.state, day) != "" || c.free[day] > 0 {
			continue
		}
		f := free{day, 9 * 60, 17 * 60}
		if on, ok := plan[day]; ok {
			if on.shift == nil {
				continue
			}
			f.from, f.to = on.shift.From, on.shift.To
		} else if len(c.terms) > 0 {
			w := dayplan.Propose(day, c.job.Due(c.state, day), c.job.MinorOn(day), past, nil, nil).Work
			if len(w) == 0 {
				continue
			}
			f.from, f.to = w[0].From, w[len(w)-1].To
		} else if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		if f.from, f.to = max(f.from, 8*60), min(f.to, 18*60); late {
			h := map[string][2]int{"morning": {8, 12}, "afternoon": {12, 18}, "evening": {17, 20}}[part]
			f.from, f.to = h[0]*60, h[1]*60
		}
		if f.to-f.from >= minutes {
			out = append(out, f)
		}
	}
	return out, nil
}

// at is a minute of a day where the company works. The clock counts, not the
// hours since midnight: ten o'clock stays ten when the clocks change.
func (d *Do) at(s slot) time.Time {
	in := d.In
	if in == nil {
		in = time.UTC
	}
	return time.Date(s.day.Year(), s.day.Month(), s.day.Day(), s.from/60, s.from%60, 0, 0, in).UTC()
}

// diary is what already stands in the way of a talk: the ones that are set or
// offered, and the days people are away.
type diary struct {
	d     *Do
	talks []Meet
	away  []Absence
}

// diary reads it for everyone who meets applicants, and for who.
func (d *Do) diary(who string) (diary, error) {
	x := diary{d: d}
	var err error
	if x.talks, err = list(d, scanMeet, `SELECT `+meetCols+` FROM meets m WHERE state IN ('open', 'set')`); err != nil {
		return x, err
	}
	x.away, err = list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state IN ('yes', 'asked') AND (last = '' OR last >= ?) AND (person = ? OR person IN (SELECT who FROM meets))`, d.today(), who)
	return x, err
}

func overlap(a, b time.Time, na, nb int) bool {
	return a.Before(b.Add(time.Duration(nb+between)*time.Minute)) && b.Before(a.Add(time.Duration(na+between)*time.Minute))
}

// meets says whether who meets somebody else then.
func (x diary) meets(who, applicant string, at time.Time, minutes int) bool {
	return slices.ContainsFunc(x.talks, func(m Meet) bool {
		return m.State == "set" && m.Who == who && m.Applicant != applicant && overlap(at, m.begins(), minutes, m.Minutes)
	})
}

// offered says whether somebody else may still pick that time.
func (x diary) offered(who, applicant string, at time.Time, minutes int) bool {
	return slices.ContainsFunc(x.talks, func(m Meet) bool {
		return m.State == "open" && m.Who == who && m.Applicant != applicant && slices.ContainsFunc(m.Times, func(t string) bool { return overlap(at, moment(t), minutes, m.Minutes) })
	})
}

// gone says whether who is away then. A wish for leave counts only where a
// time is looked for. Nobody knows when an open sickness ends: it takes the
// next two days.
func (x diary) gone(who string, at time.Time, minutes int, asked bool) bool {
	day, from := x.d.Local(at)
	return slices.ContainsFunc(x.away, func(a Absence) bool {
		if a.Person != who || a.State == "asked" && !asked {
			return false
		}
		s := a.span(x.d.today().Add(2))
		switch {
		case !s.Has(day):
			return false
		case a.Half && a.Part == "morning":
			return from < 13*60
		case a.Half && a.Part == "afternoon":
			return from+minutes > 12*60
		}
		return true
	})
}

// Local is a moment as the company's clock shows it.
func (d *Do) Local(at time.Time) (civil.Date, int) {
	if d.In != nil {
		at = at.In(d.In)
	}
	return civil.On(at), at.Hour()*60 + at.Minute()
}

func (d *Do) zone() string {
	if d.In == nil {
		return "UTC"
	}
	return d.In.String()
}

func moment(s string) time.Time {
	at, _ := time.Parse(time.RFC3339, s)
	return at
}
