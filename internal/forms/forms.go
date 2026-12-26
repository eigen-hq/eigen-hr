// Package forms is what HR's forms listen for: a sentence fills in who, how much, from when and why, and a person
// presses the button (kit/form). Numbers and days are read and counted by rules. A model gets only what no rule
// understood, and never the form with somebody's account and tax number.
package forms

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/words"
)

// Look runs a rule as who is signed in: it sees what they see.
type Look func(ctx context.Context, f func(d *hr.Do) error) error

// All are the forms that take a sentence.
func All(look Look) []form.Form {
	rules := func(f func(e *ear) error) func(context.Context, *form.Reading) error {
		return func(ctx context.Context, r *form.Reading) error {
			return look(ctx, func(d *hr.Do) error {
				e := listen(d, r)
				err := f(e)
				if len(e.rest()) == 0 && r.Left() != r.Words {
					r.Words = "" // all of it is understood, so no model is asked
				}
				return err
			})
		}
	}
	past := func(said string, today time.Time) (any, bool) {
		if l := form.Past(said, today); len(l) > 0 {
			return l[0].First, true
		}
		return nil, false
	}
	length := func(said string, _ time.Time) (any, bool) {
		if l := form.Lengths(said); len(l) > 0 {
			return l[0].Minutes, true
		}
		return nil, false
	}
	return []form.Form{
		{Name: "extra", About: "Something that comes with somebody's pay once.", Rules: rules(extra), Fields: []form.Field{
			{Name: "cents", About: "how much money", As: form.Cents},
			{Name: "title", About: "what it is for, a few words, without the name and the amount"},
		}},
		{Name: "terms", About: "What is to hold for somebody at work from a day on: hours, days, pay.", Rules: rules(terms), Fields: []form.Field{
			{Name: "since", About: "the first day it holds", As: form.From},
			{Name: "until", About: "the last day of a contract with an end", As: form.Until},
			{Name: "pay", About: "the new pay as they said it, never how much it grows", As: form.Cents},
			{Name: "why", About: "why it changes, a few words"},
		}},
		{Name: "day", About: "How somebody's working day was.", Rules: rules(told), Fields: []form.Field{
			{Name: "note", About: "what is worth a note about the day, without times and projects"},
		}},
		{Name: "shift", About: "One more shift in the plan.", Rules: rules(shift)},
		{Name: "fix", About: "Hours somebody's time account lacks or has too many of.", Rules: rules(fix), Fields: []form.Field{
			{Name: "minutes", About: "how long", As: length},
			{Name: "day", About: "the day it was", As: past},
			{Name: "why", About: "why, in words the person reads"},
		}},
		{Name: "details", About: "How somebody who works here is reached and where they live.", Rules: rules(details), Fields: []form.Field{
			{Name: "street", About: "street and number"},
			{Name: "town", About: "postcode and town"},
			{Name: "from", About: "the first day it holds", As: form.From},
		}},
		{Name: "facts", About: "What the payroll needs.", Rules: rules(facts)}, // no fields: no model reads an account
		{Name: "end", About: "Somebody leaves.", Rules: rules(end), Fields: []form.Field{
			{Name: "last", About: "their last day at work", As: form.Until},
			{Name: "arrives", About: "the day the notice arrived", As: past},
		}},
		{Name: "closing", About: "Days on which the whole company is closed.", Rules: rules(closing), Fields: []form.Field{
			{Name: "first", About: "the first day", As: form.From},
			{Name: "last", About: "the last day", As: form.Until},
			{Name: "name", About: "what the occasion is called, one or two words"},
		}},
		{Name: "times", About: "When somebody cannot work.", Rules: rules(times)},
	}
}

var (
	minus    = said(`minus|abziehen|abzug|weniger|zu ?viel|weg|runter|deduct|less|take off|too much`)
	plus     = said(`plus|dazu|mehr|extra|gutschreiben|zu wenig|fehlt|fehlen|fehlten|länger|add|more|missing|longer`)
	saidOver = said(`(\d{1,3}(?:[.,]\d{1,2})?) (überstunden|mehrstunden|plusstunden|hours of overtime|overtime hours)`)
	saidBare = said(`(\d{2,5}(?:[.,]\d{1,2})?)`)
)

// extra is a one-off with the pay: for whom, how much money or how many hours, and what for.
func extra(e *ear) error {
	if err := e.colleague("person"); err != nil {
		return err
	}
	_, off := e.hear(said(`abziehen|abzug|deduct|take off`))
	if s, ok := e.money(); ok {
		if off {
			s.cents = -s.cents
		}
		q := e.take(s.hit)
		e.Said("what", "money", q)
		e.Said("cents", s.cents, q)
	} else if h, ok := e.find(saidOver); ok {
		q := e.take(h)
		e.Said("what", "time", q)
		e.Said("minutes", int(math.Round(number(h.g[0])*60)), q)
		e.Said("title", upper(h.g[1]), q)
	} else if n, h, ok := e.length(); ok {
		q := e.take(h)
		e.Said("what", "time", q)
		e.Said("minutes", n, q)
	} else if h, ok := e.find(saidBare); ok { // "Tom 500": most likely money
		q := e.take(h)
		e.Guess("what", "money", q)
		e.Guess("cents", cents(h.g[0]), q)
	}
	e.reason("title", e.Knows("what") && e.Knows("person"))
	return nil
}

var (
	howMany   = map[string]int{"ein": 1, "einem": 1, "one": 1, "zwei": 2, "two": 2, "drei": 3, "three": 3, "vier": 4, "four": 4, "fünf": 5, "five": 5, "sechs": 6, "six": 6}
	saidDaily = said(`(?:an |auf |on |bei )?(\d|einem|zwei|drei|vier|fünf|sechs|one|two|three|four|five|six) (?:arbeitstage?n?|tage?n?|days?)(?: (?:die|in der|pro|je|a|per) (?:woche|week))?`)
	saidWeek  = said(`(um |by |auf |to |je |jeweils |each )?(\d{1,2}(?:[.,]\d{1,2})?)[ -]?(?:wochenstunden|stunden|std\.?|h|hours?)(?:[ -]?woche| (?:die|in der|pro|je|a|per) (?:woche|week)|[ -]week)?( (?:am|pro|je|per|a) (?:tag|day)| täglich| daily)?( mehr| weniger| more| less)?`)
	saidOnto  = said(`(?:stunden|arbeitszeit|hours)(?: pro woche| in der woche| a week)? (?:auf|to) (\d{1,2}(?:[.,]\d{1,2})?)`)
	saidNow   = said(`ab sofort|sofort|immediately|right away|from now on`)
	saidUp    = said(`\pL*erhöhung|\pL*erhöhen|erhöht|anheben|angehoben|aufstocken|aufgestockt|raise|raised|increase|rise|mehr|more`)
	saidDown  = said(`senken|gesenkt|kürzen|gekürzt|kürzung|reduzieren|reduziert|reduzierung|verringern|cut|reduce|weniger|less`)
	saidGross = said(`(?:auf |to )?(\d{1,3}(?:[. ]\d{3})+(?:,\d{1,2})?|\d{3,5}(?:[.,]\d{1,2})?) (?:brutto|gross)`)
	saidWork  = said(`\pL*teilzeit|teilzeitstelle|stelle|arbeitet|arbeiten|arbeitszeit|arbeitsstunden|stunden|part[ -]?time|works?|working|position`)
	saidMoney = said(`gehalt|lohn|\pL*erhöhung|erhöhen|verdient|bekommt|mehr|weniger|raise|pay|salary|more|less`)
	saidStuff = said(`gehalt|lohn|stunden|arbeitszeit|vertrag|verlängern|verlängert|verlängerung|teilzeit|stelle|brutto|jetzt|nun|nur|noch|rückwirkend|möchte|arbeiten|arbeitet|tag|täglich|\pL*erhöhung|erhöhen|erhöht|senken|reduzieren|reduziert|aufstocken|pay|salary|hours|contract|extend|raise|works?`)
	saidFull  = said(`vollzeit|full[ -]?time`)
	saidLeave = said(`(\d{1,2}(?:[.,]5)?) (?:tage? urlaub|urlaubstage?|days? of leave)`)
	saidFixed = said(`befristet|fixed[ -]?term`)
	saidOpen  = said(`unbefristet|permanent|entfristet`)
	saidPaid  = said(`(?:gehalt|lohn|verdienst|pay|salary)(?: auf| to| von| of|:)? (\d{1,3}(?:[. ]\d{3})+(?:,\d{1,2})?|\d+(?:[.,]\d{1,2})?)`)
	saidFree  = said(`(?:hat |ist |immer )?(?:frei|nicht|off|not)`)
)

// terms is what holds from a day on. "200 Euro mehr" and "5 Prozent mehr" are counted from what holds now, by the
// program.
func terms(e *ear) error {
	now, err := e.d.Agreed(strings.TrimPrefix(e.About, "person/"))
	if err != nil {
		return err
	}
	if h, ok := e.find(saidLeave); ok {
		e.Said("leave", number(h.g[0]), e.take(h))
	}
	var had []int
	for x, m := range now.Week {
		if m > 0 {
			had = append(had, x)
		}
	}
	had = fromMonday(had)
	if h, ok := e.find(saidDaily); ok {
		n := howMany[strings.ToLower(h.g[0])]
		if n == 0 {
			n, _ = strconv.Atoi(h.g[0])
		}
		// Which days, nobody said: the first of those there are, and the next ones after them.
		days := slices.Clone(had[:min(n, len(had))])
		for x := 1; len(days) < n && n <= 7; x++ {
			if !slices.Contains(days, x%7) {
				days = append(days, x%7)
			}
		}
		if q := e.take(h); n > 0 && n <= 7 {
			e.Said("days", fromMonday(days), q)
		}
	} else if l, h, ok := e.weekdays(); ok {
		q := e.take(h)
		if _, off := e.hear(saidFree); off {
			l = slices.DeleteFunc(slices.Clone(had), func(x int) bool { return slices.Contains(l, x) })
		}
		if len(l) > 0 {
			e.Said("days", fromMonday(l), q)
		}
	}
	_, up := e.find(saidUp)
	_, down := e.find(saidDown)
	way := map[bool]int{true: 1, false: -1}[up]
	// Money before hours: "15 Euro die Stunde" is pay.
	if x, ok := e.money(); ok {
		q := e.take(x.hit)
		if x.turn == 0 && up != down && x.pre != "auf" && x.pre != "to" && (x.pre == "um" || x.pre == "by" || x.cents*2 < now.Pay) {
			x.turn = way // "um 200 Euro erhöhen", "Gehaltserhöhung 200 Euro"
		}
		if x.turn == 0 {
			e.Said("pay", x.cents, q)
			if x.per != "" {
				e.Said("per", x.per, q)
			}
		} else if now.Pay > 0 {
			e.Said("pay", now.Pay+int64(x.turn)*x.cents, q)
		}
	} else if h, ok := e.find(saidGross); ok {
		e.Said("pay", cents(h.g[0]), e.take(h))
	}
	if err := perCent(e, now); err != nil {
		return err
	}
	if h, ok := e.find(saidPaid); ok {
		e.Said("pay", cents(h.g[0]), e.take(h))
	}
	if h, ok := e.find(saidWeek); ok {
		n, turn := int(math.Round(number(h.g[1])*60)), 0
		switch w := strings.TrimSpace(strings.ToLower(h.g[3])); {
		case w == "mehr" || w == "more":
			turn = 1
		case w != "":
			turn = -1
		case strings.HasPrefix(strings.ToLower(h.g[0]), "um") || strings.HasPrefix(strings.ToLower(h.g[0]), "by"):
			if turn = way; up == down {
				n = 0 // by five hours, but which way?
			}
		}
		if turn != 0 && n > 0 {
			n = now.Week.Weekly() + turn*n
		} else if first := strings.ToLower(h.g[0]); h.g[2] != "" || strings.HasPrefix(first, "je") || first == "each " {
			days := len(had)
			if l, ok := e.Get("days").([]int); ok {
				days = len(l)
			}
			n *= days
		}
		if n > 0 && n <= 60*60 {
			e.Said("weekly", n, e.take(h))
		}
	} else if h, ok := e.find(saidOnto); ok {
		if n := int(math.Round(number(h.g[0]) * 60)); n > 0 && n <= 60*60 {
			e.Said("weekly", n, e.take(h))
		}
	} else if h, ok := e.find(saidFull); ok {
		s, err := e.d.Settings()
		if err != nil {
			return err
		}
		e.Said("weekly", s.Weekly, e.take(h))
	}
	if q, ok := e.hear(saidFixed); ok {
		e.Said("kind", "fixed", q)
	} else if q, ok := e.hear(saidOpen); ok {
		e.Said("kind", "open", q)
	}
	for range 2 {
		x, ok := e.day(nearest)
		if !ok {
			break
		}
		if x.until() {
			e.Said("until", x.last, e.take(x.hit))
		} else {
			e.Said("since", x.first, e.take(x.hit))
		}
	}
	if q, ok := e.hear(saidNow); ok {
		e.Said("since", e.today, q)
	}
	e.why("why", false)
	if err := e.about(now.Person); err != nil {
		return err
	}
	for range 8 {
		e.hear(saidStuff)
	}
	return nil
}

// perCent reads per cent: of the working week ("Teilzeit 80 Prozent"), or on top of the pay and off it ("3 Prozent
// mehr Gehalt"). Where nothing says which, neither is read.
func perCent(e *ear, now hr.Terms) error {
	l := form.Percents(string(e.left))
	if len(l) == 0 {
		return nil
	}
	h, pre := e.around(l[0].Where(), len(l[0].Quote))
	a, b := strings.LastIndexAny(e.Words[:h.a], ",;")+1, len(e.Words)
	if i := strings.IndexAny(e.Words[h.b:], ",;"); i >= 0 {
		b = h.b + i
	}
	part := e.Words[a:b]
	turn, share := 0, l[0].Value/100
	if m := moreOf.FindSubmatchIndex(e.left[h.b:]); m != nil {
		if turn = 1; saidDown.Match(e.left[h.b : h.b+m[3]]) {
			turn = -1
		}
		h.b += m[3]
	} else if saidWork.MatchString(part) || pre == "auf" && !saidMoney.MatchString(part) {
		s, err := e.d.Settings()
		if err == nil && share > 0 && share <= 1 {
			e.Said("weekly", int(math.Round(float64(s.Weekly)*share)), e.take(h))
		}
		return err
	} else if saidMoney.MatchString(part) {
		if turn = 1; saidDown.MatchString(part) {
			turn = -1
		}
	}
	if turn != 0 && now.Pay > 0 {
		e.Said("pay", int64(math.Round(float64(now.Pay)*(1+float64(turn)*share))), e.take(h))
	}
	return nil
}

// booked is time on a project. Without minutes it is what is left of the day.
type booked struct {
	Project string `json:"project"`
	Minutes int    `json:"minutes,omitempty"`
}

var saidRest = said(`(?:den )?rest|(?:den )?ganze[rn]? tag|the rest|alles|den ganzen tag|ganztägig|all of it|the whole day|davon|of it`)

var saidNone = said(`(?:gar |überhaupt )?nicht gearbeitet|hatte frei|frei gehabt|did not work|didn't work`)

// told is a day as it was: from when to when, the break, and what went into which project. about is whose day it
// is and which one: me/2026-12-21.
func told(e *ear) error {
	e.pause("break")
	work := []stretch{}
	quote := ""
	for range 4 {
		x, h, ok := e.hours()
		if !ok || x.To < x.From {
			break
		}
		work = append(work, x)
		if q := e.take(h); quote == "" {
			quote = q
		}
	}
	if q, ok := e.hear(saidNone); ok && len(work) == 0 {
		e.Said("work", work, q)
		e.Said("lines", []booked{}, q)
		return nil
	}
	if len(work) == 0 {
		if err := e.oneEnd(&work, &quote); err != nil {
			return err
		}
	}
	if len(work) > 0 {
		e.Said("work", work, quote)
	}
	projects, err := e.d.Projects(false)
	if err != nil {
		return err
	}
	lines := []booked{}
	quote = ""
	for _, p := range projects {
		at, ok := hit{}, false
		for _, name := range []string{p.Name, p.Number, p.Customer} {
			// A customer with several projects does not say which one.
			if len(name) < 3 || name == p.Customer && slices.ContainsFunc(projects, func(o hr.Project) bool { return o.ID != p.ID && o.Customer == name }) {
				continue
			}
			if at, ok = e.find(said(`(?:für |auf |an |am |beim? |for |on )?` + regexp.QuoteMeta(name))); ok {
				break
			}
		}
		if !ok {
			continue
		}
		b, q := booked{Project: p.ID}, e.take(at)
		if n, h, ok := e.beside(at); ok {
			b.Minutes, q = n, e.take(h)
		}
		if quote == "" {
			quote = q
		}
		lines = append(lines, b)
	}
	if len(lines) > 0 {
		for range 2 {
			e.hear(saidRest)
		}
		e.Said("lines", lines, quote)
	}
	if _, _, long := e.length(); !long || len(work) > 0 { // "10 Stunden gearbeitet" is no note: from when to when?
		e.reason("note", len(work) > 0 || len(lines) > 0)
	}
	return nil
}

// oneEnd is "bis 18 Uhr" or "erst ab 9": the other end stays as the day has it.
func (e *ear) oneEnd(work *[]stretch, quote *string) error {
	a, h, from := e.clock(saidFrom)
	if from {
		*quote = e.take(h)
	}
	b, h, to := e.clock(saidTill)
	if to {
		*quote = e.take(h)
	}
	who, day, _ := strings.Cut(e.About, "/")
	at, err := civil.Parse(day)
	if !from && !to || err != nil {
		return nil
	}
	s, err := e.d.Days(who, civil.Span{From: at, To: at}, nil)
	if err != nil || len(s.Days) == 0 {
		return err
	}
	has := s.Days[0].Work
	if p := s.Days[0].Proposed; p != nil && len(has) == 0 {
		has = p.Work
	}
	l := []stretch{}
	for _, w := range has {
		l = append(l, stretch{w.From, w.To})
	}
	if len(l) == 0 {
		if !from || !to {
			*quote = ""
			return nil
		}
		l = []stretch{{a, b}}
	}
	if from {
		l[0].From = a
	}
	if to {
		l[len(l)-1].To = b
	}
	for _, w := range l {
		if w.To <= w.From {
			return nil
		}
	}
	*work = l
	return nil
}

// beside is the length of time that stands next to a place: right before it ("3 Stunden für Neue Rezepte"), else
// right after it ("Neue Rezepte 3 Stunden").
func (e *ear) beside(at hit) (int, hit, bool) {
	near := func(a, b int) bool { return a <= b && b-a < 16 && !strings.ContainsAny(e.Words[a:b], ",;") }
	all := form.Lengths(string(e.left))
	for _, x := range all {
		if h := (hit{a: x.Where(), b: x.Where() + len(x.Quote)}); near(h.b, at.a) {
			return x.Minutes, h, true
		}
	}
	for _, x := range all {
		if h := (hit{a: x.Where(), b: x.Where() + len(x.Quote)}); near(at.b, h.a) {
			return x.Minutes, h, true
		}
	}
	return 0, hit{}, false
}

// shift is one more shift: the day in the week the plan shows (about: week/2026-12-28), from when to when, and who.
func shift(e *ear) error {
	if err := e.colleague("person"); err != nil {
		return err
	}
	week, err := civil.Parse(strings.TrimPrefix(e.About, "week/"))
	if h, ok := e.find(saidOne); ok && err == nil {
		e.Said("day", week.Monday().Add((weekday(h.g[0])+6)%7), e.take(h))
	} else if x, ok := e.day(ahead); ok {
		e.Said("day", x.first, e.take(x.hit))
	}
	e.pause("break")
	if x, h, ok := e.hours(); ok {
		q := e.take(h)
		e.Said("from", x.From, q)
		e.Said("to", x.To, q)
		return nil
	}
	if n, h, ok := e.clock(saidFrom); ok {
		e.Said("from", n, e.take(h))
	}
	if n, h, ok := e.clock(saidTill); ok {
		e.Said("to", n, e.take(h))
	}
	return nil
}

var saidSpell = said(`(\d{1,2}):(\d{2})(?: ?h| stunden| hours)?`)

// fix puts an hours account right: how much, to which side, on which day, and why.
func fix(e *ear) error {
	n, h, ok := e.length()
	if x, short := e.find(saidSpell); !ok && short {
		m, _ := strconv.Atoi(x.g[1])
		n, h, ok = int(number(x.g[0]))*60+m, x, true
	}
	if ok {
		q := e.take(h)
		if m, off := e.hear(minus); off {
			e.Said("more", false, m)
		} else {
			e.hear(plus)
			e.Said("more", true, q)
		}
		e.Said("minutes", n, q)
	}
	if x, ok := e.day(behind); ok {
		e.Said("day", x.first, e.take(x.hit))
	}
	e.why("why", true)
	return nil
}

var (
	saidTown   = said(`(\d{5}) (\p{Lu}[\pL.\-]+(?: (?:(?:am|an der|im|in der|ob der|bei|vor der|unter) )?\p{Lu}[\pL.\-]*){0,2})`)
	saidStreet = said(`(?:in die |in der |in den |ins |nach |zur |zum |to |at )?((?:(?:am|an der|an den|auf dem|auf der|im|unter den|alte[rns]?|neue[rns]?|große[rns]?|kleine[rns]?) )?\pL[\pL.'\-]*(?: \pL[\pL.'\-]*)? \d{1,4} ?[a-z]?(?:[-/]\d{1,4}[a-z]?)?)`)
	aWay       = regexp.MustCompile(`(?i)(?:stra(?:ß|ss)e|str\.|weg|platz|allee|gasse|ring|damm|ufer|chaussee|steig|hof|markt|berg|pfad|zeile|graben|feld|linden|wall|park|street|road|lane) \d`)
	saidBorn   = said(`geboren|geburtstag|geb\.|born|birthday`)
	saidHere   = said(`jetzt|nun|ab sofort|sofort|now|seit heute`)
	saidMoves  = said(`zieht um|zieht|umzug|umgezogen|neue anschrift|neue adresse|anschrift|adresse|wohnt|moves?|new address|address|lives`)
	saidNumber = said(`(?:personalnummer|staff number):? ?(\d{1,10})`)
	saidOwn    = said(`private?|neue|new|telefon|handy|mobil|nummer|\pL*nummer|phone|mobile|number|mail|e-mail`)
)

// details are how somebody is reached and where they live, and from when it holds.
func details(e *ear) error {
	for _, m := range form.Mails(e.Words) {
		e.Said("ownMail", m, m)
		e.hear(said(regexp.QuoteMeta(m)))
	}
	if err := e.about(strings.TrimPrefix(e.About, "person/")); err != nil {
		return err
	}
	for range 3 {
		e.hear(saidHere)
	}
	if h, ok := e.find(saidNumber); ok {
		e.Said("number", h.g[0], e.take(h))
	}
	if h, ok := e.find(saidTown); ok {
		e.Said("town", h.g[0]+" "+h.g[1], e.take(h))
	}
	for _, p := range form.Phones(string(e.left), e.Today) {
		e.Said("phone", p.Number, p.Number)
		if i := strings.Index(string(e.left), p.Number); i >= 0 {
			e.take(hit{a: i, b: i + len(p.Number)})
		}
	}
	// The day before the street: "zum 1. Februar" has a word and a number as well.
	if _, born := e.hear(saidBorn); born {
		if x, ok := e.day(behind); ok {
			e.Said("born", x.first, e.take(x.hit))
		}
	} else if x, ok := e.day(ahead); ok && x.first.After(e.today) {
		e.Said("from", x.first, e.take(x.hit))
	}
	e.hear(saidMoves)
	if h, ok := e.find(saidStreet); ok {
		if s := e.Words[h.a:h.b]; e.Knows("town") || aWay.MatchString(s) {
			street := []rune(strings.TrimSpace(h.g[0]))
			e.Said("street", strings.ToUpper(string(street[:1]))+string(street[1:]), e.take(h))
		}
	}
	for range 3 {
		e.hear(saidOwn)
	}
	return nil
}

var (
	saidIBAN    = said(`(?:iban:? ?)?([a-z]{2}\d{2}(?: ?[\da-z]{4}){3,7}(?: ?[\da-z]{1,3})?)`)
	saidTax     = said(`(?:(?:steuer-?id(?:entifikationsnummer)?|steuernummer|tax (?:id|number)):? ?)?(\d{2} ?\d{3} ?\d{3} ?\d{3})`)
	saidSocial  = said(`(?:(?:sozialversicherungsnummer|sv-nummer|rentenversicherungsnummer|social security number):? ?)?(\d{2} ?\d{6} ?[a-z] ?\d{3})`)
	saidPrivate = said(`privat (?:kranken)?versichert|privately insured`)
	saidInsurer = said(`(?:krankenkasse:? |(?:kranken)?versichert bei (?:der )?|(?:wechselt |geht )?(?:zur|bei der) |health insurance:? )?((?:tk|techniker(?: krankenkasse)?|barmer|dak(?:-gesundheit)?|aok(?: (?:plus|nordost|nordwest|bayern|hessen|niedersachsen|baden-württemberg|rheinland(?:/hamburg)?|sachsen-anhalt|bremen(?:/bremerhaven)?))?|ikk(?: (?:classic|gesund plus|südwest|brandenburg und berlin|die innovationskasse))?|kkh|hkk|bkk(?: [\pL-]+)?|hek|knappschaft|sbk|viactiv|mobil krankenkasse|pronova bkk))`)
)

// facts are what only the payroll needs. No model reads them.
func facts(e *ear) error {
	for _, x := range []struct {
		name string
		re   *regexp.Regexp
	}{{"iban", saidIBAN}, {"socialNo", saidSocial}, {"taxId", saidTax}, {"insurer", saidInsurer}} {
		if h, ok := e.find(x.re); ok {
			v := h.g[0]
			if x.name != "insurer" {
				v = strings.ToUpper(strings.ReplaceAll(v, " ", ""))
			}
			e.Said(x.name, v, e.take(h))
		}
	}
	if q, ok := e.hear(saidPrivate); ok {
		e.Said("privateInsured", true, q)
	}
	if x, ok := e.day(ahead); ok && x.first.After(e.today) {
		e.Said("from", x.first, e.take(x.hit))
	}
	return nil
}

var (
	saidWeQuit   = said(`wir (?:haben )?(?:\pL+ )?(?:zum .{3,20} )?(?:ge)?kündig(?:en|t)|we (?:give|gave) notice|we let \pL+ go`)
	saidTogether = said(`aufhebungsvertrag|gemeinsam|einvernehmlich|im guten|(?:gemeinsam )?vereinbart|mutual(?:ly)?|both agree|we agreed`)
	saidQuit     = said(`(?:hat )?(?:selbst )?gekündigt|kündigt|kündigung|gave notice|gives notice|quits?|resign(?:s|ed)?`)
	saidLastDay  = said(`letzter (?:arbeits)?tag(?: ist)?(?: der)?|last day(?: is)?`)
)

// end is a last day: who gave notice, when it arrived, and another last day where one was agreed.
func end(e *ear) error {
	_, last := e.hear(saidLastDay)
	for range 2 {
		x, ok := e.day(nearest)
		if !ok {
			break
		}
		q := e.take(x.hit)
		if last || x.until() || x.pre == "zum" || x.pre == "for" || x.first.After(e.today.Add(1)) {
			e.Said("last", x.last, q) // "zum März" is the end of it, "zum 1. März" that day
			last = false
		} else {
			e.Said("arrives", x.first, q)
		}
	}
	if q, ok := e.hear(saidTogether); ok {
		e.Said("by", "", q)
	} else if q, ok := e.hear(saidWeQuit); ok {
		e.Said("by", "company", q)
	} else if q, ok := e.hear(saidQuit); ok {
		e.Said("by", "person", q)
	}
	return nil
}

var (
	saidBetween = said(`zwischen (?:den jahren|weihnachten und neujahr|weihnachten und silvester)|between christmas and new year(?:'?s)?`)
	saidShut    = said(`wir haben|wir machen|haben wir|machen wir|zu|geschlossen|betriebsferien|betriebsurlaub|schließen|we are|we're|closed|we close|shut|wegen|bis|to|until|eine|zwei|drei|wochen?|weeks?|kw \d+|von|vom|from`)
)

// closing is when the company shuts, and what people here call it.
func closing(e *ear) error {
	if h, ok := e.find(saidBetween); ok {
		q, first := e.take(h), civil.Of(e.today.Year(), 12, 27)
		if !first.After(e.today) {
			first = civil.Of(e.today.Year()+1, 12, 27)
		}
		e.Said("first", first, q)
		e.Said("last", civil.YearEnd(first.Year()), q)
		e.Said("name", words.T{De: "Weihnachten", En: "Christmas"}.Both(), q)
	} else if w, err := e.d.When(hr.Ask{}, e.Words); err == nil {
		var quote string
		for range 3 {
			if x, ok := e.day(ahead); ok {
				if q := e.take(x.hit); quote == "" {
					quote = q
				}
			}
		}
		if quote == "" {
			quote = e.Words
		}
		e.Said("first", w.First, quote)
		e.Said("last", w.Last, quote)
		if quote == e.Words {
			e.left = nil // the whole sentence says when
		}
	}
	for range 6 {
		e.hear(saidShut)
	}
	e.reason("name", e.Knows("first"))
	return nil
}

var (
	saidNot      = said(`gar nicht|geht nicht|kann (?:ich )?nicht|nicht|nie|cannot|can't|not at all|not|never|geht es|kann ich|immer|always|jede woche|every week`)
	saidOnlyTill = said(`(?:nur|höchstens|only) (?:bis|until|till) ` + aClock)
	saidOnlyFrom = said(`(?:nur|erst|frühestens|only|not before|nicht vor|vor|before)(?: (?:ab|um|from|at))? ` + aClock)
	saidAfter    = said(`(?:ab|nach|from|after) ` + aClock)
	saidNoon     = said(`(vormittags?|morgens|nachmittags?|abends|mornings?|afternoons?|evenings?)`)
)

// block is a part of the week somebody cannot work in, as keepTimes takes it.
type block struct {
	Weekday int `json:"weekday"`
	From    int `json:"from"`
	To      int `json:"to"`
}

// times are when somebody cannot work, every week: "freitags ab 14 Uhr nicht". A date is one day only.
func times(e *ear) error {
	type days struct {
		l []int
		hit
	}
	var all []days
	if x, ok := e.day(ahead); ok && dated.MatchString(e.Words[x.a:x.b]) {
		e.Said("day", x.first, e.take(x.hit))
		e.hear(saidNot)
		return nil
	}
	whole := slices.Clone(e.left)
	for range 7 {
		l, h, ok := e.weekdays()
		if !ok {
			break
		}
		e.take(h)
		all = append(all, days{l, h})
	}
	if len(all) == 0 {
		return nil
	}
	slices.SortFunc(all, func(a, b days) int { return a.a - b.a })
	out := []block{}
	for i, x := range all {
		end := len(e.Words)
		if i+1 < len(all) {
			end = all[i+1].a
		}
		// What stands behind a day, up to the next one, is about it.
		part := &ear{Reading: &form.Reading{In: form.In{Words: e.Words[x.b:end]}}, left: slices.Clone(whole[x.b:end])}
		b := block{To: 1440}
		if s, h, ok := part.hours(); ok {
			b.From, b.To = s.From, s.To
			part.take(h)
		} else if n, h, ok := part.clock(saidOnlyTill); ok {
			b.From = n
			part.take(h)
		} else if n, h, ok := part.clock(saidOnlyFrom); ok {
			b.To = n
			part.take(h)
		} else if n, h, ok := part.clock(saidAfter); ok {
			b.From = n
			part.take(h)
		} else if n, h, ok := part.clock(saidTill); ok {
			b.To = n
			part.take(h)
		} else if h, ok := part.find(saidNoon); ok {
			switch s := strings.ToLower(part.take(h)); s[0] {
			case 'v', 'm':
				b.To = 720
			case 'e':
				b.From = 1020
			default:
				if b.From = 720; strings.HasPrefix(s, "ab") {
					b.From = 1020
				}
			}
		}
		for range 3 {
			part.hear(saidNot)
		}
		if slices.ContainsFunc(part.left, func(c byte) bool { return c >= '0' && c <= '9' }) {
			return nil // a time that was not understood is no whole day
		}
		if b.From >= 60 && b.From < 360 && !early.MatchString(e.Words[x.b:end]) {
			b.From += 720 // nobody says about the night that they cannot work then: "ab halb 3" is in the afternoon
			if b.To < b.From {
				b.To += 720
			}
		}
		copy(e.left[x.b:end], part.left)
		for _, d := range x.l {
			b.Weekday = d
			out = append(out, b)
		}
	}
	e.Said("times", out, strings.TrimSpace(e.Words[all[0].a:all[0].b]))
	return nil
}

func number(s string) float64 {
	n, _ := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	return n
}
