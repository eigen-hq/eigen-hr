package hr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Period is how long something stays, and why.
type Period struct {
	What  Text
	Until Text
	Why   Text
}

// Periods are what the app forgets by itself, for people to read; the clock for it is Due, docs/law.md has the
// sources.
func Periods() []Period {
	return []Period{
		{Text{"Bewerbungen nach einer Absage", "Applications after a no"}, Text{"8 Monate, mit Einwilligung 24", "8 months, 24 with consent"}, Text{"So lange kann jemand gegen die Absage klagen (§ 15 AGG, § 61b ArbGG).", "Somebody can go to court over the no for as long (section 15 AGG, section 61b ArbGG)."}},
		{Text{"Arbeitszeiten", "Working time"}, Text{"2 Jahre nach dem Jahr", "2 years after the year"}, Text{"So lange verlangt es das Arbeitszeitgesetz (§ 16 ArbZG).", "The law on working time wants it for as long (section 16 ArbZG)."}},
		{Text{"Krankmeldungen, auch für ein Kind", "Sick notes, for a child too"}, Text{"3 Jahre nach dem Jahr", "3 years after the year"}, Text{"Danach kann niemand mehr etwas daraus verlangen (§§ 195, 199 BGB), und Angaben zur Gesundheit bleiben nicht länger als nötig.", "After that nobody can claim anything from them (sections 195 and 199 BGB), and health data stays no longer than needed."}},
		{Text{"Unfälle bei der Arbeit", "Accidents at work"}, Text{"5 Jahre", "5 years"}, Text{"So lange verlangt es die Unfallversicherung (§ 24 DGUV Vorschrift 1).", "The accident insurance wants it for as long (section 24 DGUV Vorschrift 1)."}},
		{Text{"Die Akte, wenn jemand gegangen ist", "The file, once somebody has left"}, Text{"3 Jahre nach dem Jahr", "3 years after the year"}, Text{"Bis dahin sind Ansprüche aus der Arbeit möglich (§§ 195, 199 BGB).", "Until then claims from the job are possible (sections 195 and 199 BGB)."}},
		{Text{"Was zum Lohn gehört", "What belongs to the pay"}, Text{"6 Jahre nach dem Jahr", "6 years after the year"}, Text{"So lange kann das Finanzamt prüfen (§ 41 EStG, § 147 AO).", "The tax office can look into it for as long (section 41 EStG, section 147 AO)."}},
		{Text{"Abrechnungen", "Payslips"}, Text{"8 Jahre nach dem Jahr", "8 years after the year"}, Text{"Sie sind Belege der Buchhaltung (§ 147 AO).", "They are records of the books (section 147 AO)."}},
		{Text{"Was vor einem Gespräch notiert wurde", "What was noted before a talk"}, Text{"1 Jahr", "1 year"}, Text{"Danach zählt, was ihr vereinbart habt.", "After that what you agreed on counts."}},
		{Text{"Aufenthaltstitel, Masernschutz, Arzt bei Jugendlichen", "Permission to stay, measles, the doctor's paper of somebody young"}, Text{"4 Wochen nach dem letzten Tag", "4 weeks after the last day"}, Text{"So lange muss die Ausländerbehörde vom Ende erfahren (§ 4a AufenthG).", "The immigration office has to hear of the end within that time (section 4a AufenthG)."}},
		{Text{"Wer in eine Akte gesehen hat", "Who looked into a file"}, Text{"1 Jahr", "1 year"}, Text{"Damit jeder nachfragen kann, dem etwas auffällt.", "So everyone who notices something can ask."}},
	}
}

// Deleted is what of it went last and what goes next, for who looks after
// people: everyone else is told only how long things stay.
func (d *Do) Deleted() (Period, bool, error) {
	if !d.By.HR {
		return Period{}, false, nil
	}
	out := Period{Text{"Zuletzt gelöscht", "Deleted last"}, Text{"nichts", "nothing"}, Text{"In den letzten 14 Monaten war nichts so alt. Ich sehe jede Nacht nach.", "In the last 14 months nothing was that old. I look every night."}}
	l, err := list(d, scanNote, `SELECT key, person, about, kind, at, words FROM notes WHERE kind = 'gone' AND date(at) = (SELECT max(date(at)) FROM notes WHERE kind = 'gone') ORDER BY key`)
	if err != nil {
		return out, false, err
	}
	if len(l) > 0 {
		at, err := civil.Parse(l[0].At[:10])
		if err != nil {
			return out, false, err
		}
		out.Until, out.Why = Text{"am " + german(at), "on " + dayEN(at)}, Text{"Ich sehe jede Nacht nach.", "I look every night."}
		for _, n := range slices.Backward(l) {
			out.Why = Text{n.Words.DE + ". " + out.Why.DE, n.Words.EN + ". " + out.Why.EN}
		}
	}
	// The oldest of each kind says when the next of it goes, the day after its last.
	var soonest civil.Date
	var de, en []string
	for _, k := range []struct {
		name  Text
		query string
		to    func(civil.Date) civil.Date
	}{
		{Text{"Bewerbungen", "applications"}, `SELECT coalesce(min(gone_on), '') FROM applicants WHERE gone_on <> ''`, func(d civil.Date) civil.Date { return d }},
		{Text{"Arbeitszeiten", "working times"}, `SELECT coalesce(min(day), '') FROM days`, law.TimeTo},
		{Text{"Krankmeldungen", "sick notes"}, `SELECT coalesce(min(last), '') FROM absences WHERE kind IN ('sick', 'child') AND last <> ''`, law.FileTo},
		{Text{"Akten von Leuten, die gegangen sind", "files of people who have left"}, `SELECT coalesce(min(end), '') FROM people WHERE end <> '' AND lead <> ''`, law.FileTo},
	} {
		old, _, err := one(d, func(r scanner) (x civil.Date, err error) { return x, r.Scan(&x) }, k.query)
		if err != nil {
			return out, false, err
		}
		if old.IsZero() {
			continue
		}
		at := civil.Max(k.to(old), d.today()).Add(1)
		if soonest.IsZero() || at.Before(soonest) {
			soonest, de, en = at, nil, nil
		}
		if at == soonest {
			de, en = append(de, k.name.DE), append(en, k.name.EN)
		}
	}
	if len(de) > 0 {
		out.Why = also(out.Why, Text{fmt.Sprintf("Als Nächstes sind am %s dran: %s.", german(soonest), strings.Join(de, ", ")), fmt.Sprintf("Next, on %s: %s.", dayEN(soonest), strings.Join(en, ", "))})
	}
	return out, true, nil
}
