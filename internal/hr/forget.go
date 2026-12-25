package hr

import (
	"fmt"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Gone is what goes for good: rows by table, uploaded files, and the things
// whose names leave the log with them. The log keeps that something was done,
// not what it said about someone.
type Gone struct {
	Rows  map[string][]int64
	Files []string
	Refs  []string
	// Quiet are rows that stay with less in them: what the log says of the
	// rest goes.
	Quiet map[string][]int64
}

func (g Gone) Empty() bool { return len(g.Rows) == 0 && len(g.Quiet) == 0 }

func (d *Do) gone(g *Gone, table, where string, args ...any) (int, error) {
	ids, err := list(d, func(r scanner) (n int64, err error) { return n, r.Scan(&n) }, `SELECT rowid FROM `+table+` WHERE `+where, args...)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	if g.Rows == nil {
		g.Rows = map[string][]int64{}
	}
	g.Rows[table] = append(g.Rows[table], ids...)
	return len(ids), nil
}

// goneCards takes what was prepared about someone along: a mail to them, a
// change of their file.
func (d *Do) goneCards(g *Gone, ref string) error {
	_, err := d.gone(g, "proposal", `ref = ?`, ref)
	return err
}

func (d *Do) goneApplicant(g *Gone, a Applicant) error {
	g.Refs = append(g.Refs, "applicant/"+a.ID)
	for _, f := range a.Files {
		if f.ID != "" {
			g.Files = append(g.Files, f.ID)
		}
	}
	if _, err := d.gone(g, "remarks", `applicant = ?`, a.ID); err != nil {
		return err
	}
	if err := d.goneCards(g, "applicant/"+a.ID); err != nil {
		return err
	}
	_, err := d.gone(g, "applicants", `id = ?`, a.ID)
	return err
}

// DropApplicant names all there is about an application, for the person who
// asked to be deleted or one that came by mistake.
func (d *Do) DropApplicant(id string) (Gone, error) {
	a, err := d.Applicant(id)
	if err != nil {
		return Gone{}, err
	}
	var g Gone
	return g, d.goneApplicant(&g, a)
}

// Due is what may not be kept any longer: applications some months after a
// no, working time after two years, and files three years after the year
// someone left in, but for what the pay rests on, which goes three years
// later. It notes what goes, without names.
func (d *Do) Due() (Gone, error) {
	var g Gone
	today := d.today()
	say := func(kind string, n int, one, many Text) error {
		if n == 0 {
			return nil
		}
		t := Text{fmt.Sprintf(many.DE, n), fmt.Sprintf(many.EN, n)}
		if n == 1 {
			t = one
		}
		return d.note(Note{Key: kind + "-" + today.String(), Kind: "gone", Words: t})
	}
	old, err := list(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE gone_on <> '' AND gone_on < ?`, today)
	if err != nil {
		return g, err
	}
	for _, a := range old {
		if err := d.goneApplicant(&g, a); err != nil {
			return g, err
		}
	}
	if err := say("gone-applicants", len(old), Text{"Eine alte Bewerbung gelöscht, die Frist war um", "Deleted an old application, its time was up"}, Text{"%d alte Bewerbungen gelöscht, die Frist war um", "Deleted %d old applications, their time was up"}); err != nil {
		return g, err
	}
	// The oldest day that may stay: the first whose keep-until is today or later.
	keep := civil.YearStart(today.Year() - 2)
	if !law.TimeTo(keep).Before(today) {
		if err := d.carryHours(keep); err != nil {
			return g, err
		}
		n, err := d.gone(&g, "days", `day < ?`, keep)
		if err != nil {
			return g, err
		}
		if err := say("gone-days", n, Text{"Eine Arbeitszeit gelöscht, die Frist war um", "Deleted the working time of a day, its time was up"}, Text{"Arbeitszeiten von %d Tagen gelöscht, die Frist war um", "Deleted the working time of %d days, their time was up"}); err != nil {
			return g, err
		}
	}
	left, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE end <> '' AND end < ?`, today)
	if err != nil {
		return g, err
	}
	files := 0
	for _, p := range left {
		if !law.FileTo(p.End).Before(today) {
			continue
		}
		g.Refs = append(g.Refs, "person/"+p.ID)
		if err := d.goneCards(&g, "person/"+p.ID); err != nil {
			return g, err
		}
		papers, err := list(d, text, `SELECT file FROM papers WHERE person = ? AND file <> ''`, p.ID)
		if err != nil {
			return g, err
		}
		g.Files = append(g.Files, papers...)
		n, tables := 0, []string{"days", "bookings", "told", "papers", "steps", "severe"}
		last := law.PayTo(p.End).Before(today)
		if last {
			tables = append(tables, "payfacts", "terms", "absences", "extras")
		}
		for _, t := range tables {
			k, err := d.gone(&g, t, `person = ?`, p.ID)
			if err != nil {
				return g, err
			}
			n += k
		}
		if _, err := d.gone(&g, "standins", `person = ?1 OR standin = ?1`, p.ID); err != nil {
			return g, err
		}
		if _, err := d.gone(&g, "notes", `person = ? OR about = ?`, p.ID, p.ID); err != nil {
			return g, err
		}
		if last {
			if _, err := d.gone(&g, "people", `id = ?`, p.ID); err != nil {
				return g, err
			}
			continue
		}
		kept := p.forPay()
		if p == kept && n == 0 {
			continue // done before
		}
		files++
		if err := d.savePerson(kept); err != nil {
			return g, err
		}
		if err := d.exec(`UPDATE absences SET note = '', answer = '', why_wait = '', occasion = '' WHERE person = ?`, p.ID); err != nil {
			return g, err
		}
		quiet := Gone{Rows: g.Quiet}
		for t, col := range map[string]string{"people": "id", "absences": "person"} {
			if _, err := d.gone(&quiet, t, col+` = ?`, p.ID); err != nil {
				return g, err
			}
		}
		g.Quiet = quiet.Rows
	}
	if err := say("gone-files", files, Text{"Eine Personalakte gelöscht, drei Jahre nach dem Ende des Jahres. Was zum Lohn gehört, bleibt drei Jahre länger", "Deleted a personnel file, three years after the end of the year. What belongs to the pay stays three years more"}, Text{"%d Personalakten gelöscht, drei Jahre nach dem Ende des Jahres. Was zum Lohn gehört, bleibt drei Jahre länger", "Deleted %d personnel files, three years after the end of the year. What belongs to the pay stays three years more"}); err != nil {
		return g, err
	}
	for _, t := range []string{"months", "extras"} {
		if _, err := d.gone(&g, t, `month < ?`, civil.YearStart(today.Year()-6)); err != nil {
			return g, err
		}
	}
	_, err = d.gone(&g, "notes", `at < ? AND kind NOT IN ('return', 'leave-word')`, today.AddMonths(-14))
	return g, err
}

// forPay is what stays of someone who left while their pay may still be looked
// into (section 41 (1) EStG, section 147 (3) AO): who they were, and when they
// were here and as what. With no lead, only who looks after people sees it.
func (p Person) forPay() Person {
	p.OwnMail, p.Phone, p.Street, p.Town, p.Team, p.Lead = "", "", "", "", "", ""
	if p.Sub == "" {
		p.Mail = ""
	}
	return p
}

// carryHours makes the hours account start on a day with what it stood at, so
// the days before it can go and the account stays what it is.
func (d *Do) carryHours(from civil.Date) error {
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND time_from <> '' AND time_from < ?1 AND start < ?1`, from)
	if err != nil {
		return err
	}
	today := civil.Span{From: d.today(), To: d.today()}
	for _, p := range l {
		was, err := d.Days(p.ID, today, nil)
		if err != nil {
			return err
		}
		if p.CarriedYear == 0 {
			// Where the leave account begins hung on the same day: it stays put.
			if p.CarriedYear = p.Start.Year(); p.Start.Before(p.TimeFrom) {
				p.CarriedYear = p.TimeFrom.Year() + 1
			}
		}
		p.TimeFrom, p.TimeBefore = from, 0
		if err := d.savePerson(p); err != nil {
			return err
		}
		now, err := d.Days(p.ID, today, nil)
		if err != nil {
			return err
		}
		p.TimeBefore = was.Balance - now.Balance
		if err := d.savePerson(p); err != nil {
			return err
		}
	}
	return nil
}
