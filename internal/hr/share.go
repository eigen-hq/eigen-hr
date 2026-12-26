package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// First is what someone is called among colleagues.
func First(name string) string { return first(name) }

// Stretch is a span of days in words: from 3 to 7 March.
func Stretch(a, b civil.Date) Text { return stretch(a, b) }

// OnDays names some days, or how many it are.
func OnDays(l []civil.Date) Text { return onDays(l) }

// And joins names the way people do.
func And(l []string, word string) string { return and(l, word) }

// NoStop leaves the stop of a German day away where the sentence ends with it.
func NoStop(s string) string { return noStop(s) }

// Stretch names the year too where it is not this one.
func (d *Do) Stretch(a, b civil.Date) Text {
	x, last := stretch(a, b), civil.Max(a, b)
	if y := last.Year(); y != d.today().Year() {
		x.DE, x.EN = x.DE+itoa(y), x.EN+" "+itoa(y)
	}
	return x
}

// Reach is the address mail to someone goes to: their work address, or the
// private one while they have no account or have none any more.
func (p Person) Reach() string {
	if p.Sub == "" || p.Mail == "" {
		return cmp.Or(p.OwnMail, p.Mail)
	}
	return p.Mail
}

// Lead is a person with who leads them, for the app to write to.
func (d *Do) Lead(id string) (p, lead Person, err error) {
	if p, err = d.person(id); err != nil || p.Lead == "" {
		return p, lead, err
	}
	lead, err = d.person(p.Lead)
	return p, lead, err
}

// Accounts are the people with an account, by its id.
func (d *Do) Accounts() (map[string]Account, error) {
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE sub <> ''`)
	out := map[string]Account{}
	for _, p := range l {
		out[p.Sub] = Account{Sub: p.Sub, Username: p.Username, Name: p.Name, Mail: p.Mail, Active: p.Active}
	}
	return out, err
}

// ForAccount is someone whose account is to be made or closed: for who looks
// after people, and for who runs the IT, who opens no file for it.
func (d *Do) ForAccount(id string) (Person, error) {
	if !d.By.HR && !d.By.Admin {
		return Person{}, errNotYours
	}
	return d.person(id)
}

// ForNewAccount is ForAccount for one that is to be opened: whoever has left gets none.
func (d *Do) ForNewAccount(id string) (Person, error) {
	p, err := d.ForAccount(id)
	if err == nil {
		err = d.leftBy(p, d.today(), Text{}, "")
	}
	return p, err
}

// KeepUsername notes the account someone will have, so that it is found when
// it comes.
func (d *Do) KeepUsername(id, name string) error {
	return d.exec(`UPDATE people SET username = ?, changed = ? WHERE id = ? AND sub = ''`, name, d.stamp(), id)
}

// StepDone ticks a step the app carried out: in/account.
func (d *Do) StepDone(person, step, said string) error {
	plan, key, _ := strings.Cut(step, "/")
	return d.exec(`UPDATE steps SET done = ?, done_by = ?, said = ? WHERE person = ? AND plan = ? AND key = ? AND done = ''`, d.stamp(), d.By.ID, said, person, plan, key)
}

// asked marks a step the IT was asked for by mail.
const asked = "asked"

// AskIT hands a step to who runs the IT: it waits there from today on, and no
// more with who asked.
func (d *Do) AskIT(person, step string) error {
	plan, key, _ := strings.Cut(step, "/")
	return d.exec(`UPDATE steps SET due = min(due, ?), said = ? WHERE person = ? AND plan = ? AND key = ? AND done = ''`, d.today(), asked, person, plan, key)
}

// PaySheet is what the payroll office needs to register someone, or to sign them off.
type PaySheet struct {
	Name  string
	Step  string // in/payroll or out/payroll
	Again bool   // they have it already, and something in it has changed
	Lines Text   // the lines of the mail
	Lacks []string
}

func (d *Do) PaySheet(id string) (x PaySheet, err error) {
	if !d.By.HR {
		return x, errNotYours
	}
	f, err := d.File(id)
	if err != nil {
		return x, err
	}
	p, facts := f.Person, *f.PayFacts // the asker looks after people, so they are there
	x = PaySheet{Name: p.Name, Step: "in/payroll"}
	// The end of a fixed term is known from the first day on; that alone is no leaving.
	open := slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Plan == "in" && s.Key == "payroll" && s.Done == "" })
	goes := slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Plan == "out" })
	if goes || !p.End.IsZero() && !open && !p.Start.After(d.today()) {
		x.Step = "out/payroll"
	}
	x.Again = slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Plan+"/"+s.Key == x.Step && s.Said == again })
	day := func(x civil.Date) Text { return Text{german(x), x.Time().Format("2 January 2006")} }
	var de, en strings.Builder
	line := func(name, v Text) {
		if v.DE != "" {
			fmt.Fprintf(&de, "\n- %s: %s", name.DE, v.DE)
			fmt.Fprintf(&en, "\n- %s: %s", name.EN, v.EN)
		}
	}
	same := func(s string) Text { return Text{s, s} }
	line(Text{"Name", "Name"}, same(p.Name))
	line(Text{"Personalnummer", "Staff number"}, same(p.Number))
	if x.Step == "out/payroll" {
		line(Text{"Letzter Tag", "Last day"}, day(p.End))
		line(Text{"Urlaub, der noch offen ist", "Leave still open"}, daysText(max(0, f.Leave.Left)))
		x.Lines = Text{de.String(), en.String()}
		return x, nil
	}
	line(Text{"Erster Tag", "First day"}, day(p.Start))
	line(Text{"Aufgabe", "Job title"}, same(p.Title))
	if n := len(f.Terms); n > 0 {
		t := f.Terms[n-1]
		x := News{Weekly: t.Week.Weekly(), Pay: t.Pay, PayPer: t.PayPer, Term: t.Kind}.terms()
		line(Text{"Vertrag", "Contract"}, Text{strings.TrimPrefix(x.DE, ", "), strings.TrimPrefix(x.EN, ", ")})
		if !t.Until.IsZero() {
			line(Text{"Befristet bis", "Ends on"}, day(t.Until))
		}
	}
	if !p.Born.IsZero() {
		line(Text{"Geboren", "Born"}, day(p.Born))
	}
	line(Text{"Anschrift", "Address"}, same(strings.Trim(p.Street+", "+p.Town, ", ")))
	line(Text{"Steuer-Identifikationsnummer", "Tax number"}, same(facts.TaxID))
	line(Text{"Sozialversicherungsnummer", "Social security number"}, same(facts.SocialNo))
	insurer := same(facts.Insurer)
	if facts.PrivateInsured && facts.Insurer != "" {
		insurer = Text{facts.Insurer + ", privat", facts.Insurer + ", private"}
	}
	line(Text{"Krankenkasse", "Health insurance"}, insurer)
	line(Text{"IBAN", "IBAN"}, same(facts.IBAN))
	x.Lines, x.Lacks = Text{de.String(), en.String()}, f.Missing
	return x, nil
}

var lackNames = map[string]Text{
	"start": {"der erste Tag", "the first day"}, "terms": {"der Vertrag", "the contract"}, "title": {"die Stelle", "the job title"}, "team": {"das Team", "the team"}, "address": {"die Anschrift", "the address"}, "born": {"der Geburtstag", "the date of birth"},
	"pay": {"das Gehalt", "the pay"}, "until": {"das Ende der Ausbildung", "the end of the apprenticeship"}, "iban": {"die Bankverbindung", "the bank account"}, "taxId": {"die Steuer-ID", "the tax number"},
	"socialNo": {"die Sozialversicherungsnummer", "the social security number"}, "insurer": {"die Krankenkasse", "the health insurance"}, "company": {"der Name eurer Firma", "the name of your company"}, "companyAddress": {"die Anschrift eurer Firma", "the address of your company"},
	"tasks": {"die Aufgaben", "the tasks"}, "left": {"der Resturlaub", "the leave left"}, "judgement": {"das Urteil über Leistung und Verhalten", "the judgement on work and conduct"},
}

// Missing names what is missing the way people say it: the address and the date of birth.
func Missing(what []string) Text {
	var de, en []string
	for _, k := range what {
		if n, ok := lackNames[k]; ok {
			de, en = append(de, n.DE), append(en, n.EN)
		}
	}
	return Text{and(de, "und"), and(en, "and")}
}

// alike says for whom the same is missing, together: "Ali und Mia" and what.
func alike(who []string, lacks map[string][]string, say func(who []string, what Text)) {
	for len(who) > 0 {
		what := lacks[who[0]]
		same := func(name string) bool { return slices.Equal(lacks[name], what) }
		l := slices.DeleteFunc(slices.Clone(who), func(name string) bool { return !same(name) })
		who = slices.DeleteFunc(slices.Clone(who), same)
		say(l, Missing(what))
	}
}

// Money is cents as people read them.
func Money(cents int64) Text {
	de := euro(cents)
	return Text{de, "€" + strings.NewReplacer(".", ",", ",", ".").Replace(strings.TrimSuffix(de, " Euro"))}
}

var jobKinds = map[string]Text{
	"open": {"unbefristet", "without an end"}, "fixed": {"befristet", "with an end"}, "mini": {"Minijob", "Minijob"},
	"student": {"Werkstudent", "working student"}, "trainee": {"Ausbildung", "apprenticeship"}, "intern": {"Praktikum", "internship"},
}

// Line is a piece of news for the payroll in one line.
func (n News) Line() Text {
	terms, at := n.terms(), short(n.Day)
	switch n.Kind {
	case "came":
		return Text{n.Name + " ist seit " + at.DE + " dabei" + terms.DE, n.Name + " joined on " + at.EN + terms.EN}
	case "left":
		return Text{n.Name + " hatte am " + at.DE + " den letzten Tag", "The last day of " + n.Name + " was " + at.EN}
	case "terms":
		return Text{n.Name + " arbeitet ab " + at.DE + " zu neuen Bedingungen" + terms.DE, n.Name + " works on new terms from " + at.EN + terms.EN}
	case "late":
		return Text{n.Name + ", Nachtrag für " + monthName(n.Day).DE + ": " + n.Late.DE, n.Name + ", late for " + monthName(n.Day).EN + ": " + n.Late.EN}
	}
	return Text{n.Name + " hat neue Angaben für das Gehalt (Anschrift, Bank, Steuer oder Kasse)", n.Name + " has new details for the pay (address, bank, tax or insurance)"}
}

// terms is the hours, the pay and the kind of contract, each after a comma.
func (n News) terms() Text {
	per := Text{" im Monat", " a month"}
	if n.PayPer == "hour" {
		per = Text{" je Stunde", " an hour"}
	}
	terms := Text{}
	if n.Weekly > 0 {
		h := strings.Replace(fmt.Sprintf("%g", float64(n.Weekly)/60), ".", ",", 1)
		terms = Text{", " + h + " Stunden die Woche", fmt.Sprintf(", %g hours a week", float64(n.Weekly)/60)}
	}
	if n.Pay > 0 {
		m := Money(n.Pay)
		terms = Text{terms.DE + ", " + m.DE + per.DE, terms.EN + ", " + m.EN + per.EN}
	}
	if k, ok := jobKinds[n.Term]; ok {
		terms = Text{terms.DE + ", " + k.DE, terms.EN + ", " + k.EN}
	}
	return terms
}

// Line is a one-off in one line.
func (e Extra) Line() Text {
	if e.Minutes != 0 {
		return Text{fmt.Sprintf("%s, %s auszahlen", e.Title, clock(e.Minutes)), fmt.Sprintf("%s, pay out %s", e.Title, clock(e.Minutes))}
	}
	m := Money(e.Cents)
	return Text{e.Title + ", " + m.DE + " brutto", e.Title + ", " + m.EN + " gross"}
}

// JobAt is the id of the open job at a public address.
func (d *Do) JobAt(slug string) (string, error) {
	id, ok, err := one(d, text, `SELECT id FROM jobs WHERE slug = ? AND state = 'open'`, slug)
	if err == nil && !ok {
		err = notFound("Diese Stelle", "This job")
	}
	return id, err
}

// Hello is what someone without an account sees through their own link: before
// the first day and for a while after the last.
type Hello struct {
	Person  Person
	Stage   string
	Lead    string
	Papers  []Paper
	Missing []string
	Facts   PayFacts
}

// Hello opens the asker's own welcome page. It closes once they have an
// account, and three months after they left.
func (d *Do) Hello() (Hello, error) {
	f, err := d.File("me")
	if err != nil {
		return Hello{}, err
	}
	if f.Person.Sub != "" && f.Person.Active || f.Stage == "left" && f.Person.End.Add(90).Before(d.today()) {
		return Hello{}, fault(410, "closed", Text{"Dieser Link gilt nicht mehr.", "This link no longer works."}, Text{"Er ist nur für die Zeit, in der es noch kein Konto gibt.", "It is only for the time without an account."}, Text{"Melde dich an, dort steht alles.", "Sign in, everything is there."}, "")
	}
	h := Hello{Person: f.Person, Stage: f.Stage, Missing: f.Missing, Facts: *f.PayFacts}
	for _, p := range f.Papers {
		if p.State == "draft" || !p.Seen {
			continue
		}
		if p, err = d.Paper(p.ID); err != nil {
			return h, err
		}
		h.Papers = append(h.Papers, p)
	}
	if f.Person.Lead != "" {
		h.Lead = d.Name(f.Person.Lead)
	}
	return h, nil
}

// KeepTexts notes the words found in an application's files.
func (d *Do) KeepTexts(id string, files []Attached) error {
	a, err := d.Applicant(id)
	if err != nil {
		return err
	}
	for i := range a.Files {
		for _, f := range files {
			if f.ID != "" && f.ID == a.Files[i].ID {
				a.Files[i].Text, a.Files[i].ByEye, a.Files[i].Closed = f.Text, f.ByEye, f.Closed
			}
		}
	}
	return d.saveApplicant(a)
}

// Needs are what the job of an application asks for.
func (d *Do) Needs(job string) ([]string, error) {
	j, err := d.job1(job)
	return j.Needs, err
}

// works picks who works here: with an account, or entered with a first day and
// not gone yet. Many have no account of their own.
const works = `(active = 1 OR start <> '' AND (end = '' OR end >= ?))`

// IsLead says whether someone works for the asker.
func (d *Do) IsLead() (bool, error) {
	if d.By.ID == "" {
		return false, nil
	}
	n, _, err := one(d, count, `SELECT count(*) FROM people WHERE lead = ? AND `+works, d.By.ID, d.today())
	return n > 0, err
}

// Lang is the language the company writes in.
func (d *Do) Lang() string {
	s, err := d.Settings()
	if err != nil {
		return "de"
	}
	return s.Lang
}
