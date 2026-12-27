package hr

import "github.com/eigen-hq/eigen-hr/internal/civil"

// Severe is since when somebody has a severe disability (a degree of 50 or
// more), and to when their card says so. It gives a week more leave (section
// 208 SGB IX). Nobody is asked for it: they say so themselves, or tell who
// looks after people.
type Severe struct {
	Person string     `json:"person,omitempty" jsonschema:"whose; left out: the person asking"`
	Since  civil.Date `json:"since,omitzero" jsonschema:"the first day it holds, as on the card; left out: it does not hold any more or was entered by mistake, so it is deleted"`
	Until  civil.Date `json:"until,omitzero" jsonschema:"the last day the card holds; left out: it has no end"`
}

func (d *Do) severe(person string) (Severe, error) {
	return once(d, "severe/"+person, func() (Severe, error) {
		s, _, err := one(d, func(r scanner) (s Severe, err error) { return s, r.Scan(&s.Since, &s.Until) }, `SELECT since, until FROM severe WHERE person = ?`, person)
		return s, err
	})
}

// KeepSevere notes it and answers the leave account that follows. It is the
// business of the person and of who looks after people, not of who leads them.
func (d *Do) KeepSevere(s Severe) (LeaveYear, error) {
	p, err := d.may(s.Person)
	if err != nil {
		return LeaveYear{}, err
	}
	if p.ID != d.By.ID && !d.By.HR {
		return LeaveYear{}, errNotYours
	}
	switch {
	case s.Since.IsZero():
		err = d.exec(`DELETE FROM severe WHERE person = ?`, p.ID)
	case !s.Until.IsZero() && s.Until.Before(s.Since):
		return LeaveYear{}, bad("days", Text{"Seit wann und bis wann?", "Since when and to when?"}, Text{"Der letzte Tag liegt vor dem ersten.", "The last day lies before the first."}, Text{"Beide Tage stehen auf dem Ausweis.", "Both days are on the card."})
	default:
		err = d.exec(`INSERT INTO severe (person, since, until) VALUES (?, ?, ?) ON CONFLICT (person) DO UPDATE SET since = excluded.since, until = excluded.until`, p.ID, s.Since, s.Until)
	}
	if err != nil {
		return LeaveYear{}, err
	}
	return d.leaveOf(p, d.today().Year())
}
