package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// onDay is a day as people say it: today, yesterday, on Tuesday, on 3 March.
func onDay(d, today civil.Date) Text {
	switch n := today.Sub(d); {
	case n == 0:
		return Text{"heute", "today"}
	case n == 1:
		return Text{"gestern", "yesterday"}
	case n > 1 && n < 7:
		return Text{"am " + daysDE[d.Weekday()], "on " + d.Weekday().String()}
	}
	return Text{fmt.Sprintf("am %d. %s", d.Day(), monthName(d).DE), "on " + d.Time().Format("2 January")}
}

// byDay is a last day, with its weekday.
func byDay(d civil.Date) Text {
	return Text{fmt.Sprintf("%s, %d. %s", daysDE[d.Weekday()], d.Day(), monthName(d).DE), d.Time().Format("Monday, 2 January")}
}

// insurerNames are the accident insurers in full, as they stand on a form.
var insurerNames = map[string]string{
	"BGN": "Berufsgenossenschaft Nahrungsmittel und Gastgewerbe (BGN)", "BGHW": "Berufsgenossenschaft Handel und Warenlogistik (BGHW)", "BGW": "Berufsgenossenschaft für Gesundheitsdienst und Wohlfahrtspflege (BGW)",
	"VBG": "Verwaltungs-Berufsgenossenschaft (VBG)", "BG BAU": "Berufsgenossenschaft der Bauwirtschaft (BG BAU)", "BGHM": "Berufsgenossenschaft Holz und Metall (BGHM)",
	"BG Verkehr": "Berufsgenossenschaft Verkehrswirtschaft Post-Logistik Telekommunikation (BG Verkehr)", "BG ETEM": "Berufsgenossenschaft Energie Textil Elektro Medienerzeugnisse (BG ETEM)", "BG RCI": "Berufsgenossenschaft Rohstoffe und chemische Industrie (BG RCI)",
}

// AccidentAsk is one thing that is still open, as one question.
type AccidentAsk struct {
	Field   string           `json:"field" jsonschema:"the input of noteAccident that takes the answer; insurer: accidentInsurer and accidentNumber of keepRules; hours: work of tellDay; file: page says where it is entered"`
	Asks    Text             `json:"asks"`
	Why     Text             `json:"why"`
	Options []AccidentOption `json:"options,omitempty"`
	Many    bool             `json:"many,omitempty" jsonschema:"more than one of the options may be true"`
	Known   string           `json:"known,omitempty" jsonschema:"for the insurer: which one it is, only its number is missing"`
	Page    string           `json:"page,omitempty"`
}

// AccidentOption is one answer to pick.
type AccidentOption struct {
	Key   string `json:"key"`
	Label Text   `json:"label"`
}

// AccidentLine is a line of the report. Open: nobody said it yet.
type AccidentLine struct {
	Label Text `json:"label"`
	Value Text `json:"value"`
	Open  bool `json:"open,omitempty"`
}

// AccidentPaper is a record with what is still open and, once it is needed,
// the report to the accident insurer.
type AccidentPaper struct {
	Accident
	Asks  []AccidentAsk  `json:"asks" jsonschema:"what nobody said yet, the most important first. Ask one at a time, and leave it where they do not know"`
	Lines []AccidentLine `json:"lines,omitempty" jsonschema:"the report to the accident insurer, as it stands. A person sends it, the app never does"`
	Also  []Text         `json:"also,omitempty" jsonschema:"what else the one who reports it has to know"`
	Says  Text           `json:"says,omitzero" jsonschema:"whose record it is and what to do now, such as which doctor to see, for a lead also who is asked about a sick note after it: say it"`
	Link  *AccidentLink  `json:"link,omitempty" jsonschema:"a sickness after it that nobody asked about yet"`
}

// recordAsks are the parts of the record nobody said.
func recordAsks(a Accident) []AccidentAsk {
	out := []AccidentAsk{}
	add := func(open bool, field string, asks, why Text) {
		if open {
			out = append(out, AccidentAsk{Field: field, Asks: asks, Why: why})
		}
	}
	add(a.Outside && a.Firm == "", "firm", Text{"Für welche Firma war " + a.Name + " da?", "Which company was " + a.Name + " here for?"}, Text{"Diese Firma meldet den Unfall, nicht ihr. Kundschaft und Besuch gehören zu keiner.", "That company reports the accident, not you. Customers and visitors belong to none."})
	add(a.Injury == "", "injury", Text{"Was ist verletzt, und wie?", "What is hurt, and how?"}, Text{"Zum Beispiel: linker Unterarm, verbrannt.", "Such as: left forearm, burnt."})
	add(a.Place == "", "place", Text{"Wo ist es passiert?", "Where did it happen?"}, Text{"Zum Beispiel: Backstube, am Ofen.", "Such as: at the oven."})
	add(a.Minute == nil, "minute", Text{"Um wie viel Uhr ungefähr?", "At about what time?"}, Text{"Ungefähr reicht.", "Roughly is enough."})
	add(a.Aid == "", "aid", Text{"Wer hat geholfen, und wie?", "Who helped, and how?"}, Text{"Auch ein Pflaster zählt, und auch, wer sich selbst geholfen hat.", "A plaster counts, and so does helping oneself."})
	add(a.Witness == "", "witness", Text{"Hat es jemand gesehen?", "Did anybody see it?"}, Text{"Ein Name reicht. „Niemand“ ist auch eine Antwort.", "A name is enough. “Nobody” is an answer too."})
	return out
}

// AccidentPaper opens a record with what is still open. The report is for the
// person and who looks after people: whoever got hurt has a right to what it
// says (section 193 (4) SGB VII, section 6 (1) UVAV).
func (d *Do) AccidentPaper(id string) (AccidentPaper, error) {
	a, err := d.accident(id)
	if err != nil {
		return AccidentPaper{}, err
	}
	out := AccidentPaper{Accident: d.show(a), Asks: []AccidentAsk{}}
	after := Text{}
	if !d.By.HR && a.Person != d.By.ID && len(a.Away) > 0 {
		after = whoSays(a, d.today())
	}
	if out.Closed {
		out.Says = after
		return out, nil
	}
	out.Asks = recordAsks(a)
	if a.Outside {
		if a.Reported.IsZero() {
			out.Says = d.outsideWords(a)
		}
		return out, nil
	}
	if a.Doctor == "" {
		// Section 24 (4) DGUV Vorschrift 1.
		when := Text{"Geht morgen das Arbeiten nicht, oder muss es länger behandelt werden", "If work is not possible tomorrow, or it needs treatment for longer"}
		if len(a.Away) > 0 || a.Day.Before(d.today().Add(-1)) { // that tomorrow is over
			when = Text{"Muss die Verletzung behandelt werden", "If the injury needs treatment"}
		}
		out.Says = Text{when.DE + ", ist die richtige Praxis ein Durchgangsarzt. Der ist auf Arbeitsunfälle eingestellt, und die Unfallversicherung zahlt. Bei Auge, Ohr, Nase oder Hals geht es gleich in die passende Fachpraxis.",
			when.EN + ", the right doctor is a “Durchgangsarzt”. They are there for accidents at work, and the accident insurance pays. With an eye, ear, nose or throat go straight to the doctor for that."}
	}
	out.Says = also(out.Says, after)
	if !d.By.HR && a.Person != d.By.ID {
		return out, nil
	}
	for _, w := range a.Away {
		if w.Answer == "" {
			out.Link = &AccidentLink{a.ID, d.linkWords(a)}
		}
	}
	switch {
	case !a.Reported.IsZero():
		_ = js[[]AccidentLine]{&out.Lines}.Scan(a.report)
		out.Asks = nil
	case !a.Due.IsZero():
		if err := d.report(a, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

// liableBy is the day the liability insurance has to know of what the company
// may have to answer for: within a week (section 104 (1) VVG).
func liableBy(a Accident) civil.Date { return a.Day.Add(7) }

// outsideWords say what an accident of somebody from outside asks for. The
// accident insurer hears of the people a company employs (section 193 (1) SGB
// VII): a driver is reported by his own employer, a customer by nobody. What
// the company may be liable for is the business of its liability insurance.
func (d *Do) outsideWords(a Accident) Text {
	now, by := Text{"Macht die Stelle sicher, bevor dort wieder jemand hingeht, und schreibt auf, wer es gesehen hat.", "Make the place safe before anybody goes there again, and write down who saw it."}, byDay(liableBy(a))
	out := Text{"Im Eintrag steht: " + a.Name + ", niemand aus eurem Betrieb.", "The record says: " + a.Name + ", nobody from your company."}
	switch a.Firm {
	case "":
		out = also(out, now)
	case "none":
		out = also(also(out, Text{"Eurer Unfallversicherung meldet ihr nichts, sie zahlt für Kundschaft und Besuch in der Regel nicht. Zuständig ist eure Haftpflichtversicherung: Sie muss bis " + by.DE + " wissen, was passiert ist. Versprecht kein Geld, bevor sie geantwortet hat.",
			"You report nothing to your accident insurer, as a rule it does not pay for customers and visitors. This is for your liability insurance: it has to know what happened by " + by.EN + ". Promise no money before it has answered."}), now)
	default:
		out = also(also(out, Text{"Melden muss ihn der eigene Arbeitgeber, " + a.Firm + ", nicht ihr. Sagt dort heute noch Bescheid. War bei euch etwas kaputt oder nicht gesichert, sagt es auch eurer Haftpflichtversicherung, bis " + by.DE + ".",
			"Their own employer has to report it, " + a.Firm + ", not you. Tell them today. If something of yours was broken or not secured, tell your liability insurance too, by " + by.EN + "."}), now)
	}
	if l := d.hrNames(); !d.By.HR && len(l) > 0 {
		out = also(out, Text{"Der Eintrag liegt auch bei " + strings.Join(l, " und ") + ".", strings.Join(l, " and ") + " can read the record too."})
	}
	return out
}

// report writes down what the accident insurer has to be told (sections 3 and
// 4 UVAV), from what the app knows and what people said. What nobody said
// stays open; sex and nationality the app does not keep, the insurer's page
// asks for them.
func (d *Do) report(a Accident, out *AccidentPaper) error {
	p, err := d.person(a.Person)
	if err != nil {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	w, err := d.watch()
	if err != nil {
		return err
	}
	f, err := d.payFacts(p.ID)
	if err != nil {
		return err
	}
	c, err := d.calendar(p)
	if err != nil {
		return err
	}
	own := func(v string) Text { return Text{v, v} }
	line := func(label, v Text) {
		v = Text{strings.Trim(v.DE, " ,"), strings.Trim(v.EN, " ,")}
		out.Lines = append(out.Lines, AccidentLine{Label: label, Value: v, Open: v.DE == ""})
	}
	date := func(x civil.Date) Text {
		if x.IsZero() {
			return Text{}
		}
		return long(x)
	}
	line(Text{"Unfallversicherung", "Accident insurer"}, own(cmp.Or(insurerNames[s.AccidentInsurer], s.AccidentInsurer)))
	line(Text{"Unternehmensnummer", "Company number"}, own(s.AccidentNumber))
	line(Text{"Betrieb", "Company"}, own(strings.Join(slices.DeleteFunc([]string{s.Company, s.Street, s.Town}, func(x string) bool { return x == "" }), ", ")))
	line(Text{"Name", "Name"}, own(p.Name))
	line(Text{"Geboren am", "Born on"}, date(p.Born))
	line(Text{"Anschrift", "Address"}, own(p.Street+", "+p.Town))
	insurer := own(f.Insurer)
	if f.PrivateInsured {
		insurer = Text{f.Insurer + ", privat versichert", f.Insurer + ", private"}
	}
	line(Text{"Krankenkasse", "Health insurance"}, insurer)
	line(Text{"Arbeitet als", "Works as"}, own(p.Title+", "+p.Team))
	line(Text{"Im Betrieb seit", "Here since"}, date(p.Start))
	kind := Text{}
	for _, t := range c.terms {
		if !t.Since.After(a.Day) || kind.DE == "" {
			kind = jobKinds[t.Kind]
		}
	}
	line(Text{"Arbeitsverhältnis", "Contract"}, kind)
	at := long(a.Day)
	if at = (Text{daysDE[a.Day.Weekday()] + ", " + at.DE, a.Day.Weekday().String() + ", " + at.EN}); a.Minute != nil {
		at = Text{at.DE + ", " + hhmm(*a.Minute) + " Uhr", at.EN + ", " + hhmm(*a.Minute)}
	}
	line(Text{"Tag und Uhrzeit", "Day and time"}, at)
	out.Lines[len(out.Lines)-1].Open = a.Minute == nil
	place := own(a.Place)
	if a.Way {
		place = Text{"auf dem Arbeitsweg, " + a.Place, "on the way to or from work, " + a.Place}
	}
	line(Text{"Unfallort", "Place"}, place)
	out.Lines[len(out.Lines)-1].Open = a.Place == ""
	line(Text{"Was passiert ist", "What happened"}, own(a.What))
	line(Text{"Verletzung", "Injury"}, own(a.Injury))
	line(Text{"Gesehen von", "Seen by"}, own(a.Witness))
	line(Text{"Zuerst behandelt von", "First treated by"}, own(a.Doctor))
	hours, err := d.hoursThen(p, a.Day)
	if err != nil {
		return err
	}
	line(Text{"Arbeitszeit an dem Tag", "Working hours that day"}, hours)
	line(Text{"Arbeit danach beendet", "Stopped working"}, map[string]Text{"once": {"ja, gleich", "yes, at once"}, "later": {"ja, später am selben Tag", "yes, later that day"}, "no": {"nein", "no"}}[a.Stopped])
	last, open, pay := civil.Date{}, false, Text{}
	for _, x := range a.Away {
		if x.Answer != "yes" {
			continue
		}
		last, open = civil.Max(last, x.to), open || x.Last.IsZero() || !x.Last.Before(d.today())
		e, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE id = ?`, x.Absence)
		if err != nil {
			return err
		}
		if ok { // six weeks from the first day of the sickness
			st, err := d.sickState(p, e, false)
			if err != nil {
				return err
			}
			to := long(st.PaidTo)
			if pay = (Text{"ja, längstens bis zum " + to.DE, "yes, until " + to.EN + " at the latest"}); st.PaidTo.IsZero() {
				pay = Text{"nein", "no"}
			}
		}
	}
	back := Text{"noch nicht", "not yet"}
	if !open {
		again := long(last.Add(1))
		back = Text{"ja, gesund ab " + again.DE, "yes, well again from " + again.EN}
	}
	line(Text{"Arbeitet wieder", "Back at work"}, back)
	line(Text{"Der Lohn läuft weiter", "Pay goes on"}, pay)
	for _, x := range []struct {
		key   string
		label Text
	}{{"home", Text{"Im Homeoffice passiert", "Happened while working from home"}}, {"violence", Text{"Jemand hat angegriffen", "Somebody attacked them"}}, {"family", Text{"Mit der Chefin oder dem Chef verwandt", "Related to the owner"}}} {
		v := Text{}
		if a.Traits != nil {
			if v = (Text{"nein", "no"}); slices.Contains(a.Traits, x.key) {
				v = Text{"ja", "yes"}
			}
		}
		line(x.label, v)
	}
	line(Text{"Meldet", "Reported by"}, own(d.By.Name))
	if !d.By.HR {
		out.Lines = out.Lines[:len(out.Lines)-1]
	}

	add := func(open bool, x AccidentAsk) {
		if open {
			out.Asks = append(out.Asks, x)
		}
	}
	name := first(p.Name)
	related := Text{name + " ist mit der Chefin oder dem Chef verwandt", name + " is related to the owner"}
	if p.ID == d.By.ID {
		related = Text{"Ich bin mit der Chefin oder dem Chef verwandt", "I am related to the owner"}
	}
	add(a.Doctor == "", AccidentAsk{Field: "doctor", Asks: Text{"Wo wurde die Verletzung zuerst behandelt?", "Where was the injury treated first?"}, Why: Text{"Name und Ort der Praxis oder des Krankenhauses.", "Name and town of the practice or hospital."}})
	add(a.Stopped == "", AccidentAsk{Field: "stopped", Asks: Text{"Ging die Arbeit danach weiter?", "Did the work go on afterwards?"}, Why: Text{"Die Unfallversicherung fragt, ob und wann aufgehört wurde.", "The accident insurer asks whether and when the work stopped."},
		Options: []AccidentOption{{"once", Text{"Nein, gleich aufgehört", "No, stopped at once"}}, {"later", Text{"Erst noch, dann aufgehört", "For a while, then stopped"}}, {"no", Text{"Ja, bis zum Feierabend", "Yes, until the end of the day"}}}})
	add(a.Traits == nil, AccidentAsk{Field: "traits", Many: true, Asks: Text{"Trifft etwas davon zu?", "Is any of this true?"}, Why: Text{"Danach fragt die Unfallversicherung bei jedem Unfall.", "The accident insurer asks this about every accident."},
		Options: []AccidentOption{{"home", Text{"Es war im Homeoffice", "It was while working from home"}}, {"violence", Text{"Jemand hat angegriffen", "Somebody attacked"}}, {"family", related}, {"none", Text{"Nichts davon", "None of it"}}}})
	if !d.By.HR {
		return nil
	}
	if s.AccidentInsurer == "" || s.AccidentNumber == "" {
		x := AccidentAsk{Field: "insurer", Known: s.AccidentInsurer, Asks: Text{"Bei welcher Berufsgenossenschaft seid ihr, und wie ist eure Nummer?", "Which accident insurer are you with, and what is your number?"},
			Why: Text{"Beides steht auf dem Beitragsbescheid. Ich frage nur dieses eine Mal.", "Both are on the notice about your contributions. I ask only this once."}}
		maybe, sure := law.Insurers(w.Trades)
		if sure && x.Known == "" {
			x.Known = maybe[0]
		} else if len(maybe) > 0 {
			x.Why = Text{"Nach eurer Arbeit ist es vermutlich die " + maybe[0] + ". " + x.Why.DE, "By what you do it is probably " + maybe[0] + ". " + x.Why.EN}
		}
		if x.Known != "" {
			full := cmp.Or(insurerNames[x.Known], x.Known)
			x.Asks = Text{"Wie ist eure Unternehmensnummer bei der Unfallversicherung?", "What is your company number with the accident insurer?"}
			x.Why = Text{"Zuständig ist für euch: " + full + ". Die Nummer steht auf dem Beitragsbescheid. Ich frage nur dieses eine Mal.", "Yours is: " + full + ". The number is on the notice about your contributions. I ask only this once."}
		}
		for _, k := range append(maybe, "BGN", "BGHW", "BGW", "BG BAU", "BGHM", "BG Verkehr", "VBG", "BG ETEM", "BG RCI") {
			if !slices.ContainsFunc(x.Options, func(o AccidentOption) bool { return o.Key == k }) {
				x.Options = append(x.Options, AccidentOption{k, own(insurerNames[k])})
			}
		}
		out.Asks = append([]AccidentAsk{x}, out.Asks...)
	}
	add(p.Born.IsZero() || p.Street == "" || p.Town == "" || f.Insurer == "", AccidentAsk{Field: "file", Asks: Text{"In der Akte von " + name + " fehlt noch etwas.", "Something is missing in " + name + "'s file."}, Why: Text{"Gebraucht werden Geburtstag, Anschrift und Krankenkasse.", "The birthday, the address and the health insurance are needed."}, Page: "/people/" + p.ID})
	add(hours.DE == "", AccidentAsk{Field: "hours", Asks: Text{"Von wann bis wann hat " + name + " an dem Tag gearbeitet?", "From when to when did " + name + " work that day?"}, Why: Text{"In der Zeiterfassung steht für den Tag nichts.", "The working times have nothing for that day."}, Page: "/time?person=" + p.ID + "&day=" + a.Day.String()})
	out.Also = []Text{
		{"Die Seite fragt auch nach Geschlecht und Staatsangehörigkeit. Beides steht nicht in dieser App, frag " + name + ".", "The page also asks for sex and nationality. Neither is in this app, ask " + name + "."},
		{"Habt ihr einen Betriebsrat, liest er die Meldung vorher mit.", "If you have a works council, it reads the report before it goes out."},
		{"Lass auf der Seite ankreuzen, dass auch die Arbeitsschutzbehörde eine Kopie bekommt.", "Have the page send a copy to the state's safety authority too."},
		{"Sag auch eurer Fachkraft für Arbeitssicherheit und eurer Betriebsärztin oder eurem Betriebsarzt Bescheid.", "Tell your safety expert and your company doctor as well."},
	}
	if !p.Born.IsZero() && law.Age(p.Born, a.Day) < 18 {
		out.Also = append(out.Also, Text{name + " ist unter 18. Die Seite fragt auch nach Name und Anschrift der Eltern.", name + " is under 18. The page also asks for the parents' name and address."})
	}
	return nil
}

// hoursThen are the working hours of the day of an accident: as told, else as
// planned. Nothing is guessed.
func (d *Do) hoursThen(p Person, day civil.Date) (Text, error) {
	s, err := d.sheet(p, civil.Span{From: day, To: day}, nil)
	if err != nil || len(s.Days) == 0 {
		return Text{}, err
	}
	x := s.Days[0]
	from := func(a, b int, how Text) Text {
		return Text{hhmm(a) + " bis " + hhmm(b) + " Uhr" + how.DE, hhmm(a) + " to " + hhmm(b) + how.EN}
	}
	switch {
	case x.Running: // the end is still to come
	case len(x.Work) > 0:
		return from(x.Work[0].From, x.Work[len(x.Work)-1].To, Text{}), nil
	}
	if x.Shift != nil {
		return from(x.Shift.From, x.Shift.To, Text{", laut Plan", ", as planned"}), nil
	}
	return Text{}, nil
}

// waitAccidents are the questions and the report that wait after an accident:
// whether a sickness comes from it, the report with its day, and what helps so
// that it does not happen again.
func (d *Do) waitAccidents() ([]Wait, error) {
	if d.By.ID == "" {
		return nil, nil
	}
	today := d.today()
	l, err := d.accidents(`a.day >= ?1 AND (?2 OR a.person = ?3 OR p.lead = ?3) AND (a.reported = '' OR a.learned = '')`, today.AddMonths(-12), d.By.HR, d.By.ID)
	if err != nil {
		return nil, err
	}
	out, asked := []Wait{}, false
	for _, a := range l {
		if a.Outside { // for who looks after people alone
			if a.Reported.IsZero() {
				out = append(out, outsideWait(a, today))
			}
			continue
		}
		w := Wait{ID: "accident-" + a.ID, Kind: "accident", Person: a.Person, Name: a.Name, Due: a.Due, law: !a.Due.IsZero(), Urgent: !a.Due.IsZero() && a.Due.Sub(today) < 2}
		name, on, mine := first(a.Name), onDay(a.Day, today), a.Person == d.By.ID
		unsaid := slices.IndexFunc(a.Away, func(x AccidentAway) bool { return x.Answer == "" })
		switch by := byDay(a.Due); {
		case mine && unsaid >= 0, d.By.HR && unsaid >= 0 && !a.toLong.IsZero() && a.Due.IsZero():
			// Neither answer is the better one, so none is recommended.
			w.Title = d.linkWords(a)
			w.Why = Text{"Wenn ja, zahlt die Unfallversicherung die Behandlung, und dauert es länger, muss die Firma den Unfall melden. Was du hast, fragt hier niemand.", "If so, the accident insurance pays for the treatment, and if it takes longer the company has to report it. Nobody here asks what you have."}
			if !mine {
				late := byDay(a.toLong)
				w.Why = Text{name + " hat noch nicht geantwortet. Wenn ja, muss der Unfall bis " + late.DE + " gemeldet sein.", name + " has not answered yet. If so, the accident has to be reported by " + late.EN + "."}
			}
			in := func(yes bool) map[string]any {
				return map[string]any{"id": a.ID, "absence": a.Away[unsaid].Absence, "yes": yes}
			}
			w.Other = []Act{{Op: "linkAccident", Label: Text{"Ja, davon", "Yes, from that"}, In: in(true)}, {Op: "linkAccident", Label: Text{"Nein", "No"}, In: in(false)}}
			out = append(out, w)
		case d.By.HR && !a.Due.IsZero() && a.Reported.IsZero():
			w.Title = Text{"Den Unfall von " + name + " melden, bis " + by.DE, "Report " + name + "'s accident by " + by.EN}
			w.Why = Text{name + " kann länger als drei Tage nicht arbeiten. Dann muss eure Unfallversicherung davon wissen. Die Meldung ist vorbereitet, ich frage dich nur, was noch fehlt.", name + " cannot work for more than three days, so your accident insurer has to know. The report is prepared, I only ask you what is still missing."}
			switch {
			case a.Due == today:
				w.Title = Text{"Den Unfall von " + name + " heute noch melden", "Report " + name + "'s accident today"}
			case a.Due.Before(today):
				w.Title = Text{"Den Unfall von " + name + " jetzt melden", "Report " + name + "'s accident now"}
				w.Why = Text{"Das war bis " + by.DE + " dran. Gemeldet wird trotzdem, auch später. Die Meldung ist vorbereitet.", "That was due by " + by.EN + ". It is still reported, later too. The report is prepared."}
			}
			w.Do = &Act{Label: Text{"Meldung ansehen", "See the report"}, Page: "/accidents/" + a.ID}
			w.Other = []Act{{Op: "accidentReported", Label: Text{"Ist schon gemeldet", "It is reported already"}, In: map[string]any{"id": a.ID}}}
			out = append(out, w)
		}
		if !asked && a.Learned == "" && !a.Way && !mine && !a.Day.Before(today.Add(-askLesson)) && (a.lead == d.By.ID || a.lead == "" && d.By.HR) {
			asked = true // one is enough at a time
			at := Text{}
			if a.Place != "" {
				at = Text{": " + a.Place, ": " + a.Place}
			}
			out = append(out, Wait{ID: "lesson-" + a.ID, Kind: "accident", Person: a.Person, Name: a.Name, later: true,
				Title: Text{"Was hilft, damit das nicht wieder passiert?", "What helps so that it does not happen again?"},
				Why:   Text{name + " hat sich " + on.DE + " verletzt" + at.DE + ". Um Schuld geht es nicht. Dein Satz kommt ohne Namen in die nächste Unterweisung.", name + " got hurt " + on.EN + at.EN + ". It is not about blame. Your sentence goes into the next safety briefing, without a name."},
				Do:    &Act{Op: "learnFromAccident", Label: Text{"In die Unterweisung aufnehmen", "Add it to the briefing"}, In: map[string]any{"id": a.ID}, Asks: "words"},
				Other: []Act{{Op: "learnFromAccident", Label: Text{"Nichts zu ändern", "Nothing to change"}, In: map[string]any{"id": a.ID}}}, Page: "/accidents/" + a.ID})
		}
	}
	return out, nil
}

// outsideWait is who has to hear of an accident of somebody from outside.
func outsideWait(a Accident, today civil.Date) Wait {
	on, by := onDay(a.Day, today), byDay(liableBy(a))
	w := Wait{ID: "accident-" + a.ID, Kind: "accident", Name: a.Name, Do: &Act{Label: Text{"Eintrag ansehen", "See the record"}, Page: "/accidents/" + a.ID},
		Other: []Act{{Op: "accidentReported", Label: Text{"Ist erledigt", "It is done"}, In: map[string]any{"id": a.ID}}}}
	w.Why = Text{a.Name + " hat sich " + on.DE + " bei euch verletzt.", a.Name + " got hurt at your place " + on.EN + "."}
	switch a.Firm {
	case "none":
		w.Due, w.law, w.Urgent = liableBy(a), true, liableBy(a).Sub(today) < 2
		w.Title = Text{"Eurer Haftpflichtversicherung Bescheid sagen, bis " + by.DE, "Tell your liability insurance by " + by.EN}
		w.Why = also(w.Why, Text{"Für Kundschaft und Besuch ist sie zuständig, und sie will es binnen einer Woche wissen. Versprecht vorher kein Geld.", "It is there for customers and visitors, and wants to know within a week. Promise no money before."})
	case "":
		w.Title = Text{"Klären, für wen " + a.Name + " hier war", "Find out who " + a.Name + " was here for"}
		w.Why = also(w.Why, Text{"Eine andere Firma meldet den Unfall selbst und muss davon wissen. Bei Kundschaft und Besuch muss es eure Haftpflichtversicherung wissen, bis " + by.DE + ".", "Another company reports it itself and has to know. With customers and visitors your liability insurance has to know, by " + by.EN + "."})
	default:
		w.Title = Text{a.Firm + " von dem Unfall Bescheid sagen", "Tell " + a.Firm + " about the accident"}
		w.Why = also(w.Why, Text{"Melden muss das der eigene Arbeitgeber, nicht ihr. Dafür muss er wissen, was passiert ist.", "Their own employer has to report it, not you. For that they have to know what happened."})
	}
	return w
}

// accidents writes in time: three days are short, and not everyone looks in
// every day. Nobody asks somebody at home twice.
func (r *round) accidents() error {
	// The record outlives the sick note, so it holds the days itself.
	if err := r.exec(`UPDATE accident_away SET first = s.first, last = s.last FROM absences s WHERE s.id = absence AND (accident_away.first <> s.first OR accident_away.last <> s.last)`); err != nil {
		return err
	}
	l, err := r.Do.accidents(`a.day >= ? AND a.reported = ''`, r.day.AddMonths(-12))
	if err != nil {
		return err
	}
	var hr []Person
	for _, a := range l {
		name := first(a.Name)
		if a.Due.IsZero() {
			if a.toLong.IsZero() || !slices.ContainsFunc(a.Away, func(w AccidentAway) bool { return w.Answer == "" }) {
				continue
			}
			p, err := r.person(a.Person)
			if err != nil {
				return err
			}
			on := onDay(a.Day, r.day)
			if err := r.once(Note{Key: "accident-ask-" + a.ID, Person: p.ID, About: p.ID, Kind: "accident", Words: Text{"Dich gefragt, ob du wegen des Unfalls krank bist", "Asked you whether you are sick because of the accident"}},
				&Letter{To: p, Subject: Text{"Eine kurze Frage an dich", "A quick question for you"}, Page: "/", Button: Text{"Antworten", "Answer"},
					Body: Text{"Hallo " + name + ",\n\ngute Besserung. Eine Frage nur: Kommt das von dem Unfall " + on.DE + "? Wenn ja, zahlt die Unfallversicherung die Behandlung, und wir melden es ihr. Was du hast, fragt hier niemand.", "Hello " + name + ",\n\nget well soon. Just one question: does it come from the accident " + on.EN + "? If so, the accident insurance pays for the treatment, and we report it there. Nobody here asks what you have."}}); err != nil {
				return err
			}
			continue
		}
		if hr == nil {
			if hr, err = r.HRPeople(); err != nil {
				return err
			}
		}
		by := byDay(a.Due)
		for _, p := range hr {
			if err := r.once(Note{Key: "accident-" + a.ID + "-" + p.ID, Person: p.ID, About: a.Person, Kind: "accident", Words: Text{"Die Meldung zum Unfall von " + a.Name + " vorbereitet", "Prepared the report on the accident of " + a.Name}},
				&Letter{To: p, Subject: Text{"Bis " + by.DE + " ist etwas zu melden", "Something to report by " + by.EN}, Page: "/accidents/" + a.ID, Button: Text{"Meldung ansehen", "See the report"},
					Body: Text{"Hallo " + first(p.Name) + ",\n\n" + a.Name + " kann nach einem Unfall länger als drei Tage nicht arbeiten. Eure Unfallversicherung muss bis " + by.DE + " davon wissen. Die Meldung ist vorbereitet, du ergänzt nur, was noch fehlt, und trägst sie dort ein.", "Hello " + first(p.Name) + ",\n\n" + a.Name + " cannot work for more than three days after an accident. Your accident insurer has to know by " + by.EN + ". The report is prepared: you only add what is still missing, and enter it there."}}); err != nil {
				return err
			}
		}
	}
	return nil
}
