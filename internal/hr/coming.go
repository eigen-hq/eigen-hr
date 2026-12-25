package hr

import (
	"encoding/json"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Coming is what changes in somebody's file on a day to come. Until then the
// old holds.
type Coming struct {
	Day    civil.Date        `json:"day"`
	Change map[string]string `json:"change" jsonschema:"the new values by their names in changePerson; with from this day and the value of today one is called off"`
	Says   Text              `json:"says"`
}

// details are what can start on a day. What the company changes about
// somebody's place here stays between who looks after people until then: they
// tell the person themselves.
var details = []struct {
	key string
	Text
}{
	{"name", Text{"Name", "Name"}}, {"street", Text{"Straße", "Street"}}, {"town", Text{"Ort", "Town"}}, {"phone", Text{"Telefon", "Phone"}},
	{"ownMail", Text{"Private Mail", "Private mail"}}, {"insurer", Text{"Krankenkasse", "Health insurance"}},
	{"title", Text{"Aufgabe", "Job title"}}, {"team", Text{"Team", "Team"}}, {"lead", Text{"Leitung", "Lead"}}, {"region", Text{"Arbeitet in", "Works in"}},
}

var detailNames = func() map[string]Text {
	m := map[string]Text{}
	for _, x := range details {
		m[x.key] = x.Text
	}
	return m
}()

// oursOnly is what a person does not see of it before its day.
const oursOnly = `field IN ('title', 'team', 'lead', 'region')`

func (d *Do) comingOf(person string) ([]Coming, error) {
	type row struct {
		field, value string
		day          civil.Date
	}
	l, err := list(d, func(r scanner) (x row, err error) { return x, r.Scan(&x.field, &x.value, &x.day) }, `SELECT field, value, day FROM coming WHERE person = ? AND (? OR NOT `+oursOnly+`) ORDER BY day, rowid`, person, d.By.HR)
	var out []Coming
	for i, x := range l {
		w := d.comingWord(x.field, x.value)
		if i == 0 || l[i-1].day != x.day {
			out = append(out, Coming{x.day, map[string]string{}, Text{"Ab dem " + long(x.day).DE + ": ", "From " + long(x.day).EN + ": "}})
		} else {
			w = Text{", " + w.DE, ", " + w.EN}
		}
		c := &out[len(out)-1]
		c.Change[x.field] = x.value
		c.Says = Text{c.Says.DE + w.DE, c.Says.EN + w.EN}
	}
	return out, err
}

func (d *Do) comingWord(field, value string) Text {
	what := detailNames[field]
	switch {
	case value == "":
		return Text{what.DE + " fällt weg", what.EN + " goes"}
	case field == "lead":
		value = d.Name(value)
	case field == "region":
		value = civil.States[civil.State(value)]
	}
	return Text{what.DE + " " + value, what.EN + " " + value}
}

// given are the details a change names, by their names in it.
func (c Change) given() (map[string]any, error) {
	c.ID, c.From, c.TeamTo = "", civil.Date{}, nil
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	return m, json.Unmarshal(raw, &m)
}

// comeLater keeps a change for its day. A value that holds already calls off
// what was to come.
func (d *Do) comeLater(p Person, c Change) error {
	m, err := c.given()
	if err != nil {
		return err
	}
	for k := range m {
		if detailNames[k].DE == "" {
			return bad("no-day", Text{"Das kann nicht erst ab einem Tag gelten.", "That cannot start on a day."}, Text{"Geburtstag, erster Tag, Konto und Nummern gelten, sobald sie eingetragen sind.", "A birthday, a first day, an account and numbers hold as soon as they are entered."}, Text{"Trag es ohne Tag ein.", "Enter it without a day."})
		}
	}
	facts, err := d.payFacts(p.ID)
	if err != nil {
		return err
	}
	now := map[string]string{"name": p.Name, "street": p.Street, "town": p.Town, "phone": p.Phone, "ownMail": p.OwnMail, "insurer": facts.Insurer, "title": p.Title, "team": p.Team, "lead": p.Lead, "region": string(p.Region)}
	var news, off []Text
	for _, x := range details {
		v, ok := m[x.key].(string)
		if !ok {
			continue
		}
		if v = strings.TrimSpace(v); v == now[x.key] {
			was, err := d.touched(`DELETE FROM coming WHERE person = ? AND field = ?`, p.ID, x.key)
			if err != nil {
				return err
			}
			if was {
				off = append(off, d.comingWord(x.key, v))
			}
			continue
		}
		if x.key == "name" && v == "" {
			return errNoName
		}
		if err := d.exec(`INSERT INTO coming (person, field, value, day) VALUES (?, ?, ?, ?) ON CONFLICT (person, field) DO UPDATE SET value = excluded.value, day = excluded.day`, p.ID, x.key, v, c.From); err != nil {
			return err
		}
		news = append(news, d.comingWord(x.key, v))
	}
	if len(off) > 0 {
		d.tell(Text{"Es bleibt dabei: " + listed(off).DE + ".", "It stays: " + listed(off).EN + "."})
	}
	if len(news) > 0 {
		d.tell(Text{"Ab dem " + long(c.From).DE + ": " + listed(news).DE + ". Bis dahin gilt, was jetzt in der Akte steht.", "From " + long(c.From).EN + ": " + listed(news).EN + ". Until then what is in the file now holds."})
	}
	return nil
}

// stillComes reminds whoever changes a detail now of what is entered for it already.
func (d *Do) stillComes(p Person, c Change) error {
	m, err := c.given()
	if err != nil {
		return err
	}
	l, err := d.comingOf(p.ID)
	for _, x := range l {
		for k := range m {
			if _, ok := x.Change[k]; ok {
				d.tell(Text{x.Says.DE + ". Das bleibt eingetragen.", x.Says.EN + ". That stays entered."})
				break
			}
		}
	}
	return err
}

// handTeam gives everybody somebody leads to another lead. One of them who
// leads the others from then on goes to who leads the lead.
func (d *Do) handTeam(p Person, to string, from civil.Date) error {
	x, err := d.person(to)
	if err != nil {
		return err
	}
	if x.ID == p.ID || x.Sub == "" || !x.Active {
		return bad("new-lead", Text{"Das geht mit diesem Menschen nicht.", "That does not work with this person."}, Text{"Wer ein Team übernimmt, muss jemand anderes sein und ein Konto haben.", "Whoever takes a team over has to be somebody else with an account."}, Text{"Wähle jemand anderen.", "Pick somebody else."})
	}
	led, err := d.ledBy(p)
	if err != nil {
		return err
	}
	var l []string
	for _, q := range led {
		lead := x.ID
		if q.ID == x.ID {
			if lead = p.Lead; lead == q.ID {
				lead = ""
			}
		} else {
			l = append(l, first(q.Name))
		}
		if from.After(d.today()) {
			err = d.exec(`INSERT INTO coming (person, field, value, day) VALUES (?, 'lead', ?, ?) ON CONFLICT (person, field) DO UPDATE SET value = excluded.value, day = excluded.day`, q.ID, lead, from)
		} else {
			q.Lead = lead
			err = d.savePerson(q)
		}
		if err != nil {
			return err
		}
	}
	if len(l) == 0 {
		return bad("no-team", Text{first(p.Name) + " leitet niemanden.", first(p.Name) + " leads nobody."}, Text{"Es gibt also niemanden, der jemand anderem folgt.", "So there is nobody to follow somebody else."}, Text{"Schau in der Liste nach, wer gemeint ist.", "See in the list who is meant."})
	}
	d.answer = nil
	who := names(l)
	if !from.After(d.today()) {
		d.tell(Text{x.Name + " leitet jetzt " + who.DE + ".", x.Name + " leads " + who.EN + " now."})
		return d.settled(p.ID)
	}
	d.tell(Text{x.Name + " leitet ab dem " + long(from).DE + " " + who.DE + ". An dem Tag schreibe ich allen, die es betrifft. Bis dahin sieht es nur das Personal.", x.Name + " leads " + who.EN + " from " + long(from).EN + " on. That day I write to everybody it is about. Until then only who looks after people sees it."})
	return nil
}

// comes puts in what was to change from today on. Nobody presses anything that
// day, so who has another lead now hears of it, and so does the lead.
func (r *round) comes() error {
	type row struct{ person, field, value string }
	l, err := list(r.Do, func(s scanner) (x row, err error) { return x, s.Scan(&x.person, &x.field, &x.value) }, `SELECT person, field, value FROM coming WHERE day <= ? ORDER BY field = 'lead', (SELECT name FROM people WHERE id = person) COLLATE NOCASE`, r.day)
	if err != nil || len(l) == 0 {
		return err
	}
	teams := map[string][]Person{}
	put := func(x row) error {
		p, err := r.person(x.person)
		if err != nil {
			return err
		}
		if x.field == "lead" && x.value != "" {
			to, err := r.person(x.value)
			if err == nil {
				err = r.leftBy(to, r.day, Text{}, "")
			}
			if err == nil {
				err = r.checkLead(p.ID, x.value)
			}
			if err != nil {
				return err
			}
		}
		raw, err := json.Marshal(map[string]string{x.field: x.value})
		if err != nil {
			return err
		}
		var c Change
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		anew, err := r.Keeping(func() error { _, err := r.set(p, c); return err })
		if err != nil {
			return err
		}
		for _, id := range anew { // a yes to sending it was to other words
			if err := r.exec(`UPDATE proposal SET state = 'gone', decided_at = ? WHERE ref = ? AND state IN ('open', 'later', 'timed', 'failed')`, r.stamp(), "paper/"+id); err != nil {
				return err
			}
		}
		if x.field == "lead" && x.value != "" && p.Stage(r.day) != "left" {
			p.Lead = x.value
			teams[x.value] = append(teams[x.value], p)
		}
		return nil
	}
	var again []row
	for _, x := range l {
		if x.field == "lead" && put(x) != nil {
			again = append(again, x) // two who change places: the second one first
		} else if x.field != "lead" {
			if err := put(x); err != nil {
				return err
			}
		}
	}
	for _, x := range again {
		if err := put(x); err != nil {
			who, to := r.Name(x.person), r.Name(x.value)
			if err := r.note(Note{Key: "lead-" + x.person + "-" + r.day.String() + "-hr", About: x.person, Kind: "team", Words: Text{who + " sollte ab heute zu " + to + " gehören, das ging nicht. Es bleibt, wie es war", who + " was to be led by " + to + " from today on, which did not work. It stays as it was"}}); err != nil {
				return err
			}
		}
	}
	if err := r.exec(`DELETE FROM coming WHERE day <= ?`, r.day); err != nil {
		return err
	}
	r.answer = nil
	for _, x := range l {
		team, ok := teams[x.value]
		if x.field != "lead" || !ok {
			continue
		}
		delete(teams, x.value)
		to, err := r.person(x.value)
		if err != nil {
			return err
		}
		if err := r.newLead("lead-"+to.ID+"-"+r.day.String(), to, team, Text{}); err != nil {
			return err
		}
	}
	return nil
}

// newLead tells everybody it is about who leads whom from today on, and why.
func (r *round) newLead(key string, x Person, team []Person, why Text) error {
	now := Text{"ab heute", "from today on"}
	if why.DE != "" {
		now = Text{why.DE + " Ab heute", why.EN + " From today on"}
	}
	var l []string
	for _, q := range team {
		l = append(l, first(q.Name))
		if err := r.once(Note{Key: key + "-" + q.ID, Person: q.ID, About: q.ID, Kind: "team", Words: Text{"Deine Leitung ist jetzt " + x.Name, x.Name + " leads you now"}},
			&Letter{To: q, Page: "/people", Button: Text{"Wer ist wer", "Who is who"}, Subject: Text{first(x.Name) + " ist jetzt deine Leitung", first(x.Name) + " leads you now"},
				Body: Text{"Hallo " + first(q.Name) + ",\n\n" + now.DE + " ist " + x.Name + " deine Leitung. Urlaub, Zeiten und Fragen gehen von selbst dorthin.", "Hello " + first(q.Name) + ",\n\n" + now.EN + " " + x.Name + " leads you. Leave, hours and questions go there by themselves."}}); err != nil {
			return err
		}
	}
	if len(l) == 0 {
		return nil
	}
	who := names(l)
	if err := r.once(Note{Key: key, Person: x.ID, About: x.ID, Kind: "team", Words: Text{"Du leitest jetzt " + who.DE, "You lead " + who.EN + " now"}},
		&Letter{To: x, Page: "/", Button: Text{"Ansehen", "Have a look"}, Subject: Text{"Du leitest jetzt " + who.DE, "You lead " + who.EN + " now"},
			Body: Text{"Hallo " + first(x.Name) + ",\n\n" + now.DE + " leitest du " + who.DE + ": Urlaub, Zeiten und Fragen kommen zu dir.\n\nPasst das nicht, sag der Personalstelle kurz Bescheid.", "Hello " + first(x.Name) + ",\n\n" + now.EN + " you lead " + who.EN + ": leave, hours and questions come to you.\n\nIf that does not fit, tell who looks after people."}}); err != nil {
		return err
	}
	return r.note(Note{Key: key + "-hr", About: x.ID, Kind: "team", Words: Text{who.DE + ": die Leitung ist jetzt " + x.Name, who.EN + ": led by " + x.Name + " now"}})
}
