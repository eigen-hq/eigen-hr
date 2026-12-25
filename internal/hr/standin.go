package hr

import (
	"cmp"
	"slices"
)

// StandIn is who answers in place of a lead while they are away: wishes for
// time off, and what else waits for who leads somebody.
type StandIn struct {
	Person  string `json:"person"`
	Leads   int    `json:"leads"` // how many people wait for their answers; none: nobody needs a stand-in
	StandIn string `json:"standIn,omitempty" jsonschema:"who they named; empty: nobody, so it goes to who leads them or who looks after people"`
	Answers string `json:"answers,omitempty" jsonschema:"who answers while they are away, by name; empty: who looks after people"`
	Now     bool   `json:"now,omitempty"` // they are away, so it holds at the moment
}

// StandInOf says who answers for somebody while they are away.
func (d *Do) StandInOf(person string) (StandIn, error) {
	p, err := d.may(person)
	if err != nil {
		return StandIn{}, err
	}
	out := StandIn{Person: p.ID}
	if out.Leads, _, err = one(d, count, `SELECT count(*) FROM people WHERE lead = ? AND (end = '' OR end >= ?)`, p.ID, d.today()); err != nil {
		return out, err
	}
	if out.StandIn, _, err = one(d, text, `SELECT standin FROM standins WHERE person = ?`, p.ID); err != nil {
		return out, err
	}
	if out.Now, err = d.absent(p.ID); err != nil {
		return out, err
	}
	who, err := d.instead(p, "")
	if who != "" {
		out.Answers = d.Name(who)
	}
	return out, err
}

// KeepStandIn names who answers for a lead while they are away; nobody takes
// it back. The stand-in then sees what the lead sees, no more.
func (d *Do) KeepStandIn(person, standin string) (StandIn, error) {
	p, err := d.may(person)
	if err != nil {
		return StandIn{}, err
	}
	if p.ID != d.By.ID && !d.By.HR {
		return StandIn{}, errNotYours
	}
	if standin == "" {
		err = d.exec(`DELETE FROM standins WHERE person = ?`, p.ID)
	} else {
		x, err := d.person(standin)
		if err == nil {
			err = cmp.Or(d.leftBy(p, d.today(), Text{}, ""), d.leftBy(x, d.today(), Text{}, ""))
		}
		if err != nil {
			return StandIn{}, err
		}
		if x.ID == p.ID || x.Sub == "" || !x.Active {
			return StandIn{}, bad("standin", Text{"Das geht mit diesem Menschen nicht.", "That does not work with this person."}, Text{"Wer vertritt, muss hier jemand anderes sein und ein Konto haben.", "A stand-in has to be somebody else with an account here."}, Text{"Wähle jemanden aus deinem Team.", "Pick somebody from your team."})
		}
		if err := d.exec(`INSERT INTO standins (person, standin) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET standin = excluded.standin`, p.ID, x.ID); err != nil {
			return StandIn{}, err
		}
	}
	if err != nil {
		return StandIn{}, err
	}
	d.answer = nil
	return d.StandInOf(p.ID)
}

// absent says that somebody cannot answer: they left, or they are away today and
// for two more days at least. A day off can wait.
func (d *Do) absent(id string) (bool, error) {
	today := d.today()
	n, _, err := one(d, count, `SELECT count(*) FROM people p WHERE id = ? AND (end <> '' AND end < ? OR EXISTS (
		SELECT 1 FROM absences WHERE person = p.id AND state = 'yes' AND half = 0 AND first <= ? AND (last = '' OR last >= ?)))`, id, today, today, today.Add(2))
	return n > 0, err
}

// instead is who answers when a lead is away: the stand-in they named, else
// who leads them, and so on; empty: who looks after people. Nobody answers
// their own wishes, so the asker is left out.
func (d *Do) instead(lead Person, asker string) (string, error) {
	seen := []string{}
	for {
		seen = append(seen, lead.ID)
		s, _, err := one(d, text, `SELECT standin FROM standins WHERE person = ?`, lead.ID)
		if err != nil {
			return "", err
		}
		for _, id := range []string{s, lead.Lead} {
			if id == "" || id == asker || slices.Contains(seen, id) {
				continue
			}
			if away, err := d.absent(id); err != nil || !away {
				return id, err
			}
		}
		if lead.Lead == "" || slices.Contains(seen, lead.Lead) {
			return "", nil
		}
		if lead, err = d.person(lead.Lead); err != nil {
			return "", err
		}
	}
}

// answers is who decides today on what p asks for: who leads them, or in
// their place while they are away; empty: who looks after people.
func (d *Do) answers(p Person) (string, error) {
	if p.Lead == "" {
		return "", nil
	}
	who, known := d.answer[p.Lead]
	if known && who != p.ID {
		return who, nil
	}
	away, err := d.absent(p.Lead)
	if err != nil {
		return "", err
	}
	if who = p.Lead; away {
		lead, err := d.person(p.Lead)
		if err != nil {
			return "", err
		}
		if who, err = d.instead(lead, ""); err != nil {
			return "", err
		}
		if who == p.ID {
			return d.instead(lead, p.ID)
		}
	}
	if d.answer == nil {
		d.answer = map[string]string{}
	}
	d.answer[p.Lead] = who
	return who, nil
}

func (d *Do) answersName(p Person) (string, error) {
	who, err := d.answers(p)
	if err != nil || who == "" {
		return "", err
	}
	return d.Name(who), nil
}

// WhoAnswers is a person with everyone who may answer them today, for the app
// to write to: who leads them, or in their place, or who looks after people.
func (d *Do) WhoAnswers(id string) (p Person, who []Person, err error) {
	if p, err = d.person(id); err != nil {
		return
	}
	at, err := d.answers(p)
	if err != nil {
		return p, nil, err
	}
	if at == "" {
		who, err = d.HRPeople()
		return p, who, err
	}
	x, err := d.person(at)
	return p, []Person{x}, err
}

// HRPeople are who looks after people.
func (d *Do) HRPeople() ([]Person, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE active = 1`)
	return slices.DeleteFunc(all, func(p Person) bool { return !slices.Contains(s.HR, p.ID) }), err
}
