package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Step is something to do when someone comes or goes.
type Step struct {
	ID     string     `json:"id"`
	Person string     `json:"person"`
	Plan   string     `json:"plan"` // in, out, family, reference: a question to who leads them
	Key    string     `json:"key,omitempty"`
	Title  Text       `json:"title"`
	State  string     `json:"state" jsonschema:"done, open, late: its day has passed, or sent: the contract lies with them since that day and waits for their yes"`
	Since  civil.Date `json:"since,omitzero" jsonschema:"the day the contract went to them"`
	Yours  bool       `json:"yours,omitempty" jsonschema:"the asker does it"`
	Who    string     `json:"who"` // app: does itself; people, lead, person, it
	Due    civil.Date `json:"due,omitzero"`
	Done   string     `json:"done,omitempty"`
	DoneBy string     `json:"doneBy,omitempty"`
	Said   string     `json:"said,omitempty"`
}

const stepCols = `id, person, plan, key, title, who, due, done, done_by, said`

func scanStep(r scanner) (s Step, err error) {
	var own string // the company's own words; what the app plans has its words in StepText
	err = r.Scan(&s.ID, &s.Person, &s.Plan, &s.Key, &own, &s.Who, &s.Due, &s.Done, &s.DoneBy, &s.Said)
	s.Title, _ = s.words()
	if s.Title.DE == "" {
		s.Title = Text{own, own}
	}
	return s, err
}

func (d *Do) stepsOf(p Person) ([]Step, error) {
	l, err := list(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE person = ? ORDER BY plan = 'in', pos`, p.ID)
	if err != nil {
		return nil, err
	}
	for i := range l {
		if l[i] = d.stands(l[i], p); l[i].Key != "contract" || l[i].Done != "" {
			continue
		}
		c, sent, err := d.lies(p.ID)
		if err != nil {
			return nil, err
		}
		if !sent {
			continue
		}
		if l[i].Since = c.sentOn(); p.ID == d.By.ID { // now it is theirs to do
			if l[i].Yours, l[i].Title = true, (Text{"Vertrag lesen und zustimmen", "Read the contract and agree"}); c.OnPaper {
				l[i].Title = Text{"Vertrag auf Papier unterschreiben", "Sign the contract on paper"}
			}
			continue
		}
		l[i].State, l[i].Yours, l[i].Title = "sent", false, Text{"Der Vertrag liegt bei " + first(p.Name), "The contract is with " + first(p.Name)}
	}
	return l, nil
}

// lies is the contract that went to somebody and that they have not answered yet.
func (d *Do) lies(person string) (Paper, bool, error) {
	return one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND kind = 'contract' AND state = 'sent' ORDER BY sent DESC LIMIT 1`, person)
}

// stands says how far a step is, and whether it is the asker's.
func (d *Do) stands(s Step, p Person) Step {
	if s.Plan == "in" && s.Key == "contract" {
		s.Due = p.Start // asked for from three weeks before, needed on the first day
	}
	switch {
	case s.Done != "":
		s.State = "done"
	case !s.Due.IsZero() && s.Due.Before(d.today()):
		s.State = "late"
	default:
		s.State = "open"
	}
	if s.State != "done" && s.Plan == "out" && s.Key == "leave" { // planned to the last day, or paid out
		if _, some, err := d.leaveToTake(p); err == nil && !some {
			s.State = "done"
		}
	}
	if s.Yours = d.mine(s, p); s.Key == "team" {
		s.Said = d.Name(s.Said) // who takes the team, see heir
	}
	return s
}

type planned struct {
	key, who string
	due      civil.Date
}

func (d *Do) plan(person, plan string, steps []planned) error {
	for i, s := range steps {
		if err := d.exec(`INSERT INTO steps (id, person, plan, key, title, who, due, pos) SELECT ?, ?, ?, ?, '', ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM steps WHERE person = ? AND plan = ? AND key = ?)`,
			newID("s"), person, plan, s.key, s.who, s.due, i*10, person, plan, s.key); err != nil {
			return err
		}
		// A day that moved takes the open steps along.
		if err := d.exec(`UPDATE steps SET due = ? WHERE person = ? AND plan = ? AND key = ? AND done = ''`, s.due, person, plan, s.key); err != nil {
			return err
		}
	}
	return nil
}

// planIn is what happens until someone has settled in.
func (d *Do) planIn(id string) error {
	p, err := d.person(id)
	if err != nil {
		return err
	}
	t, err := d.terms(id)
	if err != nil {
		return err
	}
	soon := func(days int) civil.Date { return civil.Max(d.today(), p.Start.Add(-days)) }
	steps := []planned{
		{"contract", "people", soon(21)},
		{"facts", "person", soon(14)},
		{"payroll", "people", soon(7)}, // some trades have to report someone before the first hour
		{"account", "it", soon(7)},
		{"computer", "it", soon(3)},
		{"firstday", "lead", soon(7)}, // early enough to change a plan
		{"hello", "app", soon(1)},
	}
	if len(t) > 0 && t[0].Kind == "trainee" {
		steps = append(steps, planned{"chamber", "people", soon(21)}) // section 36 BBiG
	}
	w, err := d.watch()
	if err != nil {
		return err
	}
	// Where the app looks after proofs, it asks them for it itself.
	if len(t) > 0 && young(p, t[0]) && !slices.Contains(light, t[0].Kind) && !slices.Contains(w.Proofs, "youth") {
		steps = append(steps, planned{"health", "people", soon(14)}) // section 32 JArbSchG
	}
	more, err := d.stepsIn(p)
	if err != nil {
		return err
	}
	steps = append(steps, more...)
	if to := trialTo(t); !to.IsZero() {
		steps = append(steps, planned{"trial", "lead", to.Add(-30)})
	} else if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'in' AND key = 'trial' AND done = ''`, id); err != nil {
		return err
	}
	return d.plan(id, "in", steps)
}

func trialTo(l []Terms) (to civil.Date) {
	for _, t := range l {
		to = civil.Max(to, t.TrialTo)
	}
	return to
}

// replan takes the open steps of someone's plan along when a day in it has moved. Who has been here for long and never
// had one gets none.
func (d *Do) replan(p Person) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM steps WHERE person = ? AND plan = 'in' AND key <> '' AND done = ''`, p.ID)
	if err != nil || n == 0 && !p.Start.After(d.today()) {
		return false, err
	}
	return true, d.planIn(p.ID)
}

// again marks a step that is to do once more: what was told then no longer holds.
const again = "again"

// tellAgain opens the steps again that told somebody outside of a day or terms which have changed since: the payroll
// office, the pension insurance, the platform that closes an account.
func (d *Do) tellAgain(person, plan string) error {
	was, err := list(d, text, `SELECT key FROM steps WHERE person = ? AND plan = ? AND key IN ('payroll', 'atonce', 'account') AND (plan = 'out' OR key <> 'account') AND (done <> '' OR said = ?) ORDER BY pos`, person, plan, again)
	if err != nil || len(was) == 0 {
		return err
	}
	for _, key := range was {
		if err := d.exec(`UPDATE steps SET done = '', done_by = '', said = ?, due = ? WHERE person = ? AND plan = ? AND key = ?`, again, d.today(), person, plan, key); err != nil {
			return err
		}
		if err := d.exec(`UPDATE notes SET key = key || '-' || ? WHERE about = ? AND kind = 'step' AND EXISTS (SELECT 1 FROM steps s WHERE s.person = ? AND s.plan = ? AND s.key = ? AND notes.key LIKE 'step-' || s.id || '-%')`, d.stamp(), person, person, plan, key); err != nil {
			return err // whoever does it hears of it once more
		}
	}
	switch {
	case !slices.Contains(was, "account"):
		d.tell(Text{"Das Lohnbüro kennt noch den alten Stand, der Schritt dafür ist wieder offen.", "The payroll office still knows it the old way, the step for that is open again."})
	case len(was) == 1:
		d.tell(Text{"Das Konto schließt noch am alten Tag, der Schritt dafür ist wieder offen.", "The account still closes on the old day, the step for that is open again."})
	default:
		d.tell(Text{"Das Lohnbüro kennt noch den alten Tag, und das Konto schließt noch dann. Beide Schritte sind wieder offen.", "The payroll office still knows the old day, and the account still closes then. Both steps are open again."})
	}
	return nil
}

// words are what a step says; what somebody wrote themselves has only its title.
func (s Step) words() (title, why Text) {
	x := StepText[s.Plan+"/"+s.Key]
	if x.Title.DE == "" {
		return s.Title, Text{}
	}
	switch {
	case s.Said != again:
		return x.Title, x.Why
	case s.Key == "payroll":
		return Text{"Dem Lohnbüro die Änderung melden", "Tell the payroll office of the change"}, Text{"Es hat noch die Angaben von vorher.", "It still has what held before."}
	case s.Key == "account":
		return x.Title, Text{"Der letzte Tag hat sich geändert, und das Konto schließt noch am alten.", "The last day has changed, and the account still closes on the old one."}
	}
	return x.Title, Text{"Der erste Tag hat sich geändert. Die Meldung muss den neuen nennen.", "The first day has changed. The registration has to name the new one."}
}

// planOut is what happens until someone's last day, and after it.
func (d *Do) planOut(id string) error {
	p, err := d.person(id)
	if err != nil {
		return err
	}
	soon := func(days int) civil.Date { return civil.Max(d.today(), p.End.Add(-days)) }
	more, err := d.stepsOut(p)
	if err != nil {
		return err
	}
	led, err := d.ledBy(p)
	if err != nil {
		return err
	}
	steps := []planned{{"notice", "people", d.today()}}
	if len(led) > 0 {
		steps = append(steps, planned{"team", "people", d.today()})
	}
	steps = append(steps, []planned{
		{"leave", "lead", soon(30)},
		{"account", "it", soon(7)},
		{"handover", "lead", soon(14)},
		{"reference", "people", soon(7)},
		{"computer", "lead", p.End},
		{"payroll", "people", p.End},
	}...)
	return d.plan(id, "out", append(steps, more...))
}

// stepDone ticks a step the app knows, wherever it was done.
func (d *Do) stepDone(person, key, by, said string) error {
	return d.exec(`UPDATE steps SET done = ?, done_by = ?, said = ? WHERE person = ? AND key = ? AND done = ''`, d.stamp(), by, said, person, key)
}

// mine says whether a step is for the asker.
func (d *Do) mine(s Step, p Person) bool {
	switch s.Who {
	case "people":
		return d.By.HR
	case "lead":
		who, err := d.answers(p)
		return err == nil && who == d.By.ID || p.Lead == d.By.ID || who == "" && d.By.HR
	case "person":
		return p.ID == d.By.ID
	case "it":
		return d.By.Admin || d.By.HR
	}
	return false
}

// TickStep says a step is done, or with undo that it is not after all.
func (d *Do) TickStep(id, said string, undo bool) (Step, error) {
	s, ok, err := one(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE id = ?`, id)
	if err != nil {
		return s, err
	}
	if !ok {
		return s, notFound("Diesen Schritt", "This step")
	}
	p, err := d.person(s.Person)
	if err != nil {
		return s, err
	}
	if !d.By.HR && !d.mine(s, p) {
		return s, errNotYours
	}
	if s.Plan == "reference" && !undo { // the words stand in the draft, nowhere else
		if _, err := d.Answered(s, said); err != nil {
			return s, err
		}
		said = ""
	}
	s.Done, s.DoneBy, s.Said = d.stamp(), d.By.ID, said
	if undo {
		s.Done, s.DoneBy = "", ""
	}
	return d.stands(s, p), d.exec(`UPDATE steps SET done = ?, done_by = ?, said = ? WHERE id = ?`, s.Done, s.DoneBy, s.Said, id)
}

// AddStep adds something of the company's own to a plan.
func (d *Do) AddStep(s Step) (Step, error) {
	p, err := d.may(s.Person)
	if err != nil {
		return s, err
	}
	if p.ID == d.By.ID && !d.By.HR {
		return s, errNotYours
	}
	if s.Title.DE == "" {
		return s, bad("no-title", Text{"Was ist zu tun?", "What is to do?"}, Text{"Ein kurzer Satz reicht.", "A short sentence is enough."}, Text{"Schreib ihn dazu.", "Add it."})
	}
	if s.Plan != "out" {
		s.Plan = "in"
	}
	switch s.Who {
	case "people", "lead", "person", "it":
	default:
		s.Who = "people"
	}
	s.ID, s.Key, s.Done, s.DoneBy = newID("s"), "", "", ""
	return d.stands(s, p), d.exec(`INSERT INTO steps (id, person, plan, key, title, who, due, pos) VALUES (?, ?, ?, '', ?, ?, ?, (SELECT coalesce(max(pos), 0) + 1 FROM steps WHERE person = ? AND plan = ?))`,
		s.ID, s.Person, s.Plan, s.Title.DE, s.Who, s.Due, s.Person, s.Plan)
}

// ReturnTalk says who has been sick for more than six weeks within a year, so
// the company has to offer them help with coming back.
type ReturnTalk struct {
	Person string     `json:"person"`
	Name   string     `json:"name"`
	Days   int        `json:"days"`
	Since  civil.Date `json:"since"`
}

// ReturnTalks lists them, for who looks after people only.
func (d *Do) ReturnTalks() ([]ReturnTalk, error) {
	out := []ReturnTalk{}
	if !d.By.HR {
		return out, nil
	}
	today := d.today()
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE kind = 'sick' AND state = 'yes' AND (last = '' OR last >= ?)`, today.AddMonths(-12))
	if err != nil {
		return nil, err
	}
	by := map[string][]civil.Span{}
	for _, a := range l {
		by[a.Person] = append(by[a.Person], a.span(today))
	}
	for id, spans := range by {
		days, since := law.Return(today, spans)
		if since.IsZero() {
			continue
		}
		p, err := d.person(id)
		if err != nil {
			return nil, err
		}
		if p.Stage(today) == "here" {
			out = append(out, ReturnTalk{Person: id, Name: p.Name, Days: days, Since: since})
		}
	}
	return out, nil
}
