package hr

// Period is how long something stays, and why.
type Period struct {
	What  Text `json:"what"`
	Until Text `json:"until"`
	Why   Text `json:"why"`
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
		{Text{"Gespräche mit dem Assistenten", "Talks with the assistant"}, Text{"6 Monate nach dem letzten Wort", "6 months after the last word"}, Text{"Sie gehören nur dir und sind dann erledigt.", "They are yours alone and have served by then."}},
		{Text{"Was der Verlauf über eine Änderung sagt", "What the history says about a change"}, Text{"3 Jahre", "3 years"}, Text{"Danach steht dort nur noch, dass jemand etwas geändert hat, nicht mehr was.", "After that it only says that somebody changed something, no longer what."}},
	}
}
