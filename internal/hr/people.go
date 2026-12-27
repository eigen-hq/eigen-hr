package hr

import (
	"cmp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Person is someone who works here, will, or did.
type Person struct {
	ID          string      `json:"id"`
	Sub         string      `json:"-"`
	Username    string      `json:"username"`
	Name        string      `json:"name"`
	Mail        string      `json:"mail"`
	OwnMail     string      `json:"ownMail,omitempty"`
	Phone       string      `json:"phone,omitempty"`
	Born        civil.Date  `json:"born,omitzero"`
	Street      string      `json:"street,omitempty"`
	Town        string      `json:"town,omitempty"`
	Title       string      `json:"title"`
	Team        string      `json:"team"`
	Lead        string      `json:"lead"`
	Region      civil.State `json:"region,omitempty"`
	Start       civil.Date  `json:"start,omitzero"`
	End         civil.Date  `json:"end,omitzero"`
	Number      string      `json:"number,omitempty"`
	TimeFrom    civil.Date  `json:"timeFrom,omitzero"`
	TimeBefore  int         `json:"timeBefore,omitempty"`
	Carried     float64     `json:"-"`
	CarriedYear int         `json:"-"`
	Active      bool        `json:"active"`
	// Aside is an account of nobody who is employed here (KeepAside).
	Aside bool `json:"aside,omitempty"`
}

const personCols = `id, sub, username, name, mail, own_mail, phone, born, street, town, title, team, lead, region, start, end, number, time_from, time_before, carried, carried_year, active, aside`

func scanPerson(r scanner) (p Person, err error) {
	return p, r.Scan(&p.ID, &p.Sub, &p.Username, &p.Name, &p.Mail, &p.OwnMail, &p.Phone, &p.Born, &p.Street, &p.Town, &p.Title, &p.Team, &p.Lead, &p.Region, &p.Start, &p.End, &p.Number, &p.TimeFrom, &p.TimeBefore, &p.Carried, &p.CarriedYear, &p.Active, &p.Aside)
}

// Stage says where someone is on their way: coming, here, or left. Someone
// with an account and nothing else is new: nobody has said yet since when and
// on what terms they work here. Aside is an account of nobody employed here.
func (p Person) Stage(today civil.Date) string {
	switch {
	case p.Start.IsZero() && p.Aside:
		return "aside"
	case p.Start.IsZero():
		return "new"
	case p.Start.After(today):
		return "coming"
	case !p.End.IsZero() && p.End.Before(today):
		return "left"
	}
	return "here"
}

func (d *Do) person(id string) (Person, error) {
	if id == "" {
		return Person{}, bad("whom", Text{"Um wen geht es?", "Who is it about?"}, Text{"Ohne den Menschen kann ich nichts eintragen und nichts ausrechnen.", "Without the person I can enter nothing and work nothing out."}, Text{"Such ihn in der Liste.", "Look for them in the list."})
	}
	return once(d, "person/"+id, func() (Person, error) {
		p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ?`, id)
		if err == nil && !ok {
			err = notFound("Diesen Menschen", "This person")
		}
		return p, err
	})
}

// leftBy refuses what only makes sense for somebody who works here on a day, when their last day was before it.
func (d *Do) leftBy(p Person, on civil.Date, next Text, op string) error {
	if p.End.IsZero() || !p.End.Before(on) {
		return nil
	}
	name, end, left := first(p.Name), long(p.End), p.End.Before(d.today())
	head := Text{name + " ist dann nicht mehr bei uns.", name + " is no longer with us then."}
	why := Text{"Der letzte Tag ist der " + end.DE + ".", "The last day is " + end.EN + "."}
	switch {
	case left:
		head, why = Text{name + " ist nicht mehr bei uns.", name + " is no longer with us."}, Text{"Der letzte Tag war der " + end.DE + ".", "The last day was " + end.EN + "."}
	case p.ID == d.By.ID:
		head = Text{"Dann bist du nicht mehr bei uns.", "You are no longer with us then."}
	}
	if next.DE == "" {
		if next = (Text{"Prüf den Tag.", "Check the day."}); left {
			next = Text{"Schau nach, ob jemand anderes gemeint ist.", "See whether somebody else is meant."}
		}
	}
	return fault(409, "left", head, why, next, op)
}

// leads says whether the asker leads p: directly, as the lead of their lead,
// or for now, in place of a lead who is away.
func (d *Do) leads(p Person) (bool, error) {
	if d.By.ID == "" {
		return false, nil
	}
	at, seen := p.Lead, []string{}
	for at != "" && !slices.Contains(seen, at) {
		if at == d.By.ID {
			return true, nil
		}
		seen = append(seen, at)
		next, err := once(d, "lead/"+at, func() (string, error) {
			lead, _, err := one(d, text, `SELECT lead FROM people WHERE id = ?`, at)
			return lead, err
		})
		if err != nil {
			return false, err
		}
		at = next
	}
	// While a lead is away, their stand-in stands where they do.
	who, err := d.answers(p)
	return err == nil && who == d.By.ID && p.ID != d.By.ID, err
}

// may reads someone the asker may act for: themself, who they lead, or
// everyone for who looks after people.
func (d *Do) may(id string) (Person, error) {
	if id == "" || id == "me" {
		id = d.By.ID
		if id == "" {
			return Person{}, fault(409, "no-entry", Text{"Dich gibt es hier noch nicht.", "You are not in here yet."},
				Text{"Dein Konto ist neu, es kommt gewöhnlich binnen einer Minute an.", "Your account is new, it usually arrives within a minute."}, Text{"Lade die Seite gleich noch einmal.", "Load the page again in a moment."}, "")
		}
	}
	p, err := d.person(id)
	if err != nil || d.By.HR || p.ID == d.By.ID {
		return p, err
	}
	ok, err := d.leads(p)
	if err == nil && !ok {
		err = d.notYours(p)
	}
	return p, err
}

// notYours refuses what is up to who leads somebody, and names them: everyone
// may know who that is.
func (d *Do) notYours(p Person) error {
	lead := d.Name(p.Lead)
	if lead == "" || p.Stage(d.today()) != "here" {
		return errNotYours
	}
	return fault(403, "not-yours", notOpen, Text{"Zuständig für " + p.Name + " ist " + lead + ".", p.Name + " is led by " + lead + "."},
		Text{"Frag " + lead + ".", "Ask " + lead + "."}, "")
}

// Named says whom to ask where a refusal only says that it is up to who looks
// after people.
func (d *Do) Named(err error) error {
	if err != errNotYours || d.By.HR {
		return err
	}
	return fault(403, "not-yours", notOpen, notOpenWhy, d.askThem(), "")
}

// Card is what everyone may know about a colleague.
type Card struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Title string     `json:"title"`
	Team  string     `json:"team"`
	Lead  string     `json:"lead"`
	Mail  string     `json:"mail"`
	Stage string     `json:"stage"`
	Start civil.Date `json:"start,omitzero"`
	// Away until this day, for whatever reason: the reason is theirs.
	Away civil.Date `json:"away,omitzero"`
	// Mine: the asker may open the file.
	Mine bool `json:"mine"`
	// Kind is for them, for who leads them and for who looks after people, as in the file.
	Kind string `json:"kind,omitempty" jsonschema:"their contract today: open (no end), fixed, mini (Minijob), student, trainee or intern; left out: not the asker's to see, or nothing is entered"`
}

// People is everyone who works here or soon will, as colleagues see them.
// Who left shows only to those who look after people.
func (d *Do) People() ([]Card, error) {
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	today, out := d.today(), []Card{}
	away, err := list(d, func(r scanner) (a struct {
		who  string
		last civil.Date
	}, err error) {
		return a, r.Scan(&a.who, &a.last)
	}, `SELECT person, last FROM absences WHERE state = 'yes' AND first <= ? AND (last = '' OR last >= ?)`, today, today)
	if err != nil {
		return nil, err
	}
	terms, err := list(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE ? OR `+untold+` ORDER BY person, since`, d.By.HR)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		stage := p.Stage(today)
		mine := d.By.HR || p.ID == d.By.ID
		if !mine {
			if mine, err = d.leads(p); err != nil {
				return nil, err
			}
		}
		if stage == "left" && !d.By.HR || !p.Active && (stage == "new" || stage == "aside") || stage == "aside" && !d.By.HR || stage == "coming" && !mine && p.Start.Sub(today) > 14 {
			continue
		}
		c := Card{ID: p.ID, Name: p.Name, Title: p.Title, Team: p.Team, Lead: p.Lead, Mail: p.Mail, Stage: stage, Mine: mine}
		if stage != "here" || mine {
			c.Start = p.Start
		}
		if mine {
			t, _ := termsOn(terms, p.ID, civil.Max(today, p.Start))
			c.Kind = t.Kind
		}
		for _, a := range away {
			if a.who == p.ID {
				if c.Away = a.last; c.Away.IsZero() {
					c.Away = today
				}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// Terms are what holds from a day on.
type Terms struct {
	ID         string      `json:"id"`
	Person     string      `json:"person"`
	Since      civil.Date  `json:"since"`
	Kind       string      `json:"kind"`
	Until      civil.Date  `json:"until,omitzero"`
	TrialTo    civil.Date  `json:"trialTo,omitzero"`
	Week       law.Pattern `json:"week"`
	Leave      float64     `json:"leave,omitzero"`
	Pay        int64       `json:"pay,omitzero"`
	PayPer     string      `json:"payPer,omitempty"`
	Notice     int         `json:"notice"`
	NoticeSame bool        `json:"noticeSame"`
	Why        string      `json:"why,omitempty"`
	Reason     string      `json:"reason,omitempty"` // why it has an end, such as standing in for somebody
}

const termsCols = `id, person, since, kind, until, trial_to, week, leave, pay, pay_per, notice, notice_same, why, reason`

func scanTerms(r scanner) (t Terms, err error) {
	return t, r.Scan(&t.ID, &t.Person, &t.Since, &t.Kind, &t.Until, &t.TrialTo, js[law.Pattern]{&t.Week}, &t.Leave, &t.Pay, &t.PayPer, &t.Notice, &t.NoticeSame, &t.Why, &t.Reason)
}

func (d *Do) terms(person string) ([]Terms, error) {
	return once(d, "terms/"+person, func() ([]Terms, error) {
		return list(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE person = ? ORDER BY since`, person)
	})
}

// job is the person's employment in the words of the law.
func (d *Do) job(p Person) (law.Job, []Terms, error) {
	t, err := d.terms(p.ID)
	j := law.Job{Start: p.Start, End: p.End, Birth: p.Born}
	for _, x := range t {
		j.Terms = append(j.Terms, law.Terms{From: x.Since, Pattern: x.Week, LeaveDays: x.Leave})
	}
	if err != nil {
		return j, t, err
	}
	s, err := d.severe(p.ID)
	j.Severe = civil.Span{From: s.Since, To: s.Until}
	return j, t, err
}

// state is where the person works, for the public holidays.
func (p Person) state(s Settings) civil.State {
	if p.Region != "" && p.Region != s.Region {
		return p.Region
	}
	return s.State()
}

// PayFacts are what only the payroll needs.
type PayFacts struct {
	IBAN           string `json:"iban"`
	TaxID          string `json:"taxId"`
	SocialNo       string `json:"socialNo"`
	Insurer        string `json:"insurer"`
	PrivateInsured bool   `json:"privateInsured"`
}

// Masked is the same with only the last four characters of each number.
func (f PayFacts) Masked() PayFacts {
	for _, s := range []*string{&f.IBAN, &f.TaxID, &f.SocialNo} {
		if len(*s) > 4 {
			*s = "…" + (*s)[len(*s)-4:]
		}
	}
	return f
}

// PaysTo is the end of the bank account someone's pay goes to, for telling
// them that it changed. Empty: there is none yet.
func (d *Do) PaysTo(id string) (string, error) {
	p, err := d.may(id)
	if err != nil || p.ID != d.By.ID && !d.By.HR {
		return "", err
	}
	f, err := d.payFacts(p.ID)
	return f.IBAN[max(0, len(f.IBAN)-4):], err
}

func (d *Do) payFacts(id string) (f PayFacts, err error) {
	f, _, err = one(d, func(r scanner) (f PayFacts, err error) {
		return f, r.Scan(&f.IBAN, &f.TaxID, &f.SocialNo, &f.Insurer, &f.PrivateInsured)
	}, `SELECT iban, tax_id, social_no, insurer, private_insured FROM payfacts WHERE person = ?`, id)
	return f, err
}

// File is everything about one person, for those who may read it.
type File struct {
	Person   Person    `json:"person"`
	Stage    string    `json:"stage"`
	Terms    []Terms   `json:"terms"`
	PayFacts *PayFacts `json:"payFacts,omitempty"`
	Severe   *Severe   `json:"severe,omitempty"`   // a severe disability they told of
	LeadName string    `json:"leadName,omitempty"` // who leads them
	Leave    LeaveYear `json:"leave"`
	Absences []Absence `json:"absences"`
	Papers   []Paper   `json:"papers"`
	Steps    []Step    `json:"steps"`
	Missing  []string  `json:"missing,omitempty" jsonschema:"what the payroll or a contract still lacks; left out: nothing, unless hidden says otherwise"`
	Coming   []Coming  `json:"coming,omitempty" jsonschema:"details that change on a day to come; until then the ones in person hold"`
	Hidden   Text      `json:"hidden,omitzero" jsonschema:"what this answer leaves out because it is not the asker's to see: say so, and never take it for zero or missing"`
	// Ends are the days something about the job ends by itself.
	Ends []End `json:"ends"`
	Says Text  `json:"says,omitzero" jsonschema:"after a change: what came with it, and what it leaves to do; else for somebody who has not started yet: what is still to do, and by whom"`
	Away *Text `json:"leadAway,omitempty" jsonschema:"who leads them is not there on their first day, and what helps"`
}

// End is a day something runs out: a trial period, a fixed term, the job.
type End struct {
	Kind string     `json:"kind"`
	Day  civil.Date `json:"day"`
}

// endsOf are the days a job has to come: a trial period, a fixed term, the last
// day. What would come after the last day no longer counts.
func endsOf(p Person, l []Terms, today civil.Date) []End {
	out := []End{}
	add := func(kind string, on civil.Date) {
		if !on.IsZero() && !on.Before(today) && (p.End.IsZero() || on.Before(p.End)) {
			out = append(out, End{kind, on})
		}
	}
	for _, t := range l {
		add("trial", t.TrialTo)
	}
	switch n := len(l); {
	case n > 0 && !l[n-1].Until.IsZero() && (p.End.IsZero() || p.End == l[n-1].Until):
		out = append(out, End{"term", l[n-1].Until})
	case !p.End.IsZero():
		out = append(out, End{"job", p.End})
	}
	return out
}

// onlyFor says once what a lead does not get to see. It is the same whatever
// stands there, so that it tells nothing by itself.
func onlyFor(p Person, what Text) Text {
	return Text{what.DE + ", das sehen nur " + first(p.Name) + " selbst und wer sich um Personal kümmert.", what.EN + ": only " + first(p.Name) + " and who looks after people see that."}
}

// File opens someone's file. Who leads them sees neither pay nor what the
// payroll needs; that is between the person and who looks after people.
func (d *Do) File(id string) (File, error) {
	p, err := d.may(id)
	if err != nil {
		return File{}, err
	}
	full := d.By.HR || p.ID == d.By.ID
	f := File{Person: p, Stage: p.Stage(d.today()), Ends: []End{}}
	if f.Terms, err = d.terms(p.ID); err != nil {
		return f, err
	}
	if !d.By.HR {
		if f.Terms, err = list(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE person = ? AND `+untold+` ORDER BY since`, p.ID); err != nil {
			return f, err
		}
	}
	facts, err := d.payFacts(p.ID)
	if err != nil {
		return f, err
	}
	if full {
		if f.Coming, err = d.comingOf(p.ID); err != nil {
			return f, err
		}
		f.PayFacts = &facts
		f.Missing = missing(p, f.Terms, facts)
		if s, err := d.severe(p.ID); err != nil {
			return f, err
		} else if !s.Since.IsZero() {
			f.Severe = &s
		}
	} else {
		for i := range f.Terms {
			// Without the days of the contract nobody can tell that a disability
			// adds some.
			f.Terms[i].Pay, f.Terms[i].PayPer, f.Terms[i].Why, f.Terms[i].Reason, f.Terms[i].Leave = 0, "", "", "", 0
		}
		f.Hidden = onlyFor(p, Text{"Gehalt, vereinbarte Urlaubstage, private Adresse, Papiere und was dem Lohnbüro noch fehlt", "Pay, the agreed days of leave, the private address, papers and what the payroll office still lacks"})
		f.Person.OwnMail, f.Person.Street, f.Person.Town, f.Person.Number = "", "", "", ""
	}
	f.Ends = endsOf(p, f.Terms, d.today())
	// Who starts next year has no leave this year: theirs is the first one.
	if f.Leave, err = d.LeaveOf(p.ID, max(d.today().Year(), p.Start.Year())); err != nil {
		return f, err
	}
	if f.Absences, err = d.absencesOf(p); err != nil {
		return f, err
	}
	if f.Absences, err = d.veil(p, f.Absences); err != nil {
		return f, err
	}
	f.Absences = slices.DeleteFunc(f.Absences, func(a Absence) bool { return a.State == "off" })
	called, err := d.names()
	if err != nil {
		return f, err
	}
	f.LeadName = called[p.Lead]
	for i, a := range f.Absences {
		f.Absences[i].Decider = called[a.DecidedBy]
	}
	if f.Papers, err = d.papersOf(p, full); err != nil {
		return f, err
	}
	if f.Steps, err = d.stepsOf(p); err != nil {
		return f, err
	}
	if !full { // that somebody expects a child or has a permit is not for who leads them
		f.Steps = slices.DeleteFunc(f.Steps, func(s Step) bool { return s.Plan == "family" || s.Key == "permit" })
	}
	if !d.By.HR && p.ID == d.By.ID { // they read the reference, not that somebody was asked for it
		f.Steps = slices.DeleteFunc(f.Steps, func(s Step) bool { return s.Plan == "reference" })
	}
	if f.Stage == "coming" {
		if err := d.arrival(&f); err != nil {
			return f, err
		}
	}
	return f, err
}

// missing names what a contract and the payroll cannot do without.
func missing(p Person, t []Terms, f PayFacts) []string {
	out := []string{}
	add := func(empty bool, what string) {
		if empty {
			out = append(out, what)
		}
	}
	add(p.Start.IsZero(), "start")
	add(len(t) == 0, "terms")
	add(p.Title == "", "title")
	add(p.Street == "" || p.Town == "", "address")
	add(p.Born.IsZero(), "born")
	add(len(t) > 0 && t[len(t)-1].Pay == 0, "pay")
	add(len(t) > 0 && t[len(t)-1].Kind == "trainee" && t[len(t)-1].Until.IsZero(), "until")
	add(f.IBAN == "", "iban")
	add(f.TaxID == "", "taxId")
	add(f.SocialNo == "", "socialNo")
	add(f.Insurer == "", "insurer")
	return out
}

// Change of a person: only what is given changes.
type Change struct {
	ID             string       `json:"id,omitempty" jsonschema:"their id; left out: the person asking"`
	From           civil.Date   `json:"from,omitzero" jsonschema:"for what starts on a day to come, such as a move or another lead: until then the old one holds. Only name, address, phone, private mail, health insurance, title, team, lead and region"`
	Name           *string      `json:"name,omitempty"`
	OwnMail        *string      `json:"ownMail,omitempty"`
	Phone          *string      `json:"phone,omitempty"`
	Born           *civil.Date  `json:"born,omitempty"`
	Street         *string      `json:"street,omitempty"`
	Town           *string      `json:"town,omitempty"`
	Title          *string      `json:"title,omitempty"`
	Team           *string      `json:"team,omitempty"`
	Lead           *string      `json:"lead,omitempty" jsonschema:"the id of who leads them"`
	TeamTo         *string      `json:"teamTo,omitempty" jsonschema:"for a lead who stays here: the id of who leads everybody they lead instead"`
	Region         *civil.State `json:"region,omitempty"`
	Start          *civil.Date  `json:"start,omitempty"`
	Number         *string      `json:"number,omitempty"`
	IBAN           *string      `json:"iban,omitempty" jsonschema:"only on the page; an assistant takes payTo"`
	TaxID          *string      `json:"taxId,omitempty"`
	SocialNo       *string      `json:"socialNo,omitempty"`
	Insurer        *string      `json:"insurer,omitempty"`
	PrivateInsured *bool        `json:"privateInsured,omitempty"`
}

var errNoName = bad("no-name", Text{"Ohne Namen geht es nicht.", "It needs a name."}, Text{"Jeder Mensch hat hier einen.", "Everyone has one here."}, Text{"Trag den Namen ein.", "Enter the name."})

// ChangePerson corrects someone's file. Everyone keeps their own address,
// phone, bank account and numbers up to date; the rest is for who looks after
// people.
func (d *Do) ChangePerson(c Change) (Person, error) {
	p, err := d.may(c.ID)
	if err != nil {
		return p, err
	}
	own := p.ID == d.By.ID
	if !own && !d.By.HR {
		return p, errNotYours
	}
	company := c.Name != nil || c.Title != nil || c.Team != nil || c.Lead != nil || c.TeamTo != nil || c.Region != nil || c.Start != nil || c.Number != nil
	if company && !d.By.HR {
		return p, fault(403, "people-only", Text{"Das ändert, wer sich um Personal kümmert.", "Who looks after people changes this."},
			Text{"Deine Anschrift, Telefonnummer, Bankverbindung und Nummern kannst du selbst ändern, Stelle, Team und Beginn nicht.", "You can change your address, phone, bank account and numbers yourself, not your job, team or start."},
			Text{"Sag der Personalstelle, was nicht stimmt.", "Tell who looks after people what is wrong."}, "")
	}
	if c.Lead != nil && *c.Lead != "" {
		if l, err := d.person(*c.Lead); err != nil {
			return p, err
		} else if err := d.leftBy(l, civil.Max(d.today(), c.From), Text{}, ""); err != nil {
			return p, err
		}
		// Who leads whom on a day to come shows on that day.
		if err := d.checkLead(p.ID, *c.Lead); err != nil && (*c.Lead == p.ID || !c.From.After(d.today())) {
			return p, err
		}
	}
	if c.TeamTo != nil {
		if err := d.handTeam(p, *c.TeamTo, c.From); err != nil {
			return p, err
		}
		if p, err = d.person(p.ID); err != nil {
			return p, err
		}
	}
	if c.From.After(d.today()) {
		return p, d.comeLater(p, c)
	}
	if c.IBAN != nil && *c.IBAN != "" {
		v, ok := IBAN(*c.IBAN)
		if !ok {
			return p, bad("iban", Text{"Diese IBAN stimmt nicht.", "This IBAN is not right."}, Text{"Die Prüfziffer passt nicht zum Rest, meist ist es ein Zahlendreher.", "Its check digits do not fit the rest, usually two digits are swapped."}, Text{"Schau noch einmal auf die Karte oder ins Bankkonto.", "Look at the card or the bank account again."})
		}
		c.IBAN = &v
	}
	if p, err = d.set(p, c); err != nil {
		return p, err
	}
	return p, d.stillComes(p, c)
}

// set puts a change into somebody's file.
func (d *Do) set(p Person, c Change) (Person, error) {
	was := p.Lead
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&p.Name, c.Name)
	set(&p.OwnMail, c.OwnMail)
	set(&p.Phone, c.Phone)
	set(&p.Street, c.Street)
	set(&p.Town, c.Town)
	set(&p.Title, c.Title)
	set(&p.Team, c.Team)
	set(&p.Lead, c.Lead)
	set(&p.Number, c.Number)
	if c.Born != nil {
		p.Born = *c.Born
	}
	if c.Region != nil {
		p.Region = *c.Region
	}
	if c.Start != nil && *c.Start != p.Start {
		if err := d.moveStart(&p, *c.Start); err != nil {
			return p, err
		}
	}
	if p.Name == "" {
		return p, errNoName
	}
	if err := d.savePerson(p); err != nil {
		return p, err
	}
	if was != p.Lead {
		if err := d.settled(was); err != nil {
			return p, err
		}
	}
	if c.IBAN == nil && c.TaxID == nil && c.SocialNo == nil && c.Insurer == nil && c.PrivateInsured == nil {
		return p, nil
	}
	f, err := d.payFacts(p.ID)
	if err != nil {
		return p, err
	}
	set(&f.IBAN, c.IBAN)
	set(&f.TaxID, c.TaxID)
	set(&f.SocialNo, c.SocialNo)
	set(&f.Insurer, c.Insurer)
	if c.PrivateInsured != nil {
		f.PrivateInsured = *c.PrivateInsured
	}
	if err := d.exec(`INSERT INTO payfacts (person, iban, tax_id, social_no, insurer, private_insured, changed) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (person) DO UPDATE SET iban = excluded.iban, tax_id = excluded.tax_id, social_no = excluded.social_no, insurer = excluded.insurer, private_insured = excluded.private_insured, changed = excluded.changed`,
		p.ID, f.IBAN, f.TaxID, f.SocialNo, f.Insurer, f.PrivateInsured, d.stamp()); err != nil {
		return p, err
	}
	if f.IBAN == "" || f.TaxID == "" || f.SocialNo == "" || f.Insurer == "" {
		return p, nil
	}
	return p, d.stepDone(p.ID, "facts", d.By.ID, "")
}

// moveStart moves the first day, and with it the first terms, the trial period and the plan. Who was told the old day
// already is to be told again.
func (d *Do) moveStart(p *Person, start civil.Date) error {
	t, err := d.terms(p.ID)
	if err != nil {
		return err
	}
	if len(t) > 1 && !start.Before(t[1].Since) {
		return bad("start-late", Text{"So spät geht der Beginn nicht.", "The start cannot be that late."}, Text{"Danach gilt schon ein geänderter Vertrag.", "Changed terms hold from an earlier day."}, Text{"Wähle einen früheren Tag.", "Pick an earlier day."})
	}
	if p.TimeFrom.IsZero() || p.TimeFrom == p.Start {
		p.TimeFrom = civil.Max(start, d.today())
	}
	was := p.Start
	p.Start = start
	if len(t) == 0 {
		return nil
	}
	trial := law.MoveTrial(was, start, t[0].Until, t[0].TrialTo, t[0].Kind == "trainee")
	if err := d.exec(`UPDATE terms SET since = ?, trial_to = ? WHERE id = ?`, start, trial, t[0].ID); err != nil {
		return err
	}
	if err := d.savePerson(*p); err != nil { // the plan reads it
		return err
	}
	planned, err := d.replan(*p)
	if err != nil {
		return err
	}
	with := Text{}
	switch {
	case trial != t[0].TrialTo && planned:
		with = Text{" Die Probezeit geht jetzt bis " + long(trial).DE + ", und der Plan bis dahin ist mitgezogen.", " The trial period now runs to " + long(trial).EN + ", and the plan until then has moved along."}
	case trial != t[0].TrialTo:
		with = Text{" Die Probezeit geht jetzt bis " + long(trial).DE + ".", " The trial period now runs to " + long(trial).EN + "."}
	case planned:
		with = Text{" Der Plan bis dahin ist mitgezogen.", " The plan until then has moved along."}
	}
	// The team hears of the new day too, if I told them the old one.
	if n, err := d.touched(`UPDATE steps SET done = '', done_by = '' WHERE person = ? AND plan = 'in' AND key = 'hello' AND done <> '' AND ? > ?`, p.ID, start, d.today()); err != nil {
		return err
	} else if n {
		if err := d.exec(`UPDATE notes SET key = key || '-' || ? WHERE about = ? AND kind = 'hello'`, d.stamp(), p.ID); err != nil {
			return err
		}
	}
	d.tell(Text{"Der erste Tag ist jetzt der " + long(start).DE + "." + with.DE, "The first day is now " + long(start).EN + "." + with.EN})
	if err := d.outdated(*p, t[0].ID); err != nil {
		return err
	}
	return d.tellAgain(p.ID, "in")
}

func (d *Do) checkLead(id, lead string) error {
	l, err := d.person(lead)
	if err != nil {
		return err
	}
	for i := 0; i < 20; i++ {
		if l.ID == id {
			return bad("circle", Text{"Das ergäbe einen Kreis.", "That would be a circle."}, Text{"Am Ende würde sich jemand selbst leiten.", "In the end someone would lead themself."}, Text{"Wähle jemand anderen.", "Pick someone else."})
		}
		if l.Lead == "" {
			return nil
		}
		if l, err = d.person(l.Lead); err != nil {
			return err
		}
	}
	return nil
}

func (d *Do) savePerson(p Person) error {
	return d.exec(`INSERT INTO people (id, sub, username, name, mail, own_mail, phone, born, street, town, title, team, lead, region, start, end, number, time_from, time_before, carried, carried_year, active, aside, changed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET sub = excluded.sub, username = excluded.username, name = excluded.name, mail = excluded.mail, own_mail = excluded.own_mail, phone = excluded.phone, born = excluded.born,
		street = excluded.street, town = excluded.town, title = excluded.title, team = excluded.team, lead = excluded.lead, region = excluded.region, start = excluded.start, end = excluded.end, number = excluded.number,
		time_from = excluded.time_from, time_before = excluded.time_before, carried = excluded.carried, carried_year = excluded.carried_year, active = excluded.active, aside = excluded.aside, changed = excluded.changed`,
		p.ID, p.Sub, p.Username, p.Name, p.Mail, p.OwnMail, p.Phone, p.Born, p.Street, p.Town, p.Title, p.Team, p.Lead, string(p.Region), p.Start, p.End, p.Number, p.TimeFrom, p.TimeBefore, p.Carried, p.CarriedYear, p.Active, p.Aside && p.Start.IsZero(), d.stamp())
}

// KeepAside says that an account belongs to nobody who is employed here, or
// that it does after all. Whoever gets a first day is one of the people again.
func (d *Do) KeepAside(person string, aside bool) (Person, error) {
	if !d.By.HR {
		return Person{}, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return p, err
	}
	if !p.Start.IsZero() {
		return p, fault(409, "here", Text{p.Name + " hat hier eine Akte.", p.Name + " has a file here."}, Text{"Ein erster Tag und Bedingungen sind eingetragen, also ist es kein Konto von außen.", "A first day and terms are entered, so this is no account from outside."}, Text{"Geht jemand, trag den letzten Tag ein.", "When somebody leaves, enter the last day."}, "endJob")
	}
	p.Aside = aside
	return p, d.savePerson(p)
}

// noTerms answers whoever wants something that takes a contract without one.
func noTerms(p Person, why Text) error {
	if p.Aside {
		return fault(409, "no-terms", Text{"Für dich gibt es hier keine Akte.", "There is no file for you here."}, Text{"Dieses Konto ist als eines von außen eingetragen, nicht als jemand, der hier angestellt ist.", "This account is entered as one from outside, not as somebody employed here."}, Text{"Stimmt das nicht, sag es dem Menschen, der sich hier um Personal kümmert.", "If that is wrong, tell whoever looks after people here."}, "")
	}
	return fault(409, "no-terms", Text{"Dein Vertrag steht hier noch nicht.", "Your contract is not in here yet."}, why, Text{"Wer sich um Personal kümmert, trägt ihn ein.", "Who looks after people enters it."}, "setTerms")
}

// Account is someone as the platform keeps them.
type Account struct {
	Sub, Username, Name, Mail string
	Active                    bool
	// ID is what they are called in here, for the example: left out, it is made up. A plan in which two
	// people fit equally well goes by it, so the example would be another one each time.
	ID string
}

// KeepAccount takes over someone the platform knows. Whoever was hired here
// before their account came is found by address or name, so nobody is there
// twice. Who left, or had an account before, is never found by name: the next
// one called the same is somebody else, and gets no file of theirs.
func (d *Do) KeepAccount(a Account) (Person, error) {
	p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE sub = ?`, a.Sub)
	if err != nil {
		return p, err
	}
	if !ok {
		p, ok, err = one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE sub = '' AND (end = '' OR end >= ?) AND (username <> '' AND username = ? OR mail <> '' AND mail = ? COLLATE NOCASE OR own_mail <> '' AND own_mail = ? COLLATE NOCASE OR username = '' AND name = ? COLLATE NOCASE)
			ORDER BY username = ? DESC LIMIT 1`, d.today(), a.Username, a.Mail, a.Mail, a.Name, a.Username)
		if err != nil {
			return p, err
		}
	}
	if !ok {
		p = Person{ID: cmp.Or(a.ID, newID("p")), Name: a.Name}
	}
	was := p
	p.Sub, p.Active = a.Sub, a.Active
	if a.Username != "" {
		p.Username = a.Username
	}
	if a.Mail != "" {
		p.Mail = a.Mail
	}
	if p.Name == "" {
		p.Name = max(a.Name, a.Username)
	}
	if ok && p == was {
		return p, nil
	}
	return p, d.savePerson(p)
}

// DropAccount forgets the account of someone whose entry the identity no
// longer has. Their file stays as long as the law wants it; one that holds
// nothing goes.
func (d *Do) DropAccount(sub string) error {
	p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE sub = ?`, sub)
	if err != nil || !ok {
		return err
	}
	if p.Start.IsZero() {
		return d.exec(`DELETE FROM people WHERE id = ?`, p.ID)
	}
	return d.exec(`UPDATE people SET sub = '', active = 0, changed = ? WHERE id = ?`, d.stamp(), p.ID)
}

// IBAN checks an account number by its check digits and takes out the blanks.
func IBAN(s string) (string, bool) {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	if len(s) < 15 || len(s) > 34 || strings.HasPrefix(s, "DE") && len(s) != 22 {
		return s, false
	}
	n := 0
	for _, r := range s[4:] + s[:4] {
		switch {
		case r >= '0' && r <= '9':
			n = (n*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			n = (n*100 + int(r-'A') + 10) % 97
		default:
			return s, false
		}
	}
	return s, n == 1
}

// Who finds the asker's own entry by their account.
func (d *Do) Who(sub string) (Person, bool, error) {
	return one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE sub = ? AND sub <> ''`, sub)
}

// MayFile says whether the asker may open an uploaded file: a paper in a file
// they may read, or what an applicant sent for a job they fill.
func (d *Do) MayFile(id string) (bool, error) {
	if d.By.HR {
		return true, nil
	}
	if n, _, err := one(d, count, `SELECT count(*) FROM papers WHERE file = ? AND person = ? AND seen = 1 AND state <> 'draft'`, id, d.By.ID); err != nil || n > 0 {
		return n > 0, err
	}
	if ok, err := d.MayPayslip(id); err != nil || ok {
		return ok, err
	}
	if ok, err := d.mayProof(id); err != nil || ok {
		return ok, err
	}
	if ok, err := d.mayCourse(id); err != nil || ok {
		return ok, err
	}
	n, _, err := one(d, count, `SELECT count(*) FROM applicants a JOIN jobs j ON j.id = a.job, json_each(a.files) f WHERE f.value ->> 'id' = ? AND j.lead = ? AND j.lead <> ''`, id, d.By.ID)
	return n > 0, err
}

// Nowhere says that an upload belongs to nothing yet, as right after somebody brought it. From then on who may open
// it is a matter of what it belongs to.
func (d *Do) Nowhere(id string) (bool, error) {
	n, _, err := one(d, count, `SELECT (SELECT count(*) FROM papers WHERE file = ?1) + (SELECT count(*) FROM payslips WHERE file = ?1) + (SELECT count(*) FROM proofs WHERE file = ?1) + (SELECT count(*) FROM courses WHERE file = ?1)
		+ (SELECT count(*) FROM briefing_texts WHERE file = ?1) + (SELECT count(*) FROM applicants a, json_each(a.files) f WHERE f.value ->> 'id' = ?1)`, id)
	return n == 0, err
}

func count(r scanner) (n int, err error) { return n, r.Scan(&n) }

// Agreed is what holds for somebody last: their newest terms, those still to come included. Only who looks after
// people reads it, as it has the pay.
func (d *Do) Agreed(person string) (Terms, error) {
	if !d.By.HR {
		return Terms{}, errNotYours
	}
	l, err := d.terms(person)
	if err != nil || len(l) == 0 {
		return Terms{}, err
	}
	return l[len(l)-1], nil
}
