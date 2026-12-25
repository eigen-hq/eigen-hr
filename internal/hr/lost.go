package hr

import (
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-kit/store"
)

// LostMail is a mail that did not get out, though the app tried for hours.
type LostMail struct {
	ID      int64
	Key     string // what it was: month-2026-03, paper-…
	To      string
	Subject string
	Why     string // what the mail server said
	Text    string
}

func scanLost(r scanner) (m LostMail, err error) {
	return m, r.Scan(&m.ID, &m.Key, &m.To, &m.Subject, &m.Why, &m.Text)
}

const lostCols = `id, key, coalesce(payload ->> 'To', ''), coalesce(payload ->> 'Subject', ''), coalesce(error, ''), coalesce(payload ->> 'Text', '')`

// LostMails are the ones that did not get out, for who looks after people:
// whoever waits for one does not know that it was ever written. One about a talk
// between two people is not theirs to know of; it waits on the start page.
func (d *Do) LostMails() ([]LostMail, error) {
	if !d.By.HR {
		return nil, nil
	}
	return list(d, scanLost, `SELECT `+lostCols+` FROM kit_job WHERE kind = 'mail' AND state = 'failed' AND key NOT LIKE 'between-%' ORDER BY id`)
}

// month is the payroll month a mail held, empty for any other.
func (m LostMail) month() string {
	at, ok := strings.CutPrefix(m.Key, "month-")
	if !ok {
		return ""
	}
	return at
}

func (m LostMail) forPayroll() bool { return m.month() != "" || strings.HasPrefix(m.Key, "payroll-") }

// LostMail is one that did not get out, with where it goes now: the payroll
// office may have moved since.
func (d *Do) LostMail(id int64) (LostMail, error) {
	m, err := d.lostMail(id)
	if err != nil {
		return m, err
	}
	if m.forPayroll() {
		s, err := d.Settings()
		if err != nil {
			return m, err
		}
		if s.Adviser != "" {
			m.To = s.Adviser
		}
	}
	return m, nil
}

// MailAgain lines a mail up once more, as it was.
func (d *Do) MailAgain(id int64) (LostMail, error) {
	m, err := d.LostMail(id)
	if err != nil {
		return m, err
	}
	return m, d.exec(`UPDATE OR REPLACE kit_job SET state = 'waiting', tries = 0, run_at = ?, at = ?, payload = json_set(payload, '$.To', ?) WHERE id = ?`, store.Now(), store.Now(), m.To, m.ID)
}

// DropMail lets a mail go that nobody needs any more.
func (d *Do) DropMail(id int64) (LostMail, error) {
	m, err := d.lostMail(id)
	if err != nil {
		return m, err
	}
	return m, d.exec(`DELETE FROM kit_job WHERE id = ?`, m.ID)
}

func (d *Do) lostMail(id int64) (LostMail, error) {
	if !d.By.HR {
		return LostMail{}, errNotYours
	}
	m, ok, err := one(d, scanLost, `SELECT `+lostCols+` FROM kit_job WHERE id = ? AND kind = 'mail' AND state = 'failed' AND key NOT LIKE 'between-%'`, id)
	if err == nil && !ok {
		err = notFound("Diese Mail", "This mail")
	}
	return m, err
}

func (d *Do) waitMails() ([]Wait, error) {
	l, err := d.LostMails()
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, m := range l {
		in := map[string]any{"id": m.ID}
		w := Wait{ID: fmt.Sprintf("mail-%d", m.ID), Kind: "mail", Raw: m.Why,
			Title: Text{"Eine Mail an " + m.To + " ging nicht raus: " + m.Subject, "A mail to " + m.To + " did not go out: " + m.Subject},
			Why:   Text{"Der Mailserver hat sie mehrmals nicht angenommen. Wer sie bekommen sollte, weiß also noch nichts davon.", "The mail server did not take it, several times. So whoever it was for does not know yet."},
			Do:    &Act{Op: "sendMailAgain", Label: Text{"Noch einmal schicken", "Send it again"}, In: in},
			Other: []Act{{Op: "dropMail", Label: Text{"Nicht mehr nötig", "No longer needed"}, In: in}}}
		if at := m.month(); at != "" {
			first, _ := civil.Parse(at + "-01")
			name := monthName(first)
			w.Title = Text{"Der Lohnmonat " + name.DE + " ist nicht angekommen", "The payroll month " + name.EN + " did not arrive"}
			w.Why = Text{"Der Mailserver hat die Mail an " + m.To + " mehrmals nicht angenommen. Ohne sie kommt das Gehalt zu spät. Klappt es wieder nicht, lade die Dateien herunter und schick sie selbst.",
				"The mail server did not take the mail to " + m.To + ", several times. Without it the pay comes late. If it fails again, download the files and send them yourself."}
			w.Page = "/payroll/" + at
		}
		out = append(out, w)
	}
	return out, nil
}
