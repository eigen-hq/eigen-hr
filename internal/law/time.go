package law

import (
	"sort"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Stretch is a piece of work without a break, in minutes from midnight of its
// day. One that goes past midnight ends after 1440.
type Stretch struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Worked is what someone recorded for a day.
type Worked struct {
	Day    civil.Date
	Work   []Stretch
	Breaks int // minutes of break that are not a gap between two stretches
}

// Minutes is the working time: what was worked without the breaks.
func (w Worked) Minutes() int {
	n := -w.Breaks
	for _, s := range w.Work {
		n += s.To - s.From
	}
	return max(0, n)
}

// Rested is every break of the day: the gaps and the ones named apart. A gap
// under a quarter of an hour is no break (section 4 ArbZG).
func (w Worked) Rested() int {
	n := w.Breaks
	for i := 1; i < len(w.Work); i++ {
		if gap := w.Work[i].From - w.Work[i-1].To; gap >= 15 {
			n += gap
		}
	}
	return n
}

func (w Worked) start() int { return w.Work[0].From }
func (w Worked) end() int   { return w.Work[len(w.Work)-1].To }

// Code names what is wrong with a day. The words for it are with the words.
type Code string

const (
	TooLong      Code = "too-long"      // more than ten hours, or eight under 18
	BreakMissing Code = "break-missing" // too little break for the length
	NoBreakLong  Code = "no-break-long" // more than six hours in one go
	RestShort    Code = "rest-short"    // under eleven hours since the last work
	Sunday       Code = "sunday"        // Sunday: a free day within two weeks
	Holiday      Code = "holiday"       // public holiday: a free day within eight weeks
	Night        Code = "night"         // someone under 18 between eight in the evening and six
	WeekLong     Code = "week-long"     // under 18: more than 40 hours in the week
	SixDays      Code = "six-days"      // under 18: more than five days in the week
	AverageLong  Code = "average-long"  // more than eight hours a working day over 24 weeks
	Overlap      Code = "overlap"       // two stretches at the same time: a slip, not law
)

// Finding is one thing the law would mind, with the numbers for its sentence.
type Finding struct {
	Code Code       `json:"code"`
	Day  civil.Date `json:"day"`
	Is   int        `json:"is"`   // minutes there are
	Must int        `json:"must"` // minutes there should be at least, or at most
	// Until is the last day a day off in return can be given.
	Until civil.Date `json:"until,omitzero"`
}

// Tidy orders the stretches of a day.
func (w Worked) Tidy() Worked {
	w.Work = append([]Stretch(nil), w.Work...)
	sort.Slice(w.Work, func(i, k int) bool { return w.Work[i].From < w.Work[k].From })
	return w
}

// NeedBreak is the break a day of n minutes needs.
func NeedBreak(n int, minor bool) int {
	switch {
	case minor && n > 6*60:
		return 60
	case minor && n > 4*60+30:
		return 30
	case minor:
		return 0
	case n > 9*60:
		return 45
	case n > 6*60:
		return 30
	}
	return 0
}

// CheckDay holds a day against the working time act (sections 3, 4, 5, 9 and
// 11 ArbZG), and against the youth employment protection act for someone
// under 18 (sections 8, 11, 13 and 14 JArbSchG). before is the last day with
// work before it, if there is one.
func CheckDay(w Worked, before *Worked, state civil.State, minor bool) (out []Finding) {
	if len(w.Work) == 0 {
		return nil
	}
	w = w.Tidy()
	add := func(c Code, is, must int) { out = append(out, Finding{Code: c, Day: w.Day, Is: is, Must: must}) }
	for i := 1; i < len(w.Work); i++ {
		if w.Work[i].From < w.Work[i-1].To {
			add(Overlap, w.Work[i-1].To-w.Work[i].From, 0)
			return out
		}
	}
	n, most, rest, atOnce := w.Minutes(), 10*60, 11*60, 6*60
	if minor {
		most, rest, atOnce = 8*60+30, 12*60, 4*60+30
	}
	if n > most {
		add(TooLong, n, most)
	}
	if need, is := NeedBreak(n, minor), w.Rested(); is < need {
		add(BreakMissing, is, need)
	} else if w.Breaks == 0 {
		// The gaps say when the breaks were, so the longest stretch counts.
		run, from := 0, w.start()
		for i, s := range w.Work {
			if i > 0 && s.From-w.Work[i-1].To >= 15 {
				from = s.From
			}
			run = max(run, s.To-from)
		}
		if run > atOnce {
			add(NoBreakLong, run, atOnce)
		}
	}
	if before != nil && len(before.Work) > 0 {
		b := before.Tidy()
		if gap := w.Day.Sub(b.Day)*1440 + w.start() - b.end(); gap < rest {
			add(RestShort, max(0, gap), rest)
		}
	}
	if minor && (w.start() < 6*60 || w.end() > 20*60) {
		add(Night, 0, 0)
	}
	if h := civil.Holiday(state, w.Day); h != "" && w.Day.Weekday() != time.Sunday {
		// The eight and the two weeks count the day itself (section 11 (3) ArbZG).
		out = append(out, Finding{Code: Holiday, Day: w.Day, Is: n, Until: w.Day.Add(8*7 - 1)})
	} else if w.Day.Weekday() == time.Sunday {
		out = append(out, Finding{Code: Sunday, Day: w.Day, Is: n, Until: w.Day.Add(14 - 1)})
	}
	return out
}

// CheckWeeks looks at what only shows over time: 48 hours a week on average
// over 24 weeks (section 3 ArbZG), under 18 at most 40 hours on five days a
// week (sections 8 and 15 JArbSchG). perDay holds the
// minutes worked by day; free are the days off with pay (leave, sickness),
// which count as neutral and so leave the average alone.
func CheckWeeks(today civil.Date, perDay map[civil.Date]int, free map[civil.Date]bool, state civil.State, minor bool) (out []Finding) {
	if minor {
		sum, days, mon := 0, 0, today.Monday()
		for i := range 7 {
			if n := perDay[mon.Add(i)]; n > 0 {
				sum, days = sum+n, days+1
			}
		}
		if days > 5 {
			out = append(out, Finding{Code: SixDays, Day: mon, Is: days, Must: 5})
		}
		if sum > 40*60 {
			out = append(out, Finding{Code: WeekLong, Day: mon, Is: sum, Must: 40 * 60})
		}
		return out
	}
	from := today.Monday().Add(-24 * 7)
	worked, days, first := 0, 0, civil.Date{}
	for d := range (civil.Span{From: from, To: today.Monday().Add(-1)}).Each {
		if perDay[d] > 0 && first.IsZero() {
			first = d.Monday()
		}
		worked += perDay[d]
		// Monday to Saturday are working days in the act.
		if !first.IsZero() && d.Weekday() != time.Sunday && civil.Holiday(state, d) == "" && !free[d] {
			days++
		}
	}
	// Four weeks say nothing yet: a busy month may even out.
	if first.IsZero() || today.Sub(first) < 8*7 || days == 0 {
		return nil
	}
	if avg := worked / days; avg > 8*60 {
		out = append(out, Finding{Code: AverageLong, Day: today, Is: avg, Must: 8 * 60})
	}
	return out
}
