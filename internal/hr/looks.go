package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Pay, sickness and warnings are looked at by few, and each of them leaves a trace: a company has to be able to
// say who was in a file (articles 5 (2) and 32 GDPR), and whoever it is about may ask when and what for (CJEU
// C-579/21). They hear the day and what was opened; the name of the colleague only who looks after people sees,
// because that court keeps it for the case that nothing else helps.

// Glance is a day somebody looked into a file.
type Glance struct {
	Day  civil.Date `json:"day"`
	By   string     `json:"by,omitempty" jsonschema:"the name, only for who looks after people"`
	What []Text     `json:"what"`
}

var lookWords = map[string]Text{
	"file": {"Akte", "File"}, "paper": {"Dokument", "Paper"}, "payslip": {"Abrechnung", "Payslip"}, "proof": {"Nachweis", "Proof"},
	"accident": {"Unfallbericht", "Accident report"}, "copy": {"Kopie von allem", "Copy of everything"},
}

// NewLook says whether a look into somebody's file is still to be written down. A lead sees neither pay nor
// reasons, so only who looks after people counts, and nobody looks into their own.
func (d *Do) NewLook(person, what string) (bool, error) {
	if !d.By.HR || person == "" || person == "me" || person == d.By.ID || d.By.ID == "" {
		return false, nil
	}
	n, _, err := one(d, count, `SELECT count(*) FROM x_looks WHERE person = ? AND by = ? AND what = ? AND day = ?`, person, d.By.ID, what, d.today())
	return n == 0, err
}

// Looked writes it down.
func (d *Do) Looked(person, what string) error {
	return d.exec(`INSERT OR IGNORE INTO x_looks (person, by, what, day) SELECT id, ?, ?, ? FROM people WHERE id = ?`, d.By.ID, what, d.today(), person)
}

// Looks are the days somebody looked into a file, the latest first.
func (d *Do) Looks(person string) ([]Glance, error) {
	p, err := d.may(person)
	if err == nil && !d.By.HR && p.ID != d.By.ID {
		err = errNotYours
	}
	if err != nil {
		return nil, err
	}
	type row struct {
		day      civil.Date
		by, what string
	}
	l, err := list(d, func(r scanner) (x row, err error) { return x, r.Scan(&x.day, &x.by, &x.what) },
		`SELECT day, coalesce((SELECT name FROM people WHERE id = by), ''), what FROM x_looks WHERE person = ? ORDER BY day DESC, 2, what`, p.ID)
	out := []Glance{}
	for _, x := range l {
		if !d.By.HR {
			x.by = ""
		}
		if n := len(out); n == 0 || out[n-1].Day != x.day || out[n-1].By != x.by {
			out = append(out, Glance{Day: x.day, By: x.by, What: []Text{}})
		}
		if w := &out[len(out)-1].What; !slices.Contains(*w, lookWords[x.what]) {
			*w = append(*w, lookWords[x.what])
		}
	}
	return out, err
}

// WhoseFile says whose file an upload lies in, and as what.
func (d *Do) WhoseFile(id string) (person, what string, err error) {
	type at struct{ person, what string }
	x, _, err := one(d, func(r scanner) (x at, err error) { return x, r.Scan(&x.person, &x.what) },
		`SELECT person, 'paper' FROM papers WHERE file = ?1 UNION ALL SELECT person, 'payslip' FROM payslips WHERE file = ?1 AND person IS NOT NULL UNION ALL SELECT person, 'proof' FROM proofs WHERE file = ?1 LIMIT 1`, id)
	return x.person, x.what, err
}
