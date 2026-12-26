package hr

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// waitProofs is what proofs, briefings and things handed out need from the
// asker. The person is asked first; who looks after people hears only of what
// got stuck, and of one quiet question at the start.
func (d *Do) waitProofs() ([]Wait, error) {
	lead, err := d.IsLead()
	if err != nil {
		return nil, err
	}
	only := d.By.ID
	if d.By.HR || lead {
		only = ""
	}
	if only == "" && !d.By.HR && !lead {
		return nil, nil // an account nobody has a file for
	}
	s, err := d.shelf(only)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, p := range s.people {
		if p.ID == d.By.ID {
			w, err := d.waitMine(s, p)
			if err != nil {
				return nil, err
			}
			out = append(out, w...)
		}
	}
	out = append(append(out, d.waitTeam(s)...), d.waitUnread(s)...)
	if !d.By.HR {
		return out, nil
	}
	if s.watch.Since.IsZero() && len(s.people) > 0 {
		out = append(out, Wait{ID: "trade", Kind: "proof", Later: true, Title: Text{"In welcher Branche seid ihr? Davon hängt ab, welche Nachweise Pflicht sind", "What trade are you in? It decides which proofs you have to have"},
			Why:   Text{"Eine Bäckerei braucht zum Beispiel Bescheinigungen vom Gesundheitsamt, ein Büro nicht. Wähl aus, was ihr macht. Dann frage ich alle selbst nach dem, was fehlt, und bei einer Kontrolle liegt es bereit.", "A bakery needs certificates from the health office, for example, and an office does not. Pick what you do. Then I ask everyone for what is missing myself, and it is ready when someone checks."},
			Do:    &Act{Label: Text{"Branche wählen", "Pick your trade"}, Page: "/proofs?trade=1"},
			Other: []Act{{Op: "keepTrade", Label: Text{"Brauchen wir nicht", "We do not need it"}, In: map[string]any{"notToday": true}}}})
	}
	out = append(out, d.waitStuck(s)...)
	wrong, err := list(d, scanThing, `SELECT `+thingCols+` FROM things WHERE wrong <> '' AND back = ''`)
	if err != nil {
		return nil, err
	}
	for _, x := range wrong {
		if n := s.names[x.Person]; n != "" && !slices.ContainsFunc(out, func(w Wait) bool { return w.ID == "wrong-"+x.Person }) {
			out = append(out, Wait{ID: "wrong-" + x.Person, Kind: "thing", Later: true, Person: x.Person, Name: n, Title: Text{"Bei " + n + " stimmt etwas nicht mit dem, was ausgegeben ist", "Something is not right with what " + n + " was handed"},
				Why: Text{"„" + x.Wrong + "“", "“" + x.Wrong + "”"}, Do: &Act{Label: Text{"Ansehen", "Have a look"}, Page: "/people/" + x.Person}, Page: "/people/" + x.Person})
		}
	}
	late, err := d.lateHours(s)
	if err != nil || s.watch.Since.IsZero() {
		return append(out, late...), err
	}
	lines, err := d.waitLines(s)
	return append(append(out, late...), lines...), err
}

// waitMine is the person's own part.
func (d *Do) waitMine(s *shelf, p Person) ([]Wait, error) {
	out, read := []Wait{}, []Duty{}
	for _, n := range s.told(p) {
		if n.yours() && n.Asks == "" {
			read = append(read, n)
		}
	}
	if len(read) > 0 {
		w := Wait{ID: "read", Kind: "read", Page: "/read", Do: &Act{Label: Text{"Lesen", "Read it"}, Page: "/read"},
			Title: Text{"Bitte lies kurz: " + read[0].Title.DE, "Please read: " + read[0].Title.EN}, Why: Text{"Das dauert zwei Minuten. Danach bestätigst du kurz, dass du es kennst.", "It takes two minutes. Then you confirm with one press that you know it."}}
		if read[0].State == "said" {
			w.Title, w.Do.Label = Text{"Warst du dabei? " + read[0].Title.DE, "Were you there? " + read[0].Title.EN}, Text{"Ansehen und bestätigen", "Look and confirm"}
			w.Why = Text{"Am " + short(read[0].On).DE + " habt ihr das zusammen besprochen. Wenn alles klar war, bestätige es kurz. Hast du noch eine Frage, stell sie gleich dort.", "You went through it together on " + short(read[0].On).EN + ". If all was clear, confirm it. If you still have a question, ask it right there."}
		}
		if n := len(read); n > 1 {
			w.Title = Text{fmt.Sprintf("%s Texte zum Lesen und Bestätigen", number(n).DE), fmt.Sprintf("%s texts to read and confirm", number(n).EN)}
			w.Do.Label = Text{"Lesen", "Read them"}
			w.Why = Text{"Einer nach dem anderen, jeder dauert etwa zwei Minuten. Danach bestätigst du ihn mit einem Klick.", "One after the other, about two minutes each. Then you confirm it with one press."}
		}
		w.Later = !slices.ContainsFunc(read, func(n Duty) bool { return n.State == "said" || n.Due.Sub(s.day) <= 7 })
		for _, n := range read {
			if by := s.please(n.Due); n.named && by.DE != "" {
				if len(read) > 1 {
					by = Text{"„" + n.Title.DE + "“: " + by.DE, "“" + n.Title.EN + "”: " + by.EN}
				}
				w.Why = also(w.Why, by)
			}
		}
		out = append(out, w)
	}
	for _, n := range s.shown(p) {
		if n.due() && !n.Lost {
			out = append(out, askFor(p, n))
		}
	}
	things, err := d.thingsOf(p.ID)
	if err != nil {
		return nil, err
	}
	var fresh []string
	for _, x := range things {
		if x.Said == "" && x.Wrong == "" {
			fresh = append(fresh, x.Name)
		}
	}
	if len(fresh) > 0 {
		rules, err := d.Settings()
		if err != nil {
			return nil, err
		}
		n := names(fresh)
		if len(fresh) > 3 {
			n = Text{and(fresh, "und"), and(fresh, "and")}
		}
		out = append(out, Wait{ID: "things", Kind: "thing", Later: true, Title: Text{"Hast du das bekommen? " + n.DE, "Did you get this? " + n.EN},
			Why: Text{"Dann weiß jeder, wer was hat. Zurück gibst du es erst, wenn du es nicht mehr brauchst.", "Then everyone knows who has what. You give it back only when you no longer need it."},
			Do:  &Act{Op: "confirmThings", Label: Text{"Ja, habe ich", "Yes, I have it"}},
			Other: []Act{{Op: "confirmThings", Label: Text{"Stimmt nicht ganz", "Not quite right"}, Asks: "wrong",
				In: map[string]any{"wrong": Text{"Da stimmt etwas nicht.", "Something is not right."}.In(rules.Lang)}}}, Page: "/me"}) // also without a sentence
	}
	return out, nil
}

// askFor asks a person for one proof: kindly, with what to do and what
// happens then.
func askFor(p Person, n Duty) Wait {
	x, page := proofText[n.Topic], "/me?proof="+n.Topic
	if n.ID != "" {
		page += "&for=" + n.ID
	}
	w := Wait{ID: "proof-" + n.Topic + n.ID, Kind: "proof", Person: p.ID, Due: n.Due, Page: page, Why: x.Ask, Do: &Act{Label: Text{"Foto oder Datei schicken", "Send a photo or file"}, Page: page}}
	at := full(n.Until)
	switch {
	case n.Seen:
		w.Title, w.Do, w.Page = Text{"Zeig deiner Leitung kurz deinen Führerschein", "Show your driving licence to who leads you"}, nil, ""
		w.Why = Text{"Weil du für die Firma fährst, schaut ihn zweimal im Jahr jemand an. Es zählt das Original, kein Foto. Danach verschwindet das hier von selbst.", "As you drive for the company, someone looks at it twice a year. The original counts, not a photo. Then this goes away by itself."}
	case n.Topic == "right" && n.ID == "":
		w.Title = Text{"Brauchst du eine Erlaubnis, um in Deutschland zu arbeiten?", "Do you need a permit to work in Germany?"}
		w.Why = Text{"Das fragen wir alle, die neu sind. Mit einem Pass aus Deutschland oder einem anderen EU-Land brauchst du keine.", "We ask everyone who is new. With a passport from Germany or another EU country you need none."}
		w.Do = &Act{Op: "keepProof", Label: Text{"Nein, brauche ich nicht", "No, I do not"}, In: map[string]any{"kind": "right", "state": "none"}}
		w.Other = []Act{{Label: Text{"Ja, ich habe eine", "Yes, I have one"}, Page: page}}
	case n.Topic == "right" && n.State == "late":
		w.Title = Text{"Deine Erlaubnis zu arbeiten ging bis zum " + at.DE, "Your permission to work went to " + at.EN}
		w.Why = Text{"Hast du die Verlängerung vorher beantragt? Dann ist alles gut, und ich brauche nur ein Foto von der Bescheinigung darüber. Wenn nicht, ruf heute noch bei der Ausländerbehörde an und sprich mit uns, wir helfen dir.", "Did you apply for the extension before? Then all is well, and I only need a photo of the paper about it. If not, call the immigration office today and talk to us, we help you."}
	case n.Topic == "right":
		w.Title = Text{"Deine Erlaubnis zu arbeiten geht bis zum " + at.DE, "Your permission to work goes to " + at.EN}
	case n.State == "open" || n.Until.IsZero():
		w.Title = Text{"Schick mir ein Foto: " + n.Title.DE, "Send me a photo: " + n.Title.EN}
		if n.Topic != "youth" {
			w.Other = []Act{{Op: "keepProof", Label: Text{"Habe ich nicht", "I have none"}, In: map[string]any{"kind": n.Topic, "state": "lost"}}}
		}
	case n.State == "late":
		w.Title = Text{n.Title.DE + " ist am " + at.DE + " abgelaufen", n.Title.EN + " ran out on " + at.EN}
	default:
		w.Title = Text{n.Title.DE + " läuft am " + at.DE + " ab", n.Title.EN + " runs out on " + at.EN}
	}
	return w
}

// please is the day somebody named, while it is still to come.
func (s *shelf) please(due civil.Date) Text {
	if due.Before(s.day) {
		return Text{}
	}
	return Text{"Bitte bis " + theDay(due).DE + ".", "Please by " + theDay(due).EN + "."}
}

// waitTeam is what a lead does for their people, or who looks after people for
// those nobody leads: hold a briefing, look at a licence, answer a question.
func (d *Do) waitTeam(s *shelf) []Wait {
	out := []Wait{}
	hold, fresh := map[string][]string{}, map[string]bool{}
	for _, p := range s.people {
		if p.ID == d.By.ID && !d.By.HR || p.Lead != d.By.ID && (p.Lead != "" || !d.By.HR) || d.By.ID == "" {
			continue
		}
		for _, n := range s.told(p) {
			if n.Asks != "" && n.due() {
				out = append(out, Wait{ID: "asks-" + n.Topic + p.ID, Kind: "read", Person: p.ID, Name: p.Name, Title: Text{first(p.Name) + " hat eine Frage zu: " + n.Title.DE, first(p.Name) + " has a question about: " + n.Title.EN},
					Why: Text{"„" + n.Asks + "“ Sprecht kurz miteinander. Danach bestätigt " + first(p.Name) + " es selbst.", "“" + n.Asks + "” Have a short talk. Then " + first(p.Name) + " confirms it."},
					Do:  &Act{Op: "answerBriefing", Label: Text{"Haben wir geklärt", "We cleared it up"}, In: map[string]any{"id": n.Topic, "person": p.ID}}})
			}
			// Before the first day it is early enough three days ahead.
			if n.Sort == "held" && n.due() && n.State != "said" && !s.away[p.ID] && p.Start.Sub(s.day) <= 3 {
				hold[n.Topic] = append(hold[n.Topic], first(p.Name))
				fresh[n.Topic] = fresh[n.Topic] || s.day.Sub(p.Start) <= 14 // whoever starts hears it first (section 12 ArbSchG)
			}
		}
		for _, n := range s.shown(p) {
			if n.Seen && n.due() && !s.away[p.ID] {
				out = append(out, Wait{ID: "see-" + n.Topic + p.ID, Kind: "proof", Person: p.ID, Name: p.Name, Due: n.Due, Title: Text{"Lass dir den Führerschein von " + p.Name + " zeigen", "Have " + p.Name + " show you their driving licence"},
					Why: Text{"Zweimal im Jahr genügt ein kurzer Blick auf das Original. Fährt jemand ohne Führerschein für euch, haftet auch die Firma.", "A short look at the original twice a year is enough. If someone drives for you without a licence, the company is liable too."},
					Do:  &Act{Op: "keepProof", Label: Text{"Gesehen, ist gültig", "Seen, it is valid"}, In: map[string]any{"person": p.ID, "kind": n.Topic}}, Page: "/people/" + p.ID})
			}
		}
	}
	for _, b := range s.briefs {
		if l := hold[b.ID]; len(l) > 0 {
			who := names(l)
			out = append(out, Wait{ID: "hold-" + b.ID, Kind: "read", Due: b.Due, Later: b.Due.IsZero() && !fresh[b.ID], Page: "/proofs?hold=" + b.ID, Title: Text{b.Title + ": zehn Minuten mit " + who.DE, b.Title + ": ten minutes with " + who.EN},
				Why: also(s.please(b.Due), Text{"Die Stichpunkte liegen bereit. Geht sie dort durch, wo ihr arbeitet, und trag danach ein, wer dabei war. Passiert ein Unfall ohne Unterweisung, haftet die Firma.", "The points are ready. Go through them where you work, and enter afterwards who was there. If there is an accident without a briefing, the company is liable."}),
				Do:  &Act{Label: Text{"Stichpunkte ansehen", "See the points"}, Page: "/proofs?hold=" + b.ID}})
		}
	}
	return out
}

// waitStuck is what the people did not get done themselves, one step each.
func (d *Do) waitStuck(s *shelf) []Wait {
	out := []Wait{}
	type group struct {
		title Text
		names []string
		first Duty
		who   Person
	}
	by, order := map[string]*group{}, []string{}
	aiders, need := 0, law.FirstAiders(len(s.people), s.watch.Trades)
	for _, p := range s.people {
		for _, n := range s.shown(p) {
			if n.Topic == "firstaid" && n.State != "late" {
				aiders++
			}
			if !s.stuck(n) || s.away[p.ID] || p.ID == d.By.ID {
				continue
			}
			if n.Topic == "right" { // one by one, and never in a list of names
				out = append(out, stuckRight(p, n))
				continue
			}
			if n.Lost {
				out = append(out, Wait{ID: "lost-" + n.ID, Kind: "proof", Later: true, Person: p.ID, Name: p.Name, Title: Text{p.Name + " hat keinen Nachweis: " + n.Title.DE, p.Name + " has no proof: " + n.Title.EN}, Why: Text{lostText(n.Topic, first(p.Name)).DE, lostText(n.Topic, first(p.Name)).EN},
					Do:    &Act{Op: "remindAbout", Label: Text{"Noch einmal bitten", "Ask once more"}, In: map[string]any{"topic": n.Topic, "person": p.ID}},
					Other: []Act{{Op: "keepProof", Label: Text{"Braucht es nicht", "Is not needed"}, In: map[string]any{"person": p.ID, "kind": n.Topic, "state": "none"}}}, Page: "/people/" + p.ID})
				continue
			}
			key := n.Topic + n.Title.DE
			if by[key] == nil {
				by[key], order = &group{title: n.Title, first: n, who: p}, append(order, key)
			}
			by[key].names = append(by[key].names, first(p.Name))
		}
	}
	for _, key := range order {
		g := by[key]
		who := names(g.names)
		w := Wait{ID: "stuck-" + g.first.Topic + "-" + slug(g.title.DE), Kind: "proof", Due: g.first.Due, law: slices.Contains([]string{"hygiene", "measles", "youth", "driver", "forklift"}, g.first.Topic), Page: "/proofs", Title: Text{g.title.DE + ": es fehlt noch von " + who.DE, g.title.EN + ": still missing from " + who.EN},
			Why: Text{proofText[g.first.Topic].Why.DE + " Ich habe schon darum gebeten.", proofText[g.first.Topic].Why.EN + " I have asked for it already."},
			Do:  &Act{Op: "remindAbout", Label: Text{"Noch einmal erinnern", "Remind once more"}, In: map[string]any{"topic": g.first.Topic}}}
		if len(g.names) == 1 {
			w.Person, w.Name, w.Page = g.who.ID, g.who.Name, "/people/"+g.who.ID
		}
		out = append(out, w)
	}
	if slices.Contains(s.watch.Proofs, "firstaid") && aiders < need {
		n := Text{"noch jemanden, der einen Kurs gemacht hat", "one more person who took a course"}
		if x := number(need - aiders); need-aiders > 1 {
			n = Text{"noch " + strings.ToLower(x.DE) + " Leute, die einen Kurs gemacht haben", strings.ToLower(x.EN) + " more people who took a course"}
		}
		out = append(out, Wait{ID: "aiders", Kind: "proof", Later: true, Title: Text{"Wer kann bei euch Erste Hilfe?", "Who knows first aid here?"}, Page: "/proofs",
			Why: Text{fmt.Sprintf("Für %d Leute braucht ihr %s. Ein Tag reicht, die Berufsgenossenschaft zahlt ihn.", len(s.people), n.DE), fmt.Sprintf("For %d people you need %s. One day is enough, the accident insurer pays it.", len(s.people), n.EN)},
			Do:  &Act{Label: Text{"Jemanden eintragen", "Enter someone"}, Page: "/proofs?add=firstaid"}})
	}
	return out
}

// waitUnread is who has not confirmed a text, for who gave it: the day after
// the one they named, else after three weeks.
func (d *Do) waitUnread(s *shelf) []Wait {
	out := []Wait{}
	for _, b := range s.briefs {
		if b.Held || b.By != d.By.ID && (b.By != "" || !d.By.HR) {
			continue
		}
		var l []string
		for _, p := range s.people {
			for _, n := range s.told(p) {
				if n.Topic == b.ID && n.State == "late" && (n.named || s.day.Sub(n.Due) >= 14) && !s.away[p.ID] && p.ID != d.By.ID {
					l = append(l, first(p.Name))
				}
			}
		}
		if len(l) > 0 {
			who := names(l)
			out = append(out, Wait{ID: "unread-" + b.ID, Kind: "read", Later: true, Page: "/proofs", Title: Text{b.Title + ": noch nicht bestätigt von " + who.DE, b.Title + ": not confirmed yet by " + who.EN},
				Why: Text{"Erinnert habe ich schon. Oft hilft es, kurz hinzugehen und es zusammen zu lesen. Wer kein Konto hat, unterschreibt auf Papier.", "I have reminded them. Often it helps to go there and read it together. Whoever has no account signs on paper."},
				Do:  &Act{Op: "remindAbout", Label: Text{"Noch einmal erinnern", "Remind once more"}, In: map[string]any{"topic": b.ID}}})
		}
	}
	return out
}

func lostText(kind, name string) Text {
	if kind == "hygiene" {
		return Text{"Das Gesundheitsamt kann oft eine Zweitschrift ausstellen. Sonst macht " + name + " die Belehrung neu, das geht meist online und dauert eine Stunde. Wer nie mit offenen Lebensmitteln arbeitet, braucht sie nicht.", "The health office can often issue a copy. Otherwise " + name + " takes the instruction again, mostly online and in an hour. Whoever never works with open food does not need it."}
	}
	return Text{"Sprich kurz mit " + name + ". Vielleicht gibt es eine Zweitschrift, oder die Aufgabe braucht den Nachweis gar nicht.", "Have a word with " + name + ". Maybe there is a copy, or the job does not need the proof at all."}
}

// stuckRight says it kindly, and what holds: an extension asked for in time
// keeps the old permit alive (section 81 (4) AufenthG).
func stuckRight(p Person, n Duty) Wait {
	w := Wait{ID: "right-" + p.ID, Kind: "proof", Person: p.ID, Name: p.Name, Due: n.Due, law: true, Page: "/people/" + p.ID,
		Do: &Act{Op: "remindAbout", Label: Text{"Freundlich nachfragen", "Ask kindly"}, In: map[string]any{"topic": "right", "person": p.ID}}}
	name := first(p.Name)
	switch {
	case n.Until.IsZero():
		w.Title = Text{"Darf " + p.Name + " hier arbeiten? Die Antwort fehlt noch", "May " + p.Name + " work here? There is no answer yet"}
		w.Why = Text{"Die Firma muss das wissen, bevor jemand anfängt. Fragt alle gleich, egal woher sie kommen. Mit einem Pass aus der EU ist es sofort erledigt.", "The company has to know before someone starts. Ask everyone the same, wherever they are from. With an EU passport it is done at once."}
		w.Other = []Act{{Op: "keepProof", Label: Text{"Braucht keine Erlaubnis", "Needs no permit"}, In: map[string]any{"person": p.ID, "kind": "right", "state": "none"}}}
	case n.State == "late":
		w.Title = Text{"Die Arbeitserlaubnis von " + p.Name + " ist am " + german(n.Until) + " abgelaufen", "The work permit of " + p.Name + " ran out on " + short(n.Until).EN}
		w.Why = Text{"Sprich heute mit " + name + ". Wurde die Verlängerung vorher beantragt, gilt die alte weiter, und ein Foto der Bescheinigung reicht. Wurde sie das nicht, darf " + name + " bis dahin nicht arbeiten.", "Talk to " + name + " today. If the extension was asked for before, the old one goes on and a photo of the paper is enough. If not, " + name + " may not work until then."}
	default:
		w.Title = Text{"Die Arbeitserlaubnis von " + p.Name + " endet am " + german(n.Until), "The work permit of " + p.Name + " ends on " + short(n.Until).EN}
		w.Why = Text{name + " weiß Bescheid und hat noch nichts geschickt. Wichtig ist der Antrag vor dem letzten Tag: Dann gilt die alte Erlaubnis weiter, und niemand muss aufhören zu arbeiten.", name + " knows and has not sent anything yet. What matters is to apply before the last day: then the old permit goes on, and nobody has to stop working."}
	}
	return w
}

func number(n int) Text {
	de := []string{"Null", "Eine Person", "Zwei", "Drei", "Vier", "Fünf", "Sechs", "Sieben", "Acht", "Neun", "Zehn"}
	en := []string{"None", "One person", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"}
	if n < 0 || n >= len(de) {
		return Text{itoa(n), itoa(n)}
	}
	return Text{de[n], en[n]}
}

// lateHours names who has not noted hours the law wants within a week, once
// the week is over.
func (d *Do) lateHours(s *shelf) ([]Wait, error) {
	who, err := d.noters(s)
	if err != nil {
		return nil, err
	}
	var l []string
	one := Person{}
	for _, p := range who {
		days, err := d.untold(p, 14)
		if err != nil {
			return nil, err
		}
		if len(days) > 0 && law.NotedBy(days[0]).Before(s.day) {
			l, one = append(l, first(p.Name)), p
		}
	}
	if len(l) == 0 {
		return nil, nil
	}
	all := names(l)
	w := Wait{ID: "hours", Kind: "days", Page: "/time?person=" + one.ID, Title: Text{"Arbeitszeiten von " + all.DE + " fehlen seit über einer Woche", "Hours of " + all.EN + " have been missing for over a week"},
		Why: Text{"Beim Minijob und in einigen Branchen müssen die Stunden nach sieben Tagen aufgeschrieben sein. Der Zoll prüft das. Ich trage nie etwas ein, was mir niemand gesagt hat.", "For minijobs and in some trades hours have to be noted after seven days. Customs checks it. I never enter what nobody told me."},
		Do:  &Act{Op: "remindAbout", Label: Text{"Noch einmal erinnern", "Remind once more"}, In: map[string]any{"topic": "hours"}}}
	if len(l) == 1 {
		w.Person, w.Name = one.ID, one.Name
		w.Do.In["person"] = one.ID
	}
	return []Wait{w}, nil
}

// handing puts the list on the step: what people with this job usually get
// when someone comes, what is to come back when someone goes.
func (d *Do) handing(w *Wait, p Person, plan string) error {
	if plan == "in" {
		l, err := d.usual(p)
		if err != nil || len(l) == 0 {
			return err
		}
		w.Title = Text{p.Name + " bekommt: " + and(l, "und"), p.Name + " gets: " + and(l, "and")}
		w.Why = Text{"Das hatten die Letzten mit dieser Arbeit auch. " + first(p.Name) + " bestätigt es dann mit einem Klick.", "The last ones with this job had the same. " + first(p.Name) + " then confirms it with one press."}
		w.Do = &Act{Op: "handOutThings", Label: Text{"Alles ausgegeben", "All handed out"}, In: map[string]any{"person": p.ID, "things": l}}
		w.Other = []Act{{Label: Text{"Etwas anderes", "Something else"}, Page: "/people/" + p.ID + "?hand=1"}}
		return nil
	}
	l, err := d.thingsOf(p.ID)
	if err != nil || len(l) == 0 {
		return err
	}
	all := []string{}
	for _, x := range l {
		all = append(all, x.Name)
	}
	w.Title = Text{"Von " + p.Name + " zurück: " + and(all, "und"), "Back from " + p.Name + ": " + and(all, "and")}
	w.Do = &Act{Op: "takeThingsBack", Label: Text{"Alles zurück", "All back"}, In: map[string]any{"person": p.ID}}
	w.Other = []Act{{Label: Text{"Etwas fehlt", "Something is missing"}, Page: "/people/" + p.ID}}
	return nil
}

// stepsIn are the steps the trade and the last people with the same job add
// for someone new.
func (d *Do) stepsIn(p Person) ([]planned, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	out := []planned{}
	if s.AtOnce {
		due := p.Start.Add(-1)
		for due.Weekday() == time.Saturday || due.Weekday() == time.Sunday {
			due = due.Add(-1)
		}
		out = append(out, planned{"atonce", "people", civil.Max(d.today(), due)})
	}
	l, err := d.usual(p)
	if len(l) > 0 {
		out = append(out, planned{"things", "lead", p.Start})
	}
	return out, err
}

// stepsOut adds the word to the immigration office when a job somebody has a
// permit for ends before the permit does.
func (d *Do) stepsOut(p Person) ([]planned, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM proofs WHERE person = ? AND kind = 'right' AND state = 'kept' AND over = 0 AND until > ?`, p.ID, p.End)
	if n == 0 || err != nil {
		return nil, err
	}
	return []planned{{"permit", "people", law.Tell(d.today())}}, nil
}

// proofs is the round's part: it asks people in time, and again once, before
// anyone else hears of it.
func (r *round) proofs() error {
	s, err := r.shelf("")
	if err != nil {
		return err
	}
	hold := map[string][]string{}
	for _, p := range s.people {
		if s.away[p.ID] {
			continue // nobody is reminded while they are off or ill
		}
		var read []Duty
		for _, n := range s.told(p) {
			if n.Sort == "held" && n.State != "said" {
				if n.due() && p.Lead != "" && p.Start.Sub(s.day) <= 3 {
					hold[p.Lead] = append(hold[p.Lead], n.Topic)
				}
				continue
			}
			if n.yours() && n.Asks == "" {
				read = append(read, n)
			}
		}
		if err := r.reading(p, read, false); err != nil {
			return err
		}
		for _, n := range s.shown(p) {
			if err := r.asking(p, n, false); err != nil {
				return err
			}
		}
	}
	note, err := r.noters(s)
	if err != nil {
		return err
	}
	for _, p := range note {
		if err := r.hours(p); err != nil {
			return err
		}
	}
	for _, b := range s.briefs {
		for lead, l := range hold {
			if !slices.Contains(l, b.ID) {
				continue
			}
			to, err := r.person(lead)
			if err != nil {
				return err
			}
			// Once a month, and at once when a day was named.
			at, by := s.day.String()[:7], s.please(b.Due)
			if by.DE != "" {
				at = b.Due.String()
			}
			ask := also(also(Text{"Es ist Zeit, mit deinen Leuten durchzugehen, worauf es ankommt: " + b.Title + ".", "It is time to go through what matters with your people: " + b.Title + "."}, by),
				Text{"Die Stichpunkte liegen bereit. Danach trägst du ein, wer dabei war.", "The points are ready. Afterwards you enter who was there."})
			if err := r.once(Note{Key: "hold-" + b.ID + "-" + lead + "-" + at, Person: lead, Kind: "hold", Words: Text{"Daran erinnert: " + b.Title, "Reminded you: " + b.Title}},
				&Letter{To: to, Subject: Text{"Zehn Minuten mit deinem Team: " + b.Title, "Ten minutes with your team: " + b.Title}, Page: "/proofs?hold=" + b.ID, Button: Text{"Stichpunkte ansehen", "See the points"},
					Body: Text{"Hallo " + first(to.Name) + ",\n\n" + ask.DE, "Hello " + first(to.Name) + ",\n\n" + ask.EN}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// reading writes one mail about everything somebody has to read, on the first
// day and again a week later, or the day before the one somebody named. Now: a
// person asked for it to go out again.
func (r *round) reading(p Person, read []Duty, now bool) error {
	if p.Sub == "" || p.Mail == "" && p.OwnMail == "" {
		return nil // without an account nobody can confirm: they sign on paper
	}
	var fresh []string
	l := Text{}
	for _, n := range read {
		stage := "1"
		if n.Due.Before(r.day) || n.named && n.Due.Sub(r.day) <= 1 || n.State == "said" && r.day.Sub(n.On) >= 7 {
			stage = "2"
		}
		if now {
			stage = r.day.String()
		}
		ok, err := r.touched(`INSERT INTO notes (key, person, about, kind, at, words) VALUES (?, ?, ?, 'read', ?, ?) ON CONFLICT (key) DO NOTHING`,
			"read-"+n.Topic+"-"+p.ID+"-"+n.Due.String()+n.On.String()+"-"+stage, p.ID, p.ID, r.stamp(), asJSON(Text{"Dir etwas zum Lesen geschickt: " + n.Title.DE, "Sent you something to read: " + n.Title.EN}))
		if err != nil {
			return err
		}
		if ok {
			fresh = append(fresh, n.Title.DE)
			at := Text{}
			if n.named && !n.Due.Before(r.day) {
				at = Text{" (bis " + theDay(n.Due).DE + ")", " (by " + theDay(n.Due).EN + ")"}
			}
			l = Text{l.DE + "\n- " + n.Title.DE + at.DE, l.EN + "\n- " + n.Title.EN + at.EN}
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	r.out = append(r.out, Letter{To: p, Page: "/read", Button: Text{"Lesen und bestätigen", "Read and confirm"}, Subject: Text{"Bitte lies kurz: " + fresh[0], "Please read: " + fresh[0]},
		Body: Text{"Hallo " + first(p.Name) + ",\n\ndas ist für dich zum Lesen und Bestätigen:\n" + l.DE + "\n\nEs dauert ein paar Minuten und geht auch am Handy. Ist etwas unklar, stell deine Frage gleich dort.", "Hello " + first(p.Name) + ",\n\nthis is for you to read and confirm:\n" + l.EN + "\n\nIt takes a few minutes and works on the phone. If something is unclear, ask right there."}})
	return nil
}

// asking writes to a person about one proof: when it is time, and again when
// it gets tight.
func (r *round) asking(p Person, n Duty, now bool) error {
	if !n.due() || n.Seen && !now || n.Lost && !now {
		return nil
	}
	stage := "1"
	if n.State == "late" || n.Until.IsZero() && n.Due.Sub(r.day) <= 3 || !n.Until.IsZero() && n.Until.Sub(r.day) <= 28 {
		stage = "2"
	}
	if now {
		stage, n.Lost = r.day.String(), false
	}
	w := askFor(p, n)
	page := w.Page
	if page == "" || n.Topic == "right" && n.ID == "" {
		page = "/"
	}
	var reads Person
	if p.Sub == "" { // no account yet, so nowhere to upload it: the photo comes back by mail, in time for the first day
		hr, err := r.HRPeople()
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(hr, func(x Person) bool { return x.ID == r.By.ID }); i > 0 {
			hr[0], hr[i] = hr[i], hr[0]
		}
		by := Text{}
		if p.Start.After(r.day) {
			by = Text{" vor deinem ersten Tag " + OnDay(p.Start).DE, " before your first day " + OnDay(p.Start).EN}
		}
		how := Text{"Zeig es" + by.DE + " der Person, die sich bei euch um Personal kümmert.", "Show it" + by.EN + " to the person who looks after people."}
		if len(hr) > 0 && hr[0].Reach() != "" {
			reads = hr[0]
			how = Text{"Antworte" + by.DE + " mit dem Foto auf diese Mail, " + first(reads.Name) + " bekommt es dann.", "Answer this mail with the photo" + by.EN + ", " + first(reads.Name) + " gets it then."}
		}
		w.Why = Text{w.Why.DE + "\n\nDu hast hier noch kein Konto. " + how.DE, w.Why.EN + "\n\nYou have no account here yet. " + how.EN}
	}
	subject := w.Title
	if n.Topic == "right" && n.ID != "" { // a subject line shows on a locked phone
		subject = Text{"Bitte schau kurz in deine Akte", "Please have a look at your file"}
		w.Why = Text{w.Title.DE + ".\n\n" + w.Why.DE, w.Title.EN + ".\n\n" + w.Why.EN}
	}
	return r.once(Note{Key: "proof-" + n.Topic + n.ID + "-" + p.ID + "-" + n.Due.String() + "-" + stage, Person: p.ID, About: p.ID, Kind: "proof", Words: Text{"Dich gebeten: " + w.Title.DE, "Asked you: " + w.Title.EN}},
		&Letter{To: p, Answer: reads, Subject: subject, Page: page, Button: Text{"Ansehen", "Have a look"}, Body: Text{"Hallo " + first(p.Name) + ",\n\n" + w.Why.DE, "Hello " + first(p.Name) + ",\n\n" + w.Why.EN}})
}

// hours reminds somebody on the fifth day of hours that have to be noted by
// the seventh (section 17 (1) MiLoG).
func (r *round) hours(p Person) error {
	days, err := r.untold(p, 14)
	if err != nil {
		return err
	}
	days = slices.DeleteFunc(days, func(x civil.Date) bool { return r.day.Sub(x) < 5 })
	if len(days) == 0 {
		return nil
	}
	x := days[len(days)-1]
	return r.once(Note{Key: "hours-" + p.ID + "-" + x.String(), Person: p.ID, About: p.ID, Kind: "days", Words: Text{"An deine Stunden vom " + short(x).DE + " erinnert", "Reminded you of your hours on " + short(x).EN}},
		&Letter{To: p, Subject: Text{"Bitte trag deine Stunden vom " + short(x).DE + " ein", "Please enter your hours for " + short(x).EN}, Page: "/time", Button: Text{"Eintragen", "Enter them"},
			Body: Text{"Hallo " + first(p.Name) + ",\n\nwie lange hast du am " + short(x).DE + " gearbeitet? Das Gesetz will deine Stunden nach spätestens sieben Tagen aufgeschrieben haben, also bis zum " + short(law.NotedBy(x)).DE + ". Es ist ein Klick.", "Hello " + first(p.Name) + ",\n\nhow long did you work on " + short(x).EN + "? The law wants your hours noted after seven days at the latest, so by " + short(law.NotedBy(x)).EN + ". It is one press."}})
}

// Reminded is who got a mail now, and why the others whom it concerns did not.
type Reminded struct {
	People  []string `json:"people" jsonschema:"who got a mail now"`
	Says    Text     `json:"says,omitzero" jsonschema:"who else it is missing from and why they got none"`
	Letters []Letter `json:"-"`
}

// Remind asks once more, now: about a kind of proof, a text, or hours, one
// person or everyone who is missing. Who is ill or off is left alone.
func (d *Do) Remind(topic, person string) (x Reminded, err error) {
	if _, paper := proofText[topic]; paper && !d.By.HR && !law.ProofOf(topic).Seen {
		return x, errNotYours // said before looking, so the answer tells a lead nothing
	}
	s, err := d.shelf(person)
	if err != nil {
		return x, err
	}
	r := &round{Do: d, day: d.today()}
	x.People = []string{}
	var away, today, mail []string
	for _, p := range s.people {
		if !d.By.HR && !s.leads(d.By.ID, p) {
			if person != "" {
				return x, errNotYours
			}
			continue
		}
		if p.ID == d.By.ID {
			continue
		}
		read := slices.DeleteFunc(slices.Clone(s.told(p)), func(n Duty) bool { return n.Topic != topic || !n.yours() })
		show := slices.DeleteFunc(slices.Clone(s.shown(p)), func(n Duty) bool { return n.Topic != topic || !n.due() })
		var hours []civil.Date
		if topic == "hours" && p.Stage(s.day) == "here" {
			if hours, err = d.untold(p, 62); err != nil {
				return x, err
			}
		}
		switch {
		case len(read)+len(show)+len(hours) == 0:
			continue
		case s.away[p.ID]:
			away = append(away, p.Name)
			continue
		case p.Mail == "" && p.OwnMail == "", len(read) > 0 && p.Sub == "":
			mail = append(mail, p.Name)
			continue
		}
		before := len(r.out)
		for _, n := range read {
			err = errors.Join(err, r.reading(p, []Duty{n}, true))
		}
		for _, n := range show {
			err = errors.Join(err, r.asking(p, n, true))
		}
		if len(hours) > 0 {
			err = errors.Join(err, r.hoursNow(p, hours[0]))
		}
		if err != nil {
			return x, err
		}
		if len(r.out) > before {
			x.People = append(x.People, p.Name)
		} else {
			today = append(today, p.Name)
		}
	}
	x.Letters = r.out
	why := func(l []string, one, many Text) {
		if len(l) == 0 {
			return
		}
		v := many
		if len(l) == 1 {
			v = one
		}
		x.Says.DE, x.Says.EN = strings.TrimSpace(x.Says.DE+" "+and(l, "und")+v.DE), strings.TrimSpace(x.Says.EN+" "+and(l, "and")+v.EN)
	}
	why(today, Text{" hat heute schon eine Mail bekommen.", " got a mail today already."}, Text{" haben heute schon eine Mail bekommen.", " got a mail today already."})
	why(away, Text{" ist heute nicht da.", " is not here today."}, Text{" sind heute nicht da.", " are not here today."})
	why(mail, Text{" hat noch kein Konto oder keine Mailadresse.", " has no account or no mail address yet."}, Text{" haben noch kein Konto oder keine Mailadresse.", " have no account or no mail address yet."})
	return x, nil
}

// hoursNow reminds of every day somebody has not told yet: a person asked for it.
func (r *round) hoursNow(p Person, since civil.Date) error {
	return r.once(Note{Key: "hours-now-" + p.ID + "-" + r.day.String(), Person: p.ID, About: p.ID, Kind: "days", Words: Text{"An deine offenen Stunden erinnert", "Reminded you of your open hours"}},
		&Letter{To: p, Subject: Text{"Deine Stunden fehlen noch", "Your hours are still missing"}, Page: "/time", Button: Text{"Eintragen", "Enter them"},
			Body: Text{"Hallo " + first(p.Name) + ",\n\nseit dem " + short(since).DE + " fehlen Stunden von dir. Schau bitte heute kurz drüber, es ist schon ausgefüllt, wie deine Tage sonst sind.", "Hello " + first(p.Name) + ",\n\nhours of yours have been missing since " + short(since).EN + ". Please have a quick look today, they are filled in the way your days usually are."}})
}

// Cleared says a question about a briefing was answered: the person can
// confirm it now.
func (d *Do) Cleared(id, person string) error {
	p, err := d.may(person)
	if err != nil {
		return err
	}
	if p.ID == d.By.ID && !d.By.HR {
		return errNotYours
	}
	return d.exec(`UPDATE confirms SET asks = '' WHERE briefing = ? AND person = ? AND at = ''`, id, p.ID)
}
