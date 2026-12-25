package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// What a file is made of, and how long each part of it stays once somebody has left. The nightly
// clock goes by this, and so does the answer to somebody who asks to be deleted (article 17 GDPR):
// what no law and no claim needs goes at once, the rest says why it stays and until when.

// lot is a part of a file.
type lot struct {
	Text
	tables []string
	// to is the day it goes, by their last one. Nil: nothing needs it once they are gone, so it goes
	// when they ask, and with the file if they do not.
	to  func(left civil.Date) civil.Date
	why Text
	// apart: each row has a day of its own to go, whether its person is still here or not.
	apart bool
}

var claims = Text{"Bis dahin kann noch jemand Ansprüche aus der Arbeit stellen (§§ 195, 199 BGB, Art. 17 Abs. 3 e DSGVO).", "Until then claims from the job can still be made (sections 195 and 199 BGB, article 17 (3) e GDPR)."}

var payLot = lot{Text{"Vertragsdaten, Gehalt und freie Tage", "Terms, pay and time off"}, []string{"payfacts", "terms", "absences", "extras"}, law.PayTo,
	Text{"So lange kann das Finanzamt den Lohn prüfen (§ 41 EStG, § 147 AO).", "The tax office can look into the pay for as long (section 41 EStG, section 147 AO)."}, false}

// slipLot goes last: a payslip stays longest, and without a name nobody finds it. See stays.
var slipLot = lot{Text{"Name und Abrechnungen", "Name and payslips"}, []string{"payslips", "people"}, law.PayslipTo,
	Text{"Abrechnungen sind Belege der Buchhaltung und bleiben acht Jahre nach ihrem Jahr (§ 147 AO).", "Payslips are records of the books and stay for eight years after their year (section 147 AO)."}, false}

// lots are the parts of a file. A table about a person that is missing here fails a test.
var lots = []lot{
	{Text{"Gespräche, Fragen und Notizen", "Talks, questions and notes"}, []string{"x_talks", "x_ahead", "questions", "confirmations", "notes", "later"}, nil, Text{}, false},
	{Text{"Was zu Kindern gesagt wurde", "What was said about children"}, []string{"children"}, nil, Text{}, false},
	{Text{"Schichten, Vertretung und Tage zu Hause", "Shifts, stand-ins and days at home"}, []string{"shifts", "planned", "cannot", "standins", "homes", "x_teamdays", "x_pins", "x_far", "x_presses", "x_asks"}, nil, Text{}, false},
	{Text{"Schritte beim Ankommen und Gehen", "Steps of coming and going"}, []string{"steps", "coming"}, nil, Text{}, false},
	{Text{"Wer in die Akte gesehen hat", "Who looked into the file"}, []string{"x_looks"}, nil, Text{}, false},
	{Text{"Verträge, Zeugnisse, Nachweise und Unterweisungen", "Contracts, references, proofs and briefings"}, []string{"papers", "proofs", "confirms", "things", "told", "severe", "wishes", "courses"}, law.FileTo, claims, false},
	{Text{"Arbeitszeiten", "Working time"}, []string{"days", "bookings", "corrections"}, law.TimeTo,
		Text{"Zwei Jahre verlangt das Arbeitszeitgesetz (§ 16 ArbZG).", "The law on working time wants two years (section 16 ArbZG)."}, false},
	{Text{"Unfälle bei der Arbeit", "Accidents at work"}, []string{"accidents", "accident_away"}, law.AidTo,
		Text{"Eine Erste Hilfe bleibt fünf Jahre aufgeschrieben (§ 24 DGUV Vorschrift 1).", "A first aid stays written down for five years (section 24 DGUV Vorschrift 1)."}, true},
	payLot,
	slipLot,
}

// stays is a part of somebody's file as it stands once they have left, and the day it goes. No day: nothing asks for it.
func (d *Do) stays(l lot, p Person) (lot, civil.Date, error) {
	if l.to == nil {
		return l, civil.Date{}, nil
	}
	last := func(q string) (x civil.Date, err error) {
		x, _, err = one(d, func(r scanner) (x civil.Date, err error) { return x, r.Scan(&x) }, q, p.ID)
		return x, err
	}
	switch l.tables[0] {
	case "accidents":
		day, err := last(`SELECT coalesce(max(day), '') FROM accidents WHERE person = ?`)
		if err != nil || day.IsZero() {
			return l, civil.Date{}, err
		}
		return l, l.to(day), nil
	case slipLot.tables[0]:
		month, err := last(`SELECT coalesce(max(month), '') FROM payslips WHERE person = ?`)
		pay := law.PayTo(p.End)
		if err != nil || month.IsZero() || l.to(month).Before(pay) { // then the name stays for the pay alone
			l.Text, l.why = Text{"Name und Zeit im Betrieb", "Name and time with the company"}, payLot.why
			return l, pay, err
		}
		return l, l.to(month), nil
	}
	return l, l.to(p.End), nil
}

// whose says which rows of a table are about somebody; the person is ?1.
func whose(table string) string {
	switch table {
	case "people":
		return "id = ?1"
	case "notes":
		return "(person = ?1 OR about = ?1)"
	case "standins":
		return "(person = ?1 OR standin = ?1)"
	case "coming":
		return "(person = ?1 OR field = 'lead' AND value = ?1)"
	}
	return "person = ?1"
}

// holdsFiles are the tables whose rows have a file.
var holdsFiles = []string{"papers", "proofs", "courses", "payslips"}

// goneOf takes the rows of a table that are about somebody, and the files that hang on them.
func (d *Do) goneOf(g *Gone, table, person, and string, args ...any) (int, error) {
	args = append([]any{person}, args...)
	where := whose(table) + and
	if slices.Contains(holdsFiles, table) {
		files, err := list(d, text, `SELECT file FROM `+table+` WHERE file <> '' AND `+where, args...)
		if err != nil {
			return 0, err
		}
		g.Files = append(g.Files, files...)
	}
	if table == "papers" {
		about, err := list(d, text, `SELECT 'paper/' || id FROM papers WHERE `+where, args...)
		if err != nil {
			return 0, err
		}
		for _, ref := range about {
			g.Refs = append(g.Refs, ref)
			if err := d.goneCards(g, ref); err != nil {
				return 0, err
			}
		}
	}
	return d.gone(g, table, where, args...)
}

// strip takes out of what stays for the pay all that the pay does not need, from the log too.
func (d *Do) strip(g *Gone, p Person) error {
	if err := d.savePerson(p.forPay()); err != nil {
		return err
	}
	if err := d.exec(`UPDATE absences SET note = '', answer = '', why_wait = '', occasion = '' WHERE person = ?`, p.ID); err != nil {
		return err
	}
	quiet := Gone{Rows: g.Quiet}
	for _, t := range []string{"people", "absences"} {
		if _, err := d.gone(&quiet, t, whose(t), p.ID); err != nil {
			return err
		}
	}
	g.Quiet = quiet.Rows
	return nil
}
