package hr

import (
	"fmt"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// One's own shifts and days off in the calendar of the phone. It comes for them
// at a private address (kit: App.Calendar) and cannot sign in, so this is what
// somebody finds who gets hold of one:
//
//   - When somebody works, in which team, and when they are off: the word is the
//     same for every kind of day off. Sickness, a child, a birth and care are left
//     out, not even shown as time away. No colleague's name.
//   - A lead's team, only when they want it. First names and agreed days off, for
//     the people who report to them. Who is ill is not in it.
//   - The past. Four weeks, so a phone keeps its last days, and no more.

// MyCalendar is what the asker's own calendar holds.
type MyCalendar struct {
	Plan  bool `json:"plan"`  // their team works by a plan, so there are shifts in it
	Leads bool `json:"leads"` // they lead somebody, so they can choose the team
	Team  bool `json:"team"`  // who of the team has a day off is in it
}

// MyCalendar is the asker's own; nobody sees another's.
func (d *Do) MyCalendar() (c MyCalendar, err error) {
	p, err := d.may("")
	if err != nil {
		return c, err
	}
	err = d.DB.QueryRowContext(d.Ctx, `SELECT EXISTS (SELECT 1 FROM plans WHERE team = ?1 AND monday >= ?2),
		EXISTS (SELECT 1 FROM people WHERE lead = ?3 AND start <> '' AND (end = '' OR end >= ?4)), EXISTS (SELECT 1 FROM x_teamdays WHERE person = ?3)`,
		p.Team, d.today().Add(-28), p.ID, d.today()).Scan(&c.Plan, &c.Leads, &c.Team)
	return c, err
}

// KeepCalendar says whether the days off of a lead's team are in the lead's own.
func (d *Do) KeepCalendar(team bool) (MyCalendar, error) {
	p, err := d.may("")
	if err != nil {
		return MyCalendar{}, err
	}
	q := `DELETE FROM x_teamdays WHERE person = ?`
	if team {
		q = `INSERT INTO x_teamdays (person) VALUES (?) ON CONFLICT DO NOTHING`
	}
	if err := d.exec(q, p.ID); err != nil {
		return MyCalendar{}, err
	}
	return d.MyCalendar()
}

// Event is one entry: a time, or whole days when From is not set.
type Event struct {
	ID          string
	From, To    time.Time
	First, Last civil.Date
	Title, More Text
	Ref         string // the page it leads to
}

// feedKinds are the days off one says out loud. The others are about health
// and family and stay out, so that nobody can tell them from a gap either.
const feedKinds = `kind IN ('leave', 'special', 'unpaid', 'comp', 'training') AND last >= ? AND first <= ?`

// MyDays is what the asker's own calendar gets.
func (d *Do) MyDays() ([]Event, error) {
	p, err := d.may("")
	if err != nil || p.Stage(d.today()) == "left" {
		return nil, err
	}
	var out []Event
	from, to := d.today().Add(-28), d.today().Add(400)
	shifts, err := list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE person = ? AND NOT gone AND day BETWEEN ? AND ? AND `+isOut+` ORDER BY day, begins`, p.ID, from, to)
	if err != nil {
		return nil, err
	}
	in := d.In
	if in == nil {
		in = time.UTC
	}
	for _, x := range shifts {
		at := func(min int) time.Time {
			return time.Date(x.Day.Year(), x.Day.Month(), x.Day.Day(), 0, min, 0, 0, in)
		}
		e := Event{ID: "shift-" + x.ID, From: at(x.From), To: at(x.To), Title: Text{"Schicht " + x.Team, "Shift " + x.Team}, Ref: "plan/" + x.Day.Monday().String()}
		if x.Break > 0 {
			e.More = Text{fmt.Sprintf("%d Minuten Pause", x.Break), fmt.Sprintf("%d minutes of break", x.Break)}
		}
		out = append(out, e)
	}
	off, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND `+feedKinds+` ORDER BY first, id`, p.ID, from, to)
	if err != nil {
		return nil, err
	}
	for _, a := range off {
		out = append(out, Event{ID: "off-" + a.ID, First: a.First, Last: a.Last, Title: offWord(a), Ref: "leave/" + a.ID})
	}
	if c, err := d.MyCalendar(); err != nil || !c.Team {
		return out, err
	}
	mates, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE lead = ? AND start <> '' AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, p.ID, d.today())
	if err != nil {
		return nil, err
	}
	// Closing days are everyone's and stand there once already, as their own.
	theirs, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE closing = '' AND (state = 'yes' OR state = 'off' AND cut_by <> '') AND person IN (SELECT id FROM people WHERE lead = ?) AND `+feedKinds+` ORDER BY first, id`, p.ID, from, to)
	if err != nil {
		return nil, err
	}
	lead := *d
	lead.By.HR = false // whoever finds the phone reads it too
	for _, a := range theirs {
		i := slices.IndexFunc(mates, func(m Person) bool { return m.ID == a.Person })
		if i < 0 {
			continue
		}
		if a.CutBy != "" { // a birth nobody was told of leaves the leave as it was
			l, err := lead.veil(mates[i], []Absence{a})
			if err != nil {
				return nil, err
			}
			if len(l) == 0 || l[0].State != "yes" {
				continue
			}
		}
		name := first(mates[i].Name)
		if slices.ContainsFunc(mates, func(m Person) bool { return m.ID != a.Person && first(m.Name) == name }) {
			name = mates[i].Name
		}
		w := offWord(a)
		out = append(out, Event{ID: "team-" + a.ID, First: a.First, Last: a.Last, Title: Text{name + ": " + w.DE, name + ": " + w.EN}, Ref: "team/" + a.ID})
	}
	return out, nil
}

// offWord is the same for every kind of day off.
func offWord(a Absence) Text {
	switch {
	case a.Part == "morning":
		return Text{"Vormittag frei", "Morning off"}
	case a.Part == "afternoon":
		return Text{"Nachmittag frei", "Afternoon off"}
	case a.Half:
		return Text{"Halber Tag frei", "Half a day off"}
	}
	return Text{"Frei", "Off"}
}
