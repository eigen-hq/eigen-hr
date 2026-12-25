package hr

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Thing is something a person was handed and gives back one day: a key, an
// apron, a till code.
type Thing struct {
	ID      string     `json:"id"`
	Person  string     `json:"person"`
	Name    string     `json:"name"`
	Given   civil.Date `json:"given"`
	GivenBy string     `json:"-"`
	Said    string     `json:"said,omitempty" jsonschema:"when they confirmed it"`
	Wrong   string     `json:"wrong,omitempty" jsonschema:"what they say is not right"`
	Back    civil.Date `json:"back,omitzero" jsonschema:"when it came back"`
}

const thingCols = `id, person, name, given, given_by, said, wrong, back`

func scanThing(r scanner) (x Thing, err error) {
	return x, r.Scan(&x.ID, &x.Person, &x.Name, &x.Given, &x.GivenBy, &x.Said, &x.Wrong, &x.Back)
}

func (d *Do) thingsOf(person string) ([]Thing, error) {
	return list(d, scanThing, `SELECT `+thingCols+` FROM things WHERE person = ? AND back = '' ORDER BY rid`, person)
}

// handed is who has what, for who looks after people and for leads about
// their own.
func (d *Do) handed(s *shelf) ([]Kept, error) {
	out := []Kept{}
	l, err := list(d, scanThing, `SELECT `+thingCols+` FROM things WHERE back = '' ORDER BY rid`)
	if err != nil {
		return out, err
	}
	by := map[string][]Thing{}
	for _, x := range l {
		by[x.Person] = append(by[x.Person], x)
	}
	people := s.people
	if d.By.HR { // also who left and still has a key
		for id := range by {
			if s.names[id] == "" {
				p, err := d.person(id)
				if err != nil {
					return out, err
				}
				people = append(people, p)
			}
		}
	}
	for _, p := range people {
		if len(by[p.ID]) == 0 {
			continue
		}
		if d.By.HR || s.leads(d.By.ID, p) {
			out = append(out, Kept{p.ID, p.Name, by[p.ID]})
		}
	}
	return out, nil
}

// usual is what the last people with the same job were handed, and the person
// does not have yet.
func (d *Do) usual(p Person) ([]string, error) {
	out := []string{}
	if p.Title == "" {
		return out, nil
	}
	l, err := list(d, text, `SELECT name FROM things WHERE person IN (SELECT id FROM people WHERE title = ? AND id <> ? AND start <> '' ORDER BY start DESC LIMIT 3)
		AND name NOT IN (SELECT name FROM things WHERE person = ? AND back = '') GROUP BY name COLLATE NOCASE ORDER BY min(rid)`, p.Title, p.ID, p.ID)
	return append(out, l...), err
}

// Usual says what to hand to someone: what others with their job have.
func (d *Do) Usual(person string) ([]string, error) {
	p, err := d.may(person)
	if err == nil && p.ID == d.By.ID && !d.By.HR {
		err = errNotYours // nobody hands things to themselves
	}
	if err != nil {
		return nil, err
	}
	return d.usual(p)
}

// HandThings notes what someone was handed; they confirm it with one press.
func (d *Do) HandThings(person string, names []string, on civil.Date) ([]Thing, error) {
	out := []Thing{}
	p, err := d.may(person)
	if err != nil {
		return out, err
	}
	if p.ID == d.By.ID && !d.By.HR {
		return out, errNotYours
	}
	if on.IsZero() || on.After(d.today()) {
		on = d.today()
	}
	if err := d.leftBy(p, on, Text{}, ""); err != nil {
		return out, err
	}
	if len(names) > 50 {
		return out, bad("many", Text{"Das sind sehr viele Sachen auf einmal.", "That is a lot at once."}, Text{"Eingetragen ist noch nichts.", "Nothing is entered yet."}, Text{"Nimm höchstens fünfzig auf einmal.", "Take fifty at most in one go."})
	}
	for _, n := range names {
		if n = brief(n, 80); n == "" {
			continue
		}
		x := Thing{ID: newID("th"), Person: p.ID, Name: n, Given: on, GivenBy: d.By.ID}
		if err := d.exec(`INSERT INTO things (`+thingCols+`) VALUES (?, ?, ?, ?, ?, '', '', '')`, x.ID, x.Person, x.Name, x.Given, x.GivenBy); err != nil {
			return out, err
		}
		out = append(out, x)
	}
	if len(out) == 0 {
		return out, bad("nothing", Text{"Was hast du ausgegeben?", "What did you hand out?"}, Text{"Ein Wort je Sache reicht, zum Beispiel Ladenschlüssel.", "One word for each thing is enough, such as shop key."}, Text{"Schreib es dazu.", "Add it."})
	}
	if err := d.stepDone(p.ID, "things", d.By.ID, ""); err != nil {
		return out, err
	}
	// Who is leaving already has one more thing on the way back.
	if !p.End.IsZero() {
		return out, d.planOut(p.ID)
	}
	return out, nil
}

// Got is the person's yes to what they were handed, or what is not right.
func (d *Do) Got(wrong string) ([]Thing, error) {
	if d.By.ID == "" {
		return nil, errNotYours
	}
	l, err := d.thingsOf(d.By.ID)
	if err != nil {
		return nil, err
	}
	l = slices.DeleteFunc(l, func(x Thing) bool { return x.Said != "" || x.Wrong != "" && wrong != "" })
	said := d.stamp()
	if wrong = strings.TrimSpace(wrong); wrong != "" {
		said = ""
	}
	for i := range l {
		l[i].Said, l[i].Wrong = said, brief(wrong, 200)
		if err := d.exec(`UPDATE things SET said = ?, wrong = ? WHERE id = ?`, l[i].Said, l[i].Wrong, l[i].ID); err != nil {
			return l, err
		}
	}
	return l, nil
}

// BackFrom notes that things came back: the ones named, or all someone has.
func (d *Do) BackFrom(person string, ids []string) ([]Thing, error) {
	p, err := d.may(person)
	if err != nil {
		return nil, err
	}
	if p.ID == d.By.ID && !d.By.HR {
		return nil, errNotYours
	}
	l, err := d.thingsOf(p.ID)
	if err != nil {
		return nil, err
	}
	out := []Thing{}
	for _, x := range l {
		if len(ids) > 0 && !slices.Contains(ids, x.ID) {
			continue
		}
		x.Back = d.today()
		if err := d.exec(`UPDATE things SET back = ?, back_by = ? WHERE id = ?`, x.Back, d.By.ID, x.ID); err != nil {
			return out, err
		}
		out = append(out, x)
	}
	if len(ids) == 0 && !p.End.IsZero() {
		return out, d.StepDone(p.ID, "out/computer", "")
	}
	return out, nil
}
