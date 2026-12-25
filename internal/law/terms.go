// Package law is German employment law as far as a small company meets it
// every day: how much leave someone has, when working time goes too far, how
// long pay goes on in sickness, which notice counts. Rules only, no data and
// no model: the same question always gets the same answer.
//
// Checked against the law as of December 25, 2026. Longer fixed terms in text
// form are a bill, sick notes from day one not even that, and the reform of
// the working time act was withdrawn (docs/law.md says what to change once
// something passes). What the law sets anew each year is in numbers.go.
package law

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Pattern is how long someone works on each day of the week in minutes,
// Sunday first as time.Weekday counts.
type Pattern [7]int

// Even spreads weekly minutes over the first days of a week from Monday.
func Even(weekly, days int) Pattern {
	var p Pattern
	for i := range days {
		p[(i+1)%7] = weekly / days
	}
	return p
}

func (p Pattern) On(d civil.Date) int { return p[d.Weekday()] }

func (p Pattern) Days() (n int) {
	for _, m := range p {
		if m > 0 {
			n++
		}
	}
	return
}

func (p Pattern) Weekly() (n int) {
	for _, m := range p {
		n += m
	}
	return
}

// Terms are what someone's contract says from a day on. A change of hours or
// of leave is a new entry, never an edit of the old one.
type Terms struct {
	From      civil.Date
	Pattern   Pattern
	LeaveDays float64 // the year's leave in days of this pattern
}

// Job is one employment from its first day to its last.
type Job struct {
	Start civil.Date
	End   civil.Date // zero: no end known
	Birth civil.Date // zero: not known
	Terms []Terms    // by From, the first one from Start
	// Severe is since when somebody has a severe disability and to when, for
	// their leave. Zero from: nobody said so.
	Severe civil.Span
}

// At is what holds on d; ok is false outside the employment.
func (j Job) At(d civil.Date) (t Terms, ok bool) {
	if !(civil.Span{From: j.Start, To: j.End}).Has(d) {
		return t, false
	}
	for _, x := range j.Terms {
		if !x.From.After(d) {
			t, ok = x, true
		}
	}
	return t, ok
}

// Age is how old someone born on birth is on d.
func Age(birth, d civil.Date) int {
	n := d.Year() - birth.Year()
	if d.Month() < birth.Month() || d.Month() == birth.Month() && d.Day() < birth.Day() {
		n--
	}
	return n
}

// MinorOn says whether the youth employment protection act applies on d.
func (j Job) MinorOn(d civil.Date) bool { return !j.Birth.IsZero() && Age(j.Birth, d) < 18 }

// DayOff is why nobody is expected on d: the holiday's name, or empty. off is
// also true on days the pattern leaves free.
func (j Job) DayOff(s civil.State, d civil.Date) (holiday string, off bool) {
	t, ok := j.At(d)
	holiday = civil.Holiday(s, d)
	return holiday, holiday != "" || !ok || t.Pattern.On(d) == 0
}

// Due is how many minutes are expected on d: none on a holiday (its hours are
// paid, section 2 EFZG) or on a day off.
func (j Job) Due(s civil.State, d civil.Date) int {
	t, ok := j.At(d)
	if !ok || civil.Holiday(s, d) != "" {
		return 0
	}
	return t.Pattern.On(d)
}

// WorkDays counts the days in the span someone would have worked, which is
// what a leave costs. Christmas Eve and New Year's Eve are ordinary days in
// law; free names the ones the company gives, whole or half.
func (j Job) WorkDays(s civil.State, span civil.Span, free map[civil.Date]float64) (n float64) {
	for d := range span.Each {
		if j.Due(s, d) > 0 {
			n += 1 - free[d]
		}
	}
	return n
}

func weekdaysPerWeek(t Terms) int { return max(1, t.Pattern.Days()) }
