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
	Plan   string     `json:"plan"` // in, out
	Key    string     `json:"key,omitempty"`
	Title  Text       `json:"title"`
	State  string     `json:"state" jsonschema:"done, open, or late: its day has passed"`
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
	s.Title = Text{own, own}
	if x, ok := StepText[s.Plan+"/"+s.Key]; ok {
		s.Title = x.Title
	}
	return s, err
}

func (d *Do) stepsOf(p Person) ([]Step, error) {
	l, err := list(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE person = ? ORDER BY plan = 'in', pos`, p.ID)
	for i := range l {
		l[i] = d.stands(l[i], p)
	}
	return l, err
}

// stands says how far a step is, and whether it is the asker's.
func (d *Do) stands(s Step, p Person) Step {
	switch {
	case s.Done != "":
		s.State = "done"
	case !s.Due.IsZero() && s.Due.Before(d.today()):
		s.State = "late"
	default:
		s.State = "open"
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
	if len(t) > 0 && !t[0].TrialTo.IsZero() {
		steps = append(steps, planned{"trial", "lead", t[0].TrialTo.Add(-30)})
	}
	return d.plan(id, "in", steps)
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
