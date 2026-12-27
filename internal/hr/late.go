package hr

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
)

// handed are the months the payroll has, each with the day it got it.
type handed map[civil.Date]civil.Date

// has says that the payroll knows this day. A month that went out before it was over does not hold its last days: they
// are told as ever, until the next month goes out and what they changed goes along with it.
func (h handed) has(day civil.Date) bool {
	month := day.MonthStart()
	sent, ok := h[month]
	if ok && !day.Before(sent) {
		for later := range h {
			if later.After(month) {
				return true
			}
		}
		return false
	}
	return ok
}

// handedOver are the months from a day on that the payroll has.
func (d *Do) handedOver(from civil.Date) (handed, error) {
	return once(d, "handed/"+from.MonthStart().String(), func() (handed, error) {
		out := handed{}
		_, err := list(d, func(r scanner) (m civil.Date, err error) {
			var sent string
			if err = r.Scan(&m, &sent); err == nil {
				out[m] = d.date(sent)
			}
			return m, err
		}, `SELECT month, sent FROM months WHERE month >= ?`, from.MonthStart())
		return out, err
	})
}

// earlier is how the payroll knew a month until the month By told it more.
type earlier struct {
	By   civil.Date    `json:"by"`
	Rows []payroll.Row `json:"rows"`
	Told string        `json:"told"`
}

// late is what changed in a month after the payroll got it, and who came, left
// or has other terms that it was not told. Nobody has to open that month again:
// it goes along with the next one. With told the payroll has it now, and the
// month is kept as it knows it.
func (d *Do) late(next civil.Date, told bool) ([]News, error) {
	type month struct {
		first civil.Date
		sent  string
		rows  []payroll.Row
		told  string
		was   []earlier
	}
	l, err := list(d, func(r scanner) (m month, err error) {
		return m, r.Scan(&m.first, &m.sent, js[[]payroll.Row]{&m.rows}, &m.told, js[[]earlier]{&m.was})
	}, `SELECT month, sent, rows, told, was FROM months WHERE month >= ? AND month < ? ORDER BY month`, next.AddMonths(-3), next)
	if err != nil {
		return nil, err
	}
	out := []News{}
	for _, m := range l {
		in := civil.Span{From: m.first, To: m.first.MonthEnd()}
		m.was = append(m.was, earlier{next, slices.Clone(m.rows), m.told})
		// Only who had a day changed since, or was away then, can have other numbers.
		people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ?2 AND (end = '' OR end >= ?1) AND id IN (
			SELECT person FROM days WHERE day BETWEEN ?1 AND ?2 AND changed >= ?3 UNION SELECT person FROM absences WHERE first <= ?2 AND (last = '' OR last >= ?1)) ORDER BY name COLLATE NOCASE`, in.From, in.To, m.sent)
		if err != nil {
			return nil, err
		}
		other := false
		if m.told != "" {
			news, marks, err := d.newsNot(in, strings.Fields(m.told))
			if err != nil {
				return nil, err
			}
			if len(marks) > 0 {
				out, m.told, other = append(out, news...), m.told+" "+strings.Join(marks, " "), true
			}
		}
		for _, p := range people {
			now, _, _, err := d.monthOf(p, in)
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(m.rows, func(r payroll.Row) bool { return r.Person == p.ID })
			if i < 0 {
				i, m.rows = len(m.rows), append(m.rows, payroll.Row{Person: p.ID, Number: p.Number, Name: p.Name, Hourly: now.Hourly})
			}
			now.Extra = m.rows[i].Extra // an extra never enters a month that is gone
			if asJSON(m.rows[i]) == asJSON(now) {
				continue
			}
			if x := differs(m.rows[i], now); x.DE != "" {
				out = append(out, News{Person: p.ID, Name: p.Name, Kind: "late", Day: m.first, Late: x})
			}
			m.rows[i], other = now, true
		}
		if told && other {
			if err := d.exec(`UPDATE months SET rows = ?, told = ?, was = ? WHERE month = ?`, asJSON(m.rows), m.told, asJSON(m.was), m.first); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// untell puts the months before one back to how the payroll knew them without it.
func (d *Do) untell(month civil.Date) error {
	type before struct {
		first civil.Date
		was   []earlier
	}
	l, err := list(d, func(r scanner) (b before, err error) { return b, r.Scan(&b.first, js[[]earlier]{&b.was}) }, `SELECT month, was FROM months WHERE month < ? AND was <> '[]'`, month)
	if err != nil {
		return err
	}
	for _, b := range l {
		if i := slices.IndexFunc(b.was, func(e earlier) bool { return e.By == month }); i >= 0 {
			if err := d.exec(`UPDATE months SET rows = ?, told = ?, was = ? WHERE month = ?`, asJSON(b.was[i].Rows), b.was[i].Told, asJSON(b.was[:i]), b.first); err != nil {
				return err
			}
		}
	}
	return nil
}

// newsOf is what a month brings about somebody that the payroll has to know. Each comes with its mark, by which the app
// knows later that it was told.
func (d *Do) newsOf(p Person, t []Terms, in civil.Span) (out []News, marks []string, err error) {
	add := func(n News, at string) {
		x := sha256.Sum256([]byte(p.ID + asJSON(n) + at))
		n.Person, n.Name = p.ID, p.Name
		out, marks = append(out, n), append(marks, hex.EncodeToString(x[:8]))
	}
	if in.Has(p.Start) {
		add(News{Kind: "came", Day: p.Start}, "")
	}
	if !p.End.IsZero() && in.Has(p.End) {
		add(News{Kind: "left", Day: p.End}, "")
	}
	for _, x := range t {
		if in.Has(x.Since) {
			add(News{Kind: "terms", Day: x.Since, Pay: x.Pay, PayPer: x.PayPer, Weekly: x.Week.Weekly(), Term: x.Kind}, "")
		}
	}
	at, ok, err := one(d, text, `SELECT changed FROM payfacts WHERE person = ? AND changed >= ? AND changed < ?`, p.ID, in.From, in.To.Add(1))
	if err == nil && ok {
		day, _ := civil.Parse(at[:10])
		add(News{Kind: "facts", Day: day}, at)
	}
	return out, marks, err
}

// known leaves out the new details of who came in the same month: with whoever is new they all are.
func known(l []News) []News {
	return slices.DeleteFunc(l, func(n News) bool {
		return n.Kind == "facts" && slices.ContainsFunc(l, func(x News) bool { return x.Kind == "came" && x.Person == n.Person })
	})
}

// newsNot is what a month brings that is not among the marks, with the marks of it.
func (d *Do) newsNot(in civil.Span, told []string) (out []News, marks []string, err error) {
	people, err := d.paidIn(in)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range people {
		t, err := d.terms(p.ID)
		if err != nil {
			return nil, nil, err
		}
		news, m, err := d.newsOf(p, t, in)
		if err != nil {
			return nil, nil, err
		}
		for i, n := range news {
			if !slices.Contains(told, m[i]) {
				out, marks = append(out, n), append(marks, m[i])
			}
		}
	}
	return known(out), marks, nil
}

// differs says what is another number now: sick 2 days instead of a day. With
// steady pay the hours worked change the hours account and not the pay.
func differs(was, now payroll.Row) Text {
	de, en := []string{}, []string{}
	add := func(what Text, a, b Text) {
		if a != b {
			de, en = append(de, what.DE+" "+b.DE+" statt "+a.DE), append(en, what.EN+" "+b.EN+" instead of "+a.EN)
		}
	}
	h := func(n int) Text { return Text{clock(n), clock(n)} }
	if now.Hourly {
		add(Text{"gearbeitet", "worked"}, h(was.Worked), h(now.Worked))
	}
	add(Text{"nachts", "at night"}, h(was.Night), h(now.Night))
	add(Text{"sonntags", "on Sundays"}, h(was.Sunday), h(now.Sunday))
	add(Text{"feiertags", "on holidays"}, h(was.Holiday), h(now.Holiday))
	add(Text{"Urlaub", "leave"}, daysText(was.Leave), daysText(now.Leave))
	add(Text{"krank", "sick"}, daysText(was.Sick), daysText(now.Sick))
	work := func(r payroll.Row) Text {
		if slices.ContainsFunc(r.Away, func(a payroll.Away) bool { return a.Work }) {
			return Text{"mit Arbeitsunfall", "with an accident at work"}
		}
		return Text{"ohne Arbeitsunfall", "without an accident at work"}
	}
	add(Text{"krank", "sick"}, work(was), work(now))
	add(Text{"krank über die Kasse", "sick, paid by the insurer"}, daysText(was.SickNo), daysText(now.SickNo))
	add(Text{"Kind krank", "sick child"}, daysText(was.Child), daysText(now.Child))
	add(Text{"unbezahlt", "unpaid"}, daysText(was.Unpaid), daysText(now.Unpaid))
	return Text{strings.Join(de, ", "), strings.Join(en, ", ")}
}
