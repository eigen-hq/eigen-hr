package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/roster"
)

// Entry is one person of a list the company brings along: what Hire takes, and
// what only somebody has who has been here for a while.
type Entry struct {
	Hire
	LeadName string     `json:"leadName,omitempty" jsonschema:"who leads them, by name, when the id is not known or they are in the same list"`
	Mail     string     `json:"mail,omitempty" jsonschema:"their address at work"`
	Number   string     `json:"number,omitempty" jsonschema:"personnel number in the payroll"`
	End      civil.Date `json:"end,omitzero" jsonschema:"their last day, if it is set already"`
	Left     *float64   `json:"left,omitempty" jsonschema:"days of leave they still have this year as of today"`
	Overtime *float64   `json:"overtime,omitempty" jsonschema:"hours on their time account as of today, below zero if they owe some"`
	IBAN     string     `json:"iban,omitempty"`
	TaxID    string     `json:"taxId,omitempty"`
	SocialNo string     `json:"socialNo,omitempty"`
	Insurer  string     `json:"insurer,omitempty"`
}

// Entered is an entry looked at: whom it is about and what is odd about it.
type Entered struct {
	Entry   Entry   `json:"entry"`
	Account bool    `json:"account,omitempty"` // has an account on the platform
	Skip    string  `json:"skip,omitempty" jsonschema:"why this one is left out: here (has a file already) or gone (left already)"`
	Notes   []Noted `json:"notes,omitempty"`
	lacks   []string
}

// Noted is something about an entry a person should know.
type Noted struct {
	Field string `json:"field"`
	Words Text   `json:"words"`
	Stops bool   `json:"stops,omitempty"` // it cannot be entered like this
}

// LookAtEntries finds out who of a list has an account or a file here already,
// and what is missing or cannot be right. It changes nothing.
func (d *Do) LookAtEntries(in []Entry) ([]Entered, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people`)
	if err != nil {
		return nil, err
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	names := map[string]int{} // everyone who could lead somebody
	for _, p := range all {
		names[roster.Fold(p.Name)]++
	}
	for _, e := range in {
		if names[roster.Fold(e.Name)] == 0 {
			names[roster.Fold(e.Name)] = 1
		}
	}
	seen := map[string]bool{}
	out := make([]Entered, 0, len(in))
	for _, e := range in {
		if e.Name == "" && !strings.HasPrefix(e.Person, "p_") {
			e.Name, e.Person = e.Person, "" // a name where the id belongs
		}
		e.Name = strings.TrimSpace(e.Name)
		x := Entered{Entry: e}
		note := func(field string, stops bool, de, en string) {
			x.Notes = append(x.Notes, Noted{field, Text{de, en}, stops})
		}
		p, known := match(all, e)
		who := roster.Fold(e.Name)
		if known {
			x.Entry.Person, x.Account = p.ID, p.Sub != ""
			who = p.ID
			if x.Entry.Name == "" {
				x.Entry.Name = p.Name
			}
		} else {
			x.Entry.Person = ""
		}
		switch {
		case x.Entry.Name == "":
			note("name", true, "Der Name fehlt.", "The name is missing.")
		case seen[who]:
			note("name", true, x.Entry.Name+" steht zweimal in der Liste.", x.Entry.Name+" is in the list twice.")
		}
		seen[who] = true
		switch {
		case known && !p.Start.IsZero():
			x.Skip = "here"
		case !e.End.IsZero() && e.End.Before(d.today()):
			x.Skip = "gone"
		}
		if x.Skip != "" {
			x.Notes = nil
			out = append(out, x)
			continue
		}
		if e.Start.IsZero() {
			note("start", true, "Der erste Tag fehlt.", "The first day is missing.")
		} else if !e.End.IsZero() && e.End.Before(e.Start) {
			note("end", true, "Der letzte Tag liegt vor dem ersten.", "The last day lies before the first.")
		}
		full := float64(s.Weekly) / 60
		hours, days := e.Hours, e.Days
		if e.Week != nil {
			hours, days = float64(e.Week.Weekly())/60, e.Week.Days()
		}
		if hours == 0 {
			hours = full
			note("hours", false, fmt.Sprintf("Die Stunden stehen nicht dabei, ich nehme %s in der Woche.", decimal(full)), fmt.Sprintf("The hours are not given, I take %s a week.", point(full)))
		} else if days == 0 && hours < .8*full {
			note("days", false, fmt.Sprintf("Auf wie viele Tage sich %s Stunden verteilen, steht nicht dabei. Ich nehme fünf.", decimal(hours)), fmt.Sprintf("How many days the %s hours are spread over is not given. I take five.", point(hours)))
		}
		if days == 0 {
			days = 5
		}
		if days > 6 || hours > 48 {
			note("hours", true, "So viele Stunden erlaubt das Gesetz nicht.", "The law does not allow that many hours.")
		}
		on, age := civil.Max(e.Start, d.today()), -1
		if !e.Born.IsZero() {
			age = law.Age(e.Born, civil.YearStart(on.Year()))
			if law.Age(e.Born, on) < 18 && (days == 6 || hours > 40) {
				note("hours", true, "Unter 18 sind höchstens 40 Stunden an fünf Tagen in der Woche erlaubt.", "Under 18 at most 40 hours on five days a week are allowed.")
			}
		}
		if least := law.LeastLeave(days, age); e.Leave != nil && *e.Leave < least {
			note("leave", true, fmt.Sprintf("Bei %d Tagen in der Woche sind mindestens %s Urlaubstage im Jahr Pflicht.", days, decimal(least)), fmt.Sprintf("With %d days a week the law wants at least %s days of leave a year.", days, point(least)))
		}
		if e.Kind == "fixed" && e.Until.IsZero() {
			note("until", false, "Bis wann der Vertrag befristet ist, steht nicht dabei.", "When the fixed term ends is not given.")
		}
		if e.IBAN != "" {
			if v, ok := IBAN(e.IBAN); ok {
				x.Entry.IBAN = v
			} else {
				x.Entry.IBAN = ""
				note("iban", false, "Die IBAN hat einen Zahlendreher, ich lasse sie weg.", "The IBAN has a mistake in it, I leave it out.")
			}
		}
		if e.LeadName != "" && e.Lead == "" && names[roster.Fold(e.LeadName)] != 1 {
			note("leadName", false, "Wer "+e.LeadName+" ist, weiß ich nicht. Die Leitung lässt sich nachtragen.", "I do not know who "+e.LeadName+" is. Who leads them can be entered later.")
		}
		lack := func(is bool, what string) {
			if is {
				x.lacks = append(x.lacks, what)
			}
		}
		lack(e.Pay == nil, "pay")
		lack(cmp.Or(e.Title, p.Title) == "", "title")
		lack(cmp.Or(e.Team, p.Team) == "" && (slices.ContainsFunc(all, func(p Person) bool { return p.Team != "" }) || slices.ContainsFunc(in, func(e Entry) bool { return e.Team != "" })), "team")
		lack(e.Left == nil && !e.Start.IsZero() && e.Start.Before(civil.YearStart(d.today().Year())), "left")
		out = append(out, x)
	}
	return out, nil
}

// Gaps says in a few words what a list does not hold, so that nobody finds it
// out one file at a time.
func Gaps(l []Entered) Text {
	who, lacks, left := []string{}, map[string][]string{}, false
	n := 0
	for _, x := range l {
		if x.Skip != "" || slices.ContainsFunc(x.Notes, func(n Noted) bool { return n.Stops }) {
			continue // left out, or a line somebody looks at first
		}
		if n++; len(x.lacks) > 0 {
			who, lacks[x.Entry.Name] = append(who, x.Entry.Name), x.lacks
			left = left || slices.Contains(x.lacks, "left")
		}
	}
	var out Text
	alike(who, lacks, func(l []string, what Text) {
		de, en := and(l, "und"), and(l, "and")
		if len(l) == n && n > 2 {
			de, en = "allen", "everyone"
		} else if len(l) > 6 {
			de, en = fmt.Sprintf("%s und %d weiteren", join(l[:3]), len(l)-3), fmt.Sprintf("%s and %d more", join(l[:3]), len(l)-3)
		}
		out.DE += "Bei " + de + " steht nicht dabei: " + what.DE + ". "
		out.EN += "Not given for " + en + ": " + what.EN + ". "
	})
	if out.DE != "" {
		out.DE, out.EN = out.DE+"Das lässt sich später nachtragen.", out.EN+"It can be entered later."
	}
	if left {
		out.DE, out.EN = out.DE+" Nach dem Resturlaub frage ich danach in einem Rutsch.", out.EN+" I ask for the leave left afterwards, in one go."
	}
	return out
}

// match finds who an entry is about: by id, by address, by name if only one
// person is called that.
func match(all []Person, e Entry) (Person, bool) {
	is := func(f func(Person) bool) (Person, bool) {
		i := slices.IndexFunc(all, f)
		if i < 0 {
			return Person{}, false
		}
		return all[i], !slices.ContainsFunc(all[i+1:], f)
	}
	if e.Person != "" {
		return is(func(p Person) bool { return p.ID == e.Person })
	}
	for _, m := range []string{e.Mail, e.OwnMail} {
		if m != "" {
			if p, ok := is(func(p Person) bool { return strings.EqualFold(p.Mail, m) || strings.EqualFold(p.OwnMail, m) }); ok {
				return p, true
			}
		}
	}
	name := roster.Fold(e.Name)
	return is(func(p Person) bool { return name != "" && roster.Fold(p.Name) == name })
}

// Enter opens the files of a whole list at once. It takes all of it or, if
// something stands in the way, nothing.
func (d *Do) Enter(in []Entry) ([]Person, error) {
	l, err := d.LookAtEntries(in)
	if err != nil {
		return nil, err
	}
	for i, x := range l {
		for _, n := range x.Notes {
			if n.Stops {
				who := Text{"Bei " + x.Entry.Name, "for " + x.Entry.Name}
				if x.Entry.Name == "" {
					who = Text{fmt.Sprintf("In Zeile %d", i+1), fmt.Sprintf("in line %d", i+1)}
				}
				return nil, bad("entry", Text{who.DE + " fehlt noch etwas.", "Something is missing " + who.EN + "."}, Text{n.Words.DE + " Bis dahin habe ich niemanden eingetragen.", n.Words.EN + " I have entered nobody so far."}, Text{"Trag es nach, oder lass die Zeile weg.", "Fill it in, or leave the line out."})
			}
		}
	}
	out := []Person{}
	leads := [][2]string{} // the new file, and who should lead it by name
	for _, x := range l {
		if x.Skip != "" {
			continue
		}
		f, err := d.Hire(x.Entry.Hire)
		if err != nil {
			return nil, err
		}
		id := f.Person.ID
		c := Change{ID: id}
		some := func(dst **string, v string) {
			if v = strings.TrimSpace(v); v != "" {
				*dst = &v
			}
		}
		some(&c.Number, x.Entry.Number)
		some(&c.IBAN, x.Entry.IBAN)
		some(&c.TaxID, x.Entry.TaxID)
		some(&c.SocialNo, x.Entry.SocialNo)
		some(&c.Insurer, x.Entry.Insurer)
		p, err := d.ChangePerson(c)
		if err != nil {
			return nil, err
		}
		if p.Mail == "" && x.Entry.Mail != "" {
			p.Mail = x.Entry.Mail
			if err := d.savePerson(p); err != nil {
				return nil, err
			}
		}
		if err := d.KeepBalance(Balance{Person: id, Left: x.Entry.Left, Overtime: x.Entry.Overtime}); err != nil {
			return nil, err
		}
		if !x.Entry.End.IsZero() {
			if _, err := d.End(Leaving{Person: id, Last: x.Entry.End}); err != nil {
				return nil, err
			}
		}
		if x.Entry.LeadName != "" && x.Entry.Lead == "" {
			leads = append(leads, [2]string{id, x.Entry.LeadName})
		}
		out = append(out, p)
	}
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people`)
	if err != nil {
		return nil, err
	}
	for _, l := range leads {
		id := l[0]
		lead, ok := match(all, Entry{Hire: Hire{Name: l[1]}})
		if !ok || d.checkLead(id, lead.ID) != nil { // nobody, or a circle: it stays open
			continue
		}
		if _, err := d.ChangePerson(Change{ID: id, Lead: &lead.ID}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Balance is what someone brings along from the time before they were in here.
type Balance struct {
	Person   string   `json:"person" jsonschema:"their id"`
	Left     *float64 `json:"left,omitempty" jsonschema:"days of leave they still have this year as of today, what is planned not taken off"`
	Overtime *float64 `json:"overtime,omitempty" jsonschema:"hours on their time account as of today, below zero if they owe some"`
}

// KeepBalance starts someone's accounts with what they have, so that nobody
// has to enter the time before.
func (d *Do) KeepBalance(b Balance) error {
	if !d.By.HR {
		return errNotYours
	}
	if b.Left == nil && b.Overtime == nil {
		return nil
	}
	p, err := d.person(b.Person)
	if err != nil {
		return err
	}
	if b.Left != nil {
		p.Carried, p.CarriedYear = 0, d.today().Year()
		y, err := d.leaveOf(p, p.CarriedYear)
		if err != nil {
			return err
		}
		p.Carried = *b.Left - y.Left - y.Planned
	}
	if b.Overtime != nil {
		p.TimeBefore = 0
		if err := d.savePerson(p); err != nil {
			return err
		}
		s, err := d.Days(p.ID, civil.Span{From: d.today(), To: d.today()}, nil)
		if err != nil {
			return err
		}
		p.TimeBefore = int(*b.Overtime*60) - s.Balance
	}
	return d.savePerson(p)
}

// point is a number as English writes it.
func point(v float64) string { return strings.Replace(decimal(v), ",", ".", 1) }

// Unsure lists who was here before the app was and about whose leave nobody
// has said yet what is left of it.
func (d *Do) Unsure() ([]Person, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	year := d.today().Year()
	if d.today().Month() < 4 { // what was left at the end of the year still counts
		year--
	}
	return list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE carried_year = 0 AND start <> '' AND start < time_from AND start <= ?1 AND (end = '' OR end >= ?1) AND time_from >= ?2 ORDER BY name COLLATE NOCASE`, d.today(), civil.YearStart(year))
}

// KeepList notes a handed in list, so it is deleted soon: it holds what
// everyone earns. A file that is part of somebody's file stays.
func (d *Do) KeepList(file int64) error {
	return d.exec(`INSERT INTO x_lists (file, at) SELECT ?1, ?2
		WHERE NOT EXISTS (SELECT 1 FROM papers WHERE file = CAST(?1 AS TEXT)) AND NOT EXISTS (SELECT 1 FROM applicants a, json_each(a.files) f WHERE f.value ->> 'id' = CAST(?1 AS TEXT))
		AND NOT EXISTS (SELECT 1 FROM proofs WHERE file = CAST(?1 AS TEXT)) AND NOT EXISTS (SELECT 1 FROM briefing_texts WHERE file = CAST(?1 AS TEXT))
		ON CONFLICT (file) DO NOTHING`, file, d.stamp())
}

// TakeLists says which lists can go now: all, or the ones of days before.
func (d *Do) TakeLists(old bool) ([]int64, error) {
	upto := d.stamp()
	if old {
		upto = d.today().String()
	}
	l, err := list(d, func(r scanner) (id int64, err error) { return id, r.Scan(&id) }, `SELECT file FROM x_lists WHERE at <= ?`, upto)
	if err != nil {
		return nil, err
	}
	return l, d.exec(`DELETE FROM x_lists WHERE at <= ?`, upto)
}
