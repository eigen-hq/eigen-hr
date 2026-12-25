package hr

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
)

// handedOver are the months from a day on that the payroll has.
func (d *Do) handedOver(from civil.Date) ([]civil.Date, error) {
	return list(d, func(r scanner) (m civil.Date, err error) { return m, r.Scan(&m) }, `SELECT month FROM months WHERE month >= ?`, from.MonthStart())
}

// late is what changed in a month after the payroll got it. Nobody has to open
// that month again: it goes along with the next one. With told the payroll has
// it now, and the month is kept as it knows it.
func (d *Do) late(next civil.Date, told bool) ([]News, error) {
	type month struct {
		first civil.Date
		sent  string
		rows  []payroll.Row
	}
	l, err := list(d, func(r scanner) (m month, err error) { return m, r.Scan(&m.first, &m.sent, js[[]payroll.Row]{&m.rows}) },
		`SELECT month, sent, rows FROM months WHERE month >= ? AND month < ? ORDER BY month`, next.AddMonths(-3), next)
	if err != nil {
		return nil, err
	}
	out := []News{}
	for _, m := range l {
		in := civil.Span{From: m.first, To: m.first.MonthEnd()}
		// Only who had a day changed since, or was away then, can have other numbers.
		people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ?2 AND (end = '' OR end >= ?1) AND id IN (
			SELECT person FROM days WHERE day BETWEEN ?1 AND ?2 AND changed >= ?3 UNION SELECT person FROM absences WHERE first <= ?2 AND (last = '' OR last >= ?1)) ORDER BY name COLLATE NOCASE`, in.From, in.To, m.sent)
		if err != nil {
			return nil, err
		}
		other := false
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
			if err := d.exec(`UPDATE months SET rows = ? WHERE month = ?`, asJSON(m.rows), m.first); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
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
