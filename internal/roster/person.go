package roster

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Person is one line of the list, understood. What the list does not say is
// empty, and a value nobody can read is named in Unclear, never guessed.
type Person struct {
	Name, Mail, OwnMail, Phone, Title, Team, Lead, Street, Town, Number string
	IBAN, TaxID, SocialNo, Insurer                                      string
	Start, End, Until, Trial, Born                                      civil.Date
	// Kind is open, fixed, mini, student, trainee or intern; empty: not said.
	Kind   string
	Hours  float64
	Days   int
	Leave  *float64
	Left   *float64
	Over   *float64 // hours on the time account
	Pay    *int64   // cents
	PayPer string   // month or hour
	// Unclear are fields with a value that could not be understood, with it.
	Unclear []Unclear
}

// Unclear is a value that could not be understood.
type Unclear struct{ Field, Said string }

// Make understands one line. week is the company's full week in hours, for a
// list that only gives a share of it.
func Make(m map[string]string, week float64) Person {
	p := Person{Mail: m[Mail], OwnMail: m[OwnMail], Phone: m[Phone], Title: m[Title], Team: m[Team], Lead: turn(m[Lead]), Number: m[Number],
		IBAN: m[IBAN], TaxID: m[TaxID], SocialNo: m[SocialNo], Insurer: m[Insurer]}
	p.Name = turn(m[Name])
	if m[Last] != "" || m[First] != "" {
		// "Name" beside "Vorname" is the family name.
		last := m[Last]
		if last == "" {
			last = m[Name]
		}
		p.Name = strings.TrimSpace(m[First] + " " + last)
	}
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	p.Street = strings.TrimSpace(m[Street] + " " + m[House])
	p.Town = strings.TrimSpace(m[Postcode] + " " + m[Town])

	date := func(f string) (d civil.Date) {
		s := m[f]
		if s == "" || nothing(s) {
			return d
		}
		d, ok := Date(s)
		if !ok {
			p.Unclear = append(p.Unclear, Unclear{f, s})
		}
		return d
	}
	number := func(f string) *float64 {
		s := m[f]
		if s == "" || nothing(s) {
			return nil
		}
		v, ok := Amount(s)
		if !ok {
			p.Unclear = append(p.Unclear, Unclear{f, s})
			return nil
		}
		return &v
	}
	p.Start, p.End, p.Until, p.Trial, p.Born = date(Start), date(End), date(Until), date(Trial), date(Born)

	if v := number(Hours); v != nil {
		p.Hours = *v
	} else if v := number(Monthly); v != nil {
		p.Hours = math.Round(*v*12/52*4) / 4 // to a quarter of an hour: 173.33 a month is 40 a week
	} else if v := number(Share); v != nil && week > 0 {
		part := *v
		if part <= 1 {
			part *= 100
		}
		p.Hours = math.Round(week*part/100*4) / 4
	}
	if p.Hours > 60 || p.Hours < 0 { // a month's hours in the wrong column
		p.Unclear, p.Hours = append(p.Unclear, Unclear{Hours, m[Hours]}), 0
	}
	if v := number(Days); v != nil {
		if *v >= 1 && *v <= 7 && *v == math.Trunc(*v) {
			p.Days = int(*v)
		} else {
			p.Unclear = append(p.Unclear, Unclear{Days, m[Days]})
		}
	}
	p.Leave, p.Left, p.Over = number(Leave), number(Left), number(Overtime)

	cents := func(v float64) *int64 { c := int64(math.Round(v * 100)); return &c }
	switch month, hour, year := number(Pay), number(Hourly), number(Yearly); {
	case month != nil && *month > 0:
		p.Pay, p.PayPer = cents(*month), "month"
		if *month < 100 { // 14.60 is what an hour pays, whatever the column is called
			p.PayPer = "hour"
		}
	case hour != nil && *hour > 0:
		p.Pay, p.PayPer = cents(*hour), "hour"
	case year != nil && *year > 0:
		p.Pay, p.PayPer = cents(*year/12), "month"
	}
	if k := m[Kind]; k != "" {
		if p.Kind = kindOf(k); p.Kind == "" && !nothing(k) {
			p.Unclear = append(p.Unclear, Unclear{Kind, k})
		}
	}
	if !p.Until.IsZero() && (p.Kind == "" || p.Kind == "open") {
		p.Kind = "fixed"
	}
	return p
}

// nothing are the ways to write that there is no value.
func nothing(s string) bool {
	return slices.Contains([]string{"", "-", "–", "—", "/", "k.A.", "k. A.", "n/a", "N/A", "keine", "keiner", "nein", "none", "no", "unbefristet", "offen", "x", "?", "00.00.0000"}, strings.TrimSpace(s))
}

// turn makes "Brandt, Tom" Tom Brandt.
func turn(s string) string {
	if last, first, ok := strings.Cut(s, ","); ok && !strings.Contains(first, ",") {
		s = strings.TrimSpace(first) + " " + strings.TrimSpace(last)
	}
	return strings.Join(strings.Fields(s), " ")
}

func kindOf(s string) string {
	f := Fold(s)
	for _, k := range []struct{ kind, words string }{
		{"mini", "mini geringf gfb aushilfe 556 603 633 520 450"},
		{"student", "werkstud student"},
		{"trainee", "ausbild azubi lehrling trainee apprentic"},
		{"intern", "prakti intern"},
		{"open", "unbefrist festangest fest vollzeit teilzeit permanent unlimited openended fulltime parttime"},
		{"fixed", "befrist fixed temporary"},
	} {
		for w := range strings.FieldsSeq(k.words) {
			if strings.Contains(f, w) {
				return k.kind
			}
		}
	}
	return ""
}

var months = map[string]time.Month{}

func init() {
	for i, w := range strings.Fields("jan feb mar apr mai jun jul aug sep okt nov dez") {
		months[w] = time.Month(i + 1)
	}
	for w, m := range map[string]time.Month{"mrz": 3, "mae": 3, "may": 5, "oct": 10, "dec": 12} {
		months[w] = m
	}
}

var (
	isoDay  = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})(?:[T ].*)?$`)
	dotDay  = regexp.MustCompile(`^(\d{1,2})\s*[./-]\s*(\d{1,2})\s*[./-]\s*(\d{4}|\d{2})$`)
	wordDay = regexp.MustCompile(`^(?:(\d{1,2})\.?\s+)?(\p{L}{3,9})\.?\s+(?:(\d{1,2}),?\s+)?(\d{4})$`)
	numDay  = regexp.MustCompile(`^(\d{1,2})[./](\d{4})$`)
	serial  = regexp.MustCompile(`^[2-6]\d{4}$`)
)

// Date reads a day the way people and programs write it. The day comes before
// the month, as everywhere but in the US.
func Date(s string) (civil.Date, bool) {
	s = strings.TrimSpace(s)
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	day := func(y, m, d int) (civil.Date, bool) {
		x := civil.Of(y, time.Month(m), d)
		return x, m >= 1 && m <= 12 && x.Day() == d && y >= 1900 && y < 2200
	}
	if g := isoDay.FindStringSubmatch(s); g != nil {
		return day(num(g[1]), num(g[2]), num(g[3]))
	}
	if g := dotDay.FindStringSubmatch(s); g != nil {
		y := num(g[3])
		if len(g[3]) == 2 {
			y += 2000
			if y > time.Now().Year()+3 {
				y -= 100
			}
		}
		return day(y, num(g[2]), num(g[1]))
	}
	if g := numDay.FindStringSubmatch(s); g != nil { // 04/2018: from its first day on
		return day(num(g[2]), num(g[1]), 1)
	}
	if g := wordDay.FindStringSubmatch(s); g != nil {
		m := months[Fold(g[2])[:min(3, len(Fold(g[2])))]]
		d := num(g[1]) + num(g[3])
		if g[1] == "" && g[3] == "" {
			d = 1
		}
		return day(num(g[4]), int(m), d)
	}
	if serial.MatchString(s) { // how a spreadsheet counts days
		return civil.Of(1899, 12, 30).Add(num(s)), true
	}
	return civil.Date{}, false
}

var amount = regexp.MustCompile(`^([+-]?)\s*(\d[\d.,' ]*)(?:\s*(?:€|EUR|Euro|h|Std\.?|Stunden|Tage|Tg\.?|d|days|hours|%|x)?\s*(?:/|pro|per|je)?\s*(?:Monat|Woche|Stunde|Jahr|Mt\.?|h|month|week|hour|year)?)?$`)
var clock = regexp.MustCompile(`^([+-]?)(\d{1,4}):(\d{2})(?::00)?\s*h?$`)

// Amount reads a number: 3.180,00 € and 3,180.00, 38,5 h, 173.33, -4:30.
func Amount(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\u00a0", " "), "−", "-"))
	s = strings.TrimSpace(strings.TrimPrefix(s, "€"))
	if g := clock.FindStringSubmatch(s); g != nil {
		h, _ := strconv.Atoi(g[2])
		m, _ := strconv.Atoi(g[3])
		v := float64(h) + float64(m)/60
		if g[1] == "-" {
			v = -v
		}
		return v, m < 60
	}
	g := amount.FindStringSubmatch(s)
	if g == nil {
		return 0, false
	}
	n := strings.NewReplacer(" ", "", "'", "").Replace(g[2])
	dot, comma := strings.LastIndex(n, "."), strings.LastIndex(n, ",")
	last := max(dot, comma)
	switch {
	case last < 0:
	case dot >= 0 && comma >= 0, strings.Count(n, n[last:last+1]) == 1 && len(n)-last-1 != 3, strings.HasPrefix(n, "0"):
		// The later sign is the decimal one: 3.180,00, 38,5, 0.125.
		whole := strings.NewReplacer(".", "", ",", "").Replace(n[:last])
		n = whole + "." + n[last+1:]
	default: // 3.180 and 1.234.567
		n = strings.NewReplacer(".", "", ",", "").Replace(n)
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(n, "."), 64)
	if g[1] == "-" {
		v = -v
	}
	return v, err == nil
}
