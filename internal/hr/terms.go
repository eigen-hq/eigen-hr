package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

var termKinds = []string{"open", "fixed", "mini", "student", "trainee", "intern"}

// NewTerms are the terms someone works on from a day on. What is left out
// stays as it was, or is the company's usual.
type NewTerms struct {
	Person  string       `json:"person,omitempty" jsonschema:"whose terms"`
	Since   civil.Date   `json:"since,omitzero" jsonschema:"from this day on; left out: today, or the first day of work"`
	Kind    string       `json:"kind,omitempty" jsonschema:"open (no end), fixed, mini (Minijob), student, trainee or intern"`
	Until   civil.Date   `json:"until,omitzero" jsonschema:"the last day of a fixed term"`
	TrialTo *civil.Date  `json:"trialTo,omitempty" jsonschema:"the last day of the trial period, six months at most; left out on a first contract: six months"`
	Hours   float64      `json:"hours,omitempty" jsonschema:"hours a week, spread evenly over the days"`
	Days    int          `json:"days,omitempty" jsonschema:"days of work a week"`
	Week    *law.Pattern `json:"week,omitempty" jsonschema:"minutes per weekday from Sunday to Saturday, instead of hours and days, for an uneven week"`
	Leave   *float64     `json:"leave,omitempty" jsonschema:"days of leave a year"`
	Pay     *int64       `json:"pay,omitempty" jsonschema:"gross pay in cents"`
	PayPer  string       `json:"payPer,omitempty" jsonschema:"month or hour"`
	Notice  *int         `json:"notice,omitempty" jsonschema:"agreed notice in months to the end of a month; 0: as the law says"`
	Why     string       `json:"why,omitempty" jsonschema:"what changed and why, for the file"`
}

// SetTerms says on what terms someone works from a day on. A change is a new
// entry, so the past keeps its own hours, leave and pay.
func (d *Do) SetTerms(n NewTerms) (Terms, error) {
	if !d.By.HR {
		return Terms{}, errNotYours
	}
	p, err := d.person(n.Person)
	if err != nil {
		return Terms{}, err
	}
	all, err := d.terms(p.ID)
	if err != nil {
		return Terms{}, err
	}
	s, err := d.Settings()
	if err != nil {
		return Terms{}, err
	}
	if n.Since.IsZero() {
		if n.Since = p.Start; n.Since.IsZero() || len(all) > 0 {
			n.Since = d.today()
		}
	}
	t := Terms{ID: newID("t"), Person: p.ID, Since: n.Since, Kind: "open", Week: law.Even(s.Weekly, 5), Leave: s.Leave, PayPer: "month", NoticeSame: true}
	first := true
	for _, x := range all {
		if !x.Since.After(n.Since) {
			id := t.ID
			if x.Since == n.Since {
				id = x.ID
			}
			t, first = x, false
			t.ID, t.Since, t.Why = id, n.Since, ""
		}
	}
	if n.Kind != "" {
		if !slices.Contains(termKinds, n.Kind) {
			return t, bad("kind", Text{"Was für ein Vertrag ist das?", "What kind of contract is it?"}, Text{"Möglich sind unbefristet, befristet, Minijob, Werkstudent, Ausbildung und Praktikum.", "It can be open ended, for a fixed term, a mini job, a student's, an apprenticeship or an internship."}, Text{"Wähle eines davon.", "Pick one."})
		}
		t.Kind = n.Kind
	}
	if !n.Until.IsZero() {
		t.Until = n.Until
		if t.Kind == "open" {
			t.Kind = "fixed"
		}
	} else if t.Kind == "open" {
		t.Until = civil.Date{}
	}
	switch {
	case n.Week != nil:
		t.Week = *n.Week
	case n.Hours > 0 || n.Days > 0:
		hours, days := n.Hours, n.Days
		if hours == 0 {
			hours = float64(t.Week.Weekly()) / 60
		}
		if days == 0 {
			if days = t.Week.Days(); days == 0 {
				days = 5
			}
		}
		if days < 1 || days > 6 || hours > 48 {
			return t, bad("hours", Text{"So viele Stunden gehen nicht.", "That many hours do not work."}, Text{"Im Schnitt sind höchstens 48 Stunden an sechs Tagen in der Woche erlaubt.", "On average at most 48 hours on six days a week are allowed."}, Text{"Prüf die Zahl der Stunden und Tage.", "Check the hours and days."})
		}
		was := t.Week.Days()
		t.Week = law.Even(int(hours*60+.5), days)
		if n.Leave == nil && was != days {
			// Fewer days a week, fewer days of leave, the same weeks off.
			t.Leave = float64(int(t.Leave/float64(max(1, was))*float64(days)*2+.5)) / 2
		}
	}
	if n.Leave != nil {
		t.Leave = *n.Leave
	}
	if least := float64(4 * t.Week.Days()); t.Leave < least {
		if n.Leave != nil {
			return t, bad("leave", Text{"Das ist zu wenig Urlaub.", "That is too little leave."}, Text{"Das Gesetz gibt jedem mindestens vier Wochen im Jahr.", "The law gives everyone at least four weeks a year."}, Text{"Trag mindestens so viele Tage ein, wie vier Wochen Arbeit haben.", "Enter at least as many days as four weeks of work have."})
		}
		t.Leave = least
	}
	if slices.ContainsFunc(t.Week[:], func(m int) bool { return m < 0 || m > 24*60 }) {
		return t, bad("week", Text{"Diese Woche geht nicht auf.", "This week does not work out."}, Text{"Ein Tag hat zwischen null und 24 Stunden.", "A day has between zero and 24 hours."}, Text{"Schau noch einmal auf die Stunden je Tag.", "Check the hours of each day once more."})
	}
	if n.Pay != nil {
		if *n.Pay < 0 {
			return t, bad("pay", Text{"Das Gehalt kann nicht unter null liegen.", "The pay cannot be below zero."}, Text{"So ginge es an die Lohnabrechnung.", "It would go to the payroll like that."}, Text{"Trag das Gehalt brutto ein.", "Enter the gross pay."})
		}
		t.Pay = *n.Pay
	}
	if n.PayPer == "hour" || n.PayPer == "month" {
		t.PayPer = n.PayPer
	}
	if n.Notice != nil {
		t.Notice = *n.Notice
	}
	if n.TrialTo != nil {
		t.TrialTo = *n.TrialTo
		if t.TrialTo.After(n.Since.AddMonths(6).Add(-1)) {
			t.TrialTo = n.Since.AddMonths(6).Add(-1) // the law allows no more
		}
	} else if first && t.Kind != "trainee" {
		t.TrialTo = n.Since.AddMonths(6).Add(-1)
	}
	t.Why = n.Why
	if p.Start.IsZero() {
		p.Start = n.Since
		p.TimeFrom = civil.Max(n.Since, d.today())
	}
	if n.Since.Before(p.Start) {
		return t, bad("before-start", Text{"Da war noch niemand hier.", "Nobody was here yet."}, Text{"Der Beginn der Beschäftigung liegt später.", "The job starts later."}, Text{"Verschieb zuerst den ersten Arbeitstag.", "Move the first day of work first."})
	}
	if !t.Until.IsZero() {
		p.End = t.Until
	} else if !p.End.IsZero() && len(all) > 0 && !all[len(all)-1].Until.IsZero() && p.End == all[len(all)-1].Until {
		p.End = civil.Date{} // a fixed term became an open one
	}
	if err := d.savePerson(p); err != nil {
		return t, err
	}
	return t, d.exec(`INSERT INTO terms (`+termsCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (person, since) DO UPDATE SET kind = excluded.kind, until = excluded.until, trial_to = excluded.trial_to, week = excluded.week, leave = excluded.leave, pay = excluded.pay, pay_per = excluded.pay_per, notice = excluded.notice, notice_same = excluded.notice_same, why = excluded.why`,
		t.ID, t.Person, t.Since, t.Kind, t.Until, t.TrialTo, asJSON(t.Week), t.Leave, t.Pay, t.PayPer, t.Notice, t.NoticeSame, t.Why)
}

// Hire is someone who will work here.
type Hire struct {
	NewTerms
	Name    string     `json:"name,omitempty"`
	OwnMail string     `json:"ownMail,omitempty" jsonschema:"their private address, for the time before the first day"`
	Phone   string     `json:"phone,omitempty"`
	Title   string     `json:"title,omitempty" jsonschema:"what they will do, such as Baker"`
	Team    string     `json:"team,omitempty" jsonschema:"the team as it is called here, see listStaff"`
	Lead    string     `json:"lead,omitempty" jsonschema:"the id of who leads them; left out: who leads the team"`
	Start   civil.Date `json:"start" jsonschema:"the first day of work"`
	Street  string     `json:"street,omitempty"`
	Town    string     `json:"town,omitempty" jsonschema:"with the postcode"`
	Born    civil.Date `json:"born,omitzero"`
}

// Hire takes someone in: their file, their terms, the draft of the contract
// and the plan for the first days.
func (d *Do) Hire(h Hire) (File, error) {
	if !d.By.HR {
		return File{}, errNotYours
	}
	if h.Name == "" || h.Start.IsZero() {
		return File{}, bad("who-when", Text{"Wer fängt wann an?", "Who starts when?"}, Text{"Mehr als Name und erster Tag muss es für den Anfang nicht sein.", "A name and a first day are enough to begin with."}, Text{"Nenn mir beides.", "Name both."})
	}
	p := Person{ID: newID("p"), Name: h.Name, OwnMail: h.OwnMail, Phone: h.Phone, Title: h.Title, Team: h.Team, Lead: h.Lead, Street: h.Street, Town: h.Town, Born: h.Born, Start: h.Start, TimeFrom: civil.Max(h.Start, d.today())}
	if h.Person != "" {
		// Someone with an account whose job is only now entered.
		was, err := d.person(h.Person)
		if err != nil {
			return File{}, err
		}
		if !was.Start.IsZero() {
			return File{}, fault(409, "here", Text{was.Name + " arbeitet schon hier.", was.Name + " works here already."}, Text{"Seit dem " + was.Start.Time().Format("2.1.2006") + ".", "Since " + was.Start.String() + "."}, Text{"Ändere den Vertrag, statt neu einzustellen.", "Change the terms instead."}, "setTerms")
		}
		p.ID, p.Sub, p.Username, p.Mail, p.Active = was.ID, was.Sub, was.Username, was.Mail, was.Active
	}
	if p.Lead == "" && p.Team != "" {
		// Whoever leads most of the team leads the new one too.
		lead, _, err := one(d, text, `SELECT lead FROM people WHERE team = ? AND lead <> '' GROUP BY lead ORDER BY count(*) DESC LIMIT 1`, p.Team)
		if err != nil {
			return File{}, err
		}
		p.Lead = lead
	}
	num, _, err := one(d, func(r scanner) (n int, err error) { return n, r.Scan(&n) }, `SELECT max(100, coalesce(max(CAST(number AS INTEGER)), 0)) + 1 FROM people`)
	if err != nil {
		return File{}, err
	}
	p.Number = itoa(num)
	if err := d.savePerson(p); err != nil {
		return File{}, err
	}
	h.NewTerms.Person, h.Since = p.ID, h.Start
	if _, err := d.SetTerms(h.NewTerms); err != nil {
		return File{}, err
	}
	if p.Start.After(d.today().Add(-1)) {
		if err := d.planIn(p.ID); err != nil {
			return File{}, err
		}
	}
	return d.File(p.ID)
}

// Leaving is an end of a job.
type Leaving struct {
	Person  string     `json:"person"`
	By      law.Who    `json:"by,omitempty" jsonschema:"who gave notice: company or person; left out: both agreed, or a fixed term ends"`
	Arrives civil.Date `json:"arrives,omitzero" jsonschema:"the day the notice arrived, left out: today"`
	Last    civil.Date `json:"last,omitzero" jsonschema:"the last day; left out after a notice: the earliest the law and the contract allow"`
}

// LastDays answers "when would be the last day?" without ending anything.
type LastDays struct {
	Last  civil.Date `json:"last"`
	Court civil.Date `json:"court,omitzero"` // to then the person can go to court
	Leave float64    `json:"leave"`          // days of leave still to take or to pay out
	// PayOut is what those days are worth in cents, roughly, when they cannot
	// be taken. The payroll works out the amount.
	PayOut int64 `json:"payOut,omitempty"`
}

func (d *Do) LookAtLeaving(l Leaving) (LastDays, error) {
	p, err := d.may(l.Person)
	if err != nil {
		return LastDays{}, err
	}
	j, t, err := d.job(p)
	if err != nil {
		return LastDays{}, err
	}
	if len(t) == 0 {
		return LastDays{}, fault(409, "no-terms", Text{"Der Vertrag steht hier noch nicht.", "The contract is not in here yet."}, Text{"Die Frist hängt davon ab.", "The notice depends on it."}, Text{"Trag ihn zuerst ein.", "Enter it first."}, "setTerms")
	}
	if l.Arrives.IsZero() {
		l.Arrives = d.today()
	}
	now := t[len(t)-1]
	out := LastDays{Last: l.Last}
	if l.By != "" {
		n := law.Notice{Months: now.Notice, Same: now.NoticeSame}
		for _, x := range t {
			n.ProbationTo = civil.Max(n.ProbationTo, x.TrialTo)
		}
		least := law.LastDay(j, n, l.By, l.Arrives)
		if l.Last.IsZero() {
			out.Last = least
		} else if l.Last.Before(least) {
			return out, bad("too-soon", Text{"Das ist zu früh.", "That is too soon."}, Text{"Die Kündigungsfrist endet erst am " + least.Time().Format("2.1.2006") + ".", "The notice runs to " + least.String() + "."}, Text{"Nimm diesen Tag, oder einigt euch beide auf einen früheren.", "Take that day, or agree on an earlier one together."})
		}
		out.Court = law.Court(l.Arrives)
	}
	if out.Last.IsZero() {
		return out, bad("last-day", Text{"Welcher Tag ist der letzte?", "Which day is the last?"}, Text{"Wenn ihr euch geeinigt habt, gilt euer Tag.", "When both agreed, your day counts."}, Text{"Nenn mir den letzten Arbeitstag.", "Name the last day of work."})
	}
	was := p.End
	p.End = out.Last
	y, err := d.leaveOf(p, out.Last.Year())
	p.End = was
	if err != nil {
		return out, err
	}
	out.Leave = max(0, y.Left)
	if now.PayPer == "month" && (d.By.HR || p.ID == d.By.ID) { // it tells the pay, which a lead does not see
		out.PayOut = int64(out.Leave * float64(law.PayOut(now.Pay, now.Week.Days())))
	}
	return out, nil
}

// End ends a job on a day and plans what has to happen until then. A notice
// itself needs paper and a signature by hand; this only notes it.
func (d *Do) End(l Leaving) (File, error) {
	if !d.By.HR {
		return File{}, errNotYours
	}
	x, err := d.LookAtLeaving(l)
	if err != nil {
		return File{}, err
	}
	p, err := d.person(l.Person)
	if err != nil {
		return File{}, err
	}
	p.End = x.Last
	if err := d.savePerson(p); err != nil {
		return File{}, err
	}
	if err := d.planOut(p.ID); err != nil {
		return File{}, err
	}
	return d.File(p.ID)
}
