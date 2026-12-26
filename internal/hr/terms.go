package hr

import (
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

var termKinds = []string{"open", "fixed", "mini", "student", "trainee", "intern"}

// NewTerms are the terms someone works on from a day on. What is left out
// stays as it was, or is the company's usual.
type NewTerms struct {
	Person  string       `json:"person,omitempty" jsonschema:"their id from listStaff; when hiring only if they have an account here already, else leave it out"`
	Since   civil.Date   `json:"since,omitzero" jsonschema:"from this day on; left out: today, or the first day of work"`
	Kind    string       `json:"kind,omitempty" jsonschema:"open (no end), fixed, mini (Minijob), student, trainee or intern"`
	Until   civil.Date   `json:"until,omitzero" jsonschema:"the last day of a fixed term"`
	TrialTo *civil.Date  `json:"trialTo,omitempty" jsonschema:"the last day of the trial period; left out on a first contract: six months, a quarter of a fixed term, four months in an apprenticeship"`
	Hours   float64      `json:"hours,omitempty" jsonschema:"hours a week, spread evenly over the days"`
	Days    int          `json:"days,omitempty" jsonschema:"days of work a week"`
	Week    *law.Pattern `json:"week,omitempty" jsonschema:"minutes per weekday from Sunday to Saturday, instead of hours and days, for an uneven week"`
	Leave   *float64     `json:"leave,omitempty" jsonschema:"days of leave a year"`
	Pay     *int64       `json:"pay,omitempty" jsonschema:"gross pay in cents"`
	PayPer  string       `json:"payPer,omitempty" jsonschema:"month or hour"`
	Notice  *int         `json:"notice,omitempty" jsonschema:"agreed notice in months to the end of a month; 0: as the law says"`
	Why     string       `json:"why,omitempty" jsonschema:"what changed and why, for the file"`
	Reason  *string      `json:"reason,omitempty" jsonschema:"why the job has an end, if there is a reason the law knows: standing in for somebody who is away, work there is only for a time, a try. With one, the limits of two years and three extensions do not hold"`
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
	p, t, all, err := d.newTerms(p, n)
	if err != nil {
		return t, err
	}
	if err := d.savePerson(p); err != nil {
		return t, err
	}
	if err := d.exec(`INSERT INTO terms (`+termsCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (person, since) DO UPDATE SET kind = excluded.kind, until = excluded.until, trial_to = excluded.trial_to, week = excluded.week, leave = excluded.leave, pay = excluded.pay, pay_per = excluded.pay_per, notice = excluded.notice, notice_same = excluded.notice_same, why = excluded.why, reason = excluded.reason`,
		t.ID, t.Person, t.Since, t.Kind, t.Until, t.TrialTo, asJSON(t.Week), t.Leave, t.Pay, t.PayPer, t.Notice, t.NoticeSame, t.Why, t.Reason); err != nil {
		return t, err
	}
	d.tell(d.moved(p, all, t))
	i := slices.IndexFunc(all, func(x Terms) bool { return x.ID == t.ID })
	if i < 0 {
		return t, nil
	}
	was := all[i]
	was.Why = t.Why
	if was == t {
		return t, nil
	}
	if was.TrialTo != t.TrialTo {
		if _, err := d.replan(p); err != nil {
			return t, err
		}
	}
	if err := d.outdated(p, t.ID); err != nil || !p.Start.After(d.today()) {
		return t, err
	}
	return t, d.tellAgain(p.ID, "in") // later changes go out with the month
}

// workDays are the days of the week somebody works: Montag bis Donnerstag.
func workDays(w law.Pattern) Text {
	var de, en []string
	for i := 1; i <= 7; i++ {
		j := i
		for j <= 7 && w[j%7] > 0 {
			j++
		}
		if n := j - i; n > 2 {
			de, en = append(de, daysDE[i%7]+" bis "+daysDE[(j-1)%7]), append(en, time.Weekday(i%7).String()+" to "+time.Weekday((j-1)%7).String())
			i = j
		} else if n > 0 {
			de, en = append(de, daysDE[i%7]), append(en, time.Weekday(i%7).String())
		}
	}
	return Text{and(de, "und"), and(en, "and")}
}

// moved says what new terms change about pay, hours and leave. More pay or leave
// is the company's to give. Everything else holds only once both agree (section
// 311 (1) BGB): on its own the company could only give notice and offer the new
// terms with it (section 2 KSchG).
func (d *Do) moved(p Person, all []Terms, t Terms) (says Text) {
	i := slices.IndexFunc(all, func(x Terms) bool { return !x.Since.Before(t.Since) })
	if i < 0 {
		i = len(all)
	}
	if i == 0 && (len(all) == 0 || all[0].Since != t.Since || p.Start.After(d.today())) {
		return says // the first terms, or put right before the first day
	}
	was, name, asks, start := all[max(0, i-1)], first(p.Name), false, true
	say := func(who, does, de, en string) {
		if start {
			de, en = "Ab dem "+long(t.Since).DE+" "+does+" "+who+" "+de, "From "+long(t.Since).EN+" "+en
		} else {
			de, en = upper(who)+" "+does+" "+de, upper(en)
		}
		says, start = also(says, Text{de + ".", en + "."}), false
	}
	diff := func(more bool, by Text) Text {
		if more {
			return Text{", also " + by.DE + " mehr", ", " + by.EN + " more"}
		}
		return Text{", also " + by.DE + " weniger", ", " + by.EN + " less"}
	}
	per := map[string]Text{"hour": {" die Stunde", " an hour"}, "month": {" im Monat", " a month"}}
	now, then := t.Week.Weekly(), was.Week.Weekly()
	if t.Pay > 0 && was.Pay > 0 {
		pay, old, is, had := roundMoney(t.Pay), roundMoney(was.Pay), per[t.PayPer], per[was.PayPer]
		switch {
		case t.PayPer != was.PayPer:
			say(name, "bekommt", pay.DE+is.DE+" statt "+old.DE+had.DE, name+" gets "+pay.EN+is.EN+" instead of "+old.EN+had.EN)
		case t.Pay != was.Pay:
			x := diff(t.Pay > was.Pay, roundMoney(max(t.Pay-was.Pay, was.Pay-t.Pay)))
			say(name, "bekommt", pay.DE+is.DE+" statt "+old.DE+x.DE, name+" gets "+pay.EN+is.EN+" instead of "+old.EN+x.EN)
			asks = t.Pay < was.Pay
		case now != then && t.PayPer == "month":
			say("das Gehalt", "bleibt", "bei "+pay.DE+is.DE, "the pay stays at "+pay.EN+is.EN)
		}
		if a, b := t.hourly(), was.hourly(); a != b && (t.PayPer != was.PayPer || now != then && t.PayPer == "month") {
			says = also(says, Text{"Auf die Stunde gerechnet sind das " + Money(a).DE + " statt " + Money(b).DE + ".", "By the hour that is " + Money(a).EN + " instead of " + Money(b).EN + "."})
			asks = asks || a < b
		}
	}
	if now != then {
		x := diff(now > then, num(float64(max(now-then, then-now))/60))
		say("die Woche", "hat", hours(now).DE+" statt "+decimal(float64(then)/60)+x.DE, "the week has "+hours(now).EN+" instead of "+point(float64(then)/60)+x.EN)
		asks = true
	}
	if a, b := workDays(t.Week), workDays(was.Week); a != b {
		say(name, "arbeitet", a.DE+" statt "+b.DE, name+" works "+a.EN+" instead of "+b.EN)
	}
	if a, b := t.Leave/float64(max(1, t.Week.Days())), was.Leave/float64(max(1, was.Week.Days())); t.Leave != was.Leave {
		x := diff(t.Leave > was.Leave, num(max(t.Leave-was.Leave, was.Leave-t.Leave)))
		if t.Week.Days() != was.Week.Days() { // fewer days of work a week, fewer days of leave for the same weeks off
			if x = (Text{". Das sind " + decimal(a) + " Wochen statt " + decimal(b), ". That is " + point(a) + " weeks instead of " + point(b)}); max(a-b, b-a) < .1 {
				x = Text{". Das sind genauso viele Wochen wie bisher", ". That is as many weeks as before"}
			}
		}
		say(name, "hat", daysText(t.Leave).DE+" Urlaub im Jahr statt "+decimal(was.Leave)+x.DE, name+" has "+daysText(t.Leave).EN+" of leave a year instead of "+point(was.Leave)+x.EN)
		asks = asks || b-a >= .1
	}
	if asks {
		says = also(says, Text{"Das gilt nur, wenn " + name + " zustimmt. Ohne das Ja bleibt es, wie es war.", "It only holds if " + name + " agrees. Without that yes it stays as it was."})
	}
	return says
}

// hourly is the pay for an hour of work.
func (t Terms) hourly() int64 { return perHour(t.Pay, t.PayPer, t.Week.Weekly()) }

// perHour turns a month into an hour, 52 weeks over 12 months. What nobody entered stays nothing.
func perHour(pay int64, per string, weekly int) int64 {
	w := int64(weekly)
	if per == "hour" || w == 0 {
		return pay
	}
	return (pay*12*60 + w*26) / (w * 52)
}

// newTerms works out what new terms would be, with the person as they would stand
// then and the terms there are. Somebody who is not in here yet has none.
func (d *Do) newTerms(was Person, n NewTerms) (p Person, t Terms, all []Terms, err error) {
	p = was
	if all, err = d.terms(p.ID); err != nil {
		return
	}
	s, err := d.Settings()
	if err != nil {
		return
	}
	if n.Since.IsZero() {
		if n.Since = p.Start; n.Since.IsZero() || len(all) > 0 {
			n.Since = civil.Max(n.Since, d.today())
		}
	}
	if p.Stage(d.today()) == "left" { // what held while they were here can still be put right, and a term that went on
		if err = d.leftBy(p, n.Since.Add(-1), Text{"Fängt " + first(p.Name) + " wieder an, stell neu ein. Die alte Akte bleibt, wie sie ist.", "If " + first(p.Name) + " starts again, hire anew. The old file stays as it is."}, "hirePerson"); err != nil {
			return
		}
	}
	t = Terms{ID: newID("t"), Person: p.ID, Since: n.Since, Kind: "open", Week: law.Even(s.Weekly, 5), Leave: s.Leave, PayPer: "month", NoticeSame: true}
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
			return p, t, all, bad("kind", Text{"Was für ein Vertrag ist das?", "What kind of contract is it?"}, Text{"Möglich sind unbefristet, befristet, Minijob, Werkstudent, Ausbildung und Praktikum.", "It can be open ended, for a fixed term, a mini job, a student's, an apprenticeship or an internship."}, Text{"Wähle eines davon.", "Pick one."})
		}
		t.Kind = n.Kind
	}
	if n.Reason != nil {
		t.Reason = strings.TrimSpace(*n.Reason)
	}
	if !n.Until.IsZero() {
		t.Until = n.Until
		if t.Kind == "open" {
			t.Kind = "fixed"
		}
	} else if t.Kind == "open" {
		t.Until, t.Reason = civil.Date{}, ""
	}
	// Whoever came at 17 and is grown up by now is entered as they are today.
	on, age := civil.Max(n.Since, d.today()), -1
	minor := !p.Born.IsZero() && law.Age(p.Born, on) < 18
	if !p.Born.IsZero() {
		age = law.Age(p.Born, civil.YearStart(on.Year()))
	}
	had := t.Week.Days()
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
		if days < 1 || days > 6 {
			return p, t, all, tooMuch
		}
		t.Week = law.Even(int(hours*60+.5), days)
	}
	if days := t.Week.Days(); n.Leave == nil && had > 0 && days > 0 && had != days {
		// Fewer days a week, fewer days of leave, the same weeks off.
		t.Leave = float64(int(t.Leave/float64(had)*float64(days)*2+.5)) / 2
	}
	if t.Week.Weekly() > 48*60 || t.Week.Days() > 6 {
		return p, t, all, tooMuch
	}
	if minor && (t.Week.Weekly() > 40*60 || t.Week.Days() > 5) {
		return p, t, all, bad("minor-hours", Text{"So viele Stunden gehen nicht, " + First(p.Name) + " ist noch keine 18.", "That many hours do not work, " + First(p.Name) + " is not 18 yet."}, Text{"Bis dahin sind höchstens 40 Stunden an fünf Tagen in der Woche erlaubt.", "Until then at most 40 hours on five days a week are allowed."}, Text{"Verteil die Woche auf fünf Tage mit höchstens acht Stunden.", "Spread the week over five days of eight hours at most."})
	}
	if n.Leave != nil {
		t.Leave = *n.Leave
	}
	if least := law.LeastLeave(t.Week.Days(), age); t.Leave < least {
		if n.Leave != nil {
			why := Text{"Das Gesetz gibt jedem mindestens vier Wochen im Jahr.", "The law gives everyone at least four weeks a year."}
			if age >= 0 && age < 18 {
				why = Text{"Wer am 1. Januar noch keine 18 ist, bekommt mehr als die üblichen vier Wochen.", "Whoever is not 18 yet on January 1 gets more than the usual four weeks."}
			}
			return p, t, all, bad("leave", Text{"Das ist zu wenig Urlaub.", "That is too little leave."}, why, Text{"Trag mindestens " + decimal(least) + " Tage ein.", "Enter at least " + point(least) + " days."})
		}
		t.Leave = least
	}
	if slices.ContainsFunc(t.Week[:], func(m int) bool { return m < 0 || m > 24*60 }) {
		return p, t, all, bad("week", Text{"Diese Woche geht nicht auf.", "This week does not work out."}, Text{"Ein Tag hat zwischen null und 24 Stunden.", "A day has between zero and 24 hours."}, Text{"Schau noch einmal auf die Stunden je Tag.", "Check the hours of each day once more."})
	}
	if n.Pay != nil {
		if *n.Pay < 0 {
			return p, t, all, bad("pay", Text{"Das Gehalt kann nicht unter null liegen.", "The pay cannot be below zero."}, Text{"So ginge es an die Lohnabrechnung.", "It would go to the payroll like that."}, Text{"Trag das Gehalt brutto ein.", "Enter the gross pay."})
		}
		t.Pay = *n.Pay
	}
	if n.PayPer == "hour" || n.PayPer == "month" {
		t.PayPer = n.PayPer
	}
	if n.Notice != nil {
		t.Notice = *n.Notice
	}
	trainee := t.Kind == "trainee"
	switch {
	case n.TrialTo != nil && (trainee || !n.TrialTo.IsZero()):
		t.TrialTo = law.FitTrial(n.Since, *n.TrialTo, trainee)
	case n.TrialTo != nil:
		t.TrialTo = civil.Date{}
	case first || all[0].Since == n.Since && !t.TrialTo.IsZero() && (n.Kind != "" || !n.Until.IsZero()):
		t.TrialTo = law.Trial(n.Since, t.Until, trainee)
	}
	t.Why = n.Why
	if p.Start.IsZero() {
		p.Start = n.Since
		p.TimeFrom = civil.Max(n.Since, d.today())
	}
	if n.Since.Before(p.Start) {
		return p, t, all, bad("before-start", Text{"Da war noch niemand hier.", "Nobody was here yet."}, Text{"Der Beginn der Beschäftigung liegt später.", "The job starts later."}, Text{"Verschieb zuerst den ersten Arbeitstag.", "Move the first day of work first."})
	}
	if !t.Until.IsZero() {
		p.End = t.Until
	} else if !p.End.IsZero() && len(all) > 0 && !all[len(all)-1].Until.IsZero() && p.End == all[len(all)-1].Until {
		p.End = civil.Date{} // a fixed term became an open one
	}
	return p, t, all, nil
}

var tooMuch = bad("hours", Text{"So viele Stunden gehen nicht.", "That many hours do not work."}, Text{"Im Schnitt sind höchstens 48 Stunden an sechs Tagen in der Woche erlaubt.", "On average at most 48 hours on six days a week are allowed."}, Text{"Prüf die Zahl der Stunden und Tage.", "Check the hours and days."})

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

var errWhoWhen = bad("who-when", Text{"Wer fängt wann an?", "Who starts when?"}, Text{"Mehr als Name und erster Tag muss es für den Anfang nicht sein.", "A name and a first day are enough to begin with."}, Text{"Nenn mir beides.", "Name both."})

// Hire takes someone in: their file, their terms, the draft of the contract
// and the plan for the first days.
func (d *Do) Hire(h Hire) (File, error) {
	if !d.By.HR {
		return File{}, errNotYours
	}
	if h.Name == "" || h.Start.IsZero() {
		return File{}, errWhoWhen
	}
	p := Person{ID: newID("p"), Name: h.Name, OwnMail: h.OwnMail, Phone: h.Phone, Title: h.Title, Team: h.Team, Lead: h.Lead, Street: h.Street, Town: h.Town, Born: h.Born, Start: h.Start, TimeFrom: civil.Max(h.Start, d.today())}
	if h.Person != "" {
		// Someone with an account whose job is only now entered.
		was, err := d.person(h.Person)
		if err != nil {
			return File{}, err
		}
		if err := d.leftBy(was, d.today(), Text{"Fängt " + first(was.Name) + " wieder an, stell neu ein und lass die alte Akte dabei weg. Sie bleibt, wie sie ist.", "If " + first(was.Name) + " starts again, hire anew and leave the old file out. It stays as it is."}, "hirePerson"); err != nil {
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
	t, err := d.SetTerms(h.NewTerms)
	if err != nil {
		return File{}, err
	}
	if p.Start.After(d.today().Add(-1)) {
		if err := d.planIn(p.ID); err != nil {
			return File{}, err
		}
	}
	f, err := d.File(p.ID)
	if err != nil {
		return f, err
	}
	if f.Stage != "coming" { // else it stands there already
		f.Says = lacking(f.Missing)
	}
	more, err := d.heed(p, t)
	f.Says = also(f.Says, more)
	return f, err
}

// Leaving is an end of a job.
type Leaving struct {
	Person  string     `json:"person,omitempty" jsonschema:"their id; left out when only looking: the person asking"`
	By      law.Who    `json:"by,omitempty" jsonschema:"who gave notice: company or person; left out: both agreed, or a fixed term ends"`
	Arrives civil.Date `json:"arrives,omitzero" jsonschema:"the day the notice arrived, left out: today"`
	Last    civil.Date `json:"last,omitzero" jsonschema:"the last day; left out after a notice: the earliest the law and the contract allow"`
	Allowed bool       `json:"allowed,omitempty" jsonschema:"only when the state's authority allowed a notice by the company in writing, although the person is protected: around a birth, with parental or care leave"`
}

// LastDays answers "when would be the last day?" without ending anything.
type LastDays struct {
	Last  civil.Date `json:"last"`
	Court civil.Date `json:"court,omitzero" jsonschema:"only when the company gives notice: the last day to go to court about it"`
	Leave float64    `json:"leave"` // days of leave still to take or to pay out
	// Going is what comes on top but lapses on the day Lapses, before the end:
	// it is only worth something taken by then.
	Going  float64    `json:"going,omitempty" jsonschema:"days more that lapse before the last day unless they are taken by lapses; not in leave and never paid out"`
	Lapses civil.Date `json:"lapses,omitzero"`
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
	if err := d.mayEnd(p, l); err != nil {
		return LastDays{}, err
	}
	now := t[len(t)-1]
	out := LastDays{Last: l.Last}
	if l.By != "" {
		n := law.Notice{Months: now.Notice, Same: now.NoticeSame, Trainee: now.Kind == "trainee"}
		for _, x := range t {
			n.ProbationTo = civil.Max(n.ProbationTo, x.TrialTo)
		}
		least := law.LastDay(j, n, l.By, l.Arrives)
		if least.IsZero() {
			return out, fault(409, "apprentice", Text{"Nach der Probezeit kann die Firma eine Ausbildung nicht kündigen.", "After the trial period the company cannot give an apprentice notice."},
				Text{"Das geht nur aus einem schweren Grund, schriftlich und binnen zwei Wochen, nachdem ihr davon wisst. " + First(p.Name) + " selbst kann mit vier Wochen gehen.", "It takes a grave reason, in writing and within two weeks of learning of it. " + First(p.Name) + " can leave with four weeks' notice."},
				Text{"Ruf zuerst die Ausbildungsberatung eurer Kammer an. Habt ihr euch beide auf ein Ende geeinigt, trag nur den letzten Tag ein.", "Call the training advisers of your chamber first. If you both agreed on an end, enter only the last day."}, "")
		}
		if l.Last.IsZero() {
			out.Last = least
		} else if l.Last.Before(least) {
			return out, bad("too-soon", Text{"Das ist zu früh.", "That is too soon."}, Text{"Die Kündigungsfrist endet erst am " + least.Time().Format("2.1.2006") + ".", "The notice runs to " + least.String() + "."}, Text{"Nimm diesen Tag, oder einigt euch beide auf einen früheren.", "Take that day, or agree on an earlier one together."})
		}
		if l.By == law.Company {
			out.Court = law.Court(l.Arrives)
		}
	}
	if out.Last.IsZero() {
		return out, bad("last-day", Text{"Welcher Tag ist der letzte?", "Which day is the last?"}, Text{"Wenn ihr euch geeinigt habt, gilt euer Tag.", "When both agreed, your day counts."}, Text{"Nenn mir den letzten Arbeitstag.", "Name the last day of work."})
	}
	p.End = out.Last
	y, err := d.leaveAtEnd(p)
	if err != nil {
		return out, err
	}
	yet, err := d.leaveOf(p, out.Last.Year())
	if err != nil {
		return out, err
	}
	out.Leave = max(0, y.Left)
	if out.Going = y.Lapsed - yet.Lapsed; out.Going > 0 {
		out.Lapses = yet.Lapses
	}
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
	p, err := d.person(l.Person)
	if err != nil {
		return File{}, err
	}
	x, err := d.LookAtLeaving(l)
	if err != nil {
		return File{}, err
	}
	moved := !p.End.IsZero() && p.End != x.Last
	p.End = x.Last
	if err := d.savePerson(p); err != nil {
		return File{}, err
	}
	if err := d.planOut(p.ID); err != nil {
		return File{}, err
	}
	if moved {
		if err := d.tellAgain(p.ID, "out"); err != nil {
			return File{}, err
		}
	}
	f, err := d.File(p.ID)
	if x := d.Said(); x.DE != "" {
		f.Says = x
	}
	return f, err
}
