package hr

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// What makes an ad fair and easy to find, by rule: pay as a range in numbers, told before the first
// talk (Art. 5 (1) of directive (EU) 2023/970, in Germany recommended until it is law there), no
// question about past pay (Art. 5 (2)), and the facts search engines for jobs ask for.

// PayRange is what a job pays, in cents.
type PayRange struct {
	From int64  `json:"payFrom,omitempty" jsonschema:"the least it pays before tax, in cents"`
	To   int64  `json:"payTo,omitempty" jsonschema:"the most it pays, in cents; the same as payFrom for one amount"`
	Per  string `json:"payPer,omitempty" jsonschema:"hour, month or year"`
}

const sum = `(\d{1,3}(?:[., ]\d{3})+|\d+)(?:[.,](\d{1,2}))?`

var (
	payRange = regexp.MustCompile(`(?i)(?:von\s+|zwischen\s+|between\s+|from\s+)?(?:€\s*)?` + sum + `\s*(?:€|euro|eur)?\s*(?:bis|und|to|and|-|–)\s*(?:zu\s+)?(?:€\s*)?` + sum + `\s*(?:€|euros?|eur)?`)
	payOne   = regexp.MustCompile(`(?i)(ab\s+|from\s+)?(?:€\s*` + sum + `|` + sum + `\s*(?:€|euros?|eur))`)
	payPer   = regexp.MustCompile(`(?i)^\s*(?:brutto\s*)?(?:(?:im|pro|je|in der|die|den|das|an?|per|/)\s*)?(stunde|stündlich|std\.?|hourly|hour|h|monatlich|monat|monthly|month|jährlich|jahr|yearly|annually|year)?\b\s*(?:brutto)?[\s,;.]*`)
	// A pay for a week, a day or a shift is none an ad has numbers for: it stays in words.
	payOther = regexp.MustCompile(`(?i)^\s*(?:brutto\s*)?(?:(?:pro|je|in der|am|die|den|an?|per|/)\s*)?(?:woche|wöchentlich|tag|täglich|schicht|quartal|week|day|dai|shift)`)
)

func cents(whole, part string) int64 {
	n, _ := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "").Replace(whole), 10, 64)
	for len(part) < 2 {
		part += "0"
	}
	c, _ := strconv.ParseInt(part, 10, 64)
	return n*100 + c
}

// readPay finds the range in words such as "3.000 bis 3.300 Euro im Monat, plus Zuschläge" and
// gives back what else they say. Without an amount all of it comes back.
func readPay(s string) (p PayRange, rest string) {
	at, open := payRange.FindStringSubmatchIndex(s), false
	sub := func(i int) string {
		if at[2*i] < 0 {
			return ""
		}
		return s[at[2*i]:at[2*i+1]]
	}
	if at != nil {
		p.From, p.To = cents(sub(1), sub(2)), cents(sub(3), sub(4))
	} else if at = payOne.FindStringSubmatchIndex(s); at != nil {
		open = sub(1) != ""
		p.From = max(cents(sub(2), sub(3)), cents(sub(4), sub(5)))
		if !open {
			p.To = p.From
		}
	}
	if at == nil || p.From == 0 || !open && p.To < p.From {
		return PayRange{}, s
	}
	tail := s[at[1]:]
	if payOther.MatchString(tail) {
		return PayRange{}, s
	}
	word := payPer.FindStringSubmatch(tail)
	switch w := strings.ToLower(word[1]); {
	case strings.HasPrefix(w, "st"), strings.HasPrefix(w, "h"):
		p.Per = "hour"
	case strings.HasPrefix(w, "m"):
		p.Per = "month"
	case w != "":
		p.Per = "year"
	case p.From < 200_00:
		p.Per = "hour"
	case p.From < 15000_00:
		p.Per = "month"
	default:
		p.Per = "year"
	}
	return p, strings.TrimSpace(strings.Trim(strings.TrimSpace(s[:at[0]]), ",;") + " " + strings.TrimSpace(tail[len(word[0]):]))
}

// Words is a range as an ad says it.
func (p PayRange) Words() Text {
	if p.From == 0 {
		return Text{}
	}
	per := map[string]Text{"hour": {"in der Stunde", "an hour"}, "month": {"im Monat", "a month"}, "year": {"im Jahr", "a year"}}[p.Per]
	from, to := roundMoney(p.From), roundMoney(p.To)
	switch p.To {
	case p.From:
		return Text{from.DE + " " + per.DE, from.EN + " " + per.EN}
	case 0:
		return Text{"ab " + from.DE + " " + per.DE, "from " + from.EN + " " + per.EN}
	}
	return Text{strings.TrimSuffix(from.DE, " Euro") + " bis " + to.DE + " " + per.DE, from.EN + " to " + to.EN + " " + per.EN}
}

// said puts the range and what stands beside it together, for the ad.
func (j *Job) said(lang string) {
	j.Pay = strings.TrimSuffix(strings.TrimPrefix(j.PayRange.Words().In(lang)+", "+j.PayMore, ", "), ", ")
}

var (
	hoursIn = regexp.MustCompile(`(\d{1,2})(?:[.,]\d)?\s*(?:(?:bis|-|–|to)\s*(\d{1,2}))?\s*(?:h\b|std|stunden|hours|wochenstunden)`)
	postal  = regexp.MustCompile(`^\s*(\d{5})\s+(\S.*)$`)
)

// weekly are the hours a week an ad names, zero without any.
func (j Job) weekly() (from, to float64) {
	m := hoursIn.FindStringSubmatch(strings.ToLower(j.Hours))
	if m == nil {
		return 0, 0
	}
	from, _ = strconv.ParseFloat(m[1], 64)
	if to, _ = strconv.ParseFloat(m[2], 64); to == 0 {
		to = from
	}
	return from, to
}

// Employment is the kind of job in the words schema.org has for it, none if the ad leaves it open.
func (j Job) Employment() (out []string) {
	s := strings.ToLower(j.Title + " " + j.Hours)
	has := func(l ...string) bool {
		for _, x := range l {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
	from, to := j.weekly()
	if has("vollzeit", "full time", "full-time") || to >= 35 {
		out = append(out, "FULL_TIME")
	}
	if has("teilzeit", "part time", "part-time", "minijob", "mini job", "werkstudent", "working student") || from > 0 && from < 35 {
		out = append(out, "PART_TIME")
	}
	if has("praktik", "intern") {
		out = append(out, "INTERN")
	}
	if has("befristet", "aushilfe", "fixed term", "temporary") && !has("unbefristet") {
		out = append(out, "TEMPORARY")
	}
	return out
}

// Address is where the work is, in the parts a search engine wants; ok is false while one is missing.
func (j Job) Address() (street, postcode, town string, ok bool) {
	m := postal.FindStringSubmatch(j.Town)
	if m == nil || strings.TrimSpace(j.Street) == "" {
		return j.Street, "", j.Town, false
	}
	return j.Street, m[1], strings.TrimSpace(m[2]), true
}

// adPay looks at what an ad says about pay. The minimum wage is the one of the day the job begins.
func adPay(j Job, today civil.Date) (out []AdNote) {
	day := civil.Max(today, j.Start)
	least := law.LeastPay(day, 0, true, false)
	if from, _ := j.weekly(); j.Per == "month" && from > 0 {
		n, _ := law.In(day)
		least = law.LeastPay(day, int(from*60), false, j.From <= n.Minijob())
	}
	switch {
	case j.From == 0:
		out = append(out, AdNote{Code: "pay"})
	case j.To == 0:
		out = append(out, AdNote{Code: "range", Word: j.PayRange.Words().DE})
	}
	// Trainees and interns have rules of their own (section 22 MiLoG).
	if w, _ := j.weekly(); j.From > 0 && j.From < least && (j.Per == "hour" || j.Per == "month" && w > 0) && !strings.Contains(strings.ToLower(j.Title), "ausbildung") && !strings.Contains(strings.ToLower(j.Title), "praktik") {
		n := AdNote{Code: "wage", Word: roundMoney(least).DE}
		if day != today {
			n.on = day
		}
		out = append(out, n)
	}
	return out
}

// OfferPay is the range to recommend for a job without one: around what those with the same work
// have here, so nobody new earns less or more than they do for no reason. Only who looks after
// people asks for it, and it is rounded, so an ad gives nobody's pay away.
func (d *Do) OfferPay(j Job) (*PayRange, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	type at struct {
		title, team string
		pay         int64
		per         string
		week        law.Pattern
	}
	all, err := list(d, func(r scanner) (a at, err error) {
		return a, r.Scan(&a.title, &a.team, &a.pay, &a.per, js[law.Pattern]{&a.week})
	},
		`SELECT p.title, p.team, t.pay, t.pay_per, t.week FROM people p JOIN terms t ON t.person = p.id
		 WHERE t.pay > 0 AND t.kind IN ('open', 'fixed') AND p.start <> '' AND p.start <= ?1 AND (p.end = '' OR p.end >= ?1)
		 AND t.since = (SELECT max(since) FROM terms WHERE person = p.id AND since <= ?1)`, d.today())
	if err != nil {
		return nil, err
	}
	near := func(same func(at) bool) (lo, hi float64) { // cents an hour
		for _, a := range all {
			week := 0
			for _, m := range a.week {
				week += m
			}
			if !same(a) || week == 0 {
				continue
			}
			h := float64(a.pay)
			if a.per == "month" {
				h = h * 12 * 60 / (52 * float64(week))
			}
			if lo == 0 || h < lo {
				lo = h
			}
			hi = max(hi, h)
		}
		return lo, hi
	}
	title := slug(strings.Split(j.Title, "(")[0])
	lo, hi := near(func(a at) bool { return title != "" && slug(a.title) == title })
	if lo == 0 {
		lo, hi = near(func(a at) bool { return j.Team != "" && a.team == j.Team })
	}
	if lo == 0 {
		return nil, nil
	}
	p, step := &PayRange{Per: "hour"}, 50.0
	day := civil.Max(d.today(), j.Start)
	least := law.LeastPay(day, 0, true, false)
	if from, to := j.weekly(); from > 0 {
		p.Per, step = "month", 5000
		lo, hi, least = lo*from*52/12, hi*to*52/12, law.LeastPay(day, int(from*60), false, false)
	}
	p.From, p.To = int64(math.Floor(lo/step)*step), int64(math.Ceil(hi*1.05/step)*step)
	if p.From < least {
		p.From = int64(math.Ceil(float64(least)/step) * step)
	}
	return p, nil
}

// begins is from when somebody is wanted, the way an ad says it.
func (j Job) begins(today civil.Date) Text {
	switch {
	case j.Start.IsZero():
		return Text{}
	case !j.Start.After(today):
		return Text{"sofort", "right away"}
	}
	return long(j.Start)
}

// Text is the ad for other places, such as the employment agency: plain words in the order their
// forms ask for them.
func (j Job) Text(company, url, lang string, d civil.Date) string {
	var b strings.Builder
	line := func(de, en, v string) {
		if v != "" {
			b.WriteString(Text{de, en}.In(lang) + ": " + v + "\n")
		}
	}
	b.WriteString(j.Title + "\n\n")
	line("Arbeitgeber", "Employer", company)
	line("Arbeitsort", "Place", strings.Trim(j.Street+", "+j.Town, ", "))
	line("Arbeitszeit", "Hours", j.Hours)
	line("Beginn", "Start", j.begins(d).In(lang))
	if j.Seats > 1 {
		line("Offene Stellen", "Openings", itoa(j.Seats))
	}
	line("Gehalt", "Pay", j.Pay)
	if !j.Until.IsZero() {
		line("Bewerben bis", "Apply by", full(j.Until).In(lang))
	}
	b.WriteString("\n" + Bare(j.Words) + "\n")
	if len(j.Needs) > 0 {
		b.WriteString("\n" + Text{"Das solltest du mitbringen", "What you should bring"}.In(lang) + "\n\n")
		for _, n := range j.Needs {
			b.WriteString("- " + n + "\n")
		}
	}
	b.WriteString("\n" + Text{"Bewerben kannst du dich hier, ein paar Sätze genügen", "Apply here, a few sentences are enough"}.In(lang) + ":\n" + url + "\n")
	return b.String()
}

var marks = regexp.MustCompile(`(?m)^#+\s*|\*\*|__|^>\s?`)

// Bare takes the marks out of Markdown; lists stay, they read well as they are.
func Bare(s string) string { return strings.TrimSpace(marks.ReplaceAllString(s, "")) }

// adsOver closes the ads whose last day to apply is over.
func (r *round) adsOver() error {
	over, err := list(r.Do, scanJob, `SELECT `+jobCols+` FROM jobs WHERE state = 'open' AND until <> '' AND until < ?`, r.day)
	if err != nil {
		return err
	}
	for _, j := range over {
		if err := r.exec(`UPDATE jobs SET state = 'closed', changed = ? WHERE id = ?`, r.stamp(), j.ID); err != nil {
			return err
		}
		if err := r.note(Note{Key: "ad-over-" + j.ID + "-" + j.Until.String(), Kind: "ad", Words: Text{"Anzeige geschlossen, die Frist war um: " + j.Title, "Closed an ad, its time was up: " + j.Title}}); err != nil {
			return err
		}
	}
	return nil
}

// JobText is the ad as plain text, to put up elsewhere.
func (d *Do) JobText(id, url string) (string, error) {
	j, err := d.job1(id)
	if err != nil {
		return "", err
	}
	if !d.fills(j) && j.State != "open" {
		return "", errNotFilling
	}
	s, err := d.Settings()
	if err != nil {
		return "", err
	}
	j.said(s.Lang)
	return j.at(s).Text(s.Company, url+j.Slug, s.Lang, d.today()), nil
}
