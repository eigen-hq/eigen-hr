package hr

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Month is what the payroll gets for a month, and what is still open.
type Month struct {
	First  civil.Date    `json:"first"`
	Rows   []payroll.Row `json:"rows"`
	News   []News        `json:"news"`
	Open   []Gap         `json:"open"`
	Extras []Extra       `json:"extras"`
	Sent   string        `json:"sent,omitempty"`
	SentTo string        `json:"sentTo,omitempty"`
	SentBy string        `json:"sentBy,omitempty"`
	Sender string        `json:"sender,omitempty"` // their name
	// Lost is the mail with it when that did not get out.
	Lost int64 `json:"lost,omitempty" jsonschema:"set when the mail with it did not get out: its id for sendMailAgain"`
	// Late names who has different numbers now than were handed over.
	Late []string `json:"late,omitempty"`
	// Unknown names whose month lies before this app: they have no row, because nobody told their hours and days here.
	Unknown []string `json:"unknown,omitempty" jsonschema:"whose month was before this app was in use: nothing is known of it, which is not the same as nothing worked and nobody ill"`
	Says    Text     `json:"says,omitzero" jsonschema:"what a person has to know before it goes out: the month is still on, what is open, what nobody knows"`
	marks   []string // of its own news, see newsOf
}

// News is something about a person the payroll has to know: they came, left,
// have other hours or pay, or another bank account.
type News struct {
	Person string     `json:"person"`
	Name   string     `json:"name"`
	Kind   string     `json:"kind"` // came, left, terms, facts, late
	Day    civil.Date `json:"day,omitzero"`
	Pay    int64      `json:"pay,omitempty"`
	PayPer string     `json:"payPer,omitempty"`
	Weekly int        `json:"weekly,omitempty"`
	Term   string     `json:"term,omitempty"`
	Late   Text       `json:"late,omitzero"` // kind late: what changed in the month Day, after it was handed over
}

// Gap is something to clear before a month goes out. None of them stops it.
type Gap struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	Kind   string `json:"kind"` // days, asked, facts
	Count  int    `json:"count,omitempty"`
	What   string `json:"what,omitempty"`
}

// Extra is a one-off for a month: a bonus, or overtime paid out.
type Extra struct {
	ID      string     `json:"id"`
	Person  string     `json:"person"`
	Name    string     `json:"name,omitempty"`
	Month   civil.Date `json:"month"`
	Title   string     `json:"title"`
	Cents   int64      `json:"cents"`
	Minutes int        `json:"minutes"`
	By      string     `json:"by"`
	Says    Text       `json:"says,omitzero"` // what KeepExtra did
}

// amount is how much it is.
func (e Extra) amount() Text {
	money, h := roundMoney(e.Cents), hours(e.Minutes)
	switch {
	case e.Minutes == 0:
		return money
	case e.Cents == 0:
		return h
	}
	return Text{money.DE + " und " + h.DE, money.EN + " and " + h.EN}
}

const extraCols = `id, person, month, title, cents, minutes, by`

func scanExtra(r scanner) (e Extra, err error) {
	return e, r.Scan(&e.ID, &e.Person, &e.Month, &e.Title, &e.Cents, &e.Minutes, &e.By)
}

// KeepExtra adds a one-off to a month. With an id only what is new has to be said; one with nothing new is taken back.
func (d *Do) KeepExtra(e Extra) (Extra, error) {
	if !d.By.HR {
		return e, errNotYours
	}
	var was Extra
	if e.ID != "" {
		var ok bool
		var err error
		if was, ok, err = one(d, scanExtra, `SELECT `+extraCols+` FROM extras WHERE id = ?`, e.ID); err == nil && !ok {
			err = notFound("Diese Einmalzahlung", "This one-off")
		}
		if err == nil {
			err = d.unsent(was.Month)
		}
		if err != nil {
			return e, err
		}
		e.Person, e.Title = cmp.Or(e.Person, was.Person), cmp.Or(e.Title, was.Title)
		if e.Month.IsZero() {
			e.Month = was.Month
		}
		if e.Month = e.Month.MonthStart(); e.Cents == 0 && e.Minutes == 0 {
			if e.Person == was.Person && e.Title == was.Title && e.Month == was.Month {
				x := was.amount()
				was.Says = Text{was.Title + " über " + x.DE + " zurückgenommen.", "Took back " + was.Title + ": " + x.EN + "."}
				return was, d.exec(`DELETE FROM extras WHERE id = ?`, e.ID)
			}
			e.Cents, e.Minutes = was.Cents, was.Minutes
		}
	}
	if e.Month.IsZero() {
		var err error
		if e.Month, err = d.payMonth(); err != nil {
			return e, err
		}
	}
	e.Month = e.Month.MonthStart()
	if err := d.unsent(e.Month); err != nil {
		return e, err
	}
	if _, err := d.person(e.Person); err != nil {
		return e, err
	}
	if e.Cents == 0 && e.Minutes <= 0 {
		return e, bad("nothing", Text{"Wie viel soll es sein?", "How much is it?"}, Text{"Ohne Betrag oder Stunden gibt es nichts zu übergeben.", "Without an amount or hours there is nothing to hand over."}, Text{"Nenn einen Betrag oder Überstunden.", "Name an amount or overtime."})
	}
	if e.Title = strings.TrimSpace(e.Title); e.Title == "" {
		return e, bad("title", Text{"Wofür ist das Geld?", "What is the money for?"}, Text{"Der Name steht auf der Abrechnung.", "Its name stands on the payslip."}, Text{"Nenn es zum Beispiel Prämie oder Überstunden.", "Call it a bonus or overtime, for example."})
	}
	x, in := e.amount(), MonthOf(e.Month)
	if y := was.amount(); was.ID != "" && y != x {
		x = Text{x.DE + " statt " + y.DE, x.EN + " instead of " + y.EN}
	}
	e.Says = Text{e.Title + ": " + x.DE + ", mit dem Lohn für " + in.DE + ".", e.Title + ": " + x.EN + ", with the pay for " + in.EN + "."}
	e.ID, e.By = cmp.Or(e.ID, newID("x")), d.By.ID
	return e, d.exec(`INSERT INTO extras (`+extraCols+`) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET person = excluded.person, month = excluded.month, title = excluded.title, cents = excluded.cents, minutes = excluded.minutes, by = excluded.by`, e.ID, e.Person, e.Month, e.Title, e.Cents, e.Minutes, e.By)
}

// Handed says whether an act changed days the payroll has.
func (d *Do) Handed(act int64) (bool, error) {
	l, err := list(d, func(r scanner) (x civil.Date, err error) { return x, r.Scan(&x) }, `SELECT x.day FROM kit_change c JOIN days x ON x.rid = c.rid WHERE c.act = ? AND c.tbl = 'days'`, act)
	if err != nil || len(l) == 0 {
		return false, err
	}
	sent, err := d.handedOver(civil.Date{})
	return slices.ContainsFunc(l, sent.has), err
}

// Act is which operation an act of the log was, and what about.
func (d *Do) Act(id int64) (op, ref string, err error) {
	x, ok, err := one(d, func(r scanner) (x [2]string, err error) { return x, r.Scan(&x[0], &x[1]) }, `SELECT op, ref FROM kit_act WHERE id = ?`, id)
	if err == nil && !ok {
		err = notFound("Diesen Eintrag", "This entry")
	}
	return x[0], x[1], err
}

// StillTheirs says whether the asker still has to do with a thing of the log:
// their team changes, and so does who fills a job.
func (d *Do) StillTheirs(ref string) bool {
	kind, id, _ := strings.Cut(ref, "/")
	var err error
	switch kind {
	case "person":
		_, err = d.may(id)
	case "team":
		var t PlanTeam
		if t, _, err = d.planTeam(id); err == nil && !t.Lead {
			err = errNotYours
		}
	case "applicant":
		_, err = d.Applicant(id)
	case "job":
		var j Job
		if j, err = d.job1(id); err == nil && !d.fills(j) {
			err = errNotYours
		} else if kf.Of(err).Code == "gone" { // as they took it back themselves: that stands in their log too
			err = nil
		}
	}
	return err == nil
}

func (d *Do) unsent(month civil.Date) error {
	_, sent, err := one(d, text, `SELECT month FROM months WHERE month = ?`, month)
	if err == nil && sent {
		return fault(409, "handed-over", Text{"Dieser Monat ist schon übergeben.", "This month has been handed over."}, Text{"Die Lohnabrechnung rechnet damit.", "The payroll works with it."}, Text{"Nimm den nächsten Monat, dort wird es nachgetragen.", "Use the next month, it is made up for there."}, "")
	}
	return err
}

// DueMonth is the month the payroll waits for: until the 15th it is the one before.
func (d *Do) DueMonth() civil.Date {
	m := d.today().MonthStart()
	if d.today().Day() < 15 {
		m = m.AddMonths(-1)
	}
	return m
}

// Month puts a month together for the payroll.
func (d *Do) Month(first civil.Date) (Month, error) {
	if !d.By.HR {
		return Month{}, errNotYours
	}
	first = cmp.Or(first, d.DueMonth()).MonthStart()
	m := Month{First: first, Rows: []payroll.Row{}, News: []News{}, Open: []Gap{}}
	in := civil.Span{From: first, To: first.MonthEnd()}
	people, err := d.paidIn(in)
	if err != nil {
		return m, err
	}
	if m.Extras, err = list(d, scanExtra, `SELECT `+extraCols+` FROM extras WHERE month = ? ORDER BY title`, first); err != nil {
		return m, err
	}
	partly := map[civil.Date][]string{} // whose hours are known only from a day in this month on
	for _, p := range people {
		row, open, asked, err := d.monthOf(p, in)
		if err != nil {
			return m, err
		}
		t, err := d.terms(p.ID)
		if err != nil {
			return m, err
		}
		news, marks, err := d.newsOf(p, t, in)
		if err != nil {
			return m, err
		}
		m.marks = append(m.marks, marks...)
		if known := p.TimeFrom; known.After(civil.Max(in.From, p.Start)) {
			if known.After(in.To) && row.Worked == 0 && len(row.Away) == 0 {
				m.Unknown = append(m.Unknown, p.Name)
				continue
			}
			partly[known] = append(partly[known], First(p.Name))
		}
		for i, e := range m.Extras {
			if e.Person == p.ID {
				m.Extras[i].Name = p.Name
				row.Extra += e.Minutes
			}
		}
		m.Rows = append(m.Rows, row)
		if open > 0 {
			m.Open = append(m.Open, Gap{Person: p.ID, Name: p.Name, Kind: "days", Count: open})
		}
		if asked > 0 {
			m.Open = append(m.Open, Gap{Person: p.ID, Name: p.Name, Kind: "asked", Count: asked})
		}
		facts, err := d.payFacts(p.ID)
		if err != nil {
			return m, err
		}
		for _, w := range missing(p, t, facts) {
			if w != "title" && w != "address" {
				m.Open = append(m.Open, Gap{Person: p.ID, Name: p.Name, Kind: "facts", What: w})
			}
		}
		m.News = append(m.News, known(news)...)
	}
	m.Says = d.stillOpen(m, partly)
	var was []payroll.Row
	_, sent, err := one(d, func(r scanner) (struct{}, error) {
		return struct{}{}, r.Scan(&m.Sent, &m.SentBy, &m.SentTo, js[[]payroll.Row]{&was})
	}, `SELECT sent, sent_by, sent_to, rows FROM months WHERE month = ?`, first)
	if err != nil {
		return m, err
	}
	if sent {
		m.Sender = d.Name(m.SentBy)
		if m.Lost, _, err = one(d, func(r scanner) (n int64, err error) { return n, r.Scan(&n) }, `SELECT id FROM kit_job WHERE kind = 'mail' AND state = 'failed' AND key = ?`, "month-"+first.String()[:7]); err != nil {
			return m, err
		}
		for _, r := range m.Rows {
			i := slices.IndexFunc(was, func(w payroll.Row) bool { return w.Person == r.Person })
			if i < 0 || asJSON(was[i]) != asJSON(r) {
				m.Late = append(m.Late, r.Name)
			}
		}
		return m, nil
	}
	late, err := d.late(first, false)
	m.News = append(m.News, late...)
	return m, err
}

// paidIn are the people who work here some day of a span.
func (d *Do) paidIn(in civil.Span) ([]Person, error) {
	return list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, in.To, in.From)
}

// monthOf works out one person's month, with the days nobody has told and the
// requests nobody has answered.
func (d *Do) monthOf(p Person, in civil.Span) (row payroll.Row, open, asked int, err error) {
	in = civil.Span{From: civil.Max(in.From, p.Start), To: in.To}
	if !p.End.IsZero() {
		in.To = civil.Min(in.To, p.End)
	}
	c, err := d.calendar(p)
	if err != nil {
		return
	}
	s, err := d.Settings()
	if err != nil {
		return
	}
	row = payroll.Row{Person: p.ID, Number: p.Number, Name: p.Name}
	t, err := d.terms(p.ID)
	if err != nil {
		return
	}
	for _, x := range t {
		if !x.Since.After(in.To) {
			row.Hourly = x.PayPer == "hour"
		}
	}
	sheet, err := d.Days(p.ID, in, nil)
	if err != nil {
		return
	}
	for _, day := range sheet.Days {
		row.Due += day.Due
		if day.Confirmed == "" {
			if day.Proposed != nil || day.Running && day.Day.Before(d.today()) {
				open++
			}
			continue
		}
		row.Worked += day.Minutes
		sun, hol, night := surcharge(day, c.state)
		row.Sunday += sun
		row.Holiday += hol
		row.Night += night
	}
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND first <= ? AND (last = '' OR last >= ?) ORDER BY first`, p.ID, in.To, in.From)
	if err != nil {
		return
	}
	for _, a := range away {
		if a.State == "asked" {
			asked++
			continue
		}
		cut, ok := a.span(civil.Min(d.today(), in.To)).Cut(in)
		if !ok {
			continue
		}
		add := func(kind string, part civil.Span) float64 {
			part, ok := part.Cut(cut)
			if !ok || part.To.Before(part.From) {
				return 0
			}
			row.Away = append(row.Away, payroll.Away{Kind: kind, From: part.From, To: part.To, Half: a.Half})
			return c.days(a, part)
		}
		switch a.Kind {
		case "leave":
			row.Leave += add("leave", cut)
		case "sick":
			ill, same, err := d.illBefore(p, a)
			if err != nil {
				return row, open, asked, err
			}
			r := law.SickFrom(c.job, c.state, a.span(d.today()), s.DoctorOn, ill, same)
			row.SickNo += add("sick-unpaid", civil.Span{From: cut.From, To: r.PaidFrom.Add(-1)})
			if n := add("sick", civil.Span{From: r.PaidFrom, To: r.PaidTo}); n > 0 {
				row.Sick += n
				row.Away[len(row.Away)-1].Ask = r.AskInsurer()
				if row.Away[len(row.Away)-1].Work, err = d.fromAccident(a.ID); err != nil {
					return row, open, asked, err
				}
			}
			row.SickNo += add("sick-unpaid", civil.Span{From: r.PaidTo.Add(1), To: cut.To})
		case "cure": // the six weeks count as with a sickness (section 9 EntgFG)
			r, err := d.cured(p, c, a)
			if err != nil {
				return row, open, asked, err
			}
			row.SickNo += add("cure-unpaid", civil.Span{From: cut.From, To: r.PaidFrom.Add(-1)})
			if n := add("cure", civil.Span{From: r.PaidFrom, To: r.PaidTo}); n > 0 {
				row.Sick += n
				row.Away[len(row.Away)-1].Ask = r.AskInsurer()
			}
			row.SickNo += add("cure-unpaid", civil.Span{From: r.PaidTo.Add(1), To: cut.To})
		case "child", "care":
			// The company pays the first days, the insurer the rest.
			to, err := d.paidTo(p, c, a)
			if err != nil {
				return row, open, asked, err
			}
			if !to.IsZero() {
				add(a.Kind+"-paid", civil.Span{From: cut.From, To: to})
			}
			n := add(a.Kind, civil.Span{From: civil.Max(cut.From, to.Add(1)), To: cut.To})
			if a.Kind == "child" {
				row.Child += n
			} else {
				row.Unpaid += n
			}
		case "rest":
			add("maternity", cut) // the same money, and no word more
		case "unpaid", "parental", "maternity":
			n := add(a.Kind, cut)
			if a.Kind == "unpaid" {
				row.Unpaid += n
			}
		}
	}
	return
}

// surcharge counts the minutes that may bring more pay. A break has no time
// of day, so it comes off the plain hours first.
func surcharge(x Day, st civil.State) (sunday, holiday, night int) {
	for _, w := range x.Work {
		for _, piece := range []struct {
			day      civil.Date
			from, to int
		}{{x.Day, w.From, min(w.To, 1440)}, {x.Day.Add(1), 0, w.To - 1440}} {
			n := piece.to - piece.from
			if n <= 0 {
				continue
			}
			switch {
			case civil.Holiday(st, piece.day) != "":
				holiday += n
			case piece.day.Weekday() == 0:
				sunday += n
			}
			night += max(0, min(piece.to, 360)-piece.from) + max(0, piece.to-max(piece.from, 1200))
		}
	}
	return min(sunday, x.Minutes), min(holiday, x.Minutes), min(night, x.Minutes)
}

// PayrollFile is a month in the form the payroll wants.
type PayrollFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Data []byte `json:"data"`
}

// PayrollFiles writes the month: always as a table a person can read, and as
// the program's own import file if the company set one up.
func (d *Do) PayrollFiles(m Month) ([]PayrollFile, []string, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, nil, err
	}
	at := m.First.String()[:7]
	pm := payroll.Month{First: m.First, Rows: m.Rows}
	out := []PayrollFile{{"lohn-" + at + ".csv", "text/csv; charset=utf-8", pm.Table()}}
	if s.Payroll == "table" {
		return out, nil, nil
	}
	set := payroll.Setup(s.DATEV)
	if lacks := set.Missing(); len(lacks) > 0 {
		return out, lacks, nil
	}
	if s.Payroll == "lodas" {
		out = append(out, PayrollFile{"lodas-" + at + ".txt", "text/plain; charset=windows-1252", pm.LODAS(set)})
	} else {
		out = append(out, PayrollFile{"lohn-und-gehalt-" + at + ".txt", "text/plain; charset=windows-1252", pm.LuG(set)})
	}
	return out, nil, nil
}

// HandOver closes a month: what went to the payroll is kept as it was.
func (d *Do) HandOver(first civil.Date, to string) (Month, error) {
	m, err := d.Month(first)
	if err != nil {
		return m, err
	}
	if m.First.MonthEnd().Sub(d.today()) > 10 {
		return m, bad("early", Text{"Dafür ist es noch zu früh.", "It is too early for that."}, Text{"Der Monat läuft noch, die meisten Stunden fehlen.", "The month is still on, most hours are missing."}, Text{"Übergib ihn in den letzten Tagen des Monats.", "Hand it over in the last days of the month."})
	}
	if err := d.unsent(m.First); err != nil {
		return m, err
	}
	says := m.Says
	if err := d.exec(`INSERT INTO months (month, sent, sent_by, sent_to, rows, told) VALUES (?, ?, ?, ?, ?, ?)`, m.First, d.stamp(), d.By.ID, to, asJSON(m.Rows), strings.Join(append(m.marks, "-"), " ")); err != nil {
		return m, err
	}
	late, err := d.late(m.First, true)
	if err != nil {
		return m, err
	}
	m, err = d.Month(m.First)
	m.News, m.Says = append(m.News, late...), says
	return m, err
}

// stillOpen puts into words what a month lacks: it is not over, days and wishes are open, facts are missing, and of the
// time before this app nothing is known.
func (d *Do) stillOpen(m Month, partly map[civil.Date][]string) (out Text) {
	add := func(de, en string) {
		out = Text{strings.TrimSpace(out.DE + " " + de), strings.TrimSpace(out.EN + " " + en)}
	}
	name := monthName(m.First)
	if end := m.First.MonthEnd(); !end.Before(d.today()) {
		add(name.DE+" läuft noch bis zum "+long(end).DE+". Was bis dahin noch kommt, steht im nächsten Monat dabei.", name.EN+" runs until "+long(end).EN+". What comes until then is in the next month.")
	}
	var days, asked, who []string
	n, lacks := 0, map[string][]string{}
	for _, g := range m.Open {
		switch g.Kind {
		case "days":
			n += g.Count
			days = append(days, g.Name+" "+itoa(g.Count))
		case "asked":
			asked = append(asked, g.Name)
		case "facts":
			if lacks[g.Name] == nil {
				who = append(who, g.Name)
			}
			lacks[g.Name] = append(lacks[g.Name], g.What)
		}
	}
	switch {
	case n == 1:
		add("Ein Arbeitstag ist noch nicht bestätigt: "+days[0]+".", "One day of work is not confirmed yet: "+days[0]+".")
	case n > 1:
		add(itoa(n)+" Arbeitstage sind noch nicht bestätigt: "+join(days)+".", itoa(n)+" days of work are not confirmed yet: "+join(days)+".")
	}
	switch len(asked) {
	case 0:
	case 1:
		add(asked[0]+" wartet auf eine Antwort zu freien Tagen.", asked[0]+" is waiting for an answer about time off.")
	default:
		add(and(asked, "und")+" warten auf eine Antwort zu freien Tagen.", and(asked, "and")+" are waiting for an answer about time off.")
	}
	alike(who, lacks, func(l []string, what Text) {
		add("Für den Lohn fehlt bei "+and(l, "und")+": "+what.DE+".", "Missing for the pay of "+and(l, "and")+": "+what.EN+".")
	})
	for _, from := range slices.SortedFunc(maps.Keys(partly), func(a, b civil.Date) int { return a.Sub(b) }) {
		add("Von "+and(partly[from], "und")+" kenne ich Stunden und freie Tage erst ab dem "+long(from).DE+".", "Of "+and(partly[from], "and")+" I only know hours and days off from "+long(from).EN+" on.")
	}
	if len(m.Unknown) > 0 {
		add("Vor dieser App liegt der Monat für "+and(m.Unknown, "und")+": Von ihren Stunden und Fehltagen weiß ich nichts.", "The month was before this app for "+and(m.Unknown, "and")+": I know nothing of their hours and days away.")
	}
	return out
}

// MaybePayroll is the address of an account from outside that looks like the payroll office. It is only put forward: who
// hands over reads it before anything goes there.
func (d *Do) MaybePayroll() (string, error) {
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE aside = 1 AND active = 1 AND mail <> ''`)
	l = slices.DeleteFunc(l, func(p Person) bool {
		of := strings.ToLower(p.Name + " " + p.Title + " " + p.Mail)
		return !slices.ContainsFunc([]string{"lohn", "steuer", "kanzlei", "datev", "payroll"}, func(w string) bool { return strings.Contains(of, w) })
	})
	if err != nil || len(l) != 1 {
		return "", err
	}
	return l[0].Mail, nil
}

// TakeBack opens a month again that was handed over by mistake.
func (d *Do) TakeBack(first civil.Date) (Month, error) {
	if !d.By.HR {
		return Month{}, errNotYours
	}
	first = cmp.Or(first, d.DueMonth()).MonthStart()
	if err := d.exec(`DELETE FROM months WHERE month = ?`, first); err != nil {
		return Month{}, err
	}
	if err := d.untell(first); err != nil {
		return Month{}, err
	}
	return d.Month(first)
}
