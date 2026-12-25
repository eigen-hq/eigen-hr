package hr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// SlipLine is a line of a payslip that carries an amount. Both parts stand
// there word for word: nothing is worked out, and nothing is guessed.
type SlipLine struct {
	Words string `json:"words"`
	Says  string `json:"says,omitempty" jsonschema:"as printed; left out: it is no longer on it"`
	Was   string `json:"was,omitempty" jsonschema:"on the one before; left out: it is new"`
}

var (
	// A word that belongs to the amount before it and begins nothing new.
	unit = regexp.MustCompile(`(?i)^[^\pL]*(?:(?:eur|euro|tage?|std|stunden?|days?|hours?|prozent|\pL{1,2})(?:[^\pL]+|$))*$`)
	// What a payslip calls the money that goes to the account.
	paidOut = regexp.MustCompile(`(?i)^(?:auszahlungsbetrag|auszahlung|überweisungsbetrag|zahlbetrag|auszuzahlender betrag|net payment|amount paid)(?: ?\(?(?:in )?(?:eur|euro|€)\)?)?:?$`)
)

// slipLines reads the lines of a payslip: the words before an amount and what
// is printed beside them. Where it cannot be sure which words an amount
// belongs to, it leaves the line out: a table with its words in one row and
// its amounts in the next says nothing here.
func slipLines(pages []string) []SlipLine {
	out := []SlipLine{}
	for _, row := range strings.Split(strings.Join(pages, "\n"), "\n") {
		row = strings.Join(strings.Fields(row), " ")
		var now []SlipLine
		from, at, sure := 0, 0, true // where the amounts of the last words begin, and how far it is read
		say := func(to int) { now[len(now)-1].Says, at = strings.TrimSpace(row[from:to]), to }
		for _, m := range amount.FindAllStringIndex(row, -1) {
			if between := row[at:m[0]]; !unit.MatchString(between) {
				sign := len(between) - len(strings.TrimLeftFunc(between, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
				if len(now) > 0 { // a minus or a euro sign still belongs to the amount before
					say(at + sign)
				} else {
					sign = 0
				}
				now, from = append(now, SlipLine{Words: strings.TrimRight(between[sign:], " :")}), m[0]
			} else if len(now) == 0 {
				sure = false // an amount with no words before it
				break
			}
			say(m[1])
		}
		if len(now) > 0 {
			if sure = sure && unit.MatchString(row[at:]); sure { // other words may belong to it, or to something below
				say(len(row))
			}
		}
		sure = sure && !slices.ContainsFunc(now, func(l SlipLine) bool {
			digits := strings.Count(strings.Map(func(r rune) rune {
				if unicode.IsDigit(r) {
					return '0'
				}
				return r
			}, l.Words), "0")
			// An account, or thousands set apart by a space.
			return digits > 6 || unicode.IsDigit(rune(l.Words[len(l.Words)-1]))
		})
		if sure {
			out = append(out, now...)
		}
	}
	return out
}

// paid is what a payslip says goes to the account; 0: it does not say it for sure.
func paid(l []SlipLine) (cents int64) {
	for _, x := range l {
		if !paidOut.MatchString(x.Words) {
			continue
		}
		s := strings.TrimSpace(strings.NewReplacer("EUR", "", "Euro", "", "€", "").Replace(x.Says))
		n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "").Replace(s), 10, 64)
		if err != nil || amount.FindString(s) != s || cents != 0 && cents != n {
			return 0
		}
		cents = n
	}
	return cents
}

// kind is what a line is about, whatever month or number stands in it.
func (l SlipLine) kind() string {
	return strings.Join(strings.FieldsFunc(inWords.ReplaceAllString(strings.ToLower(l.Words), ""), func(r rune) bool { return !unicode.IsLetter(r) }), " ")
}

// changes are the lines that differ between two payslips: first what is new
// or gone, for that is mostly why, then what is only another amount. Lines
// of one kind are taken together.
func changes(was, now []SlipLine) []SlipLine {
	by, order := map[string]*SlipLine{}, []string{}
	put := func(l []SlipLine, to func(*SlipLine) *string) {
		for _, x := range l {
			k := x.kind()
			if by[k] == nil {
				by[k], order = &SlipLine{Words: x.Words}, append(order, k)
			}
			s := to(by[k])
			*s = strings.TrimPrefix(*s+", "+x.Says, ", ")
		}
	}
	put(now, func(l *SlipLine) *string { return &l.Says })
	put(was, func(l *SlipLine) *string { return &l.Was })
	var whole, part []SlipLine
	for _, k := range order {
		switch l := *by[k]; {
		case l.Says == "" || l.Was == "":
			whole = append(whole, l)
		case l.Says != l.Was:
			part = append(part, l)
		}
	}
	return append(append([]SlipLine{}, whole...), part...)
}

// Tell fills in what stands on a payslip and what is different from the one
// before, out of the words of their pages.
func (s *Payslip) Tell(before Payslip, now, was []string) {
	s.Lines = slipLines(now)
	pay := paid(s.Lines)
	if pay == 0 {
		s.Says = Text{"Was ausgezahlt wird, kann ich aus dieser PDF nicht sicher herauslesen. Dort steht es.", "I cannot read for sure out of this PDF what is paid out. It stands there."}
		if len(s.Lines) == 0 {
			s.Says = Text{"Die Beträge kann ich aus dieser PDF nicht sicher herauslesen. Dort stehen sie.", "I cannot read the amounts out of this PDF for sure. They stand there."}
		}
	} else {
		m := Money(pay)
		s.Says = Text{"Ausgezahlt werden " + m.DE + ".", m.EN + " is paid out."}
	}
	if before.ID == "" {
		return
	}
	l := slipLines(was)
	on := monthName(before.Month)
	if len(l) == 0 {
		s.Says.DE += " Die Abrechnung für " + on.DE + " kann ich nicht lesen, deshalb vergleiche ich nicht."
		s.Says.EN += " I cannot read the payslip for " + on.EN + ", so I do not compare."
		return
	}
	if len(s.Lines) == 0 {
		return
	}
	s.Before, s.Changed = before.Month, changes(l, s.Lines)
	then := Text{"im " + on.DE, "in " + on.EN}
	if before.Month == s.Month {
		then = Text{"vor der Korrektur", "before the correction"}
	}
	old := paid(l)
	if pay == 0 || old == 0 {
		return
	}
	switch m := Money(max(pay-old, old-pay)); {
	case pay < old:
		s.Says.DE += " Das sind " + m.DE + " weniger als " + then.DE + "."
		s.Says.EN += " That is " + m.EN + " less than " + then.EN + "."
	case pay > old:
		s.Says.DE += " Das sind " + m.DE + " mehr als " + then.DE + "."
		s.Says.EN += " That is " + m.EN + " more than " + then.EN + "."
	default:
		s.Says.DE += " Das ist so viel wie " + then.DE + "."
		s.Says.EN += " That is as much as " + then.EN + "."
	}
	lone := func(is func(SlipLine) bool, de, en string) {
		l := []string{}
		for _, x := range s.Changed {
			if is(x) {
				l = append(l, x.Words+" ("+x.Says+x.Was+")")
			}
		}
		if len(l) > 0 && len(l) < 4 { // more than that is another form, not another month
			s.Says.DE += " " + de + ": " + join(l) + "."
			s.Says.EN += " " + en + ": " + join(l) + "."
		}
	}
	lone(func(x SlipLine) bool { return x.Was == "" }, "Neu darauf", "New on it")
	lone(func(x SlipLine) bool { return x.Says == "" }, "Nicht mehr darauf", "No longer on it")
}
