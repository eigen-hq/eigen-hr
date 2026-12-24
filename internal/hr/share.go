package hr

import (
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// First is what someone is called among colleagues.
func First(name string) string { return first(name) }

// Stretch is a span of days in words: from 3 to 7 March.
func Stretch(a, b civil.Date) Text { return stretch(a, b) }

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
	at := short(n.Day)
	switch n.Kind {
	case "came":
		return Text{n.Name + " ist seit " + at.DE + " dabei" + terms.DE, n.Name + " joined on " + at.EN + terms.EN}
	case "left":
		return Text{n.Name + " hatte am " + at.DE + " den letzten Tag", "The last day of " + n.Name + " was " + at.EN}
	case "terms":
		return Text{n.Name + " arbeitet ab " + at.DE + " zu neuen Bedingungen" + terms.DE, n.Name + " works on new terms from " + at.EN + terms.EN}
	}
	return Text{n.Name + " hat neue Angaben für das Gehalt (Anschrift, Bank, Steuer oder Kasse)", n.Name + " has new details for the pay (address, bank, tax or insurance)"}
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
				a.Files[i].Text = f.Text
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

// IsLead says whether someone works for the asker.
func (d *Do) IsLead() (bool, error) {
	if d.By.ID == "" {
		return false, nil
	}
	n, _, err := one(d, count, `SELECT count(*) FROM people WHERE lead = ? AND active = 1`, d.By.ID)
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
