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
	Mails []string // addresses: what waits to go to them goes too
}

func (g Gone) Empty() bool { return len(g.Rows) == 0 }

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
	if a.Mail != "" {
		g.Mails = append(g.Mails, a.Mail)
	}
	for _, f := range a.Files {
		// What stands in someone's personnel file stays: they were hired with it.
		if n, _, err := one(d, count, `SELECT count(*) FROM papers WHERE file = ?`, f.ID); err != nil {
			return err
		} else if f.ID != "" && n == 0 {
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
// no or after the job was closed, working time after two years, and files three years after the year
// someone left in. It notes what goes, without names.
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
	if err := d.unanswered(); err != nil {
		return g, err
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
		files++
		g.Refs = append(g.Refs, "person/"+p.ID)
		for _, m := range []string{p.Mail, p.OwnMail} {
			if m != "" {
				g.Mails = append(g.Mails, m)
			}
		}
		if err := d.goneCards(&g, "person/"+p.ID); err != nil {
			return g, err
		}
		about, err := list(d, text, `SELECT 'paper/' || id FROM papers WHERE person = ?`, p.ID)
		if err != nil {
			return g, err
		}
		for _, ref := range about {
			g.Refs = append(g.Refs, ref)
			if err := d.goneCards(&g, ref); err != nil {
				return g, err
			}
		}
		papers, err := list(d, text, `SELECT file FROM papers WHERE person = ? AND file <> ''`, p.ID)
		if err != nil {
			return g, err
		}
		g.Files = append(g.Files, papers...)
		for _, t := range []string{"payfacts", "terms", "absences", "days", "bookings", "told", "papers", "steps", "extras"} {
			if _, err := d.gone(&g, t, `person = ?`, p.ID); err != nil {
				return g, err
			}
		}
		if _, err := d.gone(&g, "notes", `person = ? OR about = ?`, p.ID, p.ID); err != nil {
			return g, err
		}
		if _, err := d.gone(&g, "people", `id = ?`, p.ID); err != nil {
			return g, err
		}
	}
	if err := say("gone-files", files, Text{"Eine Personalakte gelöscht, drei Jahre nach dem Ende des Jahres", "Deleted a personnel file, three years after the end of the year"}, Text{"%d Personalakten gelöscht, drei Jahre nach dem Ende des Jahres", "Deleted %d personnel files, three years after the end of the year"}); err != nil {
		return g, err
	}
	if _, err := d.gone(&g, "months", `month < ?`, civil.YearStart(today.Year()-3)); err != nil {
		return g, err
	}
	_, err = d.gone(&g, "notes", `at < ? AND kind NOT IN ('return', 'leave-word')`, today.AddMonths(-14))
	return g, err
}
