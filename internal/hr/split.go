package hr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Known is someone a payslip can be for.
type Known struct{ ID, Name, Number, SocialNo string }

// Slip is the pages of one payslip in a longer paper, and whose they are.
type Slip struct {
	Pages  []int
	Person string // empty: a person has to look
	Guess  string // who it might be then
	Month  civil.Date
	Sums   []int64 // every amount on it, in cents
}

// A payslip carries the name, the social security number and the month (section 1 EBV).
var (
	socialNo = regexp.MustCompile(`\b\d{2} ?\d{6} ?[A-Z] ?\d{3}\b`)
	staffNo  = regexp.MustCompile(`(?i)\bpers(?:onal|\.)? ?-? ?(?:nummer|nr\.?|no\.?) ?:? ?(\d{1,8})\b`)
	amount   = regexp.MustCompile(`\d{1,3}(?:\.\d{3})+,\d{2}\b|\d+,\d{2}\b`)
	inWords  = regexp.MustCompile(`(?i)(\d{1,2}\. ?)?\b(januar|jänner|februar|märz|maerz|april|mai|juni|juli|august|september|oktober|november|dezember|january|february|march|may|june|july|october|december) (20\d\d)\b`)
	inDigits = regexp.MustCompile(`(^|[^\d.])(0?[1-9]|1[0-2]) ?[./] ?(20\d\d)\b`)
	pageOne  = regexp.MustCompile(`(?i)\b(?:seite|blatt|page):? ?1\b`)
	// What only the first page of a payslip says.
	opening = regexp.MustCompile(`(?i)gesamt-?brutto|brutto/netto|auszahlungsbetrag|(?:entgelt|gehalts|lohn|verdienst)abrechnung|payslip`)
)

var months = map[string]int{"januar": 1, "january": 1, "jänner": 1, "februar": 2, "february": 2, "märz": 3, "maerz": 3, "march": 3, "april": 4, "mai": 5, "may": 5, "juni": 6, "june": 6,
	"juli": 7, "july": 7, "august": 8, "september": 9, "oktober": 10, "october": 10, "november": 11, "dezember": 12, "december": 12}

// Split sorts the pages of a paper from the payroll office by person. It
// gives a page to someone only when the page says so itself: a payslip in the
// wrong hands is worse than one a person has to look at. Each entry of files
// is the pages of one file; the pages of a slip are counted through them all.
func Split(files [][]string, people []Known) []Slip {
	var pages []string
	starts := map[int]bool{}
	for _, f := range files {
		starts[len(pages)] = true
		pages = append(pages, f...)
	}
	read := make([]page, len(pages))
	names := make([]*regexp.Regexp, len(people))
	for i, p := range people {
		names[i] = nameIn(p.Name)
	}
	beside := map[string]map[string]bool{} // with whom a name shares its pages
	for i, s := range pages {
		read[i] = look(s, people, names)
		for _, p := range read[i].named {
			if len(read[i].named) > 1 {
				if beside[p] == nil {
					beside[p] = map[string]bool{}
				}
				beside[p][strings.Join(read[i].named, " ")] = true
			}
		}
	}
	// A name that stands beside one person here and another there is the
	// owner's in the letterhead, or a clerk's. It says nothing.
	for i := range read {
		read[i].named = slices.DeleteFunc(read[i].named, func(p string) bool { return len(beside[p]) > 1 })
	}
	var out []Slip
	var last page // the page the slip under way began with
	for i, p := range read {
		id, guess := p.whose(people)
		var now *Slip
		if len(out) > 0 {
			now = &out[len(out)-1]
		}
		own := id != "" || guess != "" || len(p.named) > 0 || p.stranger(now, people) || p.opens && last.opens || p.alike(last)
		if id != "" && now != nil && id == now.Person && (p.month.IsZero() || p.month == now.Month) && !p.first && p.text != last.text {
			own = false // the second page has the name again
		}
		if now != nil && !starts[i] && (!own || p.text == "") {
			now.Pages = append(now.Pages, i)
			now.Sums = append(now.Sums, p.sums...)
			if now.Month.IsZero() {
				now.Month = p.month
			}
			continue
		}
		last = p
		out = append(out, Slip{Pages: []int{i}, Person: id, Guess: guess, Month: p.month, Sums: p.sums})
	}
	for i := range out {
		slices.Sort(out[i].Sums)
		out[i].Sums = slices.Compact(out[i].Sums)
	}
	return out
}

type page struct {
	text     string
	named    []string // who is named on it
	numbered []string // whose personnel number stands on it
	numbers  []string
	social   []string
	month    civil.Date
	sums     []int64
	opens    bool
	first    bool
}

func look(s string, people []Known, names []*regexp.Regexp) page {
	s = strings.Join(strings.Fields(s), " ")
	p := page{text: s, opens: opening.MatchString(s), first: pageOne.MatchString(s), month: monthIn(s)}
	for _, m := range socialNo.FindAllString(s, -1) {
		p.social = append(p.social, strings.ReplaceAll(m, " ", ""))
	}
	for _, m := range staffNo.FindAllStringSubmatch(s, -1) {
		p.numbers = append(p.numbers, strings.TrimLeft(m[1], "0"))
	}
	plain := fold(s)
	for i, x := range people {
		if names[i] != nil && names[i].MatchString(plain) {
			p.named = append(p.named, x.ID)
		}
		if n := strings.TrimLeft(x.Number, "0"); n != "" && slices.Contains(p.numbers, n) {
			p.numbered = append(p.numbered, x.ID)
		}
	}
	for _, m := range amount.FindAllString(s, -1) {
		if n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "").Replace(m), 10, 64); err == nil && n > 0 {
			p.sums = append(p.sums, n)
		}
	}
	return p
}

// whose says who a page is for, or who it might be for.
func (p page) whose(people []Known) (id, guess string) {
	var social []string
	for _, x := range people {
		if n := strings.ReplaceAll(x.SocialNo, " ", ""); n != "" && slices.Contains(p.social, n) {
			social = append(social, x.ID)
		}
	}
	if len(social) == 1 { // nobody shares this number
		return social[0], ""
	}
	who := p.named
	if len(who) > 1 { // two of a name, or a clerk on the page
		who = slices.DeleteFunc(slices.Clone(who), func(id string) bool { return !slices.Contains(p.numbered, id) })
	}
	switch {
	case len(who) == 1:
		i := slices.IndexFunc(people, func(x Known) bool { return x.ID == who[0] })
		if len(p.social) > 0 && len(social) == 0 && people[i].SocialNo != "" {
			return "", who[0] // the number is someone else's
		}
		return who[0], ""
	case len(p.named) == 0 && len(p.numbered) == 1:
		return "", p.numbered[0] // the payroll office may count on its own
	}
	return "", ""
}

// stranger says that a page carries a number the slip before it does not.
func (p page) stranger(now *Slip, people []Known) bool {
	if now == nil {
		return true
	}
	i := slices.IndexFunc(people, func(x Known) bool { return x.ID == now.Person })
	if i < 0 {
		return len(p.social) > 0
	}
	return len(p.social) > 0 && !slices.Contains(p.social, strings.ReplaceAll(people[i].SocialNo, " ", ""))
}

// alike says that two pages are the same form filled in twice, so the second
// begins a slip of its own even if it names nobody known here.
func (p page) alike(o page) bool {
	words := func(s string) map[string]bool {
		out := map[string]bool{}
		for w := range strings.FieldsSeq(fold(s)) {
			if len(w) > 3 && strings.Trim(w, "0123456789") == w {
				out[w] = true
			}
		}
		return out
	}
	a, b, both := words(p.text), words(o.text), 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	return both > 4 && 3*both > 2*max(len(a), len(b))
}

// monthIn finds the month a payslip is about, and leaves the dates on it be.
func monthIn(s string) civil.Date {
	n := map[civil.Date]int{}
	var best civil.Date
	add := func(year string, month int) {
		y, _ := strconv.Atoi(year)
		d := civil.YearStart(y).AddMonths(month - 1)
		if n[d]++; best.IsZero() || n[d] > n[best] {
			best = d
		}
	}
	for _, m := range inWords.FindAllStringSubmatch(s, -1) {
		if m[1] == "" {
			add(m[3], months[strings.ToLower(m[2])])
		}
	}
	if best.IsZero() {
		for _, m := range inDigits.FindAllStringSubmatch(s, -1) {
			v, _ := strconv.Atoi(m[2])
			add(m[3], v)
		}
	}
	return best
}

var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "ł", "l", "ø", "o", "đ", "d", "ı", "i", "æ", "ae")

// fold writes text the way old payroll programs do, so that names meet:
// Müller, MUELLER and Mueller are one, and so are Łukasz and Lukasz.
func fold(s string) string {
	s = umlauts.Replace(strings.ToLower(norm.NFC.String(s)))
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// nameIn finds a name in folded text in the orders payslips write it: Tom
// Brandt, Brandt, Tom, with or without the names in between.
func nameIn(name string) *regexp.Regexp {
	w := strings.Fields(name)
	for len(w) > 0 && strings.HasSuffix(w[0], ".") { // Dr.
		w = w[1:]
	}
	if len(w) < 2 {
		return nil // one word is no name to go by
	}
	n := len(w) - 1
	orders := []string{}
	for _, o := range []string{strings.Join(w, " "), w[0] + " " + w[n], w[n] + " " + w[0], strings.Join(w[1:], " ") + " " + w[0], w[n] + " " + strings.Join(w[:n], " ")} {
		if o = regexp.QuoteMeta(fold(o)); !slices.Contains(orders, o) {
			orders = append(orders, o)
		}
	}
	return regexp.MustCompile(`(?:^| )(?:` + strings.Join(orders, "|") + `)(?: |$)`)
}
