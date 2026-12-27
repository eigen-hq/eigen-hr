// Package civil has calendar days without a time or a zone, as a contract, a
// day off and a public holiday mean them.
package civil

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar day, counted from 1970-01-01. The zero value is no day.
type Date struct{ n int32 }

const offset = 1 << 20 // keeps 1970-01-01 apart from the zero value

// Of is the day y-m-d; a day past the month's end runs into the next one, as
// time.Date does.
func Of(y int, m time.Month, d int) Date {
	return Date{int32(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()/86400) + offset}
}

// On is the day t falls on in its own zone.
func On(t time.Time) Date { return Of(t.Date()) }

// Parse reads 2026-12-24; empty text is no day.
func Parse(s string) (Date, error) {
	if s == "" {
		return Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a day like 2026-12-24", s)
	}
	return On(t), nil
}

// Must is Parse for days written in code.
func Must(s string) Date {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

func (d Date) IsZero() bool { return d.n == 0 }

// Time is midnight UTC of the day.
func (d Date) Time() time.Time { return time.Unix(int64(d.n-offset)*86400, 0).UTC() }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.Time().Format(time.DateOnly)
}

func (d Date) Year() int             { return d.Time().Year() }
func (d Date) Month() time.Month     { return d.Time().Month() }
func (d Date) Day() int              { return d.Time().Day() }
func (d Date) Weekday() time.Weekday { return time.Weekday(((int(d.n-offset)+4)%7 + 7) % 7) }

func (d Date) Add(days int) Date { return Date{d.n + int32(days)} }

// Sub is how many days d lies after e.
func (d Date) Sub(e Date) int     { return int(d.n - e.n) }
func (d Date) Before(e Date) bool { return d.n < e.n }
func (d Date) After(e Date) bool  { return d.n > e.n }

// AddMonths goes n months on and stays in the month it lands in: January 31
// and one month is the last of February (section 188 (3) BGB).
func (d Date) AddMonths(n int) Date {
	t := d.Time()
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return Of(first.Year(), first.Month(), min(t.Day(), last))
}

// Monday is the first day of d's week.
func (d Date) Monday() Date { return d.Add(-(int(d.Weekday()) + 6) % 7) }

func (d Date) MonthStart() Date { return Of(d.Year(), d.Month(), 1) }
func (d Date) MonthEnd() Date   { return Of(d.Year(), d.Month()+1, 0) }

func YearStart(y int) Date { return Of(y, 1, 1) }
func YearEnd(y int) Date   { return Of(y, 12, 31) }

func Min(a, b Date) Date {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

func Max(a, b Date) Date {
	if b.After(a) {
		return b
	}
	return a
}

func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := Parse(s)
	*d = v
	return err
}

// Value and Scan keep a day as text, so a person reading the database sees it.
func (d Date) Value() (driver.Value, error) { return d.String(), nil }

func (d *Date) Scan(v any) error {
	switch v := v.(type) {
	case nil:
		*d = Date{}
		return nil
	case string:
		p, err := Parse(v)
		*d = p
		return err
	case time.Time:
		*d = On(v)
		return nil
	}
	return fmt.Errorf("a day cannot be read from %T", v)
}

// Month is a month the way it is named: 2026-12. A day in it names it too, so that nobody who says
// 2026-12-01 gets another month than they asked for.
type Month struct{ Date }

func (m Month) String() string {
	if m.IsZero() {
		return ""
	}
	return m.Date.String()[:7]
}

func (m Month) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

func (m *Month) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	day := s
	if len(s) == len("2026-12") {
		day += "-01"
	}
	d, err := Parse(day)
	if err != nil {
		return fmt.Errorf("%q is not a month like 2026-12", s)
	}
	if !d.IsZero() {
		d = d.MonthStart()
	}
	m.Date = d
	return nil
}

// Span is every day from From to To, both included. A zero To has no end.
type Span struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

func (s Span) Has(d Date) bool {
	return !d.Before(s.From) && (s.To.IsZero() || !d.After(s.To))
}

// Cut is the part of s inside t; ok is false when they do not meet.
func (s Span) Cut(t Span) (Span, bool) {
	out := Span{Max(s.From, t.From), Min(s.To, t.To)}
	return out, out.To.IsZero() || !out.To.Before(out.From)
}

// Days counts the days of a span that ends.
func (s Span) Days() int { return s.To.Sub(s.From) + 1 }

// Each walks the days of a span that ends.
func (s Span) Each(yield func(Date) bool) {
	for d := s.From; !d.After(s.To); d = d.Add(1) {
		if !yield(d) {
			return
		}
	}
}
