package hr

import (
	"cmp"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// StandIn is who answers in place of a lead while they are away: wishes for
// time off, and what else waits for who leads somebody.
type StandIn struct {
	Person  string `json:"person"`
	Leads   int    `json:"leads"` // how many people wait for their answers; none: nobody needs a stand-in
	StandIn string `json:"standIn,omitempty" jsonschema:"who they named; empty: nobody, so it goes to who leads them or who looks after people"`
	Answers string `json:"answers,omitempty" jsonschema:"who answers on the first of those days, by name; empty: who looks after people"`
	Now     bool   `json:"now,omitempty"` // they are away, so it holds at the moment
	Says    Text   `json:"says" jsonschema:"who answers on which days, and why"`
}

// StandInOf says who answers for somebody from a day to a day. No day named:
// the next time they are away.
func (d *Do) StandInOf(person string, from, to civil.Date) (StandIn, error) {
	p, err := d.may(person)
	if err != nil {
		return StandIn{}, err
	}
	out := StandIn{Person: p.ID}
	led, err := d.ledBy(p)
	if err != nil {
		return out, err
	}
	out.Leads = len(led)
	if out.StandIn, _, err = one(d, text, `SELECT standin FROM standins WHERE person = ?`, p.ID); err != nil {
		return out, err
	}
	if out.Now, err = d.absent(p.ID); err != nil {
		return out, err
	}
	// Asked for no days, it is the next time they are away, or any time at all.
	in := Text{}
	if from.IsZero() {
		a, away, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ?1 AND state IN ('yes', 'asked') AND closing = '' AND half = 0 AND (last = '' OR last >= ?2 AND julianday(last) - julianday(first) >= 2) ORDER BY first LIMIT 1`, p.ID, d.today())
		if err != nil {
			return out, err
		}
		switch from, to = civil.Max(a.First, d.today()), a.Last; {
		case away && to.IsZero():
			in = Text{"Zurzeit", "At the moment"}
		case away:
		case p.ID == d.By.ID:
			in = Text{"Bist du länger als zwei Tage weg,", "When you are away for more than two days,"}
		default:
			in = Text{"Ist " + first(p.Name) + " länger als zwei Tage weg,", "When " + first(p.Name) + " is away for more than two days,"}
		}
	}
	if to = civil.Max(from, to); to.After(from.Add(92)) {
		to = from.Add(92)
	}
	turns, err := d.turns(p, from, to)
	if err != nil {
		return out, err
	}
	out.Answers = d.Name(turns[0].who)
	out.Says = d.turnText(p, out, turns, in)
	return out, d.after(p, led, &out)
}

// turn is one stretch of days with the same person answering, and who would
// have but is away too.
type turn struct {
	first, last civil.Date
	who         string
	away        []Absence
}

func (d *Do) turns(lead Person, from, to civil.Date) ([]turn, error) {
	var out []turn
	for day := from; !day.After(to); day = day.Add(1) {
		who, away, err := d.instead(lead, "", day)
		if err != nil {
			return nil, err
		}
		same := func(a, b Absence) bool { return a.Person == b.Person }
		if n := len(out); n > 0 && out[n-1].who == who && slices.EqualFunc(out[n-1].away, away, same) {
			out[n-1].last, out[n-1].away = day, away
			continue
		}
		out = append(out, turn{day, day, who, away})
	}
	return out, nil
}

// turnText says it in sentences: to whom the questions go on which days, and
// why it is not who one would expect. That somebody is away everyone may know,
// what for is not said.
func (d *Do) turnText(p Person, s StandIn, turns []turn, in Text) Text {
	own := p.ID == d.By.ID
	if s.Leads == 0 {
		if own {
			return Text{"Du leitest niemanden, also braucht dich auch niemand zu vertreten.", "You lead nobody, so nobody needs to stand in for you."}
		}
		return Text{first(p.Name) + " leitet niemanden und braucht keine Vertretung.", first(p.Name) + " leads nobody and needs no stand-in."}
	}
	team, stand, above := Text{"dem Team von " + first(p.Name), first(p.Name) + "'s team"}, Text{"die Vertretung", "the stand-in"}, Text{"leitet auch " + first(p.Name), "leads " + first(p.Name) + " too"}
	if own {
		team, stand, above = Text{"deinem Team", "your team"}, Text{"deine Vertretung", "your stand-in"}, Text{"leitet auch dich", "leads you too"}
	}
	var out Text
	for i, x := range turns {
		at, to := stretch(x.first, x.last), Text{"alle, die sich um Personal kümmern", "everyone who looks after people"}
		if x.who != "" {
			to = Text{d.Name(x.who), d.Name(x.who)}
		}
		if i > 0 {
			out = also(out, Text{upper(at.DE) + " gehen sie an " + to.DE + ".", upper(at.EN) + " they go to " + to.EN + "."})
		} else {
			if in.DE == "" {
				in = Text{upper(at.DE), upper(at.EN)}
			}
			out = Text{in.DE + " gehen Fragen aus " + team.DE + " an " + to.DE + ".", in.EN + " questions from " + team.EN + " go to " + to.EN + "."}
		}
		for _, a := range x.away {
			n, is := d.Name(a.Person), above
			if a.Person == s.StandIn {
				is = Text{"ist " + stand.DE, "is " + stand.EN}
			}
			switch {
			case a.Kind == "left":
				out = also(out, Text{n + " " + is.DE + ", ist dann aber nicht mehr hier.", n + " " + is.EN + ", but is not here any more by then."})
			case a.Last.IsZero():
				out = also(out, Text{n + " " + is.DE + ", ist gerade aber auch nicht da.", n + " " + is.EN + ", but is away right now as well."})
				if x.first.After(d.today()) {
					out = also(out, Text{"Ist " + first(n) + " bis dahin zurück, gehen die Fragen dorthin.", "If " + first(n) + " is back by then, the questions go there."})
				}
			default:
				out = also(out, Text{n + " " + is.DE + ", ist aber bis " + short(a.Last).DE + " auch nicht da.", n + " " + is.EN + ", but is away until " + short(a.Last).EN + " as well."})
			}
		}
		if i == 0 && len(x.away) == 0 && s.StandIn == "" && x.who != "" {
			out = also(out, Text{"Eine Vertretung ist nicht festgelegt, und " + first(d.Name(x.who)) + " " + above.DE + ".", "No stand-in is named, and " + first(d.Name(x.who)) + " " + above.EN + "."})
		}
	}
	return out
}

// KeepStandIn names who answers for a lead while they are away; nobody takes
// it back. The stand-in then sees what the lead sees, no more. For a lead who
// leaves, who looks after people settles with it who leads the team afterwards.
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
		if d.By.HR && !p.End.IsZero() {
			if err := d.exec(`UPDATE steps SET done = ?, done_by = ?, said = ? WHERE person = ? AND plan = 'out' AND key = 'team'`, d.stamp(), d.By.ID, x.ID, p.ID); err != nil {
				return StandIn{}, err
			}
		}
		if err := d.exec(`INSERT INTO standins (person, standin) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET standin = excluded.standin`, p.ID, x.ID); err != nil {
			return StandIn{}, err
		}
	}
	if err != nil {
		return StandIn{}, err
	}
	d.answer = nil
	return d.StandInOf(p.ID, civil.Date{}, civil.Date{})
}

// Team names the people somebody leads.
func (d *Do) Team(lead string) ([]string, error) {
	p, err := d.may(lead)
	if err != nil {
		return nil, err
	}
	led, err := d.ledBy(p)
	l := []string{}
	for _, x := range led {
		l = append(l, x.Name)
	}
	return l, err
}

// ledBy are the people somebody leads, without those who leave before them.
func (d *Do) ledBy(p Person) ([]Person, error) {
	return list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE lead = ?1 AND (end = '' OR end >= ?2 AND end > ?3) ORDER BY name COLLATE NOCASE`, p.ID, d.today(), p.End)
}

// heir is who leads somebody's team once they have left: who was chosen for
// it, else who leads them, who sees the team already. Nobody: that is open.
func (d *Do) heir(p Person) (Person, error) {
	chosen, _, err := one(d, text, `SELECT said FROM steps WHERE person = ? AND plan = 'out' AND key = 'team' AND done <> ''`, p.ID)
	if err != nil {
		return Person{}, err
	}
	for _, id := range []string{chosen, p.Lead} {
		x, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ? AND active = 1 AND sub <> '' AND (end = '' OR end > ?)`, id, p.End)
		if err != nil || ok {
			return x, err
		}
	}
	return Person{}, nil
}

// after adds who leads the team of a lead who leaves.
func (d *Do) after(p Person, led []Person, s *StandIn) error {
	if p.End.IsZero() || len(led) == 0 {
		return nil
	}
	x, err := d.heir(p)
	at, who := long(p.End.Add(1)), Text{"leitet " + x.Name + " das Team.", x.Name + " leads the team."}
	if x.ID == "" {
		who = Text{"ist noch offen, wer das Team leitet.", "it is open who leads the team."}
	}
	s.Says = also(s.Says, Text{"Ab dem " + at.DE + " " + who.DE, "From " + at.EN + " on " + who.EN})
	return err
}

// away is why somebody cannot answer on a day: they left, or they are off then,
// for three days or more in all. A day or two can wait.
func (d *Do) away(id string, day civil.Date) (Absence, bool, error) {
	if n, _, err := one(d, count, `SELECT count(*) FROM people WHERE id = ? AND end <> '' AND end < ?`, id, day); n > 0 || err != nil {
		return Absence{Person: id, Kind: "left"}, err == nil, err
	}
	return one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ?1 AND state = 'yes' AND half = 0 AND first <= ?2 AND (last = '' OR last >= ?2 AND julianday(last) - julianday(first) >= 2) ORDER BY last = '' DESC, last DESC LIMIT 1`, id, day)
}

func (d *Do) absent(id string) (bool, error) {
	_, away, err := d.away(id, d.today())
	return away, err
}

// instead is who answers when a lead is away on a day: the stand-in they named,
// else who leads them, and so on; empty: who looks after people. Nobody answers
// their own wishes, so the asker is left out. With it who was passed over.
func (d *Do) instead(lead Person, asker string, day civil.Date) (who string, out []Absence, err error) {
	seen := []string{}
	for {
		seen = append(seen, lead.ID)
		s, _, err := one(d, text, `SELECT standin FROM standins WHERE person = ?`, lead.ID)
		if err != nil {
			return "", out, err
		}
		for _, id := range []string{s, lead.Lead} {
			if id == "" || id == asker || slices.Contains(seen, id) {
				continue
			}
			a, away, err := d.away(id, day)
			if err != nil || !away {
				return id, out, err
			}
			if !slices.ContainsFunc(out, func(b Absence) bool { return b.Person == id }) {
				out = append(out, a)
			}
		}
		if lead.Lead == "" || slices.Contains(seen, lead.Lead) {
			return "", out, nil
		}
		if lead, err = d.person(lead.Lead); err != nil {
			return "", out, err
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
		if who, _, err = d.instead(lead, "", d.today()); err != nil {
			return "", err
		}
		if who == p.ID {
			who, _, err = d.instead(lead, p.ID, d.today())
			return who, err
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
