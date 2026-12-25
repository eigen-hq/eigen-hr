package hr

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// Everything there is about someone, to take along: the copy Art. 15 (3) GDPR gives everyone, in a
// form programs read too (Art. 20). What is about others stays out (Art. 15 (4)): names of who
// decided something are in it, who else was away that week is not. The whole company can be taken
// out the same way, so nobody has to stay because of their data.

// column is one thing a row says: its name in the table, its name for people, how it is written.
type column struct {
	key string
	Text
	as func(k *Taker, v any) string
}

// part is a table as people read it.
type part struct {
	table string
	Text
	of    string // whose rows: a condition with one ?; empty: person = ?
	only  string // what never goes along
	own   string // what the person sees by themselves; who looks after people hands out the rest too
	order string
	cols  []column
}

// parts is what people read, in this order. A table with a person that is missing here goes along
// all the same, under the names it has in the database.
var parts = []part{
	{table: "people", Text: Text{"Angaben", "Details"}, of: "id = ?", cols: []column{
		{"name", Text{"Name", "Name"}, asIs}, {"number", Text{"Personalnummer", "Staff number"}, asIs}, {"title", Text{"Aufgabe", "Job"}, asIs}, {"team", Text{"Team", "Team"}, asIs}, {"lead", Text{"Leitung", "Lead"}, asIs},
		{"start", Text{"Erster Tag", "First day"}, asDay}, {"end", Text{"Letzter Tag", "Last day"}, asDay}, {"born", Text{"Geboren", "Born"}, asDay}, {"street", Text{"Straße", "Street"}, asIs}, {"town", Text{"Ort", "Town"}, asIs},
		{"phone", Text{"Telefon", "Phone"}, asIs}, {"mail", Text{"Mail bei der Arbeit", "Mail at work"}, asIs}, {"own_mail", Text{"Private Mail", "Private mail"}, asIs}}},
	{table: "payfacts", Text: Text{"Für den Lohn", "For the payroll"}, cols: []column{
		{"iban", Text{"Bankverbindung", "Bank account"}, asIs}, {"tax_id", Text{"Steuernummer", "Tax number"}, asIs}, {"social_no", Text{"Sozialversicherungsnummer", "Social security number"}, asIs},
		{"insurer", Text{"Krankenkasse", "Health insurance"}, asIs}, {"private_insured", Text{"Privat versichert", "Privately insured"}, asYes}}},
	{table: "terms", Text: Text{"Was vereinbart ist", "What is agreed"}, only: untold, order: "since", cols: []column{
		{"since", Text{"Ab", "From"}, asDay}, {"kind", Text{"Vertrag", "Contract"}, worded(jobKinds)}, {"until", Text{"Bis", "Until"}, asDay}, {"trial_to", Text{"Probezeit bis", "Trial until"}, asDay}, {"week", Text{"Stunden in der Woche", "Hours a week"}, asWeek},
		{"leave", Text{"Urlaubstage im Jahr", "Days of leave a year"}, asNum}, {"pay", Text{"Euro brutto", "Euros before tax"}, asCents}, {"pay_per", Text{"je", "per"}, worded(map[string]Text{"month": {"Monat", "month"}, "hour": {"Stunde", "hour"}})}, {"why", Text{"Anlass", "Reason"}, asIs}, {"reason", Text{"Grund der Befristung", "Why it is fixed"}, asIs}}},
	{table: "absences", Text: Text{"Freie Tage und Krankheit", "Time off and sickness"}, order: "first DESC", cols: []column{
		{"kind", Text{"Was", "What"}, worded(kindText)}, {"first", Text{"Von", "From"}, asDay}, {"last", Text{"Bis", "To"}, asDay}, {"half", Text{"Halber Tag", "Half a day"}, asYes},
		{"state", Text{"Stand", "State"}, worded(stateText)},
		{"note", Text{"Dazu gesagt", "Said with it"}, asIs}, {"decided_by", Text{"Entschieden von", "Decided by"}, asRule}, {"answer", Text{"Antwort", "Answer"}, asIs}, {"doctor_to", Text{"Krankgeschrieben bis", "Doctor's note until"}, asDay}, {"occasion", Text{"Anlass", "Occasion"}, asIs},
		{"same_as", Text{"Dieselbe Krankheit wie davor", "Same illness as before"}, asSaid}}},
	{table: "accidents", Text: Text{"Unfälle bei der Arbeit", "Accidents at work"}, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"minute", Text{"Uhrzeit", "Time"}, asWhen}, {"way", Text{"Auf dem Arbeitsweg", "On the way to or from work"}, asYes}, {"place", Text{"Ort", "Place"}, asIs}, {"what", Text{"Was passiert ist", "What happened"}, asIs}, {"injury", Text{"Verletzung", "Injury"}, asIs},
		{"aid", Text{"Wer geholfen hat", "Who helped"}, asIs}, {"witness", Text{"Gesehen von", "Seen by"}, asIs}, {"doctor", Text{"Zuerst behandelt von", "First treated by"}, asIs}, {"reported", Text{"Gemeldet am", "Reported on"}, asDay}, {"report", Text{"Das stand in der Meldung", "What the report said"}, asReport}, {"by", Text{"Aufgeschrieben von", "Written down by"}, asIs}}},
	{table: "accident_away", Text: Text{"Krank nach einem Unfall", "Sick after an accident"}, order: "first DESC", cols: []column{
		{"first", Text{"Von", "From"}, asDay}, {"last", Text{"Bis", "To"}, asDay}, {"answer", Text{"Kam von dem Unfall", "Came from the accident"}, worded(map[string]Text{"yes": {"ja", "yes"}, "no": {"nein", "no"}})}}},
	{table: "severe", Text: Text{"Schwerbehinderung", "Severe disability"}, cols: []column{
		{"since", Text{"Seit", "Since"}, asDay}, {"until", Text{"Bis", "Until"}, asDay}}},
	{table: "children", Text: Text{"Kinder", "Children"}, order: "told DESC", cols: []column{
		{"due", Text{"Erwartet am", "Expected on"}, asDay}, {"born", Text{"Geboren", "Born"}, asDay}, {"longer", Text{"Zwölf Wochen Schutz", "Twelve weeks of protection"}, asYes}, {"works_to", Text{"Arbeitet noch bis", "Works on until"}, asDay},
		{"lead_knows", Text{"Leitung weiß es", "The lead knows"}, asYes}, {"lost", Text{"Beendet am", "Ended on"}, asDay}, {"safe_to", Text{"Geschützt bis", "Protected until"}, asDay}, {"told", Text{"Gesagt", "Told"}, asDate}}},
	{table: "wishes", Text: Text{"Wünsche zu Stunden und Auszeiten", "Wishes for hours and leaves"}, order: "asked DESC", cols: []column{
		{"kind", Text{"Was", "What"}, worded(map[string]Text{"hours": {"andere Stunden", "other hours"}, "parental": {"Elternzeit", "parental leave"}, "return": {"andere Rückkehr", "another return"}, "care": {"Pflege", "care"}})},
		{"since", Text{"Ab", "From"}, asDay}, {"until", Text{"Bis", "Until"}, asDay}, {"week", Text{"Stunden in der Woche", "Hours a week"}, asWeek}, {"note", Text{"Dazu gesagt", "Said with it"}, asIs}, {"asked", Text{"Gefragt", "Asked"}, asDate},
		{"state", Text{"Stand", "State"}, worded(stateText)}, {"decided_by", Text{"Entschieden von", "Decided by"}, asRule}, {"answer", Text{"Antwort", "Answer"}, asIs}}},
	{table: "courses", Text: Text{"Bildungszeit", "Education leave"}, order: "asked DESC", cols: []column{
		{"title", Text{"Kurs", "Course"}, asIs}, {"asked", Text{"Gefragt", "Asked"}, asDay}, {"answer_by", Text{"Antwort fällig", "Answer due"}, asDay}}},
	{table: "days", Text: Text{"Arbeitszeit", "Working time"}, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"work", Text{"Gearbeitet", "Worked"}, asWork}, {"brk", Text{"Pause", "Break"}, asMin}, {"note", Text{"Notiz", "Note"}, asIs}, {"confirmed", Text{"Bestätigt", "Confirmed"}, asTime}}},
	{table: "corrections", Text: Text{"Stunden berichtigt", "Hours put right"}, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"minutes", Text{"Dazu oder weg", "Added or taken off"}, asMin}, {"why", Text{"Warum", "Why"}, asIs}, {"by", Text{"Von", "By"}, asIs}, {"at", Text{"Wann", "When"}, asDate}}},
	{table: "cannot", Text: Text{"Wann es nie geht", "Times that never work"}, cols: []column{{"times", Text{"Zeiten", "Times"}, asTimes}, {"paired", Text{"Nie allein in einer Schicht", "Never alone in a shift"}, asYes}}},
	{table: "homes", Text: Text{"Arbeit zu Hause", "Work from home"}, order: "day", cols: []column{
		{"day", Text{"Wann", "When"}, asHome}, {"here", Text{"Doch bei der Arbeit", "At work after all"}, asYes}}},
	{table: "x_teamdays", Text: Text{"Freie Tage des Teams im eigenen Kalender", "Days off of the team in one's own calendar"}, cols: []column{
		{"person", Text{"Gewählt", "Chosen"}, func(k *Taker, _ any) string { return asYes(k, int64(1)) }}}},
	{table: "shifts", Text: Text{"Schichten", "Shifts"}, only: out, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"begins", Text{"Von", "From"}, asClock}, {"ends", Text{"Bis", "To"}, asClock}, {"brk", Text{"Pause", "Break"}, asMin}, {"team", Text{"Team", "Team"}, asIs}, {"skill", Text{"Aufgabe", "Job"}, asIs}}},
	{table: "planned", Text: Text{"Stunden laut Plan", "Hours by the plan"}, order: "monday DESC", cols: []column{
		{"monday", Text{"Woche ab", "Week from"}, asDay}, {"due", Text{"Soll", "Due"}, asMin}}},
	{table: "coming", Text: Text{"Was sich bald ändert", "What changes soon"}, own: "NOT " + oursOnly, order: "day", cols: []column{{"day", Text{"Ab", "From"}, asDay}, {"field", Text{"Was", "What"}, worded(detailNames)}, {"value", Text{"Neu", "New"}, asIs}}},
	{table: "standins", Text: Text{"Vertretung", "Stand-in"}, cols: []column{{"standin", Text{"Vertreten von", "Stood in for by"}, asIs}}},
	{table: "bookings", Text: Text{"Zeit auf Projekten", "Time on projects"}, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"project", Text{"Projekt", "Project"}, asIs}, {"activity", Text{"Tätigkeit", "Activity"}, asIs}, {"minutes", Text{"Dauer", "Length"}, asMin}, {"note", Text{"Notiz", "Note"}, asIs}}},
	{table: "extras", Text: Text{"Einmal gezahlt", "Paid once"}, order: "month DESC", cols: []column{
		{"month", Text{"Monat", "Month"}, asMonth}, {"title", Text{"Wofür", "What for"}, asIs}, {"cents", Text{"Euro", "Euros"}, asCents}, {"minutes", Text{"Überstunden", "Overtime"}, asMin}}},
	{table: "payslips", Text: Text{"Abrechnungen", "Payslips"}, only: "given <> ''", order: "month DESC", cols: []column{
		{"month", Text{"Monat", "Month"}, asMonth}, {"given", Text{"Ausgeteilt", "Handed out"}, asDate}}},
	{table: "papers", Text: Text{"Dokumente", "Papers"}, only: "state <> 'draft'", own: "seen = 1", order: "made DESC", cols: []column{
		{"title", Text{"Titel", "Title"}, asIs}, {"made", Text{"Vom", "Of"}, asDate}, {"sent", Text{"Geschickt", "Sent"}, asDate}, {"agreed", Text{"Bestätigt", "Agreed"}, asDate}, {"state", Text{"Stand", "State"}, worded(map[string]Text{"sent": {"geschickt", "sent"}, "agreed": {"gilt", "holds"}, "withdrawn": {"zurückgezogen", "taken back"}})}}},
	{table: "told", Text: Text{"Auskunft zum Resturlaub", "Word on leave left"}, order: "at DESC", cols: []column{
		{"at", Text{"Wann", "When"}, asDate}, {"year", Text{"Jahr", "Year"}, asIs}, {"days", Text{"Tage", "Days"}, asNum}}},
	{table: "confirmations", Text: Text{"Bescheinigungen", "Confirmations"}, order: "asked DESC", cols: []column{
		{"use", Text{"Für", "For"}, func(k *Taker, v any) string { return uses[asIs(k, v)].In(k.lang) }}, {"asked", Text{"Gefragt", "Asked for"}, asDate}, {"closed", Text{"Erledigt", "Done"}, asDate}, {"answer", Text{"Antwort", "Answer"}, asIs}}},
	{table: "questions", Text: Text{"Fragen an das Personal", "Questions to HR"}, order: "asked DESC", cols: []column{
		{"asked", Text{"Gefragt", "Asked"}, asDate}, {"words", Text{"Frage", "Question"}, asIs}, {"answer", Text{"Antwort", "Answer"}, asIs}, {"answered_by", Text{"Von", "By"}, asIs}}},
	{table: "proofs", Text: Text{"Nachweise", "Proofs"}, order: "at DESC", cols: []column{
		{"title", Text{"Nachweis", "Proof"}, asIs}, {"issued", Text{"Vom", "Of"}, asDay}, {"until", Text{"Gilt bis", "Holds until"}, asDay}, {"state", Text{"Stand", "State"}, func(k *Taker, v any) string { return proofState[asIs(k, v)].In(k.lang) }}, {"by", Text{"Eingetragen von", "Entered by"}, asRule}}},
	{table: "confirms", Text: Text{"Gelesen und unterwiesen", "Read and briefed"}, order: "coalesce(nullif(at, ''), held) DESC", cols: []column{
		{"briefing", Text{"Text", "Text"}, asIs}, {"no", Text{"Fassung", "Version"}, asNum}, {"held", Text{"Besprochen", "Talked through"}, asDay}, {"held_by", Text{"Mit", "With"}, asIs}, {"at", Text{"Bestätigt", "Confirmed"}, asDate}, {"asks", Text{"Offene Frage", "Open question"}, asIs}}},
	{table: "things", Text: Text{"Ausgegeben", "Handed out"}, order: "given DESC", cols: []column{
		{"name", Text{"Was", "What"}, asIs}, {"given", Text{"Am", "On"}, asDay}, {"given_by", Text{"Von", "By"}, asIs}, {"said", Text{"Erhalt bestätigt", "Confirmed"}, asDate}, {"wrong", Text{"Stimmt nicht", "Not right"}, asIs}, {"back", Text{"Zurück am", "Back on"}, asDay}}},
	{table: "steps", Text: Text{"Ankommen und Abschied", "Coming and going"}, order: "plan, pos", cols: []column{
		{"title", Text{"Schritt", "Step"}, asIs}, {"due", Text{"Bis", "By"}, asDay}, {"done", Text{"Erledigt", "Done"}, asDate}, {"done_by", Text{"Von", "By"}, asRule}, {"said", Text{"Dazu gesagt", "Said with it"}, asIs}}},
	{table: "x_looks", Text: Text{"Wann das Personal in die Akte gesehen hat", "When HR looked into the file"}, order: "day DESC", cols: []column{
		{"day", Text{"Tag", "Day"}, asDay}, {"what", Text{"Was", "What"}, worded(lookWords)}}},
	{table: "applicants", Text: Text{"Bewerbung", "Application"}, order: "came DESC", cols: []column{
		{"came", Text{"Eingegangen", "Came"}, asDate}, {"words", Text{"Geschrieben", "Written"}, asIs}}},
	// The letters to and from someone who applied; what colleagues noted among themselves only on request.
	{table: "remarks", Text: Text{"Briefe zur Bewerbung", "Letters on the application"}, of: "applicant IN (SELECT id FROM applicants WHERE person = ? AND person <> '')", own: "mail = 1", order: "at", cols: []column{
		{"at", Text{"Wann", "When"}, asTime}, {"by", Text{"Von", "By"}, asRule}, {"words", Text{"Geschrieben", "Written"}, asIs}}},
}

// applied is what there is about somebody who applied and does not work here.
var applied = []part{
	{table: "applicants", Text: Text{"Bewerbung", "Application"}, of: "id = ?", cols: []column{
		{"name", Text{"Name", "Name"}, asIs}, {"mail", Text{"Mail", "Mail"}, asIs}, {"phone", Text{"Telefon", "Phone"}, asIs}, {"came", Text{"Eingegangen", "Came"}, asDate}, {"words", Text{"Geschrieben", "Written"}, asIs},
		{"keep", Text{"Darf länger bleiben", "May stay longer"}, asYes}, {"gone_on", Text{"Wird gelöscht am", "Deleted on"}, asDay}}},
	{table: "remarks", Text: Text{"Briefe und Notizen", "Letters and notes"}, of: "applicant = ?", order: "at", cols: []column{
		{"at", Text{"Wann", "When"}, asTime}, {"by", Text{"Von", "By"}, asRule}, {"words", Text{"Geschrieben", "Written"}, asIs}}},
	{table: "meets", Text: Text{"Gespräch", "Interview"}, of: "applicant = ?", cols: []column{
		{"at", Text{"Wann", "When"}, asTime}, {"who", Text{"Mit", "With"}, asIs}, {"place", Text{"Wo", "Where"}, asIs}}},
}

var proofState = map[string]Text{"kept": {"liegt vor", "there"}, "none": {"nicht nötig", "not needed"}, "lost": {"nicht vorhanden", "none to show"}}

var stateText = map[string]Text{"asked": {"angefragt", "asked for"}, "yes": {"zugesagt", "agreed"}, "no": {"abgesagt", "turned down"}, "off": {"zurückgenommen", "taken back"}}

// out is a shift of a week the team was told of.
const out = `EXISTS (SELECT 1 FROM plans WHERE plans.team = shifts.team AND shifts.day >= plans.since AND shifts.day < date(plans.monday, '+7 days'))`

// others are columns that say something about somebody else, or nothing to anybody.
var others = map[string]bool{"rid": true, "sub": true, "accidents.open_to": true, "absences.why_wait": true, "courses.absence": true, "courses.silence": true, "payslips.guess": true, "payslips.sums": true, "payslips.file": true, "papers.file": true,
	"shifts.was": true, "shifts.why": true, "shifts.wish": true, "shifts.asked": true, "shifts.hand": true, "shifts.gone": true, "shifts.swap": true}

// Taker writes data down for someone to take along.
type Taker struct {
	Person Person // zero: the whole company
	// Applied: they applied, and Person holds only their name and the application's id.
	Applied bool
	// Whole: everything there is, made by who looks after people; otherwise what the person sees.
	Whole   bool
	Company string
	// Who sees it, by name (Art. 15 (1) c GDPR).
	HR, Lead, Payroll string
	Keeps             Keeps

	lang  string
	in    *time.Location
	names map[string]string // people, projects and texts to read by id
	parts []part
}

// Keeps says until when things stay (Art. 15 (1) d GDPR), if someone left today or on their last day.
type Keeps struct{ File, Pay, Time, Payslips civil.Date }

// Says is what the law wants said along with somebody's data (Art. 15 (1) GDPR).
type Says struct{ For, From, Seen, Long Text }

// Says speaks to who works here, or did.
func (k *Taker) Says() (s Says) {
	s.For = Text{"Deine Akte braucht die Firma für deinen Vertrag, deinen Lohn, deinen Urlaub und deine Arbeitszeit. Vieles davon verlangt das Gesetz.", "The company needs your file for your contract, your pay, your leave and your working time. The law asks for much of it."}
	s.From = Text{"Deine Akte kommt von dir selbst, von denen, mit denen du es vereinbart hast, und vom Lohnbüro.", "Your file comes from you, from the people you agreed it with, and from the payroll office."}
	say := func(de, en string) {
		s.Seen.DE, s.Seen.EN = strings.TrimSpace(s.Seen.DE+" "+de), strings.TrimSpace(s.Seen.EN+" "+en)
	}
	if k.HR != "" {
		say(k.HR+" und du selbst sehen deine ganze Akte.", k.HR+" and you see your whole file.")
	}
	if k.Lead != "" {
		say(k.Lead+" sieht als deine Leitung deine Arbeitszeit und deine freien Tage, aber kein Gehalt.", k.Lead+" leads you and sees your working time and your time off, but no pay.")
	}
	say("Alle anderen sehen nur, dass du nicht da bist, und nicht warum.", "Everyone else only sees that you are away, and not why.")
	if k.Payroll != "" {
		say("Das Lohnbüro bekommt jeden Monat, was es für deine Abrechnung braucht, und meldet es an Finanzamt und Krankenkasse: "+k.Payroll+".", "The payroll office gets what it needs for your payslip each month and reports it to the tax office and the health insurance: "+k.Payroll+".")
	}
	say("Wenn du den Assistenten etwas fragst, liest das KI-Modell mit, das deine Firma dafür gewählt hat.", "When you ask the assistant something, the AI model your company has chosen for it reads along.")
	day := func(d civil.Date) string { return d.Time().Format("2.1.2006") }
	if k.Person.End.IsZero() {
		s.Long = Text{"Arbeitszeit von heute bleibt bis zum " + day(k.Keeps.Time) + ", eine Abrechnung von heute bis zum " + day(k.Keeps.Payslips) + ". Krankmeldungen gehen nach drei Jahren, alles andere bleibt, solange du hier arbeitest. Würdest du heute gehen, wäre deine Akte am " + day(k.Keeps.File) + " gelöscht, und was zum Lohn gehört, am " + day(k.Keeps.Pay) + ", bis auf die Abrechnungen.",
			"Today's working time stays until " + day(k.Keeps.Time) + ", today's payslip until " + day(k.Keeps.Payslips) + ". Sick notes go after three years, everything else stays as long as you work here. If you left today, your file would be gone on " + day(k.Keeps.File) + ", and what belongs to the pay on " + day(k.Keeps.Pay) + ", except for payslips."}
	} else {
		s.Long = Text{"Am " + day(k.Keeps.File) + " wird deine Akte gelöscht, Arbeitszeiten schon früher. Was zum Lohn gehört, geht am " + day(k.Keeps.Pay) + ".",
			"Your file is deleted on " + day(k.Keeps.File) + ", working time earlier. What belongs to the pay goes on " + day(k.Keeps.Pay) + "."}
		if k.Keeps.Payslips != k.Keeps.Pay {
			s.Long = also(s.Long, Text{"Deine Abrechnungen bleiben bis zum " + day(k.Keeps.Payslips) + ", so lange verlangt es die Buchhaltung.", "Your payslips stay until " + day(k.Keeps.Payslips) + ", the books ask for them that long."})
		}
	}
	return s
}

// Table is a part of someone's data: for people, and row by row for programs.
type Table struct {
	Key, Title string
	Cols       []string
	Rows       []Line
	Raw        []map[string]any
	Files      bool // files can belong to its rows
}

// Line is a row as people read it, with the files that belong to it.
type Line struct {
	Cells []string
	Docs  []*Doc
}

// Doc is a file that goes along: one that was brought in, or a paper written here.
type Doc struct{ Folder, Name, File, Paper, Path string }

// Take prepares what someone takes along: their own, or for who looks after people anyone's.
func (d *Do) Take(person, lang string) (*Taker, error) {
	p, err := d.may(person)
	if err == nil && !d.By.HR && p.ID != d.By.ID {
		err = errNotYours
	}
	if err != nil {
		return nil, err
	}
	k, err := d.taker(lang)
	if err != nil {
		return nil, err
	}
	k.Person, k.Whole = p, d.By.HR && p.ID != d.By.ID
	k.parts = append(k.parts, talkParts(k.Whole)...)
	k.Lead = k.names[p.Lead]
	look, err := d.HRPeople()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(look))
	for i, x := range look {
		names[i] = x.Name
	}
	k.HR = join(names)
	leaves := p.End
	if leaves.IsZero() {
		leaves = d.today()
	}
	k.Keeps = Keeps{File: law.FileTo(leaves), Pay: law.PayTo(leaves), Time: law.TimeTo(d.today()), Payslips: law.PayslipTo(d.today())}
	if !p.End.IsZero() {
		_, k.Keeps.Payslips, err = d.stays(slipLot, p)
	}
	return k, err
}

// TakeApplicant prepares everything about somebody who applied, for who fills the job to hand over.
func (d *Do) TakeApplicant(id, lang string) (*Taker, error) {
	a, err := d.Applicant(id)
	if err != nil {
		return nil, err
	}
	k, err := d.taker(lang)
	if err != nil {
		return nil, err
	}
	k.Person, k.Whole, k.Applied, k.parts = Person{ID: a.ID, Name: a.Name}, true, true, applied
	k.HR = d.By.Name
	return k, nil
}

// TakeCompany prepares everything about everyone, and who that is.
func (d *Do) TakeCompany(lang string) (*Taker, []Person, error) {
	if !d.By.HR {
		return nil, nil, errNotYours
	}
	k, err := d.taker(lang)
	if err != nil {
		return nil, nil, err
	}
	k.Whole, k.parts = true, append(k.parts, talkParts(true)...)
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE aside = 0 ORDER BY name`)
	return k, all, err
}

func (d *Do) taker(lang string) (*Taker, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	k := &Taker{Company: s.Company, Payroll: s.Adviser, lang: lang, in: d.In, names: map[string]string{}, parts: slices.Clone(parts)}
	if k.in == nil {
		k.in = time.UTC
	}
	type named struct{ id, name string }
	names, err := list(d, func(r scanner) (n named, err error) { return n, r.Scan(&n.id, &n.name) }, `SELECT id, name FROM people UNION ALL SELECT id, name FROM projects UNION ALL SELECT id, title FROM briefings`)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		k.names[n.id] = n.name
	}
	// What other features know about people comes along without being asked. Notes are what the app
	// said to someone about others, the facts behind them are in the other tables; what somebody put off
	// is about others too. x_ holds PINs and what is gone within days.
	tables, err := list(d, text, `SELECT m.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c ON c.name = 'person' WHERE m.type = 'table' AND m.name NOT IN ('notes', 'later') AND m.name NOT LIKE 'x\_%' ESCAPE '\' ORDER BY m.name`)
	for _, t := range tables {
		if !slices.ContainsFunc(k.parts, func(p part) bool { return p.table == t }) {
			k.parts = append(k.parts, part{table: t, Text: Text{t, t}})
		}
	}
	return k, err
}

// Parts are the tables there are, by their place in Read.
func (k *Taker) Parts() int { return len(k.parts) }

// Read takes one table of one person.
func (k *Taker) Read(d *Do, n int, person string) (Table, error) {
	p := k.parts[n]
	t := Table{Key: p.table, Title: p.In(k.lang)}
	where := p.of
	if where == "" {
		where = "person = ?"
	}
	if p.only != "" {
		where += " AND " + p.only
	}
	if p.own != "" && !k.Whole {
		where += " AND " + p.own
	}
	order := p.order
	if order == "" {
		order = "rowid"
	}
	rows, err := d.DB.QueryContext(d.Ctx, `SELECT * FROM `+p.table+` WHERE `+where+` ORDER BY `+order, person)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	keys, err := rows.Columns()
	if err != nil {
		return t, err
	}
	t.Files = p.table == "papers" || slices.Contains(keys, "file") || slices.Contains(keys, "files")
	known := len(p.cols) > 0
	for _, c := range p.cols {
		t.Cols = append(t.Cols, c.In(k.lang))
	}
	for _, key := range keys {
		if !known && !others[key] && key != "person" {
			t.Cols = append(t.Cols, key)
		}
	}
	for rows.Next() {
		vals, to := make([]any, len(keys)), make([]any, len(keys))
		for i := range vals {
			to[i] = &vals[i]
		}
		if err := rows.Scan(to...); err != nil {
			return t, err
		}
		raw := map[string]any{}
		for i, key := range keys {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			raw[key] = vals[i]
		}
		if known := asIs(k, raw["key"]); p.table == "steps" && known != "" {
			raw["title"] = StepText[asIs(k, raw["plan"])+"/"+known].Title.In(k.lang)
		}
		if p.table == "proofs" && raw["title"] == "" {
			raw["title"] = ProofName(asIs(k, raw["kind"])).In(k.lang)
		}
		e := Line{Docs: k.docs(p, raw)}
		for _, key := range keys {
			if others[key] || others[p.table+"."+key] {
				delete(raw, key)
				continue
			}
			raw[key] = k.plain(key, raw[key])
			if !known && key != "person" {
				e.Cells = append(e.Cells, asIs(k, raw[key]))
			}
		}
		for _, c := range p.cols {
			e.Cells = append(e.Cells, c.as(k, raw[c.key]))
		}
		t.Rows, t.Raw = append(t.Rows, e), append(t.Raw, raw)
	}
	return t, rows.Err()
}

// plain is a value as programs read it: names for people, lists as lists.
func (k *Taker) plain(key string, v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	if n := k.names[s]; n != "" && key != "id" {
		return n
	}
	if len(s) > 1 && (s[0] == '[' || s[0] == '{') && json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	return s
}

// docs are the files of a row: in a column file, in a list files, or the paper itself.
func (k *Taker) docs(p part, raw map[string]any) (out []*Doc) {
	s := func(key string) string { v, _ := raw[key].(string); return v }
	doc := Doc{Folder: p.In(k.lang), Name: s("title"), File: s("file")}
	switch p.table {
	case "payslips":
		doc.Name = Text{"Abrechnung ", "Payslip "}.In(k.lang) + s("month")[:min(7, len(s("month")))]
	case "papers":
		if doc.Name += " " + s("made")[:min(10, len(s("made")))]; doc.File == "" {
			doc.Paper = s("id")
		}
	}
	if doc.File != "" || doc.Paper != "" {
		out = append(out, &doc)
	}
	var files []Attached
	_ = json.Unmarshal([]byte(s("files")), &files)
	for _, f := range files {
		if f.ID != "" {
			out = append(out, &Doc{Folder: p.In(k.lang), Name: f.Name, File: f.ID})
		}
	}
	return out
}

func asIs(_ *Taker, v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.RawMessage:
		return string(v)
	}
	return fmt.Sprint(v)
}

func asDay(k *Taker, v any) string {
	d, err := civil.Parse(asIs(k, v))
	if err != nil || d.IsZero() {
		return asIs(k, v)
	}
	return Text{d.Time().Format("02.01.2006"), d.String()}.In(k.lang)
}

func asMonth(k *Taker, v any) string {
	d, err := civil.Parse(asIs(k, v))
	if err != nil {
		return asIs(k, v)
	}
	return Text{monthsDE[d.Time().Month()-1] + d.Time().Format(" 2006"), d.Time().Format("January 2006")}.In(k.lang)
}

func asTime(k *Taker, v any) string {
	t, err := time.Parse(time.RFC3339, asIs(k, v))
	if err != nil {
		return asDay(k, v)
	}
	return Text{t.In(k.in).Format("02.01.2006 15:04"), t.In(k.in).Format("2006-01-02 15:04")}.In(k.lang)
}

// asDate is the day of a moment, where the minute says nothing to anybody.
func asDate(k *Taker, v any) string {
	s := asTime(k, v)
	return s[:min(len(s), len(time.DateOnly))]
}

func asMin(_ *Taker, v any) string {
	n, _ := v.(int64)
	if n == 0 {
		return ""
	}
	return hhmmOf(int(n))
}

// hhmmOf is a length of time that may be more than a day, or less than nothing.
func hhmmOf(min int) string {
	if min < 0 {
		return "-" + hhmmOf(-min)
	}
	return fmt.Sprintf("%d:%02d", min/60, min%60)
}

// asClock is a time of day, said in minutes from midnight; past midnight it is more than a day.
func asClock(_ *Taker, v any) string {
	n, _ := v.(int64)
	return hhmm(int(n))
}

// asWhen is a time of day that nobody may have said.
func asWhen(k *Taker, v any) string {
	if n, _ := v.(int64); n < 0 {
		return ""
	}
	return asClock(k, v)
}

// asReport are the lines a report to the accident insurer had.
func asReport(k *Taker, v any) string {
	var l []AccidentLine
	_ = json.Unmarshal([]byte(asIs(k, v)), &l)
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = x.Label.In(k.lang) + ": " + x.Value.In(k.lang)
	}
	return strings.Join(out, "; ")
}

func asTimes(k *Taker, v any) string {
	var l []shiftplan.Block
	_ = json.Unmarshal([]byte(asIs(k, v)), &l)
	out := make([]string, len(l))
	for i, x := range l {
		on := weekdays[x.Weekday]
		if !x.Day.IsZero() {
			on = long(x.Day)
		}
		out[i] = on.In(k.lang) + " " + hhmm(x.From) + Text{" bis ", " to "}.In(k.lang) + hhmm(x.To)
	}
	return join(out)
}

func asCents(k *Taker, v any) string {
	n, _ := v.(int64)
	if n == 0 {
		return ""
	}
	m := Money(n)
	return Text{strings.TrimSuffix(m.DE, " Euro"), strings.TrimPrefix(m.EN, "€")}.In(k.lang)
}

func asNum(k *Taker, v any) string {
	switch v := v.(type) {
	case int64:
		return num(float64(v)).In(k.lang)
	case float64:
		return num(v).In(k.lang)
	}
	return asIs(k, v)
}

// asSaid tells that there is something, not what.
func asSaid(k *Taker, v any) string {
	if asIs(k, v) == "" {
		return ""
	}
	return asYes(k, int64(1))
}

func asYes(k *Taker, v any) string {
	if n, _ := v.(int64); n == 0 {
		return ""
	}
	return Text{"ja", "yes"}.In(k.lang)
}

func asWeek(k *Taker, v any) string {
	var w law.Pattern
	_ = json.Unmarshal([]byte(asIs(k, v)), &w)
	sum := 0
	for _, m := range w {
		sum += m
	}
	return hhmmOf(sum)
}

func asWork(k *Taker, v any) string {
	var l []law.Stretch
	_ = json.Unmarshal([]byte(asIs(k, v)), &l)
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = hhmm(s.From) + Text{" bis ", " to "}.In(k.lang) + hhmm(s.To)
	}
	return join(out)
}

// asRule is who did it, or that a rule did.
func asRule(k *Taker, v any) string {
	switch s := asIs(k, v); s {
	case "rule", "app", "agent":
		return Text{"die App", "the app"}.In(k.lang)
	case "applicant":
		return Text{"wer sich beworben hat", "the applicant"}.In(k.lang)
	default:
		return s
	}
}

func worded(words map[string]Text) func(k *Taker, v any) string {
	return func(k *Taker, v any) string {
		s := asIs(k, v)
		if t, ok := words[s]; ok {
			return t.In(k.lang)
		}
		return s
	}
}

// HandedMonths are the months that went to the payroll office, as they were then.
func (d *Do) HandedMonths() ([]Month, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	return list(d, func(r scanner) (m Month, err error) { return m, r.Scan(&m.First, js[[]payroll.Row]{&m.Rows}) }, `SELECT month, rows FROM months ORDER BY month`)
}
