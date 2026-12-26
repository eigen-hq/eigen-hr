package hr

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	kf "github.com/eigen-hq/eigen-kit/fault"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Took is what the rule read out of a sentence about time off.
type Took struct {
	Kind  string     `json:"kind"`
	First civil.Date `json:"first"`
	Last  civil.Date `json:"last"`
	Half  bool       `json:"half,omitempty"`
	Part  string     `json:"part,omitempty"`
	// Best is set where they named no day, only a month: the first days in it
	// that nothing speaks against.
	Best bool `json:"best,omitempty" jsonschema:"they named only the month: these are the first days in it that nothing speaks against, so say which"`
}

// sentence is one taken apart: the days in it, how long, and which month.
type sentence struct {
	days  []saidDay
	n     int // how many of
	unit  string
	week  *int // weeks from this one
	kw    int
	month time.Month
	year  int
	part  byte // a, m or e: the beginning, the middle or the end of the month
	nth   int  // the second week of it; -1 for the last
	half  bool
	noon  string
	comp  bool
}

type saidDay struct {
	d    int
	m    time.Month
	y    int
	wd   int // 0 for none, else a weekday from 1 for Monday
	then bool
	at   civil.Date // today and tomorrow
}

var (
	saidMonths = map[string]time.Month{"jan": 1, "januar": 1, "january": 1, "jänner": 1, "feb": 2, "februar": 2, "february": 2, "mär": 3, "märz": 3, "maerz": 3, "mar": 3, "march": 3, "apr": 4, "april": 4, "mai": 5, "may": 5, "jun": 6, "juni": 6, "june": 6, "jul": 7, "juli": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9, "okt": 10, "oct": 10, "oktober": 10, "october": 10, "nov": 11, "november": 11, "dez": 12, "dec": 12, "dezember": 12, "december": 12}
	saidDays   = map[string]int{"montag": 1, "dienstag": 2, "mittwoch": 3, "donnerstag": 4, "freitag": 5, "samstag": 6, "sonnabend": 6, "sonntag": 7, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6, "sunday": 7}
	saidCount  = map[string]int{"ein": 1, "eine": 1, "einen": 1, "a": 1, "one": 1, "zwei": 2, "two": 2, "drei": 3, "three": 3, "vier": 4, "four": 4, "fünf": 5, "five": 5, "sechs": 6, "six": 6, "sieben": 7, "seven": 7, "acht": 8, "eight": 8, "neun": 9, "nine": 9, "zehn": 10, "ten": 10}
	saidNth    = map[string]int{"erste": 1, "ersten": 1, "first": 1, "zweite": 2, "zweiten": 2, "second": 2, "dritte": 3, "dritten": 3, "third": 3, "vierte": 4, "vierten": 4, "fourth": 4, "letzte": -1, "letzten": -1, "last": -1}
	saidUnit   = map[string]string{"woche": "week", "wochen": "week", "week": "week", "weeks": "week", "tag": "day", "tage": "day", "day": "day", "days": "day"}
	saidPart   = map[string]byte{"anfang": 'a', "early": 'a', "beginning": 'a', "mitte": 'm', "mid": 'm', "middle": 'm', "ende": 'e', "late": 'e', "end": 'e'}
	saidNext   = map[string]int{"diese": 0, "dieser": 0, "this": 0, "nächste": 1, "nächsten": 1, "nächster": 1, "kommende": 1, "kommenden": 1, "next": 1, "übernächste": 2, "übernächsten": 2}
	saidFill   = map[string]bool{"ganze": true, "ganzen": true, "freie": true, "freien": true, "whole": true, "full": true, "of": true, "im": true, "in": true, "off": true}

	saidISO  = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	saidTo   = regexp.MustCompile(`([\d.])\s*[–—-]\s*(\d)`)
	saidGlue = regexp.MustCompile(`(\d)\.([a-zä])`)
	saidDate = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})(?:\.(\d{4}|\d{2})?)?$`)
	saidNo   = regexp.MustCompile(`^(\d{1,2})(\.|st|nd|rd|th)?$`)
	// What is more than a plain wish for days: a right of its own, a condition,
	// several times. A model reads that, not a rule.
	saidMore = regexp.MustCompile(`krank|\bill\b|sick|eltern|parental|mutter|matern|\bkur\b|reha|pflege|\bcare\b|umzug|umzieh|\bmov(e|ing)\b|hochzeit|heirat|wedding|beerdig|funeral|geburt|birth|bildung|kurs|course|sonder|special|unbezahlt|unpaid|\bnicht\b|\bnot\b|außer|except|\bohne\b|without|\boder\b|\bor\b|jede|every|\bfalls\b|\bwenn\b|\bif\b|verschieb|storn|absag|cancel|\bund\b.*\bund\b`)
)

// When reads the days somebody means out of how they say it: "eine Woche im
// März", "8. bis 12. März", "zwei Wochen ab dem 8.", "morgen". Counting days
// takes no model. What is more than that is left to one.
func (d *Do) When(k Ask, words string) (Took, error) {
	no := bad("words", Text{"Welche Tage meinst du?", "Which days do you mean?"}, Text{"Aus dem Satz lese ich keine Tage heraus.", "I cannot tell the days from the sentence."}, Text{"Sag zum Beispiel „eine Woche im März“ oder „8. bis 12. März“, oder tipp die Tage an.", "Say “a week in March” or “8 to 12 March”, or press the days."})
	s, ok := takeApart(words)
	if !ok {
		return Took{}, no
	}
	p, err := d.may(k.Person)
	if err != nil {
		return Took{}, err
	}
	c, err := d.calendar(p)
	if err != nil {
		return Took{}, err
	}
	out := Took{Kind: cmp.Or(k.Kind, "leave"), Half: s.half, Part: s.noon}
	if s.comp {
		out.Kind = "comp"
	}
	k.Kind = out.Kind
	works := func(x civil.Date) bool {
		if len(c.terms) == 0 {
			return x.Weekday()%6 != 0
		}
		return c.due(x) > 0
	}
	// run is n working days from one on.
	run := func(first civil.Date, n int) civil.Date {
		last := first
		for x, left := first, n; left > 0 && x.Sub(first) < 120; x = x.Add(1) {
			if works(x) {
				last, left = x, left-1
			}
		}
		return last
	}
	// weeks ends on a Friday where the weekend would only hang on to it.
	weeks := func(first civil.Date, n int) civil.Date {
		last := first.Add(7*n - 1)
		for last.Weekday()%6 == 0 && !works(last) && last.After(first) {
			last = last.Add(-1)
		}
		return last
	}
	for i := range s.days {
		if s.days[i].m == 0 && s.days[i].d != 0 {
			s.days[i].m = s.month
			if s.month == 0 && i == 0 && len(s.days) > 1 {
				s.days[i].m = s.days[1].m
			}
			if s.month == 0 && i > 0 && s.days[i].d > s.days[0].d {
				s.days[i].m = s.days[0].m
			}
		}
		if s.days[i].y == 0 && s.days[i].d != 0 {
			s.days[i].y = s.year
		}
	}
	if len(s.days) > 1 && s.days[0].y == 0 && s.days[0].m != 0 {
		s.days[0].y = s.days[1].y
	}
	switch {
	case len(s.days) > 2:
		return Took{}, no
	case len(s.days) > 0:
		if out.First, ok = d.sayDay(s.days[0], s, p.ID != d.By.ID, d.today()); !ok {
			return Took{}, no
		}
		switch {
		case len(s.days) == 2:
			if out.Last, ok = d.sayDay(s.days[1], s, false, out.First); !ok || out.Last.Before(out.First) {
				return Took{}, no
			}
		case s.unit == "week":
			out.Last = weeks(out.First, max(1, s.n))
		case s.unit == "day" && s.n > 0:
			out.Last = run(out.First, s.n)
		case s.days[0].then: // from when, and nobody said until when
			return Took{}, bad("until", Text{"Bis wann?", "Until when?"}, Text{"Den ersten Tag habe ich, den letzten noch nicht.", "I have the first day, not the last one yet."}, Text{"Sag zum Beispiel „eine Woche“ dazu.", "Add “one week”, for example."})
		default:
			out.Last = out.First
		}
	case s.week != nil || s.kw > 0:
		mon := d.today().Monday()
		if s.kw > 0 {
			mon = week(d.today().Year(), s.kw)
			if mon.Add(6).Before(d.today()) {
				mon = week(d.today().Year()+1, s.kw)
			}
		} else {
			mon = mon.Add(7 * *s.week)
		}
		out.First, out.Last = mon, weeks(mon, max(1, s.n))
		if s.unit == "day" && s.n > 0 {
			out.Last = run(mon, s.n)
		}
	case s.month != 0 && (s.unit != "" || s.nth != 0 || s.part != 0):
		if out.First, out.Last, ok = d.bestIn(k, s, weeks, run, works); !ok {
			return Took{}, no
		}
		out.Best = s.nth == 0
	default:
		return Took{}, no
	}
	if out.First != out.Last {
		out.Half, out.Part = false, ""
	}
	return out, nil
}

// sayDay is the day somebody means: the next one of that name from a day on,
// also one just gone where somebody enters it for others.
func (d *Do) sayDay(x saidDay, s sentence, late bool, from civil.Date) (civil.Date, bool) {
	switch {
	case !x.at.IsZero():
		return d.today().Add(x.at.Sub(civil.YearStart(2000))), true
	case x.wd > 0:
		if s.week != nil {
			return d.today().Monday().Add(7**s.week + x.wd - 1), true
		}
		for y := from; ; y = y.Add(1) {
			if (int(y.Weekday())+6)%7+1 == x.wd {
				return y, true
			}
		}
	case x.m == 0:
		for y := from; y.Sub(from) < 62; y = y.Add(1) {
			if y.Day() == x.d {
				return y, true
			}
		}
		return civil.Date{}, false
	}
	year := cmp.Or(x.y, from.Year())
	y := civil.Of(year, x.m, x.d)
	if x.y == 0 && y.Before(from) && !(late && from.Sub(y) <= 45) {
		y = civil.Of(year+1, x.m, x.d)
	}
	return y, y.Day() == x.d
}

// bestIn finds days in a month: the first that nothing speaks against, else
// those with the least in the way.
func (d *Do) bestIn(k Ask, s sentence, weeks, run func(civil.Date, int) civil.Date, works func(civil.Date) bool) (first, last civil.Date, ok bool) {
	at := civil.Of(cmp.Or(s.year, d.today().Year()), s.month, 1)
	if s.year == 0 && at.MonthEnd().Before(d.today()) {
		at = civil.Of(at.Year()+1, s.month, 1)
	}
	n := max(1, s.n)
	var l []civil.Span
	for x := range (civil.Span{From: at, To: at.MonthEnd()}).Each {
		if s.unit == "day" && works(x) {
			l = append(l, civil.Span{From: x, To: run(x, n)})
		} else if s.unit != "day" && x.Weekday() == time.Monday {
			l = append(l, civil.Span{From: x, To: weeks(x, n)})
		}
	}
	if s.nth != 0 {
		if s.nth > len(l) {
			return first, last, false
		}
		x := l[len(l)-1]
		if s.nth > 0 {
			x = l[s.nth-1]
		}
		return x.From, x.To, true
	}
	whole := func(x civil.Span) bool { return !x.To.After(at.MonthEnd()) }
	if slices.ContainsFunc(l, whole) {
		l = slices.DeleteFunc(l, func(x civil.Span) bool { return !whole(x) })
	}
	in := func(x civil.Span) bool {
		switch s.part {
		case 'a':
			return x.From.Day() <= 10
		case 'm':
			return x.From.Day() >= 8 && x.From.Day() <= 20
		case 'e':
			return x.To.Day() >= 21
		}
		return true
	}
	if slices.ContainsFunc(l, in) {
		l = slices.DeleteFunc(l, func(x civil.Span) bool { return !in(x) })
	}
	least := -1
	for _, x := range l {
		if x.From.Before(d.today()) {
			continue
		}
		k.First, k.Last = x.From, x.To
		p, c, err := d.check(k)
		if err != nil {
			continue
		}
		v, err := d.look(p, c, k)
		if err != nil {
			continue
		}
		if least < 0 || len(v.Snags) < least {
			first, last, least = x.From, x.To, len(v.Snags)
		}
		if least == 0 {
			break
		}
	}
	return first, last, least >= 0
}

// week is the Monday of a calendar week: the first is the one with 4 January.
func week(year, n int) civil.Date { return civil.Of(year, 1, 4).Monday().Add(7 * (n - 1)) }

func takeApart(words string) (s sentence, ok bool) {
	low := strings.ToLower(words)
	if saidMore.MatchString(low) || len(low) > 200 {
		return s, false
	}
	low = saidISO.ReplaceAllString(low, "$3.$2.$1")
	low = saidTo.ReplaceAllString(low, "$1 bis $2")
	low = saidGlue.ReplaceAllString(low, "$1. $2")
	w := strings.Fields(strings.NewReplacer(",", " ", "!", " ", "?", " ", ";", " ").Replace(low))
	at := func(i int) string {
		if i < 0 || i >= len(w) {
			return ""
		}
		return w[i]
	}
	then, lone := false, -1 // "ab" before a day; a month that no day has yet
	add := func(x saidDay) {
		x.then, then = then, false
		s.days = append(s.days, x)
	}
	for i := 0; i < len(w); i++ {
		x := strings.TrimRight(w[i], ".")
		if v := strings.HasSuffix(w[i], "."); v && saidNo.MatchString(w[i]) {
			x = w[i]
		}
		// How many weeks or days, with a word between: "eine ganze Woche".
		n, count := saidCount[x]
		if m := saidNo.FindStringSubmatch(x); m != nil && m[2] == "" {
			n, count = atoi(m[1]), true
		}
		if count {
			j := i + 1
			if saidFill[at(j)] {
				j++
			}
			if u := saidUnit[strings.TrimRight(at(j), ".")]; u != "" {
				s.n, s.unit, i = n, u, j
				continue
			}
		}
		if m := saidDate.FindStringSubmatch(w[i]); m != nil {
			y := atoi(m[3])
			if y > 0 && y < 100 {
				y += 2000
			}
			if atoi(m[2]) < 1 || atoi(m[2]) > 12 {
				return s, false
			}
			add(saidDay{d: atoi(m[1]), m: time.Month(atoi(m[2])), y: y})
			continue
		}
		if at(i) == "kw" || at(i) == "kalenderwoche" || (at(i) == "week" || at(i) == "woche") && saidNo.MatchString(at(i+1)) && saidMonths[at(i+2)] == 0 {
			m := saidNo.FindStringSubmatch(at(i + 1))
			if m == nil || atoi(m[1]) < 1 || atoi(m[1]) > 53 {
				return s, false
			}
			s.kw, i = atoi(m[1]), i+1
			continue
		}
		if m := saidNo.FindStringSubmatch(x); m != nil {
			day := saidDay{d: atoi(m[1])}
			j := i + 1
			if saidFill[at(j)] {
				j++
			}
			if v := saidMonths[strings.TrimRight(at(j), ".")]; v != 0 {
				day.m, i = v, j
				if y := atoi(at(i + 1)); y > 2000 && y < 2100 {
					day.y, i = y, i+1
				}
			} else if m[2] == "" && lone < 0 && (len(s.days) == 0 || s.days[len(s.days)-1].d == 0) && at(i+1) != "bis" && at(i+1) != "to" {
				return s, false // a bare number that is no day
			}
			if day.d < 1 || day.d > 31 {
				return s, false
			}
			add(day)
			continue
		}
		if v := saidMonths[x]; v != 0 && (x != "may" || saidFill[at(i-1)] || saidPart[at(i-1)] != 0) {
			if s.month != 0 && s.month != v {
				return s, false
			}
			s.month, lone = v, i
			if y := atoi(at(i + 1)); y > 2000 && y < 2100 {
				s.year, i = y, i+1
			}
			continue
		}
		if v := strings.TrimSuffix(x, "woche"); v != x && saidMonths[v] != 0 { // die zweite Märzwoche
			s.month, s.unit = saidMonths[v], "week"
			s.nth = saidNth[at(i-1)]
			continue
		}
		if v := saidDays[x]; v > 0 {
			if saidNext[at(i-1)] == 1 && len(s.days) == 0 && s.week == nil {
				one := 1
				s.week = &one
			}
			add(saidDay{wd: v})
			continue
		}
		switch {
		case x == "ab" || x == "from" || x == "starting":
			then = true
		case x == "heute" || x == "today" || x == "morgen" || x == "tomorrow" || x == "übermorgen":
			add(saidDay{at: civil.YearStart(2000).Add(map[string]int{"morgen": 1, "tomorrow": 1, "übermorgen": 2}[x])})
		case x == "vormittag" || x == "vormittags" || x == "morning":
			s.half, s.noon = true, "morning"
		case x == "nachmittag" || x == "nachmittags" || x == "afternoon":
			s.half, s.noon = true, "afternoon"
		case x == "halb" || x == "halben" || x == "halber" || x == "half":
			s.half = true
		case strings.HasPrefix(x, "überstunden") || x == "overtime" || x == "lieu":
			s.comp = true
		case saidPart[x] != 0:
			s.part = saidPart[x]
		case saidUnit[x] == "week":
			if v, on := saidNext[at(i-1)]; on {
				s.week = &v
			} else if v := saidNth[at(i-1)]; v != 0 {
				s.nth, s.unit = v, "week"
			} else if s.unit == "" {
				s.unit = "week"
			}
		}
	}
	if s.half && s.noon == "" {
		s.noon = "morning"
	}
	return s, true
}

// LookAtWords is LookAtLeave for days said in words. What keeps it from
// working at all is said with the days it is about.
func (d *Do) LookAtWords(k Ask, words string) (Look, error) {
	w, err := d.When(k, words)
	if err != nil {
		return Look{}, err
	}
	k.Kind, k.First, k.Last, k.Half, k.Part = w.Kind, w.First, w.Last, w.Half, w.Part
	l, err := d.LookAtLeave(k)
	if f := (*kf.Fault)(nil); errors.As(err, &f) && f.Status < 500 {
		l, err = Look{Snags: []Snag{{Code: f.Code, Says: Text{twoOf(f.Says.De), twoOf(f.Says.En)}}}}, nil
	}
	l.Took = &w
	return l, err
}

// twoOf is what happened and why, without what to do.
func twoOf(s string) string {
	l := strings.Split(s, " | ")
	return strings.Join(l[:min(2, len(l))], " ")
}
