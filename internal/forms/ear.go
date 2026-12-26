package forms

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/table"
)

// ear goes through a sentence. What a rule has understood it blots out in left, so no other rule hears the same
// words again, and what stays is what somebody said in words of their own.
type ear struct {
	*form.Reading
	d     *hr.Do
	today civil.Date
	left  []byte
}

const blot = 1 // no letter and no figure, so words end at it

func listen(d *hr.Do, r *form.Reading) *ear {
	return &ear{Reading: r, d: d, today: civil.On(r.Today), left: []byte(r.Words)}
}

// said is a pattern that begins and ends where a word does, also at an umlaut.
func said(p string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\pL\d])(` + p + `)(?:$|[^\pL\d])`)
}

// hit is a place in the sentence, and what the groups of a pattern found there.
type hit struct {
	a, b int
	g    []string
}

func (e *ear) find(re *regexp.Regexp) (h hit, ok bool) {
	m := re.FindSubmatchIndex(e.left)
	if m == nil {
		return h, false
	}
	h.a, h.b = m[2], m[3]
	for i := 4; i < len(m); i += 2 {
		if m[i] < 0 {
			h.g = append(h.g, "")
		} else {
			h.g = append(h.g, string(e.left[m[i]:m[i+1]]))
		}
	}
	return h, true
}

// take blots a place out and answers the words that stood there.
func (e *ear) take(h hit) string {
	for i := h.a; i < h.b; i++ {
		e.left[i] = blot
	}
	return strings.TrimSpace(e.Words[h.a:h.b])
}

func (e *ear) hear(re *regexp.Regexp) (string, bool) {
	h, ok := e.find(re)
	if !ok {
		return "", false
	}
	return e.take(h), true
}

// ---- days, money, lengths: the kit reads them, here it is what they are for

var small = regexp.MustCompile(`(?i)((?:^|[^\pL\d])(?:ab dem|ab|seit dem|seit|bis zum|bis|spätestens|zum|vom|am|von|den|dem|im|in|from|since|by|until|till|on|as of|starting|to|for|um|auf)(?: the)?)\s+$`)

// around is a place with the small word before it, and that word: it says what the day or the sum is for.
func (e *ear) around(at, n int) (h hit, pre string) {
	h = hit{a: at, b: at + n}
	if m := small.FindSubmatchIndex(e.left[:at]); m != nil {
		h.a = m[2]
		pre = strings.ToLower(strings.TrimFunc(string(e.left[m[2]:at]), func(r rune) bool { return !unicode.IsLetter(r) }))
	} else if w, _, ok := strings.Cut(strings.ToLower(e.Words[at:at+n]), " "); ok && slices.Contains([]string{"ab", "bis", "until", "by", "from", "im", "in"}, w) {
		pre = w
	}
	return h, pre
}

type span struct {
	first, last civil.Date
	pre         string
	hit
}

// until says that the day is an end and no beginning.
func (s span) until() bool {
	return strings.HasPrefix(s.pre, "bis") || slices.Contains([]string{"until", "till", "by", "spätestens"}, s.pre)
}

// When somebody names a day without its year: the next one, the last one, or the closer one, where what is just
// gone counts for six weeks.
type how int

const (
	ahead how = iota
	behind
	nearest
)

var (
	saidThe = said(`(?:ab dem|zum|bis zum|vom|am|den) (\d{1,2})\.`)
	early   = regexp.MustCompile(`(?i)\d ?am\b|\b(?:nachts|früh|morgens|night|morning)\b|\b0\d`)
	dated   = regexp.MustCompile(`(?i)\d\.\s?\d|\d\.?\s*\pL{3}`)
)

// day takes the first day out of the sentence.
func (e *ear) day(h how) (s span, ok bool) {
	at := time.Date(e.today.Year(), e.today.Month(), e.today.Day(), 0, 0, 0, 0, time.UTC)
	left := string(e.left)
	days, past := form.Days(left, at), form.Past(left, at)
	if h == behind {
		days = past
	}
	if len(days) > 0 {
		x := days[0]
		if h == nearest && len(past) == len(days) && dated.MatchString(x.Quote) {
			if was := civil.Must(past[0].First); !was.After(e.today) && e.today.Sub(was) <= 45 {
				x = past[0]
			}
		}
		s = span{first: civil.Must(x.First), last: civil.Must(x.Last)}
		s.hit, s.pre = e.around(x.Where(), len(x.Quote))
		ok = true
	}
	// "zum 15." is the next 15th.
	if x, on := e.find(saidThe); on && (!ok || x.a < s.a) {
		n, _ := strconv.Atoi(x.g[0])
		for i := range 62 {
			y := e.today.Add(i)
			if h == behind {
				y = e.today.Add(-i)
			}
			if y.Day() == n {
				s, ok = span{first: y, last: y, hit: x}, true
				s.pre = strings.ToLower(strings.TrimRight(e.Words[x.a:x.b], " .0123456789"))
				break
			}
		}
	}
	return s, ok
}

func (e *ear) length() (min int, h hit, ok bool) {
	l := form.Lengths(string(e.left))
	if len(l) == 0 || l[0].Minutes == 0 {
		return 0, h, false
	}
	return l[0].Minutes, hit{a: l[0].Where(), b: l[0].Where() + len(l[0].Quote)}, true
}

var (
	perHour = regexp.MustCompile(`(?i)^\s*(?:brutto |gross )?(?:(?:die|je|pro|in der|per|an) (?:stunde|hour)|/ ?(?:h|std\.?|stunde|hour)|stündlich|hourly|stundenlohn)`)
	moreOf  = regexp.MustCompile(`(?i)^\s*(?:brutto |gross )?(mehr|weniger|more|less|dazu|drauf)(?:[^\pL]|$)`)
	gross   = regexp.MustCompile(`(?i)^\s*(?:brutto|gross)(?:[^\pL]|$)`)
)

// sum is an amount: how much, for which time, and whether it comes on top of what there is (1) or off it (-1).
type sum struct {
	cents int64
	per   string
	turn  int
	pre   string // "um", "auf"
	hit
}

func (e *ear) money() (s sum, ok bool) {
	l := form.Euros(string(e.left))
	if len(l) == 0 {
		return s, false
	}
	x := l[0]
	s = sum{cents: x.Cents, per: x.Per}
	s.hit, s.pre = e.around(x.Where(), len(x.Quote))
	for range 2 { // in either order: "200 Euro mehr im Monat", "2 Euro die Stunde mehr"
		if m := perHour.Find(e.left[s.b:]); m != nil {
			s.per = "hour"
			s.b += len(m)
		}
		if m := moreOf.FindSubmatchIndex(e.left[s.b:]); m != nil {
			s.turn = 1
			if w := strings.ToLower(string(e.left[s.b+m[2] : s.b+m[3]])); w == "weniger" || w == "less" {
				s.turn = -1
			}
			s.b += m[3]
		}
		if m := gross.Find(e.left[s.b:]); m != nil {
			s.b += len(m)
		}
	}
	if per, q := form.Often(string(e.left[s.b:])); s.per == "" && per == "month" {
		if i := strings.Index(string(e.left[s.b:]), q); i >= 0 && i < 3 {
			s.per = per
			s.b += i + len(q)
		}
	}
	return s, true
}

// ---- times of the day. In these forms a bare number is one: "8 bis 17".

const aClock = `(halb )?(\d{1,2})(?:[:.](\d{2}))? ?(?:(uhr|h|am|pm)\b)?`

var (
	saidRange = said(`(?:von |from )?` + aClock + ` ?(?:bis|to|until|till|–|-|—) ?` + aClock)
	saidAmid  = said(`(?:zwischen|between) ` + aClock + ` ?(?:und|and) ?` + aClock)
	saidFrom  = said(`(?:ab|seit|erst ab|erst um|from|since) ` + aClock)
	saidTill  = said(`(?:nur bis|bis|until|till|only until) ` + aClock)
	saidPause = said(`(?:mit |und |davon |with |and )?(?:einer |einem |a )?(?:(ohne|keine|no|without a|without) (?:pause|break)|durchgearbeitet)`)
	aPause    = regexp.MustCompile(`(?i)^\s*(?:of )?(?:pause|break)`)
	ofPause   = regexp.MustCompile(`(?i)(?:pause|break)(?: von| of|:)?\s*$`)
	withPause = regexp.MustCompile(`(?i)(?:mit|und|davon|with|and)\s*$`)
)

// minutes are those of the day, from what aClock found. "Halb 5" is 4:30.
func minutes(g []string) (int, bool) {
	n, _ := strconv.Atoi(g[1])
	k, _ := strconv.Atoi(g[2])
	ok := n <= 24 && k < 60
	if g[0] != "" && n > 0 && g[2] == "" {
		n, k = n-1, 30
	}
	switch strings.ToLower(g[3]) {
	case "pm":
		if n < 12 {
			n += 12
		}
	case "am":
		n %= 12
	}
	return n*60 + k, ok
}

// stretch is from when to when, in minutes of the day.
type stretch struct {
	From int `json:"from"`
	To   int `json:"to"`
}

func (e *ear) hours() (x stretch, h hit, ok bool) {
	if h, ok = e.find(saidRange); !ok {
		if h, ok = e.find(saidAmid); !ok {
			return
		}
	}
	from, to := h.g[:4], h.g[4:]
	if strings.EqualFold(to[3], "am") {
		from[3] = cmp.Or(from[3], "am")
	}
	a, ok1 := minutes(from)
	b, ok2 := minutes(to)
	if b < a && b+720 > a && b < 720 && len(to[1]) == 1 && !strings.EqualFold(to[3], "am") {
		b += 720 // from 8 to 5 is until the afternoon
	}
	return stretch{a, b}, h, ok1 && ok2 && a != b
}

func (e *ear) clock(re *regexp.Regexp) (n int, h hit, ok bool) {
	if h, ok = e.find(re); ok {
		n, ok = minutes(h.g)
	}
	return n, h, ok
}

// pause is the break: "mit 45 Minuten Pause", "Pause 30 Minuten", "ohne Pause".
func (e *ear) pause(field string) {
	if q, ok := e.hear(saidPause); ok {
		e.Said(field, 0, q)
		return
	}
	for _, x := range form.Lengths(string(e.left)) {
		h := hit{a: x.Where(), b: x.Where() + len(x.Quote)}
		if m := aPause.Find(e.left[h.b:]); m != nil {
			h.b += len(m)
		} else if m := ofPause.FindIndex(e.left[:h.a]); m != nil {
			h.a = m[0]
		} else {
			continue
		}
		if m := withPause.FindIndex(e.left[:h.a]); m != nil {
			h.a = m[0]
		}
		e.Said(field, x.Minutes, e.take(h))
		return
	}
}

// ---- days of the week

const (
	aShort = `montags?|dienstags?|mittwochs?|donnerstags?|freitags?|samstags?|sonnabends?|sonntags?|mondays?|tuesdays?|wednesdays?|thursdays?|fridays?|saturdays?|sundays?`
	aBrief = aShort + `|mo|di|mi|do|fr|sa|so|mon|tue|wed|thu|fri|sat|sun`
)

var (
	saidSpan = said(`(?:von |from )?(` + aBrief + `)\.? ?(?:bis|-|–|to) ?(` + aBrief + `)\.?`)
	saidList = said(`(?:am |an |on )?(?:` + aBrief + `)\.?(?:(?:, ?| und | and | & |\+)(?:` + aBrief + `)\.?)+`)
	weekend  = said(`(?:am |an |on |the )?(?:wochenenden?|weekends?)`)
	saidOne  = said(`(?:am |an |on |immer |nur |jeden |every )?(` + aShort + `)`)
	briefDay = said(aBrief)
	firsts   = map[string]int{"so": 0, "su": 0, "mo": 1, "di": 2, "tu": 2, "mi": 3, "we": 3, "do": 4, "th": 4, "fr": 5, "sa": 6}
)

func weekday(s string) int { return firsts[strings.ToLower(s)[:2]] }

// weekdays reads "Montag bis Donnerstag", "Mo, Di und Do" and "freitags", 0 for Sunday. One day alone counts only
// by its full name: "so" and "do" are words of their own.
func (e *ear) weekdays() (l []int, h hit, ok bool) {
	if h, ok = e.find(saidSpan); ok {
		for x, end := weekday(h.g[0]), weekday(h.g[1]); ; x = (x + 1) % 7 {
			l = append(l, x)
			if x == end {
				return l, h, true
			}
		}
	}
	if h, ok = e.find(saidList); ok {
		for s := e.Words[h.a:h.b]; ; {
			m := briefDay.FindStringSubmatchIndex(s)
			if m == nil {
				return l, h, true
			}
			l = append(l, weekday(s[m[2]:m[3]]))
			s = s[m[3]:]
		}
	}
	if h, ok = e.find(weekend); ok {
		return []int{6, 0}, h, true
	}
	if h, ok = e.find(saidOne); ok {
		return []int{weekday(h.g[0])}, h, true
	}
	return nil, h, false
}

// fromMonday puts days of the week in their order, each once.
func fromMonday(l []int) []int {
	slices.SortFunc(l, func(a, b int) int { return (a+6)%7 - (b+6)%7 })
	return slices.Compact(l)
}

// ---- who

// colleague finds somebody who works here by their name, or by the part of it that only one of them has.
func (e *ear) colleague(field string) error {
	l, err := e.d.People()
	if err != nil {
		return err
	}
	l = slices.DeleteFunc(l, func(p hr.Card) bool { return p.Stage != "here" && p.Stage != "coming" })
	last := func(s string) string { return s[strings.LastIndex(s, " ")+1:] }
	var named []hit
	for _, part := range []func(string) string{func(s string) string { return s }, hr.First, last} {
		who, at, n := "", hit{}, 0
		for _, p := range l {
			name := part(p.Name)
			if len(name) < 2 {
				continue
			}
			if h, ok := e.find(said(`(?:für |an |for )?` + regexp.QuoteMeta(name) + `(?:'?s)?`)); ok {
				who, at, n = p.ID, h, n+1
				named = append(named, h)
			}
		}
		if n == 1 {
			e.Said(field, who, e.take(at))
			return nil
		}
	}
	for _, h := range named { // two of them: who is meant, somebody has to say
		e.take(h)
	}
	return nil
}

// about hears the name of whom the form is about anyway.
func (e *ear) about(person string) error {
	l, err := e.d.People()
	for _, p := range l {
		if p.ID == person {
			e.hear(said(regexp.QuoteMeta(p.Name)))
			e.hear(said(regexp.QuoteMeta(hr.First(p.Name))))
		}
	}
	return err
}

// ---- what is left

var (
	because = said(`(?:weil|wegen|aufgrund|because|due to)\s[^,;]+`)
	aPiece  = regexp.MustCompile(`[^,;]+`)
)

// why is the reason somebody gives: what stands behind "weil" or "wegen", or a part between commas from which
// nothing else was read.
func (e *ear) why(field string, pieces bool) {
	if q, ok := e.hear(because); ok {
		e.Said(field, upper(strings.TrimRight(q, " .!")), q)
		return
	}
	for _, m := range aPiece.FindAllIndex(e.left, -1) {
		s := strings.Trim(e.Words[m[0]:m[1]], " .!")
		if pieces && !slices.Contains(e.left[m[0]:m[1]], blot) && strings.Contains(s, " ") {
			e.take(hit{a: m[0], b: m[1]})
			e.Said(field, upper(s), s)
			return
		}
	}
}

func upper(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

var (
	front = said(`und|and|bitte|please|soll|sollen|wird|werden|bekommt|bekommen|kriegt|erhält|gets?|gib|give|zahl|zahle|pay|trag|trage|enter|hat|has|ist|is|arbeitet|works|verdient|earns|geht|es|er|sie|he|she|it|für|for|von|of|mit|with|am|ab|auf|im|in|an|zu|zum|zur|on|from|to|at|den|der|die|das|dem|the|a|ein|eine|einen|einmalig|brutto|davon|dann|noch|ich|i|wir|we|möchte|will|wants?|jetzt|nun|now|sofort|gilt|statt|gehalt|lohn|salary|nur|only|da|dort|nach`)
	back  = said(`und|and|bitte|please|für|for|von|of|mit|with|am|ab|auf|im|in|an|zu|zum|zur|on|from|to|at|den|der|die|das|dem|the|a|eintragen|ein|einmalig|brutto|aus|auszahlen|ausbezahlen|arbeiten|gearbeitet|worked|work|in der woche|a week|pro woche|die woche|wegen`)
)

// rest is what no rule understood, piece by piece, without the small words that hung on to what is gone.
func (e *ear) rest() (l []string) {
	for _, s := range strings.FieldsFunc(string(e.left), func(r rune) bool { return r == blot || r == ';' }) {
		for was := " "; was != s; {
			was = s
			s = strings.TrimFunc(s, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(`()"„“`, r)
			})
			if m := front.FindStringSubmatchIndex(s); m != nil && m[2] == 0 {
				s = s[m[3]:]
			}
			for at := 0; at < len(s); {
				m := back.FindStringSubmatchIndex(s[at:])
				if m == nil {
					break
				}
				if at+m[3] == len(s) {
					s = s[:at+m[2]]
					break
				}
				at += m[3]
			}
		}
		if len([]rune(s)) > 2 && strings.ContainsFunc(s, unicode.IsLetter) {
			l = append(l, s)
		}
	}
	return l
}

// reason keeps what is left as the reason, or as what it is called. sure: everything the form needs has been
// found, so these are the person's own words; else a model that reads along may know better.
func (e *ear) reason(field string, sure bool) {
	l := e.rest()
	if len(l) == 0 {
		return
	}
	text := upper(strings.Join(l, ", "))
	quote := slices.MaxFunc(l, func(a, b string) int { return len(a) - len(b) })
	if sure {
		e.Said(field, text, quote)
		e.left = nil
	} else {
		e.Guess(field, text, quote)
	}
}

// cents reads 3.300 and 14,60.
func cents(s string) int64 { n, _ := table.Cents(s); return n }
