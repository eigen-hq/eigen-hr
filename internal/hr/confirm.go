package hr

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// WantConfirmation is what someone needs a paper for.
type WantConfirmation struct {
	Person string `json:"person,omitempty" jsonschema:"whose it is; left out: the asker's own"`
	For    string `json:"for" jsonschema:"home: a landlord; bank: a bank or a loan; visa: a visa; nursery: a nursery or school; job: the next employer; other: anyone else; leave: the leave had this year, for who leaves; reference: an interim reference, which who looks after people begins with draftReference"`
	Lang   string `json:"lang,omitempty" jsonschema:"de or en; left out: de"`
	// Facts is what it says beside the name; none: what this use usually needs.
	Facts []string `json:"facts,omitempty" jsonschema:"what it says: job, since, open, end, notice, trial, hours, pay, leave, born, address; left out: what is usually needed"`
}

// Confirmation is a paper someone needs for others, written from their file.
type Confirmation struct {
	ID     string `json:"id,omitempty"` // empty: only looked at
	Person string `json:"person"`
	Name   string `json:"name"`
	For    string `json:"for"`
	Lang   string `json:"lang"`
	Title  string `json:"title"`
	Words  string `json:"words"` // as it stands now, Markdown
	Facts  []Fact `json:"facts"`
	Hints  []Text `json:"hints"` // worth knowing before it goes out
	Asked  string `json:"asked,omitempty"`
	Closed string `json:"closed,omitempty"`
	By     string `json:"by,omitempty"`     // who answered
	Answer string `json:"answer,omitempty"` // why not
	Paper  string `json:"paper,omitempty"`  // what it became
	// Mine: the asker may not confirm their own while someone else can.
	Mine bool `json:"mine,omitempty"`

	facts []string
}

// Fact is something a confirmation can say.
type Fact struct {
	Key   string `json:"key"`
	Label Text   `json:"label"`
	On    bool   `json:"on"`
}

// uses is what each kind of reader usually needs, and no more: the person sees it before and can
// change it (data only as far as needed, Art. 5 (1) c GDPR).
var uses = map[string]struct {
	Text
	facts []string
}{
	"home":      {Text{"die Wohnung", "a landlord"}, []string{"job", "since", "open", "end", "notice", "pay"}},
	"bank":      {Text{"die Bank", "the bank"}, []string{"job", "since", "open", "end", "notice", "trial", "pay"}},
	"visa":      {Text{"das Visum", "a visa"}, []string{"born", "job", "since", "open", "end", "leave"}},
	"nursery":   {Text{"die Kita", "the nursery"}, []string{"since", "hours"}},
	"job":       {Text{"die nächste Stelle", "the next employer"}, []string{"job", "since"}},
	"other":     {Text{"andere", "someone else"}, []string{"job", "since"}},
	"leave":     {Text{"den Urlaub", "the leave"}, []string{"born"}},
	"reference": {Text{"ein Zwischenzeugnis", "an interim reference"}, nil},
}

// useWords is what people call them: whatever the question names is understood.
var useWords = map[string]string{
	"vermieter": "home", "vermieterin": "home", "wohnung": "home", "miete": "home", "landlord": "home", "rent": "home", "flat": "home",
	"kredit": "bank", "loan": "bank", "mortgage": "bank", "visum": "visa", "kita": "nursery", "kindergarten": "nursery", "schule": "nursery", "school": "nursery",
	"nächste stelle": "job", "arbeitgeber": "job", "employer": "job", "next employer": "job",
	"etwas anderes": "other", "andere": "other", "something else": "other", "urlaub": "leave", "zwischenzeugnis": "reference",
}

var article = regexp.MustCompile(`^(?:an?|the|der|die|das|den|einen?) `)

// factWords is each fact the way one says it in a sentence.
var factWords = map[string]Text{
	"job":     {"die Aufgabe", "the job"},
	"since":   {"den ersten Tag", "the first day"},
	"born":    {"das Geburtsdatum", "the date of birth"},
	"address": {"die Anschrift", "the address"},
	"end":     {"den letzten Tag", "the last day"},
	"open":    {"ob der Vertrag befristet ist", "whether the contract has an end"},
	"notice":  {"dass niemand gekündigt hat", "that nobody has given notice"},
	"trial":   {"die Probezeit", "the trial period"},
	"hours":   {"die Arbeitszeit", "the working hours"},
	"pay":     {"das Gehalt", "the pay"},
	"leave":   {"den genehmigten Urlaub", "the approved leave"},
}

const confirmationCols = `c.id, c.person, p.name, c.use, c.lang, c.facts, c.asked, c.closed, coalesce(b.name, ''), c.answer, c.paper`
const confirmationFrom = ` FROM confirmations c JOIN people p ON p.id = c.person LEFT JOIN people b ON b.id = c.closed_by `

func scanConfirmation(r scanner) (c Confirmation, err error) {
	return c, r.Scan(&c.ID, &c.Person, &c.Name, &c.For, &c.Lang, js[[]string]{&c.facts}, &c.Asked, &c.Closed, &c.By, &c.Answer, &c.Paper)
}

// full is a day in words, with its year.
func full(d civil.Date) Text {
	t := d.Time()
	return Text{fmt.Sprintf("%d. %s %d", t.Day(), monthsDE[t.Month()-1], t.Year()), t.Format("2 January 2006")}
}

func num(n float64) Text {
	de := decimal(n)
	return Text{de, strings.Replace(de, ",", ".", 1)}
}

// daysOf names the days of a working week: Monday to Friday.
func daysOf(w law.Pattern) Text {
	en := func(i int) string { return time.Weekday(i % 7).String() }
	var a, b []string
	for i := 1; i <= 7; i++ {
		if w[i%7] == 0 {
			continue
		}
		j := i
		for j < 7 && w[(j+1)%7] > 0 {
			j++
		}
		switch {
		case j-i >= 2:
			a, b = append(a, daysDE[i]+" bis "+daysDE[j%7]), append(b, en(i)+" to "+en(j))
			i = j
		default:
			a, b = append(a, daysDE[i%7]), append(b, en(i))
		}
	}
	return Text{join(a), join(b)}
}

// LookAtConfirmation writes a confirmation without asking for it.
func (d *Do) LookAtConfirmation(w WantConfirmation) (Confirmation, error) {
	p, err := d.confirms(w.Person)
	if err != nil {
		return Confirmation{}, err
	}
	w.For = article.ReplaceAllString(strings.ToLower(strings.TrimSpace(w.For)), "")
	w.For = cmp.Or(useWords[w.For], w.For)
	u, ok := uses[w.For]
	if !ok {
		return Confirmation{}, bad("for", Text{"Für wen ist die Bescheinigung?", "Who is the confirmation for?"}, Text{"Danach richtet sich, was darin steht.", "What it says depends on that."}, Text{"Nenn Vermieter, Bank, Visum, Kita, die nächste Stelle oder etwas anderes.", "Name a landlord, a bank, a visa, a nursery, the next employer or something else."})
	}
	c := Confirmation{Person: p.ID, Name: p.Name, For: w.For, Lang: "de", facts: w.Facts}
	if w.Lang == "en" {
		c.Lang = "en"
	}
	if w.Facts == nil {
		c.facts = u.facts
	}
	return c, d.write(&c, p)
}

// confirms is the person a confirmation is about: only they and who looks after people deal with it,
// not who leads them, for it can say what they earn.
func (d *Do) confirms(person string) (Person, error) {
	p, err := d.may(person)
	if err == nil && !d.By.HR && p.ID != d.By.ID {
		err = errNotYours
	}
	if err == nil && p.Start.IsZero() {
		err = fault(409, "no-start", Text{"Dafür fehlt noch der erste Tag.", "The first day is still missing."}, Text{"In der Akte steht nicht, seit wann " + first(p.Name) + " hier arbeitet.", "The file does not say since when " + first(p.Name) + " works here."}, Text{"Wer sich um Personal kümmert, trägt ihn ein.", "Whoever looks after people enters it."}, "changePerson")
	}
	return p, err
}

// write fills in what a confirmation says today.
func (d *Do) write(c *Confirmation, p Person) error {
	c.Facts, c.Hints = []Fact{}, []Text{}
	switch c.For {
	case "reference":
		c.Title = Text{"Zwischenzeugnis", "Interim reference"}.In(c.Lang)
		hint := Text{"Ein Zeugnis braucht Worte über die Arbeit, deshalb steht es nicht fertig hier. Bitte darum, dann schreibt es, wer sich um Personal kümmert.", "A reference needs words on the work, so it is not ready here. Ask for it, and who looks after people writes it."}
		if d.By.HR {
			hint = Text{"Ein Zeugnis braucht Worte über die Arbeit, deshalb steht es nicht fertig hier. Der Entwurf füllt die Angaben aus und fragt auf Wunsch die Leitung nach Aufgaben und Urteil.", "A reference needs words on the work, so it is not ready here. The draft fills in the facts and asks who leads them for the tasks and the judgement if you like."}
		}
		c.Hints = append(c.Hints, hint)
		return nil
	case "leave":
		return d.writeLeave(c, p)
	}
	all, err := d.terms(p.ID)
	if err != nil {
		return err
	}
	today := d.today()
	t, known := termsOn(all, p.ID, civil.Max(p.Start, today))
	gone, coming := !p.End.IsZero() && p.End.Before(today), p.Start.After(today)

	on := map[string]bool{}
	offer := func(key string, label Text, there bool) bool {
		if there {
			on[key] = slices.Contains(c.facts, key)
			c.Facts = append(c.Facts, Fact{key, label, on[key]})
		}
		return on[key]
	}
	out := []Text{}
	say := func(de, en string) { out = append(out, Text{de, en}) }

	// Who, since when, as what: one sentence.
	who := Text{"**" + p.Name + "**", "**" + p.Name + "**"}
	job := offer("job", Text{"Aufgabe", "Job title"}, p.Title != "")
	since := offer("since", Text{"Seit wann", "Since when"}, true)
	if offer("born", Text{"Geburtsdatum", "Date of birth"}, !p.Born.IsZero()) {
		who.DE, who.EN = who.DE+", geboren am "+full(p.Born).DE+",", who.EN+", born on "+full(p.Born).EN+","
	}
	if offer("address", Text{"Anschrift", "Address"}, p.Street != "" && p.Town != "") {
		at := strings.TrimSuffix(who.DE, ",")
		who.DE, who.EN = at+", wohnhaft "+p.Street+", "+p.Town+",", strings.TrimSuffix(who.EN, ",")+", living at "+p.Street+", "+p.Town+","
	}
	as, when := Text{}, Text{}
	if job {
		as = Text{" als " + p.Title, " as " + p.Title}
	}
	switch {
	case gone:
		if since {
			when = Text{" vom " + full(p.Start).DE + " bis zum " + full(p.End).DE, " from " + full(p.Start).EN + " to " + full(p.End).EN}
		}
		say("Wir bestätigen, dass "+who.DE+when.DE+as.DE+" bei uns gearbeitet hat.", "We confirm that "+who.EN+" worked for us"+as.EN+when.EN+".")
	case coming:
		if since {
			when = Text{" ab dem " + full(p.Start).DE, " from " + full(p.Start).EN + " on"}
		}
		say("Wir bestätigen, dass "+who.DE+when.DE+as.DE+" bei uns arbeiten wird.", "We confirm that "+who.EN+" will work for us"+as.EN+when.EN+".")
	default:
		if since {
			when = Text{" seit dem " + full(p.Start).DE, " since " + full(p.Start).EN}
			say("Wir bestätigen, dass "+who.DE+when.DE+as.DE+" bei uns arbeitet.", "We confirm that "+who.EN+" has been working for us"+as.EN+when.EN+".")
		} else {
			say("Wir bestätigen, dass "+who.DE+as.DE+" bei uns arbeitet.", "We confirm that "+who.EN+" works for us"+as.EN+".")
		}
	}
	if k := kindSays[t.Kind]; known && job && k.DE != "" {
		say(k.DE, k.EN)
	}

	if !gone {
		notice, _, err := one(d, count, `SELECT count(*) FROM papers WHERE person = ? AND kind = 'notice'`, p.ID)
		if err != nil {
			return err
		}
		if offer("end", Text{"Letzter Tag", "Last day"}, !p.End.IsZero()) {
			say("Das Arbeitsverhältnis endet am "+full(p.End).DE+".", "The employment ends on "+full(p.End).EN+".")
		}
		if offer("open", Text{"Unbefristet oder bis wann", "Open ended or until when"}, known && p.End.IsZero()) {
			if t.Until.IsZero() {
				say("Der Arbeitsvertrag ist unbefristet.", "The contract is open ended.")
			} else {
				say("Der Arbeitsvertrag ist bis zum "+full(t.Until).DE+" befristet.", "The contract runs until "+full(t.Until).EN+".")
			}
		}
		if offer("notice", Text{"Nicht gekündigt", "Not under notice"}, p.End.IsZero() && notice == 0 && !coming) {
			say("Er ist nicht gekündigt.", "No notice has been given.")
			if !on["open"] {
				out[len(out)-1] = Text{"Das Arbeitsverhältnis ist nicht gekündigt.", "No notice has been given."}
			}
		}
		if offer("trial", Text{"Probezeit", "Trial period"}, known && !t.TrialTo.IsZero() && p.End.IsZero()) {
			if t.TrialTo.Before(today) {
				say("Die Probezeit ist beendet.", "The trial period is over.")
			} else {
				say("Die Probezeit dauert bis zum "+full(t.TrialTo).DE+".", "The trial period lasts until "+full(t.TrialTo).EN+".")
			}
		}
		week := num(math.Round(float64(t.Week.Weekly())/6) / 10)
		if offer("hours", Text{"Arbeitszeit", "Working hours"}, known && t.Week.Weekly() > 0) {
			on := daysOf(t.Week)
			say("Die Arbeitszeit beträgt "+week.DE+" Stunden in der Woche ("+on.DE+").", "The working time is "+week.EN+" hours a week ("+on.EN+").")
		}
		if offer("pay", Text{"Gehalt", "Pay"}, known && t.Pay > 0) {
			m := roundMoney(t.Pay)
			switch {
			case t.PayPer != "hour":
				say("Das Gehalt beträgt "+m.DE+" brutto im Monat.", "The salary is "+m.EN+" gross a month.")
			case on["hours"]:
				say("Der Lohn beträgt "+m.DE+" brutto je Stunde.", "The pay is "+m.EN+" gross an hour.")
			default:
				say("Der Lohn beträgt "+m.DE+" brutto je Stunde bei "+week.DE+" Stunden in der Woche.", "The pay is "+m.EN+" gross an hour at "+week.EN+" hours a week.")
			}
		}
		a, off, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ?1 AND kind = 'leave' AND state = 'yes' AND last >= ?2 AND (?3 = '' OR last <= ?3) ORDER BY first LIMIT 1`, p.ID, today, p.End)
		if err != nil {
			return err
		}
		if offer("leave", Text{"Genehmigter Urlaub", "Approved leave"}, off) {
			say("Vom "+full(a.First).DE+" bis zum "+full(a.Last).DE+" ist Urlaub genehmigt. Danach geht die Arbeit bei uns weiter.", "Leave is approved from "+full(a.First).EN+" to "+full(a.Last).EN+". Work with us goes on after that.")
		} else if !off && c.For == "visa" {
			c.Hints = append(c.Hints, Text{"Für ein Visum wird oft nach dem genehmigten Urlaub gefragt. Trag ihn zuerst ein, dann steht er hier mit drin.", "A visa often asks for approved leave. Enter it first and it stands in here."})
		}
		if !on["end"] && !p.End.IsZero() {
			c.Hints = append(c.Hints, Text{"Der letzte Tag ist am " + full(p.End).DE + ". Das steht hier nicht darin.", "The last day is " + full(p.End).EN + ". It does not say so here."})
		}
	}
	if c.For == "home" || c.For == "bank" {
		l, err := list(d, func(r scanner) (m civil.Date, err error) { return m, r.Scan(&m) }, `SELECT DISTINCT month FROM payslips WHERE person = ? AND given <> '' ORDER BY month DESC LIMIT 3`, p.ID)
		if err != nil {
			return err
		}
		if len(l) > 0 && p.ID == d.By.ID {
			de, en := []string{}, []string{}
			for _, m := range slices.Backward(l) {
				de, en = append(de, monthName(m).DE), append(en, monthName(m).EN)
			}
			h := Text{"Oft werden auch die letzten drei Abrechnungen gewünscht. In deiner Akte liegen die für " + and(de, "und") + ".", "Often the last three payslips are wanted too. Those for " + and(en, "and") + " are in your file."}
			if len(l) < 3 {
				h = Text{"Oft werden auch die letzten drei Abrechnungen gewünscht. In deiner Akte liegt bisher nur die für " + de[0] + ".", "Often the last three payslips are wanted too. So far only the one for " + en[0] + " is in your file."}
				if len(l) == 2 {
					h = Text{"Oft werden auch die letzten drei Abrechnungen gewünscht. In deiner Akte liegen bisher nur die für " + and(de, "und") + ".", "Often the last three payslips are wanted too. So far only those for " + and(en, "and") + " are in your file."}
				}
			}
			c.Hints = append(c.Hints, h)
		}
	}
	c.Title = Text{"Arbeitsbescheinigung", "Confirmation of employment"}.In(c.Lang)
	if on["pay"] {
		c.Title = Text{"Arbeits- und Verdienstbescheinigung", "Confirmation of employment and pay"}.In(c.Lang)
	}
	paras := []string{}
	for i, x := range out {
		if i == 0 {
			paras = append(paras, x.In(c.Lang), "")
			continue
		}
		paras[1] = strings.TrimSpace(paras[1] + " " + x.In(c.Lang))
	}
	c.Words = strings.TrimSpace(strings.Join(paras, "\n\n"))
	return nil
}

var kindSays = map[string]Text{"mini": {"Es handelt sich um einen Minijob.", "It is a mini job."}, "student": {"Es handelt sich um eine Tätigkeit neben dem Studium.", "It is a job alongside university."},
	"trainee": {"Es handelt sich um eine Ausbildung.", "It is an apprenticeship."}, "intern": {"Es handelt sich um ein Praktikum.", "It is an internship."}}

// writeLeave is the paper everyone gets at the end: how much leave of the year was given or is paid
// out, so the next employer can count it (section 6 (2) BUrlG).
func (d *Do) writeLeave(c *Confirmation, p Person) error {
	if p.End.IsZero() {
		return fault(409, "stays", Text{"Die Urlaubsbescheinigung gibt es zum Abschied.", "The confirmation of leave comes with the farewell."}, Text{"Sie sagt der nächsten Firma, wie viel Urlaub es dieses Jahr schon gab.", "It tells the next company how much leave there was this year."}, Text{"Sobald ein letzter Tag eingetragen ist, schreibe ich sie.", "As soon as a last day is entered I write it."}, "endJob")
	}
	y, err := d.leaveAtEnd(p)
	if err != nil {
		return err
	}
	if y.Unsure {
		return fault(409, "unsure", Text{"Dafür fehlt noch, wie viel Urlaub schon genommen war.", "How much leave was taken before is still missing."}, Text{"Vor dieser App hat das niemand hier eingetragen, und raten will ich nicht.", "Nobody entered that from before this app, and I do not want to guess."}, Text{"Trag den Resturlaub in der Akte ein, dann ist sie fertig.", "Enter the leave left in the file, then it is ready."}, "keepBalances")
	}
	// Leave brought along from the year before goes first and does not count here.
	used := y.Taken + y.Planned
	used -= min(used, max(0, y.Carried-y.Lapsed))
	from := civil.Max(p.Start, civil.YearStart(p.End.Year()))
	born := Text{}
	if !p.Born.IsZero() {
		on := slices.Contains(c.facts, "born")
		c.Facts = append(c.Facts, Fact{"born", Text{"Geburtsdatum", "Date of birth"}, on})
		if on {
			born = Text{", geboren am " + full(p.Born).DE + ",", ", born on " + full(p.Born).EN + ","}
		}
	}
	was := Text{"beschäftigt war", "was employed by us"}
	if !p.End.Before(d.today()) {
		was = Text{"beschäftigt ist", "is employed by us"}
	}
	year := itoa(y.Year)
	c.Title = Text{"Urlaubsbescheinigung " + year, "Confirmation of leave " + year}.In(c.Lang)
	c.Words = Text{
		fmt.Sprintf("Wir bestätigen, dass **%s**%s im Jahr %s vom %s bis zum %s bei uns %s.\n\n- Urlaub für diese Zeit: %s Tage\n- Davon genommen: %s Tage\n- Ausgezahlt: %s Tage", p.Name, born.DE, year, full(from).DE, full(p.End).DE, was.DE, num(y.Days).DE, num(used).DE, num(max(0, y.Days-used)).DE),
		fmt.Sprintf("We confirm that **%s**%s %s in %s from %s to %s.\n\n- Leave for this time: %s days\n- Taken: %s days\n- Paid out: %s days", p.Name, born.EN, was.EN, year, full(from).EN, full(p.End).EN, num(y.Days).EN, num(used).EN, num(max(0, y.Days-used)).EN),
	}.In(c.Lang)
	return nil
}

// AskForConfirmation asks who looks after people for it. Asking again for the same changes what was
// asked for.
func (d *Do) AskForConfirmation(w WantConfirmation) (Confirmation, error) {
	c, err := d.LookAtConfirmation(w)
	if err != nil {
		return c, err
	}
	id, ok, err := one(d, text, `SELECT id FROM confirmations WHERE person = ? AND use = ? AND closed = ''`, c.Person, c.For)
	switch {
	case err != nil:
		return c, err
	case ok:
		err = d.exec(`UPDATE confirmations SET lang = ?, facts = ? WHERE id = ?`, c.Lang, asJSON(append([]string{}, c.facts...)), id)
	default:
		id = newID("c")
		err = d.exec(`INSERT INTO confirmations (id, person, use, lang, facts, asked) VALUES (?, ?, ?, ?, ?, ?)`, id, c.Person, c.For, c.Lang, asJSON(append([]string{}, c.facts...)), d.stamp())
	}
	if err != nil {
		return c, err
	}
	return d.Confirmation(id)
}

// Confirmation opens one that was asked for, as it reads today.
func (d *Do) Confirmation(id string) (Confirmation, error) {
	c, ok, err := one(d, scanConfirmation, `SELECT `+confirmationCols+confirmationFrom+`WHERE c.id = ?`, id)
	if err != nil {
		return c, err
	}
	if !ok || !d.By.HR && c.Person != d.By.ID {
		return Confirmation{}, notFound("Diese Bescheinigung", "This confirmation")
	}
	p, err := d.person(c.Person)
	if err != nil {
		return c, err
	}
	if c.Mine, err = d.own(p.ID); err != nil {
		return c, err
	}
	return c, d.write(&c, p)
}

// own says whether someone else has to confirm it: nobody does it for themselves where another
// person looks after people too.
func (d *Do) own(person string) (bool, error) {
	if person != d.By.ID {
		return false, nil
	}
	l, err := d.HRPeople()
	return len(l) > 1 || len(l) == 1 && l[0].ID != person, err
}

// Confirmations are the open ones of a person.
func (d *Do) Confirmations(person string) ([]Confirmation, error) {
	p, err := d.confirms(person)
	if err != nil {
		return nil, err
	}
	l, err := list(d, scanConfirmation, `SELECT `+confirmationCols+confirmationFrom+`WHERE c.person = ? AND c.closed = '' ORDER BY c.asked`, p.ID)
	for i := range l {
		l[i].Facts, l[i].Hints = []Fact{}, []Text{}
		l[i].Title = confirmationTitle(l[i]).DE
	}
	return l, err
}

func confirmationTitle(c Confirmation) Text {
	switch c.For {
	case "reference":
		return Text{"Zwischenzeugnis", "Interim reference"}
	case "leave":
		return Text{"Urlaubsbescheinigung", "Confirmation of leave"}
	}
	return Text{"Bescheinigung für " + uses[c.For].DE, "Confirmation for " + uses[c.For].EN}
}

// HandOutConfirmation is the yes of who looks after people. The paper lies in the file at once, with
// the name of who confirmed it. Words replace what it would say.
func (d *Do) HandOutConfirmation(id, words string) (Paper, error) {
	c, err := d.openConfirmation(id)
	if err != nil {
		return Paper{}, err
	}
	if !d.By.HR {
		return Paper{}, errNotYours
	}
	if c.Mine {
		return Paper{}, fault(403, "own", Text{"Die eigene Bescheinigung bestätigt jemand anders.", "Someone else confirms one's own."}, Text{"So glaubt ihr auch jeder, der sie bekommt.", "That way whoever gets it believes it."}, Text{"Wer sich noch um Personal kümmert, sieht sie auf der Startseite.", "Whoever else looks after people sees it on their start page."}, "")
	}
	if c.For == "reference" {
		return Paper{}, fault(409, "reference", Text{"Ein Zeugnis braucht erst Worte über die Arbeit.", "A reference needs words on the work first."}, Text{"Aus der Akte allein kann ich es nicht schreiben.", "I cannot write it from the file alone."}, Text{"Fang mit dem Entwurf an.", "Start with the draft."}, "draftReference")
	}
	s, err := d.Settings()
	if err != nil {
		return Paper{}, err
	}
	if s.Company == "" || s.Street == "" || s.Town == "" {
		return Paper{}, fault(409, "no-company", Text{"Auf dem Briefkopf fehlt noch eure Anschrift.", "Your address is still missing on the letterhead."}, Text{"Ohne Namen und Anschrift der Firma nimmt so ein Schreiben niemand an.", "Nobody accepts such a letter without the company's name and address."}, Text{"Trag beides in den Einstellungen ein.", "Enter both in the settings."}, "keepRules")
	}
	me, err := d.person(d.By.ID)
	if err != nil {
		return Paper{}, err
	}
	now := d.stamp()
	p := Paper{ID: newID("d"), Person: c.Person, Kind: "certificate", Title: c.Title, State: "agreed", Made: now, Sent: now, Agreed: now, Seen: true,
		Words: cmp.Or(strings.TrimSpace(words), c.Words) + signed(s, me, d.today(), c.Lang)}
	if err := d.savePaper(p); err != nil {
		return p, err
	}
	return p, d.exec(`UPDATE confirmations SET closed = ?, closed_by = ?, paper = ? WHERE id = ?`, now, d.By.ID, p.ID, id)
}

// signed is the end of a letter: where and when, who stands behind it, and room for ink above it.
// It needs none: no law asks for a form here.
func signed(s Settings, by Person, day civil.Date, lang string) string {
	town := strings.TrimLeft(s.Town, "0123456789 ")
	who := []string{"**" + by.Name + "**"}
	if by.Title != "" {
		who = append(who, by.Title)
	}
	who = append(who, s.Company)
	if by.Mail != "" {
		who = append(who, by.Mail)
	}
	return "\n\n" + town + ", " + full(day).In(lang) + "\n\n\u00a0\n\n\u00a0\n\n" + strings.Join(who, "  \n") + "\n\n" +
		Text{"Dieses Schreiben wurde elektronisch erstellt und gilt auch ohne Unterschrift.", "This letter was made electronically and is valid without a signature."}.In(lang)
}

func (d *Do) openConfirmation(id string) (Confirmation, error) {
	c, err := d.Confirmation(id)
	if err == nil && c.Closed != "" {
		err = fault(409, "closed", Text{"Das ist schon erledigt.", "This is done already."}, Text{"Beantwortet " + noStop(stretch(dayAt(c.Closed), civil.Date{}).DE) + ".", "Answered " + stretch(dayAt(c.Closed), civil.Date{}).EN + "."}, Text{"Bitte bei Bedarf um eine neue.", "Ask for a new one if need be."}, "")
	}
	return c, err
}

func dayAt(stamp string) civil.Date {
	d, _ := civil.Parse(stamp[:min(10, len(stamp))])
	return d
}

// CloseConfirmation ends one without a paper: the person takes it back, or who looks after people
// says why not. A reference that was handed over on paper is closed the same way.
func (d *Do) CloseConfirmation(id, why string) (Confirmation, error) {
	c, err := d.Confirmation(id)
	if err != nil {
		return c, err
	}
	mine, why := c.Person == d.By.ID, strings.TrimSpace(why)
	if c.Closed != "" { // they have read the answer
		if mine {
			err = d.exec(`UPDATE confirmations SET opened = ? WHERE id = ?`, d.stamp(), id)
		}
		return c, err
	}
	if !mine && why == "" && c.For != "reference" {
		return c, bad("why", Text{"Warum nicht?", "Why not?"}, Text{first(c.Name) + " wartet darauf und braucht einen Grund.", first(c.Name) + " is waiting for it and needs a reason."}, Text{"Schreib einen Satz dazu.", "Write a sentence with it."})
	}
	opened := ""
	if mine || why == "" {
		opened = d.stamp()
	}
	return c, d.exec(`UPDATE confirmations SET closed = ?, closed_by = ?, answer = ?, opened = ? WHERE id = ?`, d.stamp(), d.By.ID, why, opened, id)
}

// NewPaper says whether the asker opens a confirmation of theirs for the first time.
func (d *Do) NewPaper(paper string) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM confirmations WHERE paper = ? AND person = ? AND opened = ''`, paper, d.By.ID)
	return n > 0, err
}

// OpenedPaper notes that they have.
func (d *Do) OpenedPaper(paper string) error {
	return d.exec(`UPDATE confirmations SET opened = ? WHERE paper = ? AND person = ? AND opened = ''`, d.stamp(), paper, d.By.ID)
}

// waitConfirmations tells the person what became of what they asked for, and lays the open ones out
// for who looks after people.
func (d *Do) waitConfirmations() ([]Wait, error) {
	out := []Wait{}
	mine, err := list(d, scanConfirmation, `SELECT `+confirmationCols+confirmationFrom+`WHERE c.person = ? AND c.closed <> '' AND c.opened = '' AND c.closed >= ? ORDER BY c.closed`, d.By.ID, d.today().AddMonths(-1))
	if err != nil {
		return nil, err
	}
	for _, c := range mine {
		t := confirmationTitle(c)
		if c.Paper != "" {
			out = append(out, Wait{ID: c.ID, Kind: "confirmation", Title: Text{"Fertig: " + t.DE, "Ready: " + t.EN},
				Why: Text{c.By + " hat sie bestätigt. Du kannst sie als PDF weiterschicken oder drucken.", c.By + " has confirmed it. You can send it on as a PDF or print it."}, Do: &Act{Label: Text{"Ansehen", "Have a look"}, Page: "/papers/" + c.Paper}})
			continue
		}
		out = append(out, Wait{ID: c.ID, Kind: "confirmation", Title: Text{t.DE + ": das geht gerade nicht", t.EN + ": not possible right now"},
			Why: Text{c.By + " schreibt: " + c.Answer, c.By + " writes: " + c.Answer}, Do: &Act{Op: "closeConfirmation", In: map[string]any{"id": c.ID}, Label: Text{"Verstanden", "Understood"}}})
	}
	if !d.By.HR {
		return out, nil
	}
	open, err := list(d, text, `SELECT id FROM confirmations WHERE closed = '' ORDER BY asked`)
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		w, ok, err := d.adviseConfirmation(id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, w)
		}
	}
	return out, nil
}

func (d *Do) adviseConfirmation(id string) (w Wait, ok bool, err error) {
	c, err := d.Confirmation(id)
	no := Act{Op: "closeConfirmation", In: map[string]any{"id": id}, Asks: "why", Label: Text{"Geht nicht", "Not possible"}}
	page := "/confirmations/" + id
	w = Wait{ID: id, Kind: "confirmation", Person: c.Person, Name: c.Name}
	hi, t := first(c.Name), confirmationTitle(c)
	if err != nil && kf.Of(err).Code == "unsure" { // the leave taken before this app is not known yet
		w.Person, _, _ = one(d, text, `SELECT person FROM confirmations WHERE id = ?`, id)
		w.Name = d.Name(w.Person)
		hi = first(w.Name)
		w.Title = Text{w.Name + " braucht zum Abschied eine Urlaubsbescheinigung", w.Name + " needs a confirmation of leave for the farewell"}
		w.Why = Text{"Dafür fehlt noch, wie viel Urlaub " + hi + " schon genommen hatte, bevor es diese App gab.", "How much leave " + hi + " had taken before this app is still missing."}
		w.Do = &Act{Label: Text{"Zur Akte", "To the file"}, Page: "/people/" + w.Person}
		return w, true, nil
	}
	if err != nil || c.Mine {
		return w, false, err
	}
	switch {
	case c.For == "reference":
		x, there, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND kind = 'reference' AND made >= ? ORDER BY made DESC LIMIT 1`, c.Person, c.Asked)
		if err != nil {
			return w, false, err
		}
		if there {
			w.Title = Text{"Das Zwischenzeugnis für " + c.Name + " ist angefangen", "The interim reference for " + c.Name + " is begun"}
			w.Why = Text{"Es fehlen die Worte über die Arbeit. Ist es unterschrieben übergeben, hak es ab.", "The words on the work are missing. Once it is signed and handed over, tick it off."}
			if len(x.lacks()) == 0 {
				w.Why = Text{"Der Entwurf ist vollständig. Lies ihn, druck ihn aus und unterschreib ihn. Ist er übergeben, hak es ab.", "The draft is complete. Read it, print it and sign it. Once it is handed over, tick it off."}
			}
			w.Do, w.Other = &Act{Label: Text{"Weiterschreiben", "Go on writing"}, Page: "/papers/" + x.ID}, []Act{{Op: "closeConfirmation", In: map[string]any{"id": id}, Label: Text{"Ist übergeben", "It is handed over"}}}
			return w, true, nil
		}
		w.Title = Text{c.Name + " möchte ein Zwischenzeugnis", c.Name + " would like an interim reference"}
		w.Why = Text{"Das ist üblich, wenn sich viel ändert, zum Beispiel die Leitung. Die Angaben trage ich ein, das Urteil kommt von dem, der mit " + hi + " arbeitet.", "That is common when a lot changes, such as the lead. I fill in the facts, the judgement comes from who works with " + hi + "."}
		w.Do, w.Other = &Act{Op: "draftReference", In: map[string]any{"person": c.Person}, Label: Text{"Entwurf machen", "Draft it"}}, []Act{no}
	case c.For == "leave":
		w.Title = Text{"Zum Abschied: Urlaubsbescheinigung für " + c.Name, "For the farewell: confirmation of leave for " + c.Name}
		w.Why = Text{"Darauf hat jeder ein Recht, die nächste Firma fragt danach. Sie ist geschrieben und stimmt mit dem Urlaub in der Akte überein.", "Everyone has a right to it, the next company asks for it. It is written and matches the leave in the file."}
		w.Do, w.Other = &Act{Op: "handOutConfirmation", In: map[string]any{"id": id}, Label: Text{"Bestätigen und aushändigen", "Confirm and hand out"}}, []Act{{Label: Text{"Lesen", "Read it"}, Page: page}}
	default:
		w.Title = Text{c.Name + " braucht eine " + t.DE, c.Name + " needs a " + strings.ToLower(t.EN[:1]) + t.EN[1:]}
		var de, en []string
		for _, f := range c.Facts {
			if f.On {
				de, en = append(de, factWords[f.Key].DE), append(en, factWords[f.Key].EN)
			}
		}
		w.Why = Text{"Sie ist geschrieben und nennt " + and(de, "und") + ". Alles stimmt mit der Akte überein.", "It is written and gives " + and(en, "and") + ". All of it matches the file."}
		w.Do, w.Other = &Act{Op: "handOutConfirmation", In: map[string]any{"id": id}, Label: Text{"Bestätigen und aushändigen", "Confirm and hand out"}}, []Act{{Label: Text{"Lesen", "Read it"}, Page: page}, no}
	}
	return w, true, nil
}

// farewell asks for the confirmation of leave a week before someone's last day: it is owed at the
// end without anyone asking (section 6 (2) BUrlG).
func (r *round) farewell() error {
	return r.exec(`INSERT INTO confirmations (id, person, use, lang, facts, asked)
		SELECT 'c_leave_' || p.id, p.id, 'leave', 'de', '["born"]', ?1 FROM people p WHERE p.end <> '' AND p.end >= ?2 AND p.end <= ?3 AND p.start <> ''
		AND NOT EXISTS (SELECT 1 FROM confirmations c WHERE c.person = p.id AND c.use = 'leave')`, r.stamp(), r.day.Add(-30), r.day.Add(7))
}
