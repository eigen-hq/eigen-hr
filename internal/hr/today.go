package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Today is where someone starts: what the day is like, what waits for them,
// and what was done without them.
type Today struct {
	Day    Day        `json:"day"`
	Leave  LeaveYear  `json:"leave"`
	Open   int        `json:"open"`    // days nobody has told
	Bal    int        `json:"balance"` // the hours account in minutes
	Sick   *SickState `json:"sick,omitempty"`
	Next   *Absence   `json:"next,omitempty"` // their next time off
	Waits  []Wait     `json:"waits"`
	Asked  []Asked    `json:"asked" jsonschema:"what they wait for from others, nothing to do about it: say it when they ask whether something arrived or where it stands"`
	Did    []Note     `json:"did"`
	Away   []Mate     `json:"away"`
	Coming []Mate     `json:"coming"`
	Years  []Mate     `json:"years"` // whole years here, today
	New    bool       `json:"new,omitempty"`
	Aside  bool       `json:"aside,omitempty"` // an account of nobody employed here
	Shift  *MyShift   `json:"shift,omitempty"` // the one that runs or comes next
	Home   *HomeToday `json:"home,omitempty"`  // who works from home, where people do
}

// Mate is a colleague in a list.
type Mate struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Title string     `json:"title,omitempty"`
	Day   civil.Date `json:"day,omitzero"`
	Years int        `json:"years,omitempty"`
}

// Wait is something that needs this person: what it is, what is best and
// why, and the call that does it.
type Wait struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // leave, wish, family, paper, step, applicants, days, return, month, doctor, term, mail, hours, changed, pin, accident, meet
	Person string `json:"person,omitempty"`
	Name   string `json:"name,omitempty"`
	Title  Text   `json:"title"`
	Why    Text   `json:"why"`
	Do     *Act   `json:"do,omitempty"`    // the one recommended
	Other  []Act  `json:"other,omitempty"` // at most two more
	Page   string `json:"page,omitempty"`  // where to read more
	Raw    string `json:"raw,omitempty" jsonschema:"what a server said, for whoever looks into it"`
	// Urgent is what cannot wait until the next morning; Due is the day it has to be done, where there is one.
	Urgent bool       `json:"urgent,omitempty"`
	Due    civil.Date `json:"due,omitzero"`
	// Later is what the start page keeps folded and does not count: whoever has
	// done what is due today is done for today.
	Later bool `json:"later,omitempty" jsonschema:"it has time: nobody waits for it and no day is near. Say so, and never push it"`
	law   bool // a law wants it done by the day in Due, or at once where there is none
}

// spare says that something has time: it said so itself, or its day is further
// off than doing it takes. What somebody waits for an answer to never has.
func (w Wait) spare(today civil.Date) bool {
	switch w.Kind {
	case "leave", "wish", "question", "paper", "shift", "meet":
		return w.Later && !w.Urgent
	}
	need := 7
	switch {
	case w.Kind == "term": // a new contract has to be agreed on and signed before the old one ends
		need = 30
	case w.law:
		need = 14
	}
	return !w.Urgent && (w.Later || !w.Due.IsZero() && w.Due.Sub(today) > need)
}

// Act is a call that is ready to go.
type Act struct {
	Op    string         `json:"op"`
	Label Text           `json:"label"`
	In    map[string]any `json:"in,omitempty"`
	// Asks names the input the person still gives, such as a word why.
	Asks string `json:"asks,omitempty"`
	Page string `json:"page,omitempty"` // opens a page instead of a call
}

func short(d civil.Date) Text {
	return Text{d.Time().Format("2.1."), d.Time().Format("2 Jan")}
}

func stretch(a, b civil.Date) Text {
	if a == b || b.IsZero() {
		return Text{"am " + short(a).DE, "on " + short(a).EN}
	}
	return Text{"vom " + short(a).DE + " bis " + short(b).DE, "from " + short(a).EN + " to " + short(b).EN}
}

func daysText(n float64) Text {
	de, en := decimal(n)+" Tage", strings.Replace(decimal(n), ",", ".", 1)+" days"
	if n == 1 {
		de, en = "einen Tag", "a day"
	}
	if n == .5 {
		de, en = "einen halben Tag", "half a day"
	}
	return Text{de, en}
}

var kindText = map[string]Text{
	"leave": {"Urlaub", "leave"}, "special": {"Sonderurlaub", "special leave"}, "unpaid": {"unbezahlt frei", "unpaid time off"}, "comp": {"Überstunden abbauen", "time in lieu"},
	"training": {"Fortbildung", "training"}, "education": {"Bildungszeit", "education leave"}, "parental": {"Elternzeit", "parental leave"}, "child": {"Kind krank", "a sick child"}, "maternity": {"Mutterschutz", "maternity leave"}, "care": {"Pflege", "care"}, "cure": {"Kur oder Reha", "a cure or rehab"}, "rest": {"zu Hause", "at home"}, "sick": {"krank", "sick"},
}

// first is the name people call someone by.
func first(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// Today puts the start page together for who asks.
func (d *Do) Today() (Today, error) {
	out := Today{Waits: []Wait{}, Asked: []Asked{}, Did: []Note{}, Away: []Mate{}, Coming: []Mate{}, Years: []Mate{}}
	today := d.today()
	if d.By.ID != "" {
		p, err := d.person(d.By.ID)
		if err != nil {
			return out, err
		}
		if p.Start.IsZero() {
			out.New, out.Aside = !p.Aside, p.Aside
		} else {
			s, err := d.Days(p.ID, civil.Span{From: today, To: today}, nil)
			if err != nil {
				return out, err
			}
			out.Day, out.Open, out.Bal = s.Days[0], s.Open, s.Balance
			if out.Leave, err = d.LeaveOf(p.ID, today.Year()); err != nil {
				return out, err
			}
			if out.Shift, err = d.nextShift(p); err != nil {
				return out, err
			}
			abs, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND (last = '' OR last >= ?) ORDER BY first`, p.ID, today)
			if err != nil {
				return out, err
			}
			c, err := d.calendar(p)
			if err != nil {
				return out, err
			}
			for _, a := range abs {
				a.Days = c.days(a, a.span(today))
				if a.Kind == "sick" && !a.First.After(today) {
					st, err := d.sickState(p, a, false)
					if err != nil {
						return out, err
					}
					out.Sick = &st
				} else if out.Next == nil && a.Kind != "sick" {
					out.Next = &a
				}
			}
		}
	}
	cards, err := d.People()
	if err != nil {
		return out, err
	}
	for _, c := range cards {
		switch {
		case c.Stage == "here" && !c.Away.IsZero():
			out.Away = append(out.Away, Mate{ID: c.ID, Name: c.Name, Title: c.Title, Day: c.Away})
		case c.Stage == "coming" && c.Start.Sub(today) <= 60:
			out.Coming = append(out.Coming, Mate{ID: c.ID, Name: c.Name, Title: c.Title, Day: c.Start})
		}
	}
	if out.Home, err = d.homeToday(cards, out.Day.Holiday != "" && out.Day.Due == 0); err != nil {
		return out, err
	}
	years, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND substr(start, 6) = ? AND start < ?`, today.String()[5:], today)
	if err != nil {
		return out, err
	}
	for _, p := range years {
		if p.Stage(today) == "here" {
			out.Years = append(out.Years, Mate{ID: p.ID, Name: p.Name, Years: today.Year() - p.Start.Year()})
		}
	}
	if out.Waits, err = d.Waits(); err != nil {
		return out, err
	}
	if out.Asked, err = d.asked(); err != nil {
		return out, err
	}
	out.Did, err = d.did()
	return out, err
}

// Waits is what needs the asker, the most pressing first.
func (d *Do) Waits() ([]Wait, error) {
	out := []Wait{}
	for _, f := range []func() ([]Wait, error){d.waitSetup, d.waitMails, d.waitSick, d.waitAccidents, d.waitShifts, d.waitEnd, d.waitClosing, d.waitWanted, d.waitLeave, d.waitWorked, d.waitClocks, d.waitWishes, d.waitFamily, d.waitPapers, d.waitPayslips, d.waitConfirmations, d.waitQuestions, d.waitSteps, d.waitApplicants, d.waitPINs, d.waitChanged, d.waitDays, d.waitPay, d.waitTerms, d.waitRaise, d.waitPeople, d.waitProofs, d.waitHours, d.waitTalks} {
		w, err := f()
		if err != nil {
			return out, err
		}
		for _, w := range w {
			w.Later = w.spare(d.today())
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, pressing(d.today()))
	return out, nil
}

func (d *Do) waitSick() ([]Wait, error) {
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND (last = '' OR last >= ?) ORDER BY first DESC LIMIT 1`, d.By.ID, d.today())
	if err != nil || !ok {
		return nil, err
	}
	p, err := d.person(d.By.ID)
	if err != nil {
		return nil, err
	}
	s, err := d.sickState(p, a, false)
	if err != nil || s.DoctorBy.IsZero() || s.DoctorBy.After(d.today().Add(1)) {
		return nil, err
	}
	f, err := d.payFacts(p.ID)
	if err != nil {
		return nil, err
	}
	why := Text{"Geh zur Ärztin oder zum Arzt und sag mir, bis wann du krankgeschrieben bist. Die Bescheinigung selbst holt die Firma bei deiner Krankenkasse.", "See a doctor and tell me until when you are signed off. The company gets the note itself from your health insurance."}
	if f.PrivateInsured {
		why = Text{"Geh zur Ärztin oder zum Arzt und gib die Bescheinigung ab. Bei privat Versicherten kann die Firma sie nicht selbst abrufen.", "See a doctor and hand in the note. For people with private insurance the company cannot get it itself."}
	}
	return []Wait{{ID: "doctor-" + a.ID, Kind: "doctor", Person: p.ID, Name: p.Name, Due: s.DoctorBy, law: true,
		Title: Text{"Ab " + short(s.DoctorBy).DE + " brauchst du eine Krankschreibung", "From " + short(s.DoctorBy).EN + " you need a doctor's note"}, Why: why,
		Do:    &Act{Op: "saySick", Label: Text{"Ich bin krankgeschrieben", "I have a doctor's note"}, In: map[string]any{"first": a.First}, Asks: "doctorTo"},
		Other: []Act{{Op: "recovered", Label: Text{"Ich bin wieder da", "I am back"}}}}}, nil
}

func (d *Do) waitLeave() ([]Wait, error) {
	asked, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'asked' AND closing = '' ORDER BY first`)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, a := range asked {
		p, err := d.person(a.Person)
		if err != nil {
			return nil, err
		}
		ok, err := d.decider(p)
		if err != nil {
			return nil, err
		}
		who, err := d.answers(p)
		if err != nil {
			return nil, err
		}
		// Who else may decide steps in only where nobody answers.
		if !ok || who != d.By.ID && p.Lead != d.By.ID && (who != "" || !d.By.HR) && a.First.Sub(d.today()) > 7 && a.Asked >= d.Now.AddDate(0, 0, -5).UTC().Format("2006-01-02") {
			continue
		}
		w, err := d.adviseLeave(p, a)
		if err != nil {
			return nil, err
		}
		if who == d.By.ID && p.Lead != d.By.ID {
			lead := d.Name(p.Lead)
			w.Why = Text{"Du antwortest für " + lead + ", solange " + First(lead) + " weg ist. " + w.Why.DE, "You answer for " + lead + " while " + First(lead) + " is away. " + w.Why.EN}
		}
		out = append(out, w)
	}
	return out, nil
}

// adviseLeave recommends an answer to a leave the rule left open. The person's
// own words come first, then what the time off means for the others, and that a
// yes holds: nobody takes it back but the person.
func (d *Do) adviseLeave(p Person, a Absence) (Wait, error) {
	behind, opens, err := d.leaves(p, a)
	if err != nil {
		return Wait{}, err
	}
	w, err := d.recommend(p, a, opens)
	if err != nil {
		return w, err
	}
	if n := noStop(strings.TrimSpace(a.Note)); n != "" {
		w.Why = Text{first(p.Name) + " schreibt: „" + n + "“. " + w.Why.DE, first(p.Name) + " writes: “" + n + "”. " + w.Why.EN}
	}
	for _, t := range append(behind, Text{"Eine Zusage gilt dann fest.", "A yes holds then."}) {
		w.Why.DE, w.Why.EN = w.Why.DE+" "+t.DE, w.Why.EN+" "+t.EN
	}
	return w, nil
}

func (d *Do) recommend(p Person, a Absence, opens bool) (Wait, error) {
	c, err := d.calendar(p)
	if err != nil {
		return Wait{}, err
	}
	a.Days = c.days(a, a.span(d.today()))
	n, at, kind := daysText(a.Days), d.Stretch(a.First, a.Last), kindText[a.Kind]
	w := Wait{ID: a.ID, Kind: "leave", Person: p.ID, Name: p.Name, Page: "/people/" + p.ID}
	w.Title = Text{fmt.Sprintf("%s möchte %s %s (%s)", first(p.Name), at.DE, "Urlaub", n.DE), fmt.Sprintf("%s would like leave %s (%s)", first(p.Name), at.EN, n.EN)}
	if a.Kind != "leave" {
		w.Title = Text{fmt.Sprintf("%s möchte %s frei: %s", first(p.Name), at.DE, kind.DE), fmt.Sprintf("%s would like time off %s: %s", first(p.Name), at.EN, kind.EN)}
	}
	yes := Act{Op: "decideLeave", Label: Text{"Zusagen", "Say yes"}, In: map[string]any{"id": a.ID, "yes": true}}
	no := Act{Op: "decideLeave", Label: Text{"Absagen", "Say no"}, In: map[string]any{"id": a.ID, "yes": false}, Asks: "answer"}
	// Look again: what stood in the way when it was asked may be gone.
	look, lookErr := d.LookAtLeave(Ask{Person: p.ID, Kind: a.Kind, First: a.First, Last: a.Last, Half: a.Half, Part: a.Part, Occasion: a.Occasion, again: a, clear: true})
	if lookErr != nil {
		look = Look{Snags: a.Waits}
	}
	has := func(code string) (Snag, bool) {
		i := slices.IndexFunc(look.Snags, func(s Snag) bool { return s.Code == code })
		if i < 0 {
			return Snag{}, false
		}
		return look.Snags[i], true
	}
	if a.Kind == "education" {
		var team *Snag
		if t, ok := has("team"); ok {
			team = &t
		}
		w.Do, w.Other = &yes, []Act{no}
		w.Why, err = d.adviseCourse(p, a, look, team)
		return w, err
	}
	if t, ok := has("team"); ok {
		de, en := and(t.Who, "und"), and(t.Who, "and")
		w.Why = Text{"Am " + short(t.Day).DE + " sind schon " + de + " weg. Dann wäre zu wenig vom Team da.", en + " are away on " + short(t.Day).EN + " already. Too few of the team would be there."}
		if len(t.Who) == 1 {
			w.Why = Text{"Am " + short(t.Day).DE + " ist schon " + de + " weg. Dann wäre zu wenig vom Team da.", en + " is away on " + short(t.Day).EN + " already. Too few of the team would be there."}
		}
		if len(look.Better) > 0 {
			b := stretch(look.Better[0].From, look.Better[0].To)
			w.Why.DE += " " + strings.ToUpper(b.DE[:1]) + b.DE[1:] + " ginge es."
			w.Why.EN += " " + strings.ToUpper(b.EN[:1]) + b.EN[1:] + " would work."
			w.Do = &Act{Op: "decideLeave", Label: Text{"Andere Tage vorschlagen", "Suggest other days"}, In: map[string]any{"id": a.ID, "yes": false,
				"answer": "In der Zeit sind schon andere aus dem Team weg. " + strings.ToUpper(b.DE[:1]) + b.DE[1:] + " würde es gehen, magst du das nehmen?"}}
			yes.Label = Text{"Trotzdem zusagen", "Say yes anyway"}
			w.Other = []Act{yes, no}
			return w, nil
		}
		w.Why.DE += " Sprecht am besten kurz miteinander."
		w.Why.EN += " Best have a short word with each other."
		w.Do, w.Other = &yes, []Act{no}
		return w, nil
	}
	if _, ok := has("unsure"); ok && a.Kind == "leave" {
		w.Why = Text{"Wie viel Urlaub " + first(p.Name) + " dieses Jahr noch hat, steht hier nicht, denn die Zeit vor dieser App kenne ich nicht.", "How much leave " + first(p.Name) + " still has this year is not in here, as I do not know the time before this app."}
		w.Do, w.Other = &yes, []Act{no}
		if d.By.HR {
			w.Why.DE += " Trag es ein, dann rechne ich."
			w.Why.EN += " Enter it, and I work it out."
			w.Do, w.Other = &Act{Label: Text{"Resturlaub eintragen", "Enter what is left"}, Page: "/people?left=1"}, []Act{yes, no}
		}
		return w, nil
	}
	if f, ok := has("few-days"); ok {
		left := daysText(max(0, f.Left))
		w.Why = Text{fmt.Sprintf("Für %d sind nur noch %s übrig. Den Rest gibt es höchstens unbezahlt.", f.Day.Year(), left.DE), fmt.Sprintf("Only %s are left for %d. The rest could only be unpaid.", left.EN, f.Day.Year())}
		w.Do = &Act{Op: "decideLeave", Label: Text{"Nein, mit Erklärung", "No, with the reason"}, In: map[string]any{"id": a.ID, "yes": false,
			"answer": fmt.Sprintf("Für %d hast du nur noch %s Urlaub. Magst du es kürzer planen, oder brauchst du den Rest unbezahlt?", f.Day.Year(), left.DE)}}
		yes.Label = Text{"Trotzdem zusagen", "Say yes anyway"}
		w.Other = []Act{yes}
		return w, nil
	}
	if f, ok := has("few-hours"); ok && look.Says != nil {
		w.Why = Text{look.Says.DE + " Die fehlenden " + clock(f.Lack) + " müsste " + first(p.Name) + " nacharbeiten.", look.Says.EN + " " + first(p.Name) + " would have to make up for the missing " + clock(f.Lack) + "."}
		w.Do = &Act{Op: "decideLeave", Label: Text{"Nein, mit Erklärung", "No, with the reason"}, In: map[string]any{"id": a.ID, "yes": false,
			"answer": fmt.Sprintf("Für so viele Tage reichen deine Überstunden nicht, es fehlen %s. Magst du es kürzer planen oder für den Rest Urlaub nehmen?", clock(f.Lack))}}
		yes.Label = Text{"Trotzdem zusagen", "Say yes anyway"}
		w.Other = []Act{yes}
		return w, nil
	}
	w.Do, w.Other = &yes, []Act{no}
	if opens {
		w.Why = Text{"Die Tage sind da. Such am besten gleich, wer einspringt, dann geht es.", "The days are there. Best look right away for who can step in, then it works."}
	} else if _, ok := has("soon"); ok {
		w.Why = Text{"Das ist kurzfristig, aber die Tage sind da und das Team ist besetzt. Ich würde zusagen.", "It is short notice, but the days are there and enough of the team stays. I would say yes."}
	} else if _, ok := has("ask"); ok {
		w.Why = Text{"Das Team ist besetzt. Darüber entscheidet bei euch immer ein Mensch.", "Enough of the team stays. A person always decides on this here."}
	} else {
		w.Why = Text{"Jetzt spricht nichts mehr dagegen: Die Tage sind da, und das Team ist besetzt.", "Nothing speaks against it any more: the days are there and enough of the team stays."}
	}
	return w, nil
}

func (d *Do) waitPapers() ([]Wait, error) {
	out := []Wait{}
	mine, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE state = 'sent' AND (person = ? OR on_paper = 1) ORDER BY sent`, d.By.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range mine {
		page := "/papers/" + x.ID
		switch {
		case x.Person == d.By.ID && x.Kind == "raise":
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Title: Text{"Du bekommst mehr Gehalt", "Your pay goes up"},
				Why: Text{"Wie viel und ab wann, steht in deinem Brief.", "How much and from when is in your letter."}, Do: &Act{Label: Text{"Lesen", "Read it"}, Page: page}, Page: page})
		case x.Kind == "reference" && x.Person == d.By.ID:
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Title: Text{"Dein Zeugnis ist zum Lesen da", "Your reference is here to read"},
				Why: Text{"Das Original bekommst du auf Papier, von Hand unterschrieben. Stimmt etwas nicht, sag es vorher.", "You get the original on paper, signed by hand. If something is wrong, say so before."}, Do: &Act{Label: Text{"Lesen", "Read it"}, Page: page}, Page: page})
		case x.Kind == "reference":
			n := d.Name(x.Person)
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Name: n, Title: Text{"Hat " + n + " das Zeugnis auf Papier?", "Does " + n + " have the reference on paper?"},
				Why: Text{"Es zählt erst ausgedruckt und von Hand unterschrieben.", "It only counts printed and signed by hand."},
				Do:  &Act{Op: "agreePaper", Label: Text{"Ja, übergeben", "Yes, handed over"}, In: map[string]any{"id": x.ID}}, Page: page})
		case x.Person == d.By.ID && !x.OnPaper:
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Title: Text{x.Title + " liegt für dich bereit", x.Title + " is ready for you"},
				Why: Text{"Lies ihn in Ruhe. Mit deinem Ja gilt er, und du findest ihn immer in deiner Akte.", "Take your time to read it. Your yes makes it hold, and it stays in your file."}, Do: &Act{Label: Text{"Lesen", "Read it"}, Page: page}, Page: page})
		case x.Person == d.By.ID:
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Title: Text{x.Title + " braucht deine Unterschrift auf Papier", x.Title + " needs your signature on paper"},
				Why: d.HandWhy(x, true), Do: &Act{Label: Text{"Lesen und drucken", "Read and print"}, Page: page}, Page: page})
		case d.By.HR && x.OnPaper:
			p, err := d.person(x.Person)
			if err != nil {
				return nil, err
			}
			out = append(out, Wait{ID: x.ID, Kind: "paper", Person: x.Person, Name: p.Name, Due: p.Start, Title: Text{"Ist der Vertrag mit " + p.Name + " unterschrieben?", "Is the contract with " + p.Name + " signed?"},
				Why: d.HandWhy(x, false),
				Do:  &Act{Op: "agreePaper", Label: Text{"Ja, von allen", "Yes, by everyone"}, In: map[string]any{"id": x.ID}}, Page: page})
		}
	}
	return out, nil
}

// StepText is what a step says, by its key.
var StepText = map[string]struct{ Title, Why Text }{
	"in/contract":         {Text{"Vertrag schicken", "Send the contract"}, Text{"Der Entwurf ist fertig ausgefüllt. Name, Gehalt und Arbeitszeit müssen am ersten Tag schriftlich vorliegen.", "The draft is filled in. Name, pay and hours have to be there in writing on the first day."}},
	"in/facts":            {Text{"Angaben für das Gehalt eintragen", "Enter what the pay needs"}, Text{"Bankverbindung, Steuernummer, Sozialversicherungsnummer und Krankenkasse. Ohne sie gibt es kein pünktliches Gehalt.", "Bank account, tax number, social security number and health insurance. Without them the pay is late."}},
	"in/payroll":          {Text{"Bei der Lohnabrechnung anmelden", "Register with the payroll"}, Text{"Das Steuerbüro meldet neue Leute bei der Sozialversicherung an. In Gastronomie, Bau und einigen anderen Branchen muss das vor der ersten Stunde sein.", "The tax adviser registers new people with social security. In catering, construction and some other trades that has to be before the first hour."}},
	"in/account":          {Text{"Konto anlegen", "Create the account"}, Text{"Damit am ersten Tag alle Apps da sind. Die Einladung geht an die private Adresse.", "So every app is there on the first day. The invitation goes to the private address."}},
	"in/computer":         {Text{"Computer vorbereiten", "Prepare a computer"}, Text{"Beim ersten Anmelden richtet er sich selbst ein.", "It sets itself up at the first sign-in."}},
	"in/firstday":         {Text{"Den ersten Tag planen", "Plan the first day"}, Text{"Wer holt ab, wer zeigt alles, was gibt es zu tun? Eine Stunde Vorbereitung entscheidet, wie jemand ankommt.", "Who picks them up, who shows them around, what is there to do? An hour of preparation decides how someone arrives."}},
	"in/chamber":          {Text{"Ausbildung bei der Kammer eintragen lassen", "Register the apprenticeship with the chamber"}, Text{"Schick der Kammer den Vertrag und den Ausbildungsplan, am besten gleich nach dem Unterschreiben. Ohne den Eintrag gibt es später keine Prüfung.", "Send the chamber the contract and the training plan, best right after signing. Without it there is no exam later."}},
	"in/health":           {Text{"Ärztliche Bescheinigung zeigen lassen", "Ask for the doctor's certificate"}, Text{"Wer noch keine 18 ist, darf erst anfangen, wenn die Bescheinigung über die erste Untersuchung da ist. Sie darf höchstens 14 Monate alt sein.", "Nobody under 18 may start before the certificate of the first examination is there. It may be 14 months old at most."}},
	"in/hello":            {Text{"Dem Team Bescheid sagen", "Tell the team"}, Text{"Ich sage am Tag vorher allen im Team Bescheid.", "I tell everyone in the team the day before."}},
	"in/trial":            {Text{"Über die Probezeit sprechen", "Talk about the trial period"}, Text{"Die Probezeit endet in einem Monat. Danach gelten längere Fristen, also sprecht vorher miteinander.", "The trial period ends in a month. Longer notice holds after it, so talk before."}},
	"in/atonce":           {Text{"Vor der ersten Stunde anmelden", "Register before the first hour"}, Text{"In eurer Branche muss die Sofortmeldung bei der Rentenversicherung sein, bevor die Arbeit beginnt. Frag das Lohnbüro kurz, ob sie raus ist. Der Zoll prüft genau das.", "In your trade the immediate registration has to be with the pension insurance before work begins. Ask the payroll office whether it went out. Customs checks exactly that."}},
	"in/things":           {Text{"Schlüssel und Kleidung ausgeben", "Hand out keys and clothes"}, Text{"Mit einem Klick steht in der Akte, wer was hat.", "One press, and the file says who has what."}},
	"out/permit":          {Text{"Der Ausländerbehörde Bescheid geben", "Tell the immigration office"}, Text{"Die Erlaubnis gilt für die Arbeit bei euch, und die endet früher als geplant. Dafür habt ihr vier Wochen. Ein kurzer Brief oder eine Mail genügt.", "The permit is for the work here, and that ends earlier than planned. You have four weeks. A short letter or mail is enough."}},
	"out/notice":          {Text{"Kündigung oder Vereinbarung ablegen", "File the notice or agreement"}, Text{"Sie gilt nur auf Papier mit Unterschrift. Heb das Original auf.", "It only holds on paper with a signature. Keep the original."}},
	"out/leave":           {Text{"Resturlaub planen", "Plan the leave that is left"}, Text{"Was bis zum letzten Tag nicht genommen wird, muss ausgezahlt werden.", "What is not taken by the last day has to be paid out."}},
	"out/account":         {Text{"Konto zum letzten Tag schließen", "Close the account on the last day"}, Text{"Die Plattform sperrt es dann von selbst, übergibt Dateien und sperrt den Computer.", "The platform then locks it by itself, hands over files and locks the computer."}},
	"out/handover":        {Text{"Aufgaben übergeben", "Hand over the work"}, Text{"Wer übernimmt was? Am besten, solange man noch fragen kann.", "Who takes over what? Best while one can still ask."}},
	"out/reference":       {Text{"Zeugnis schreiben", "Write the reference"}, Text{"Darauf gibt es einen Anspruch. Ich kann einen Entwurf machen.", "They have a right to it. I can draft one."}},
	"out/computer":        {Text{"Computer und Schlüssel zurücknehmen", "Take back computer and keys"}, Text{"Am letzten Tag, damit nichts hinterhergeschickt werden muss.", "On the last day, so nothing has to be sent after."}},
	"reference/tasks":     {Text{"Welche Aufgaben gehören ins Zeugnis?", "Which tasks belong into the reference?"}, Text{"Zähl die wichtigsten auf, Stichworte reichen. Was du schreibst, kommt in den Entwurf, und wer sich um Personal kümmert, liest ihn vorher.", "Name the main ones, a few words will do. What you write goes into the draft, and who looks after people reads it first."}},
	"reference/judgement": {Text{"Wie war die Arbeit? Das kommt ins Zeugnis", "How was the work? It goes into the reference"}, Text{"Was ist gut gelungen, und wie war der Umgang im Team? Es muss wahr und wohlwollend sein. Was du schreibst, kommt in den Entwurf, und wer sich um Personal kümmert, liest ihn vorher.", "What went well, and how was it to work together? It has to be true and kind. What you write goes into the draft, and who looks after people reads it first."}},
	"out/team":            {Text{"Festlegen, wer das Team danach leitet", "Settle who leads the team afterwards"}, Text{}},
	"out/payroll":         {Text{"Bei der Lohnabrechnung abmelden", "Sign off with the payroll"}, Text{"Das Steuerbüro braucht den letzten Tag und den Resturlaub.", "The tax adviser needs the last day and the leave that is left."}},
}

// waitSteps are the steps that are due. The leave of who goes comes two months
// before the last day, while there are days left to take it on. The first day of somebody new comes two
// weeks ahead, with everything a lead has to do for it, while a plan can change.
func (d *Do) waitSteps() ([]Wait, error) {
	steps, err := list(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE done = '' AND plan <> 'family' AND who <> 'app' AND (due = '' OR due <= ?1 OR plan = 'reference' OR key = 'firstday' AND person IN (SELECT id FROM people WHERE start <= ?2)
		OR key = 'leave' AND plan = 'out' AND person IN (SELECT id FROM people WHERE end <> '' AND end <= ?3)) ORDER BY due, pos`, d.today().Add(2), d.today().Add(14), d.today().Add(60))
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, s := range steps {
		p, err := d.person(s.Person)
		if err != nil {
			return nil, err
		}
		if !d.mine(s, p) || s.Said == asked && !d.By.Admin || s.Key == "account" && s.Plan == "in" && p.Sub != "" {
			continue
		}
		w := Wait{ID: s.ID, Kind: "step", Person: p.ID, Name: p.Name, Due: s.Due, law: s.Key == "chamber" || s.Key == "health", Page: "/people/" + p.ID}
		done := Act{Op: "tickStep", Label: Text{"Erledigt", "Done"}, In: map[string]any{"id": s.ID}}
		w.Title, w.Why = s.words()
		if s.Who != "person" {
			w.Title = Text{p.Name + ": " + w.Title.DE, p.Name + ": " + w.Title.EN}
		}
		switch s.Plan + "/" + s.Key {
		case "in/contract":
			w.Do = &Act{Op: "draftContract", Label: Text{"Entwurf ansehen", "See the draft"}, In: map[string]any{"person": p.ID}}
			w.Other, w.Due, w.law = []Act{done}, p.Start, true // sending it may wait, having it may not
			c, sent, err := d.lies(p.ID)
			if err != nil {
				return nil, err
			}
			if sent {
				// It lies with them now, see asked. It comes back only when nothing happens.
				at, _ := time.Parse(time.RFC3339, c.Sent)
				if c.OnPaper || d.Now.Sub(at) < 3*24*time.Hour && d.today().Before(p.Start.Add(-2)) {
					continue
				}
				w.Title = Text{p.Name + " hat dem Vertrag noch nicht zugestimmt", p.Name + " has not agreed to the contract yet"}
				w.Why = Text{"Er ging am " + short(civil.On(at)).DE + " raus. Am ersten Tag müssen Name, Gehalt und Arbeitszeit schriftlich vorliegen. Vielleicht ist die Mail untergegangen.", "It went out on " + short(civil.On(at)).EN + ". On the first day name, pay and hours have to be there in writing. Perhaps the mail got lost."}
				w.Do, w.Page = &Act{Op: "sendPaper", Label: Text{"Noch einmal schicken", "Send it again"}, In: map[string]any{"id": c.ID}}, "/papers/"+c.ID
			}
		case "in/facts":
			w.Do, w.Page = &Act{Label: Text{"Eintragen", "Enter them"}, Page: "/people/me/pay"}, "/people/me/pay"
		case "in/account":
			w.Do = &Act{Op: "openAccount", Label: Text{"Konto anlegen und einladen", "Create the account and invite"}, In: map[string]any{"person": p.ID}}
			w.Other = []Act{done}
		case "in/payroll", "out/payroll":
			w.Do = &Act{Op: "tellPayroll", Label: Text{"Dem Lohnbüro schicken", "Send to the payroll office"}, In: map[string]any{"person": p.ID}}
			w.Other = []Act{done}
		case "out/notice":
			w.Do = &Act{Label: Text{"Zur Akte", "To the file"}, Page: w.Page}
			w.Other = []Act{done}
		case "out/account":
			w.Do = &Act{Op: "closeAccount", Label: Text{"Zum letzten Tag schließen", "Close on the last day"}, In: map[string]any{"person": p.ID}}
			w.Other = []Act{done}
		case "out/leave":
			if ok, err := d.waitLastLeave(&w, p); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
			w.Other = []Act{done}
		case "out/team":
			if ok, err := d.waitTeamless(&w, p); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		case "in/firstday":
			if d.today().After(p.Start) {
				continue // it was
			}
			w.Do = &done
			if err := d.welcome(&w, p); err != nil {
				return nil, err
			}
		case "out/reference":
			w.Do = &Act{Op: "draftReference", Label: Text{"Entwurf machen", "Draft it"}, In: map[string]any{"person": p.ID}}
			w.Other = []Act{done}
		case "reference/tasks", "reference/judgement":
			w.Do, w.Page = &Act{Op: "tickStep", Label: Text{"Antworten", "Answer"}, In: done.In, Asks: "said"}, ""
		case "in/things", "out/computer":
			w.Do = &done
			if err := d.handing(&w, p, s.Plan); err != nil {
				return nil, err
			}
		default:
			w.Do = &done
		}
		if s.Plan == "out" && s.Key != "team" && s.Key != "leave" && !p.End.IsZero() {
			w.Why = also(d.goes(p), w.Why)
		}
		out = append(out, w)
	}
	return out, nil
}

// brief is the beginning of a text on one line, cut between words.
func brief(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	s = string(r[:n])
	return s[:max(strings.LastIndexByte(s, ' '), 1)] + " …"
}

func (d *Do) waitApplicants() ([]Wait, error) {
	jobs, err := d.Jobs()
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, j := range jobs {
		if !d.fills(j) {
			continue
		}
		if j.State == "draft" && (j.Asked != "" && d.By.HR || j.Asked == "" && j.Lead == d.By.ID) { // the other's is with them
			w, err := d.waitJob(j)
			if err != nil {
				return nil, err
			}
			out = append(out, w)
		}
		l, err := d.Applicants(j.ID)
		if err != nil {
			return nil, err
		}
		fresh, long, waiting, gone := 0, 0, 0, civil.Date{}
		for _, a := range l {
			if a.Stage != "no" && a.Stage != "hired" {
				waiting, gone = waiting+1, a.GoneOn
			}
			meet, dated := d.waitMeet(j, a)
			out = append(out, meet...)
			if a.Wrote != "" {
				said, _, err := one(d, text, `SELECT words FROM remarks WHERE applicant = ? AND by = 'applicant' AND mail = 1 ORDER BY rid DESC LIMIT 1`, a.ID)
				if err != nil {
					return nil, err
				}
				out = append(out, Wait{ID: "wrote-" + a.ID, Kind: "applicants", Title: Text{a.Name + " hat geantwortet", a.Name + " has answered"}, Why: Text{"„" + brief(said, 160) + "“", "“" + brief(said, 160) + "”"},
					Do: &Act{Label: Text{"Lesen", "Read it"}, Page: "/applicants/" + a.ID}, Page: "/applicants/" + a.ID})
				continue
			}
			if a.Lost != "" {
				out = append(out, Wait{ID: "lost-" + a.ID, Kind: "applicants", Title: Text{"Die Mail an " + a.Name + " kam nicht an", "The mail to " + a.Name + " did not arrive"},
					Why: Text{"Unter " + a.Mail + " nimmt niemand Post an, oft ist es ein Tippfehler. " + First(a.Name) + " weiß also noch nichts von euch.", "Nobody takes mail at " + a.Mail + ", often it is a typo. So " + First(a.Name) + " has not heard from you yet."},
					Do:  &Act{Label: Text{"Ansehen", "See to it"}, Page: "/applicants/" + a.ID}, Page: "/applicants/" + a.ID})
				continue
			}
			if a.Stage == "new" {
				fresh++
			} else if a.Fair != nil && !dated {
				long++
			}
		}
		title, page := j.name(), "/jobs/"+j.ID
		open := &Act{Label: Text{"Ansehen", "Look at them"}, Page: page}
		if j.State == "closed" {
			if waiting > 0 && !gone.IsZero() {
				t := Text{fmt.Sprintf("%d Menschen haben noch keine Antwort (%s)", waiting, title), fmt.Sprintf("%d people have not heard from you yet (%s)", waiting, title)}
				if waiting == 1 {
					t = Text{"Ein Mensch hat noch keine Antwort (" + title + ")", "One person has not heard from you yet (" + title + ")"}
				}
				out = append(out, Wait{ID: "unanswered-" + j.ID, Kind: "applicants", Title: t, Why: Text{"Die Stelle ist geschlossen, ein kurzes Wort genügt. Am " + short(gone).DE + " lösche ich, was sie geschickt haben.", "The job is closed, a short word is enough. On " + short(gone).EN + " I delete what they sent."}, Do: open, Page: page})
			}
			continue
		}
		if fresh > 0 {
			t := Text{fmt.Sprintf("%d neue Bewerbungen für %s", fresh, title), fmt.Sprintf("%d new applications for %s", fresh, title)}
			if fresh == 1 {
				t = Text{"Eine neue Bewerbung für " + title, "A new application for " + title}
			}
			out = append(out, Wait{ID: "new-" + j.ID, Kind: "applicants", Title: t, Why: Text{"Zu jeder steht dabei, was sie zu euren Anforderungen sagt. Gute Leute sagen schnell woanders zu.", "Each shows what it says about what you ask for. Good people soon say yes elsewhere."}, Do: open, Page: page})
		}
		if long > 0 {
			t := Text{fmt.Sprintf("%d Menschen warten seit über einer Woche auf eine Antwort (%s)", long, title), fmt.Sprintf("%d people have been waiting for an answer for over a week (%s)", long, title)}
			if long == 1 {
				t = Text{"Jemand wartet seit über einer Woche auf eine Antwort (" + title + ")", "Someone has been waiting for an answer for over a week (" + title + ")"}
			}
			out = append(out, Wait{ID: "long-" + j.ID, Kind: "applicants", Title: t, Why: Text{"Ein kurzer Zwischenstand reicht oft schon.", "A short word on where things stand is often enough."}, Do: open, Page: page})
		}
	}
	return out, nil
}

// waitJob is a lead who needs somebody: the ad is written and waits for a yes. Or the lead has it already, and it
// waits for them.
func (d *Do) waitJob(j Job) (Wait, error) {
	w := Wait{ID: "wanted-" + j.ID, Kind: "applicants", Title: Text{cmp.Or(j.Asks, "Eine Leitung") + " sucht jemanden: " + j.name(), cmp.Or(j.Asks, "A lead") + " needs somebody: " + j.name()}, Page: "/jobs/" + j.ID, Due: j.Start,
		Do: &Act{Op: "openJob", Label: Text{"Veröffentlichen", "Publish it"}, In: map[string]any{"id": j.ID}}, Other: []Act{{Label: Text{"Anzeige lesen", "Read the ad"}, Page: "/jobs/" + j.ID}, {Op: "closeJob", Label: Text{"Gerade nicht", "Not now"}, In: map[string]any{"id": j.ID}}}}
	if j.Asked == "" {
		w.ID, w.Title, w.Later = "ad-"+j.ID, Text{"Die Anzeige für " + j.name() + " ist noch nicht draußen", "The ad for " + j.name() + " is not out yet"}, true
		p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE lead = ? AND team = ? AND end >= ? AND aside = 0 ORDER BY end LIMIT 1`, d.By.ID, j.Team, d.today())
		if err != nil {
			return w, err
		}
		if ok { // it is their place that has to be filled
			goes := d.goes(p)
			w.Later, w.Why = false, Text{goes.DE + " ", goes.EN + " "}
		}
	}
	facts := j.Facts(d.today())
	if facts.DE != "" && j.Asked != "" { // who fills it knows them
		w.Why.DE, w.Why.EN = w.Why.DE+strings.ToUpper(facts.DE[:1])+facts.DE[1:]+". ", w.Why.EN+strings.ToUpper(facts.EN[:1])+facts.EN[1:]+". "
	}
	same, err := d.running(j)
	if err != nil {
		return w, err
	}
	if same.DE != "" {
		w.Why.DE, w.Why.EN = w.Why.DE+same.DE+" ", w.Why.EN+same.EN+" "
	}
	if len(j.Notes) > 0 || strings.TrimSpace(j.Words) == "" { // first what is missing in it
		w.Do, w.Other = &Act{Label: Text{"Ansehen", "Have a look"}, Page: w.Page}, w.Other[1:]
		if len(j.Notes) > 0 {
			w.Why.DE, w.Why.EN = w.Why.DE+j.Notes[0].Says.DE+" ", w.Why.EN+j.Notes[0].Says.EN+" "
		}
		w.Why.DE += "Danach kann die Anzeige ins Internet."
		w.Why.EN += "After that the ad can go on the internet."
		return w, nil
	}
	w.Why.DE += "Die Anzeige ist fertig. Mit deinem Ja steht sie im Internet, vorher sieht sie dort niemand."
	w.Why.EN += "The ad is written. With your yes it is on the internet, before that nobody sees it there."
	return w, nil
}

func (d *Do) waitDays() ([]Wait, error) {
	if d.By.ID == "" {
		return nil, nil
	}
	p, err := d.person(d.By.ID)
	if err != nil || p.Start.IsZero() || p.Stage(d.today()) != "here" {
		return nil, err
	}
	s, err := d.Days(p.ID, civil.Span{From: d.today().Add(-365), To: d.today().Add(-1)}, nil) // as far as a yes reaches
	if err != nil || s.Open == 0 {
		return nil, err
	}
	if w := forgotWait(s); w != nil {
		return []Wait{*w}, nil
	}
	t := Text{fmt.Sprintf("%d Tage sind noch offen", s.Open), fmt.Sprintf("%d days are still open", s.Open)}
	why := Text{"Ich habe sie so ausgefüllt, wie deine Tage sonst sind. Schau kurz drüber, dann zählen sie.", "I filled them in the way your days usually are. Have a quick look, then they count."}
	if s.Open == 1 {
		t = Text{"Ein Tag ist noch offen", "One day is still open"}
		why = Text{"Ich habe ihn so ausgefüllt, wie deine Tage sonst sind. Schau kurz drüber, dann zählt er.", "I filled it in the way your days usually are. Have a quick look, then it counts."}
	}
	for _, x := range s.Days {
		if x.Running && x.State == "open" && x.Proposed != nil {
			end := hhmm(x.Proposed.Work[len(x.Proposed.Work)-1].To)
			why = Text{why.DE + " Am " + short(x.Day).DE + " hast du dich nicht abgemeldet, da habe ich " + end + " Uhr eingesetzt.", why.EN + " On " + short(x.Day).EN + " you did not clock out, so I put in " + end + "."}
		}
	}
	why = also(why, books(s.Days))
	return []Wait{{ID: "days", Kind: "days", Person: p.ID, Title: t, Why: why,
		Do: &Act{Label: Text{"Ansehen", "Have a look"}, Page: "/time"}, Other: []Act{{Op: "confirmDays", Label: Text{"Stimmt so", "That is right"}}}, Page: "/time"}}, nil
}

// books names the projects a yes to the proposals of some days would put time on, as somebody may be billed for it.
func books(l []Day) Text {
	ids, name, sum := []string{}, map[string]string{}, map[string]int{}
	for _, x := range l {
		if x.Proposed == nil {
			continue
		}
		for _, b := range x.Proposed.Lines {
			if b.From == "" { // it stands there already
				continue
			}
			if sum[b.Project] == 0 {
				ids, name[b.Project] = append(ids, b.Project), b.Name
			}
			sum[b.Project] += b.Minutes
		}
	}
	if len(ids) == 0 {
		return Text{}
	}
	de, en := []string{}, []string{}
	for _, id := range ids {
		de, en = append(de, clock(sum[id])+" auf „"+name[id]+"“"), append(en, clock(sum[id])+" on “"+name[id]+"”")
	}
	return Text{"Mit deinem Ja stehen " + and(de, "und") + ", wie an den meisten deiner Tage.", "With your yes " + and(en, "and") + " are booked, as on most of your days."}
}

// waitPeople is what only concerns who looks after people.
func (d *Do) waitPeople() ([]Wait, error) {
	out := []Wait{}
	if !d.By.HR {
		return out, nil
	}
	today := d.today()
	// A month to hand over: the one behind, or this one in its last days.
	month := today.MonthStart().AddMonths(-1)
	if today.MonthEnd().Sub(today) <= 4 {
		month = today.MonthStart()
	}
	began, _, err := one(d, text, `SELECT coalesce(min(time_from), '') FROM people WHERE time_from <> ''`)
	if err != nil {
		return nil, err
	}
	_, sent, err := one(d, text, `SELECT month FROM months WHERE month = ?`, month)
	if err != nil {
		return nil, err
	}
	if !sent && began != "" && began <= month.MonthEnd().String() {
		m, err := d.Month(month)
		if err != nil {
			return nil, err
		}
		name := monthName(month)
		why := Text{"Stunden, Urlaub und Krankheit sind zusammengerechnet, es ist nichts mehr offen.", "Hours, leave and sickness are added up, nothing is open."}
		if n := len(m.Open); n > 0 {
			why = Text{fmt.Sprintf("Stunden, Urlaub und Krankheit sind zusammengerechnet. %d Punkte fehlen noch, sie stehen dabei.", n), fmt.Sprintf("Hours, leave and sickness are added up. %d things are missing, they are listed.", n)}
			if n == 1 {
				why = Text{"Stunden, Urlaub und Krankheit sind zusammengerechnet. Ein Punkt fehlt noch, er steht dabei.", "Hours, leave and sickness are added up. One thing is missing, it is listed."}
			}
		}
		page := "/payroll/" + month.String()[:7]
		out = append(out, Wait{ID: "month-" + month.String()[:7], Kind: "month", Title: Text{name.DE + " an die Lohnabrechnung geben", "Hand " + name.EN + " to the payroll"}, Why: why, Do: &Act{Label: Text{"Prüfen und übergeben", "Check and hand over"}, Page: page}, Page: page})
	}
	back, err := d.ReturnTalks()
	if err != nil {
		return nil, err
	}
	for _, r := range back {
		if _, offered, err := one(d, text, `SELECT key FROM notes WHERE key = ?`, "bem-"+r.Person+"-"+r.Since.String()[:7]); err != nil {
			return nil, err
		} else if offered {
			continue
		}
		out = append(out, Wait{ID: "bem-" + r.Person, Kind: "return", Person: r.Person, Name: r.Name, Page: "/people/" + r.Person,
			Title: Text{r.Name + " Hilfe bei der Rückkehr anbieten", "Offer " + r.Name + " help with coming back"},
			Why:   Text{"Wer in zwölf Monaten länger als sechs Wochen krank war, dem muss die Firma ein Gespräch anbieten. Annehmen ist freiwillig. Den Brief habe ich entworfen.", "Whoever was sick for more than six weeks in twelve months has to be offered a talk. Taking it is up to them. I drafted the letter."},
			Do:    &Act{Op: "offerReturnTalk", Label: Text{"Brief ansehen", "See the letter"}, In: map[string]any{"person": r.Person}}})
	}
	ends, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE end >= ? AND end <= ? AND id IN (SELECT person FROM terms t WHERE until = people.end) AND id NOT IN (SELECT person FROM steps WHERE plan = 'out')`, today, today.Add(95))
	if err != nil {
		return nil, err
	}
	for _, p := range ends {
		out = append(out, Wait{ID: "term-" + p.ID, Kind: "term", Person: p.ID, Name: p.Name, Due: p.End, Page: "/people/" + p.ID,
			Title: Text{"Der Vertrag mit " + p.Name + " endet am " + german(p.End), "The contract with " + p.Name + " ends on " + short(p.End).EN},
			Why:   Text{"Soll " + first(p.Name) + " bleiben, braucht es vorher einen neuen Vertrag auf Papier. Wer danach einfach weiterarbeitet, ist unbefristet angestellt.", "If " + first(p.Name) + " is to stay, there has to be a new contract on paper before. Whoever just keeps working is employed for good."},
			Do:    &Act{Label: Text{"Verlängern oder unbefristet anstellen", "Extend, or make it permanent"}, Page: "/people/" + p.ID + "/terms"},
			Other: []Act{{Op: "endJob", Label: Text{"Er läuft aus", "Let it end"}, In: map[string]any{"person": p.ID, "last": p.End}}}})
	}
	return out, nil
}

var monthsDE = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// MonthOf names a month the way a person writes it, from 2026-11.
func MonthOf(at string) Text {
	d, err := civil.Parse(at + "-01")
	if err != nil {
		return Text{at, at}
	}
	n := monthName(d)
	return Text{n.DE + " " + at[:4], n.EN + " " + at[:4]}
}

func monthName(d civil.Date) Text { return Text{monthsDE[d.Month()-1], d.Month().String()} }

// OfferReturnTalk writes the letter the law asks for and notes that it was
// offered (section 167 (2) SGB IX).
func (d *Do) OfferReturnTalk(person string) (Paper, error) {
	if !d.By.HR {
		return Paper{}, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return Paper{}, err
	}
	s, err := d.Settings()
	if err != nil {
		return Paper{}, err
	}
	l, err := d.ReturnTalks()
	if err != nil {
		return Paper{}, err
	}
	i := slices.IndexFunc(l, func(r ReturnTalk) bool { return r.Person == person })
	if i < 0 {
		return Paper{}, fault(409, "not-needed", Text{"Das ist gerade nicht nötig.", "There is no need right now."}, Text{p.Name + " war in den letzten zwölf Monaten nicht länger als sechs Wochen krank.", p.Name + " was not sick for more than six weeks in the last twelve months."}, Text{"Ein Gespräch könnt ihr trotzdem jederzeit führen.", "You can still talk any time."}, "")
	}
	words := "# Einladung zu einem Gespräch\n\nHallo " + first(p.Name) + ",\n\ndu warst in den letzten zwölf Monaten länger als sechs Wochen krank. Wir möchten mit dir überlegen, wie wir dir helfen können, gesund zu bleiben und gut zu arbeiten. Das Gesetz nennt das betriebliches Eingliederungsmanagement.\n\n**Das Gespräch ist freiwillig.** Wenn du es nicht möchtest, entstehen dir daraus keine Nachteile. Du kannst jederzeit wieder absagen.\n\n**Worum es geht:** ob etwas an der Arbeit zur Krankheit beigetragen hat, und was helfen könnte, zum Beispiel andere Aufgaben, andere Zeiten, ein anderer Arbeitsplatz oder Unterstützung der Krankenkasse oder Rentenversicherung.\n\n**Wer dabei ist:** du und wer sich bei uns um Personal kümmert. Du darfst eine Person deines Vertrauens mitbringen, und wenn du möchtest, holen wir eine Betriebsärztin oder einen Betriebsarzt dazu.\n\n**Deine Daten:** Wir halten nur fest, dass wir das Gespräch angeboten haben, wie du geantwortet hast und welche Schritte wir vereinbaren. Welche Krankheit du hast, musst du nicht sagen. Alles liegt getrennt von deiner Personalakte und wird drei Jahre nach dem Ende gelöscht.\n\nSag uns bitte in den nächsten zwei Wochen, ob du das Gespräch möchtest.\n\n" + s.Company + "\n"
	c, err := d.KeepPaper(Paper{Person: p.ID, Kind: "letter", Title: "Einladung zum Rückkehrgespräch", Words: words, Seen: true})
	if err != nil {
		return c, err
	}
	return c, d.note(Note{Key: "bem-" + p.ID + "-" + l[i].Since.String()[:7], Kind: "return", About: p.ID, Words: Text{"Rückkehrgespräch für " + p.Name + " vorbereitet", "Prepared the talk with " + p.Name}})
}

// waitSetup asks for what the app cannot work out by itself: who the company
// is, and since when people with an account work here.
func (d *Do) waitSetup() ([]Wait, error) {
	if !d.By.HR || d.By.App {
		return nil, nil
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	if s.Company == "" || s.Street == "" || s.Town == "" {
		title := Text{"Wie heißt eure Firma, und wo sitzt sie?", "What is your company called, and where is it?"}
		if s.Company != "" {
			title = Text{"Wo sitzt " + s.Company + "?", "Where is " + s.Company + "?"}
		}
		out = append(out, Wait{ID: "setup-company", Kind: "setup", Title: title,
			Why: Text{"Name und Anschrift stehen in jedem Vertrag, und das Bundesland entscheidet über die Feiertage.", "Name and address stand in every contract, and the state decides on the public holidays."},
			Do:  &Act{Label: Text{"Eintragen", "Enter it"}, Page: "/settings#company"}})
	}
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start = '' AND active = 1 AND aside = 0 ORDER BY name`)
	if err != nil {
		return out, err
	}
	some := func(l []Person) string {
		names := make([]string, 0, 3)
		for _, p := range l[:min(3, len(l))] {
			names = append(names, p.Name)
		}
		return join(names)
	}
	left, err := d.Unsure()
	if err != nil {
		return out, err
	}
	if len(left) > 0 {
		w := Wait{ID: "setup-left", Kind: "setup", Later: true, Title: Text{fmt.Sprintf("Wie viel Urlaub haben diese %d noch?", len(left)), fmt.Sprintf("How much leave do these %d still have?", len(left))},
			Why: Text{"Zum Beispiel " + some(left) + ". Sie waren schon vor dieser App da, und was sie dieses Jahr schon genommen haben, weiß ich nicht. Bis dahin entscheidet über jeden Wunsch ein Mensch.", some(left) + ", for example. They were here before this app, and I do not know what they have taken this year. Until then a person decides on every wish."},
			Do:  &Act{Label: Text{"Resturlaub eintragen", "Enter what is left"}, Page: "/people?left=1"}}
		if len(left) == 1 {
			w.Title = Text{"Wie viel Urlaub hat " + left[0].Name + " noch?", "How much leave does " + left[0].Name + " still have?"}
			w.Why = Text{"Was vor dieser App schon genommen war, weiß ich nicht. Bis dahin entscheidet über jeden Wunsch ein Mensch.", "I do not know what was taken before this app. Until then a person decides on every wish."}
		}
		out = append(out, w)
	}
	if len(l) == 0 {
		return out, nil
	}
	begun, _, err := one(d, count, `SELECT count(*) FROM people WHERE start <> ''`)
	if err != nil {
		return out, err
	}
	w := Wait{ID: "setup-people", Kind: "setup", Later: begun > 0, Title: Text{fmt.Sprintf("Seit wann arbeiten diese %d hier?", len(l)), fmt.Sprintf("Since when do these %d work here?", len(l))},
		Why: Text{some(l) + ". Sie haben ein Konto, aber noch keine Akte. Gib mir eine Liste, etwa die vom Lohnbüro, dann lege ich alle auf einmal an.", some(l) + ". They have an account but no file yet. Give me a list, such as the one from your payroll office, and I open all the files at once."},
		Do:  &Act{Label: Text{"Liste hochladen", "Upload a list"}, Page: "/people?list=1"}, Other: []Act{{Label: Text{"Der Reihe nach eintragen", "Enter one by one"}, Page: "/people?new=1"}}}
	if len(l) == 1 {
		w.Do, w.Other = &w.Other[0], []Act{{Op: "keepAside", Label: Text{"Arbeitet nicht hier", "Does not work here"}, In: map[string]any{"person": l[0].ID, "aside": true}}}
		w.Do.Label = Text{"Eintragen", "Enter it"}
		w.Title = Text{"Seit wann arbeitet " + l[0].Name + " hier?", "Since when does " + l[0].Name + " work here?"}
		w.Why = Text{"Es gibt ein Konto, aber noch keine Akte. Mit erstem Tag und Stunden rechne ich Urlaub und Arbeitszeit von selbst.", "There is an account but no file yet. With a first day and hours I work out leave and working time by myself."}
	}
	return append(out, w), nil
}
