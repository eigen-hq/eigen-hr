package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// What the app says and writes around a child, a time at home and other
// hours: the cards of who has something to do, the letters, the reminders.

// long is a day in a sentence: 3. März 2027.
func long(d civil.Date) Text {
	return Text{fmt.Sprintf("%d. %s %d", d.Day(), monthName(d).DE, d.Year()), d.Time().Format("2 January 2006")}
}

func init() {
	for k, v := range map[string]struct{ Title, Why Text }{
		"family/authority": {Text{"Der Behörde Bescheid sagen", "Tell the authority"}, Text{"Die Behörde für Arbeitsschutz muss gleich davon wissen. Den Brief habe ich geschrieben, und dort steht, wohin er geht.", "The authority for occupational safety has to know at once. I wrote the letter, and it says where it goes."}},
		"family/place":     {Text{"Arbeitsplatz prüfen, Gespräch anbieten", "Check the workplace, offer a talk"}, Text{"Was gilt, steht schon im Brief.", "What holds is in the letter already."}},
		"family/payroll":   {Text{"Dem Lohnbüro den Mutterschutz melden", "Tell the payroll office of the protection"}, Text{"Es rechnet den Zuschuss aus und holt ihn von der Krankenkasse zurück. Euch kostet er nichts.", "It works out the top-up and gets it back from the health insurer. It costs you nothing."}},
		"family/birthday":  {Text{"Der Geburtstag des Kindes fehlt noch", "The child's birthday is still missing"}, Text{"Danach richtet sich, bis wann der Mutterschutz geht. Frag behutsam nach, nicht immer geht alles gut.", "The end of the protection depends on it. Ask gently, not everything always goes well."}},
		"family/born":      {Text{"Dem Lohnbüro die Geburt melden", "Tell the payroll office of the birth"}, Text{"Damit steht fest, bis wann der Mutterschutz geht.", "It settles until when the protection goes."}},
		"family/rest":      {Text{"Dem Lohnbüro eine Schutzzeit melden", "Tell the payroll office of a protected time"}, Text{"Das Gehalt läuft weiter, und die Krankenkasse erstattet es. Sonst ist nichts zu tun. Sprich das Thema bitte nicht an, solange es niemand von selbst tut.", "Pay goes on, and the health insurer refunds it. There is nothing else to do. Please do not bring it up unless they do."}},
		"family/lead":      {Text{"Weiß deine Leitung schon Bescheid?", "Does who leads you know yet?"}, Text{"", ""}},
		"family/parental":  {Text{"Möchtest du Elternzeit nehmen?", "Would you like to take parental leave?"}, Text{"", ""}},
		"family/cover":     {Text{"Vertretung planen", "Plan who stands in"}, Text{"", ""}},
		"family/return":    {Text{"Über die Rückkehr sprechen", "Talk about coming back"}, Text{"Wie viele Stunden, welche Tage, was hat sich geändert? Ein Anruf jetzt spart am ersten Tag viel.", "How many hours, which days, what has changed? A call now saves much on the first day."}},
		"family/back":      {Text{"Bald bist du wieder da", "You will be back soon"}, Text{"", ""}},
		"family/first":     {Text{"Den ersten Tag zurück planen", "Plan the first day back"}, Text{"Wer ist da, was ist neu, und was braucht noch Zeit? Schön, wenn jemand den Kaffee bereithält.", "Who is there, what is new, and what needs time? Nice if someone has the coffee ready."}},
	} {
		StepText[k] = v
	}
}

// waitFamily are the open steps around a child, each with the one thing to do.
func (d *Do) waitFamily() ([]Wait, error) {
	steps, err := list(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE plan = 'family' AND done = '' AND due <= ? ORDER BY due, pos`, d.today().Add(2))
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, s := range steps {
		p, err := d.person(s.Person)
		if err != nil {
			return nil, err
		}
		if !d.mine(s, p) {
			continue
		}
		t, page, name := StepText["family/"+s.Key], "/people/"+p.ID, first(p.Name)
		w := Wait{ID: s.ID, Kind: "family", Person: p.ID, Name: p.Name, Due: s.Due, law: s.Key == "authority" || s.Key == "place", Title: Text{p.Name + ": " + t.Title.DE, p.Name + ": " + t.Title.EN}, Why: t.Why, Page: page}
		if !d.By.HR && p.ID != d.By.ID {
			w.Kind = "away" // who leads them plans for the time, and is not told what it is for
		}
		done := Act{Op: "tickStep", Label: Text{"Erledigt", "Done"}, In: map[string]any{"id": s.ID}}
		letter := func(which string) *Act {
			return &Act{Op: "draftFamilyLetter", Label: Text{"Brief ansehen", "See the letter"}, In: map[string]any{"person": p.ID, "which": which}}
		}
		c, ok, err := d.child(p.ID)
		if err != nil {
			return nil, err
		}
		if !ok && (s.Who == "person" || s.Key != "rest" && s.Who == "people") {
			continue // nothing is said of a child that is not there
		}
		k := kid(c)
		switch s.Key {
		case "authority":
			quiet := Text{" Sonst weiß es hier noch niemand.", " Nobody else here knows yet."}
			if c.LeadKnows {
				quiet = Text{}
			}
			w.Why = Text{name + " erwartet ein Kind, um den " + long(c.Due).DE + "." + quiet.DE + " " + t.Why.DE, name + " is expecting a child, around " + long(c.Due).EN + "." + quiet.EN + " " + t.Why.EN}
			w.Do, w.Other = letter("authority"), []Act{done}
		case "place":
			over, err := d.overLimits(p, d.today().Add(-28))
			if err != nil {
				return nil, err
			}
			w.Why = Text{over.DE + "Ab jetzt gelten höchstens achteinhalb Stunden am Tag, nicht vor 6 und nicht nach 20 Uhr, nicht am Sonntag, nichts Schweres. Der Brief an " + name + " ist fertig, mit dem Angebot zu reden.",
				over.EN + "From now on it is eight and a half hours a day at most, not before 6 and not after 20:00, not on Sundays, nothing heavy. The letter to " + name + " is ready, with the offer of a talk."}
			w.Do, w.Other = letter("talk"), []Act{done}
		case "payroll", "born", "rest":
			w.Do, w.Other = &Act{Op: "tellPayrollOfChild", Label: Text{"Dem Lohnbüro schicken", "Send to the payroll office"}, In: map[string]any{"person": p.ID}}, []Act{done}
		case "birthday":
			w.Do = &Act{Label: Text{"Zur Akte", "To the file"}, Page: page}
		case "lead":
			lead := first(d.Name(p.Lead))
			w.Title = Text{"Weiß " + lead + " schon Bescheid?", "Does " + lead + " know yet?"}
			w.Why = Text{"Am " + long(k.Rests.From).DE + " beginnt dein Mutterschutz. Mit etwas Vorlauf lässt sich gut planen, wer für dich einspringt. Ich sage es nur, wenn du es möchtest.", "Your protection begins on " + long(k.Rests.From).EN + ". With some time ahead it is easy to plan who stands in for you. I only say it if you want me to."}
			w.Do = &Act{Op: "tellChild", Label: Text{lead + " Bescheid sagen", "Tell " + lead}, In: map[string]any{"leadKnows": true}}
			done.Label = Text{"Das mache ich selbst", "I do it myself"}
			w.Other, w.Page = []Act{done}, "/leave"
		case "parental":
			by := long(k.ParentalBy)
			w.Title = t.Title
			// Before the best days it stands here only for two days.
			w.Why = Text{"Soll sie gleich nach der Geburt beginnen, melde sie " + d.Stretch(k.ParentalBest.From, k.ParentalBy).DE + " an. Ab dann darf dir die Firma auch nicht mehr kündigen. Ablehnen kann sie niemand.", "If it is to begin right after the birth, ask for it " + d.Stretch(k.ParentalBest.From, k.ParentalBy).EN + ". From then on the company may not give you notice either. Nobody can refuse it."}
			if c.Role == "mother" {
				w.Why = Text{"Soll sie direkt an den Mutterschutz anschließen, sag es bis zum " + by.DE + ". Ablehnen kann sie niemand.", "If it is to follow right on the protection, say so by " + by.EN + ". Nobody can refuse it."}
			}
			if d.today().After(k.ParentalBy) {
				w.Why = Text{"Sie beginnt sieben Wochen, nachdem du es sagst. Ablehnen kann sie niemand.", "It begins seven weeks after you say so. Nobody can refuse it."}
			}
			done.Label = Text{"Jetzt nicht", "Not now"}
			w.Do, w.Other, w.Page = &Act{Label: Text{"Elternzeit planen", "Plan parental leave"}, Page: "/leave?plan=parental"}, []Act{done}, "/leave"
		case "cover":
			if w.Why, err = d.cover(p); err != nil {
				return nil, err
			}
			w.Do = &done
		case "back":
			w.Title, w.Page = t.Title, "/leave"
			if s, ok, err := d.stretch(p.ID); err != nil {
				return nil, err
			} else if ok {
				at, err := d.workday(p, s.To.Add(1))
				if err != nil {
					return nil, err
				}
				w.Why = Text{"Dein erster Tag ist der " + long(at).DE + ". Passen deine Stunden von früher noch? Wenn nicht, ist jetzt die Zeit, das zu sagen.", "Your first day is " + long(at).EN + ". Do your hours from before still fit? If not, now is the time to say so."}
			}
			done.Label = Text{"Sie passen", "They fit"}
			w.Do, w.Other = &Act{Label: Text{"Andere Stunden wünschen", "Ask for other hours"}, Page: "/leave?plan=hours"}, []Act{done}
		default:
			w.Do = &done
		}
		out = append(out, w)
	}
	if !d.By.HR {
		return out, nil
	}
	more, err := d.waitLetters()
	return append(out, more...), err
}

// waitLetters are what the company owes in writing and has not sent: the
// certificate of a parental leave, the change of a contract after a yes.
func (d *Do) waitLetters() ([]Wait, error) {
	l, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE state = 'draft' AND (terms = 'family/certificate' OR kind = 'change' AND person IN (SELECT person FROM wishes WHERE kind = 'hours' AND state = 'yes')) ORDER BY made`)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, x := range l {
		name := d.Name(x.Person)
		w := Wait{ID: x.ID, Kind: "family", Person: x.Person, Name: name, Page: "/papers/" + x.ID, Title: Text{name + ": Elternzeit bescheinigen", name + ": Certify the parental leave"},
			Why: Text{"Die Bescheinigung steht " + first(name) + " zu, zum Beispiel für das Elterngeld. Sie ist fertig.", first(name) + " has a right to the certificate, for the parental allowance for example. It is ready."},
			Do:  &Act{Op: "sendPaper", Label: Text{"Schicken", "Send it"}, In: map[string]any{"id": x.ID}}, Other: []Act{{Label: Text{"Erst lesen", "Read it first"}, Page: "/papers/" + x.ID}}}
		if x.Kind == "change" {
			w.Title = Text{name + ": Die neuen Stunden schriftlich festhalten", name + ": Put the new hours in writing"}
			w.Why = Text{"Der Entwurf ist fertig, mit Stunden, Gehalt und Urlaub. Spätestens am ersten Tag damit muss " + first(name) + " ihn haben.", "The draft is ready, with hours, pay and leave. " + first(name) + " needs to have it on the first day of them at the latest."}
			w.Do, w.Other = &Act{Label: Text{"Lesen und schicken", "Read and send"}, Page: w.Page}, nil
		}
		out = append(out, w)
	}
	return out, nil
}

// overLimits says how someone's days of late go beyond what an expecting
// mother may work (sections 4 to 6 MuSchG); empty when they do not.
func (d *Do) overLimits(p Person, since civil.Date) (Text, error) {
	how, hour, err := d.beyond(p, since)
	name := first(p.Name)
	switch how {
	case "early":
		return Text{fmt.Sprintf("%s fängt oft schon vor 6 Uhr an, zuletzt um %s. Das geht jetzt nicht mehr. ", name, hour), fmt.Sprintf("%s often starts before 6, as early as %s. That is no longer allowed. ", name, hour)}, err
	case "late":
		return Text{name + " arbeitet manchmal nach 20 Uhr. Das geht jetzt nicht mehr. ", name + " sometimes works after 20:00. That is no longer allowed. "}, err
	case "long":
		return Text{name + " hatte zuletzt Tage mit mehr als achteinhalb Stunden. Das geht jetzt nicht mehr. ", name + " had days of more than eight and a half hours of late. That is no longer allowed. "}, err
	case "sunday":
		return Text{name + " arbeitet manchmal am Sonntag. Das geht jetzt nur noch, wenn " + name + " es selbst möchte. ", name + " sometimes works on Sundays. Now only if " + name + " wants to. "}, err
	}
	return Text{}, err
}

func (d *Do) beyond(p Person, since civil.Date) (how, hour string, err error) {
	l, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND day >= ?`, p.ID, since)
	if err != nil {
		return "", "", err
	}
	early, late, long, sunday := false, false, false, false
	at := 24 * 60
	for _, x := range l {
		if len(x.Work) == 0 {
			continue
		}
		if from := x.Work[0].From; from < 6*60 {
			early, at = true, min(at, from)
		}
		late = late || x.Work[len(x.Work)-1].To > 20*60
		long = long || (law.Worked{Day: x.Day, Work: x.Work, Breaks: x.Break}).Minutes() > 510
		sunday = sunday || x.Day.Weekday() == 0
	}
	switch {
	case early:
		return "early", fmt.Sprintf("%d:%02d", at/60, at%60), nil
	case late:
		return "late", "", nil
	case long:
		return "long", "", nil
	case sunday:
		return "sunday", "", nil
	}
	return "", "", nil
}

// ChildLook is what holds around a child on its way, worked out for nobody
// but who asks: nothing of it is kept, and nobody learns of the question.
type ChildLook struct {
	Role       string      `json:"role"`
	Rests      *civil.Span `json:"rests,omitempty" jsonschema:"when a mother does not work around the birth, with full pay"`
	ParentalAt civil.Date  `json:"parentalAt" jsonschema:"the first possible day of parental leave"`
	ParentalBy civil.Date  `json:"parentalBy" jsonschema:"the last day to ask for it from then on"`
	SafeTo     civil.Date  `json:"safeTo,omitzero" jsonschema:"no notice until then"`
	TellBy     civil.Date  `json:"tellBy" jsonschema:"by when it makes sense to tell"`
	Says       []Text      `json:"says"`
}

// LookAtChild works that out from the expected day.
func (d *Do) LookAtChild(due civil.Date, role string) (out ChildLook, err error) {
	p, err := d.person(d.By.ID)
	if err != nil {
		return out, err
	}
	if due.IsZero() {
		return out, bad("due", Text{"Wann ist es ungefähr so weit?", "When will it be, roughly?"}, Text{"Aus dem Termin rechne ich alles Weitere aus.", "I work out everything else from that day."}, Text{"Nenn mir den errechneten Termin. Ich behalte ihn nicht.", "Name the expected day. I do not keep it."})
	}
	if err := cmp.Or(d.expected(due), carries(role)); err != nil {
		return out, err
	}
	k, today := kid(Child{Role: role, Due: due}), d.today()
	out = ChildLook{Role: role, Rests: k.Rests, ParentalAt: k.ParentalAt, ParentalBy: k.ParentalBy, SafeTo: k.SafeTo}
	say := func(de, en string) { out.Says = append(out.Says, Text{de, en}) }
	by := Text{"sag es bis zum " + long(k.ParentalBy).DE, "say so by " + long(k.ParentalBy).EN}
	if today.After(k.ParentalBy) {
		by = Text{"sag es gleich, denn sie beginnt sieben Wochen danach", "say so now, as it begins seven weeks after that"}
	}
	if role == "parent" {
		out.TellBy = civil.Max(today, k.ParentalBy)
		// Section 18 (1) BEEG: from the asking on, eight weeks before at the earliest.
		if since := k.ParentalBest.From; since.After(today) {
			week := d.Stretch(since, k.ParentalBy)
			say("Möchtest du von der Geburt an Elternzeit, melde sie am besten "+week.DE+" an. Ablehnen kann sie niemand.", "If you would like parental leave from the birth on, it is best to ask for it "+week.EN+". Nobody can refuse it.")
			say("Mach es nicht früher: Vor einer Kündigung schützt sie dich erst ab dem "+long(since).DE+", und dann bis sie vorbei ist.", "Do not ask sooner: it protects you from a notice only from "+long(since).EN+" on, and then until it is over.")
		} else {
			say("Möchtest du von der Geburt an Elternzeit, "+by.DE+". Ablehnen kann sie niemand.", "If you would like parental leave from the birth on, "+by.EN+". Nobody can refuse it.")
			say("Sobald du es sagst und bis sie vorbei ist, darf dir die Firma nicht mehr kündigen.", "Once you say so and until it is over, the company may not give you notice.")
		}
		say("Vorher musst du nichts sagen.", "You do not have to say anything before that.")
	} else {
		// Section 3 MuSchG.
		say("Vom "+long(k.Rests.From).DE+" bis zum "+long(k.Rests.To).DE+" bist du im Mutterschutz und zu Hause, mit vollem Gehalt. Kommt das Kind früher oder später, rückt das Ende mit.", "From "+long(k.Rests.From).EN+" to "+long(k.Rests.To).EN+" you are protected and at home, with full pay. If the child comes sooner or later, the end moves along.")
		say("Soll die Elternzeit gleich danach beginnen, "+by.DE+". Ablehnen kann sie niemand.", "If parental leave is to begin right after that, "+by.EN+". Nobody can refuse it.")
		// Section 17 (1) MuSchG: also when she says it within two weeks after a notice.
		say("Kündigen darf dir die Firma jetzt schon nicht, und auch nicht bis zum "+long(k.SafeTo).DE+". Käme trotzdem eine Kündigung, sag innerhalb von zwei Wochen, dass du schwanger bist.", "The company may not give you notice from now on, and not until "+long(k.SafeTo).EN+". If a notice came all the same, say within two weeks that you are pregnant.")
		// Sections 4, 5, 7, 10 and 11 MuSchG hold once the company knows.
		say("Sobald du es sagst, arbeitest du höchstens achteinhalb Stunden am Tag, nicht vor 6 und nicht nach 20 Uhr, und nichts, was dir oder dem Kind schaden kann. Zur Vorsorge gehst du in bezahlter Zeit.", "Once you say it, you work eight and a half hours a day at most, not before 6 and not after 20:00, and nothing that can harm you or the child. You go to check-ups in paid time.")
		// She should say it as soon as she knows (section 15 (1) MuSchG), but
		// nothing happens to her if she does not.
		how, hour, err := d.beyond(p, today.Add(-28))
		if err != nil {
			return out, err
		}
		out.TellBy = today
		now := map[string]Text{
			"early":  {"Du fängst zurzeit oft vor 6 Uhr an, zuletzt um " + hour + ".", "You often start before 6 at present, as early as " + hour + "."},
			"late":   {"Du arbeitest zurzeit manchmal nach 20 Uhr.", "You sometimes work after 20:00 at present."},
			"long":   {"Du hattest zuletzt Tage mit mehr als achteinhalb Stunden.", "You had days of more than eight and a half hours of late."},
			"sunday": {"Du arbeitest zurzeit manchmal am Sonntag.", "You sometimes work on Sundays at present."},
		}[how]
		switch week13 := due.Add(-28 * 7); {
		case how != "":
			say(now.DE+" Das hört erst auf, wenn du es sagst. Deshalb würde ich nicht lange warten.", now.EN+" That only stops once you say it. So I would not wait long.")
		case week13.After(today):
			out.TellBy = week13
			say("Einen festen Tag dafür gibt es nicht. Viele warten die ersten zwölf Wochen ab, bei dir bis zum "+long(week13).DE+". Hebst du schwer oder arbeitest du mit Hitze oder scharfen Mitteln, sag es lieber gleich.", "There is no fixed day for it. Many wait for the first twelve weeks to pass, with you until "+long(week13).EN+". If you lift heavy things or work with heat or harsh substances, better say it now.")
		default:
			say("Einen festen Tag dafür gibt es nicht. Ich würde es bald sagen, dann gilt der Schutz, und es bleibt Zeit, eine Vertretung zu finden.", "There is no fixed day for it. I would say it soon, then the protection holds and there is time to find somebody to stand in.")
		}
	}
	money, err := d.allowance(k.Child, k.ParentalAt)
	if err != nil {
		return out, err
	}
	out.Says = append(out.Says, money...)
	say("Das bleibt unter uns: Ich habe nichts davon gespeichert, und niemand erfährt, dass du gefragt hast.", "This stays between us: I kept nothing of it, and nobody learns that you asked.")
	return out, nil
}

// allowance says to a parent what they live on in a parental leave from a day on,
// as the company pays nothing then (sections 1, 4 and 7 BEEG).
func (d *Do) allowance(c Child, from civil.Date) ([]Text, error) {
	out := []Text{{"In der Elternzeit zahlt die Firma kein Gehalt. Stattdessen gibt es Elterngeld vom Staat, wenn du es für mindestens zwei Monate nimmst. Beantrag es bald nach der Geburt bei der Elterngeldstelle, rückwirkend gibt es nur drei Monate.",
		"The company pays nothing during parental leave. Instead there is parental allowance from the state, if you take it for two months at least. Apply for it soon after the birth at the parental allowance office, as it is paid back for three months only."},
		{"Beide Eltern zugleich bekommen das volle Elterngeld nur in einem der ersten zwölf Monate. Ausnahmen gibt es zum Beispiel bei Zwillingen oder einer sehr frühen Geburt.",
			"Both parents at the same time get the full allowance in one of the first twelve months only. There are exceptions, for twins or a very early birth for example."}}
	if !from.Before(c.day().AddMonths(14)) { // only as Elterngeld Plus, if one of the parents drew it all along
		return []Text{{"In der Elternzeit zahlt die Firma kein Gehalt. Elterngeld gibt es so lange nach der Geburt meist nicht mehr. Frag vorher bei der Elterngeldstelle.",
			"The company pays nothing during parental leave. So long after the birth there is mostly no parental allowance any more. Ask the parental allowance office first."}}, nil
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(s.Special, func(o Occasion) bool { return o.ID == "birth" }); i >= 0 && s.Special[i].Days > 0 && c.Role == "parent" && c.Born.IsZero() {
		n := daysText(s.Special[i].Days)
		out = append(out, Text{"Für die Geburt gibt dir die Firma " + n.DE + " bezahlt frei, wenn deine Elternzeit nicht schon an dem Tag beginnt.", "For the birth the company gives you " + n.EN + " off with pay, unless your parental leave begins that very day."})
	}
	return out, nil
}

// cover recommends how the time is bridged: the team for some weeks, someone
// for a limited time for longer (section 21 BEEG).
func (d *Do) cover(p Person) (Text, error) {
	s, ok, err := d.stretch(p.ID)
	if err != nil || !ok {
		return Text{}, err
	}
	at, name := stretch(s.From, s.To), first(p.Name)
	if s.Days() > 200 {
		at = Text{"vom " + long(s.From).DE + " bis " + long(s.To).DE, "from " + long(s.From).EN + " to " + long(s.To).EN}
	}
	t := Text{name + " ist " + at.DE + " nicht da. ", name + " is away " + at.EN + ". "}
	n, _, err := one(d, count, `SELECT count(*) FROM people WHERE team = ? AND team <> '' AND id <> ? AND start <> '' AND start <= ? AND (end = '' OR end >= ?)`, p.Team, p.ID, d.today(), s.From)
	if err != nil {
		return t, err
	}
	if s.Days() < 100 && n > 1 {
		return Text{t.DE + fmt.Sprintf("Für die paar Wochen würde ich die Arbeit auf die anderen %d im Team verteilen und in der Zeit keinen Urlaub mehr zusagen.", n), t.EN + fmt.Sprintf("For these weeks I would share the work among the other %d in the team and agree on no more leave then.", n)}, nil
	}
	from := long(civil.Max(d.today(), s.From.Add(-14)))
	return Text{t.DE + "Ich würde für diese Zeit jemanden befristet einstellen, ab dem " + from.DE + ", damit ihr euch zwei Wochen überschneidet. Suchen dauert, fangt also bald an.", t.EN + "I would hire someone for this time, from " + from.EN + " on, so that the two of you overlap for two weeks. Finding someone takes a while, so begin soon."}, nil
}

// Around a child the company writes three letters: to the authority, to the
// person with what holds now, and the certificate of a parental leave.
const familyPaper = "family/"

// FamilyLetter drafts one of them, or draws it up anew. office is the authority somebody picked, where the town does not
// settle it.
func (d *Do) FamilyLetter(person, which, office string) (Paper, error) {
	if !d.By.HR {
		return Paper{}, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return Paper{}, err
	}
	if which == "certificate" {
		return d.certificate(p)
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return Paper{}, err
	}
	if !ok || c.Role != "mother" || which != "authority" && which != "talk" {
		return Paper{}, fault(409, "not-needed", Text{"Dafür braucht es gerade keinen Brief.", "No letter is needed for this right now."}, Text{"Hier steht nicht, dass " + first(p.Name) + " ein Kind erwartet.", "Nothing here says that " + first(p.Name) + " is expecting a child."}, Text{"Hat sie es dir gesagt, trag es für sie ein.", "If she told you, enter it for her."}, "tellChild")
	}
	s, err := d.Settings()
	if err != nil {
		return Paper{}, err
	}
	j, _, err := d.job(p)
	if err != nil {
		return Paper{}, err
	}
	now, _ := j.At(civil.Max(d.today(), p.Start))
	gap := func(v string) string { return cmp.Or(v, "________________") }
	rests, week := c.rests(), decimal(float64(now.Pattern.Weekly())/60)
	if which == "authority" {
		to := "An die Behörde für Arbeitsschutz\n\n________________\n\n________________"
		if at := law.SafetyFor(s.State(), s.Town); at.Office != nil {
			to = at.Office.Name + "\n" + at.Office.Address
		} else if o, ok := at.Named(office); ok {
			to = o.Name + "\n" + o.Address
		}
		words := "# Mitteilung über die Beschäftigung einer schwangeren Frau\n\n" + to + fmt.Sprintf("\n\nGuten Tag,\n\nwir teilen Ihnen mit, dass wir eine schwangere Frau beschäftigen (§ 27 Mutterschutzgesetz).\n\n- **Betrieb:** %s, %s, %s\n- **Name:** %s\n- **Voraussichtlicher Tag der Geburt:** %s\n- **Tätigkeit:** %s\n- **Arbeitszeit:** %s Stunden in der Woche an %d Tagen, höchstens achteinhalb Stunden am Tag, zwischen 6 und 20 Uhr, nicht an Sonn- und Feiertagen\n- **Mutterschutz:** vom %s bis voraussichtlich %s\n\nDen Arbeitsplatz prüfen wir und legen fest, was zum Schutz nötig ist. Ein Gespräch über weitere Anpassungen bieten wir an.\n\nFür Fragen erreichen Sie %s.\n\nMit freundlichen Grüßen\n\n________________\n\n%s, %s\n",
			gap(s.Company), gap(s.Street), gap(s.Town), p.Name, german(c.Due), gap(p.Title), week, now.Pattern.Days(), german(rests.From), german(rests.To), d.By.Name, d.By.Name, german(d.today()))
		return d.familyPaper(p, "office", which, "Mitteilung an die Behörde für Arbeitsschutz", words)
	}
	words := fmt.Sprintf("# Alles Gute für dich und dein Kind\n\nHallo %s,\n\nwir freuen uns mit dir. Damit es dir bei der Arbeit gut geht, gilt ab jetzt:\n\n- Du arbeitest höchstens achteinhalb Stunden am Tag, nicht vor 6 und nicht nach 20 Uhr.\n- Sonntage und Feiertage hast du frei.\n- Nichts Schweres heben, nichts mit gefährlichen Stoffen, kein Arbeiten unter Zeitdruck. Brauchst du eine Pause oder willst du dich kurz hinlegen, dann tu es.\n- Zu den Vorsorgeterminen gehst du in der Arbeitszeit, bezahlt.\n- Ab dem **%s** bist du im Mutterschutz, bis voraussichtlich **%s**. Möchtest du vorher länger arbeiten, geht das nur auf deinen eigenen Wunsch, und du kannst es dir jederzeit anders überlegen.\n- Dein Urlaub wächst weiter. Was du vorher nicht schaffst, nimmst du danach.\n- Bis mindestens vier Monate nach der Geburt kann dir niemand kündigen.\n\nWir möchten gern mit dir darüber reden, was dir sonst noch hilft: andere Zeiten, andere Aufgaben, ein Stuhl an der richtigen Stelle. Sag einfach, wann es dir passt. Du musst nicht, wenn alles gut ist.\n\nVon deinem Kind weiß hier nur, wem du es erzählst.\n\nHerzliche Grüße\n\n%s\n\n%s\n",
		first(p.Name), german(rests.From), german(rests.To), d.By.Name, german(d.today()))
	return d.familyPaper(p, "letter", which, "Was jetzt für dich gilt", words)
}

// Safety says whom a letter to the authority goes to, and where the state takes it online.
func (d *Do) Safety(p Paper) (*law.Safety, error) {
	if p.Terms != familyPaper+"authority" || p.State != "draft" || !d.By.HR {
		return nil, nil
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	at := law.SafetyFor(s.State(), s.Town)
	if !strings.Contains(p.Words, "________________\n\n________________") {
		at.Offices = nil // it has its address
	}
	return &at, nil
}

// familyPaper keeps one draft of a kind, so that a second press does not make
// a second letter.
func (d *Do) familyPaper(p Person, kind, which, title, words string) (Paper, error) {
	x := Paper{ID: newID("d"), Person: p.ID, Kind: kind, Title: title, Words: words, State: "draft", Terms: familyPaper + which, Made: d.stamp(), Seen: kind != "office"}
	if old, ok, err := one(d, text, `SELECT id FROM papers WHERE person = ? AND terms = ? AND state = 'draft'`, p.ID, x.Terms); err != nil {
		return x, err
	} else if ok {
		x.ID = old
	}
	return x, d.savePaper(x)
}

// certify drafts the certificate anew when the days of a parental leave changed.
func (d *Do) certify(p Person) error {
	_, err := d.certificate(p)
	return err
}

func (d *Do) certificate(p Person) (Paper, error) {
	l, err := d.parentalOf(p.ID)
	if err != nil {
		return Paper{}, err
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return Paper{}, err
	}
	l = slices.DeleteFunc(l, func(s civil.Span) bool { return ok && s.To.Before(c.day()) })
	if len(l) == 0 {
		return Paper{}, d.exec(`DELETE FROM papers WHERE person = ? AND terms = 'family/certificate' AND state = 'draft'`, p.ID)
	}
	s, err := d.Settings()
	if err != nil {
		return Paper{}, err
	}
	var b strings.Builder
	for _, x := range l {
		fmt.Fprintf(&b, "- vom %s bis zum %s\n", german(x.From), german(x.To))
	}
	birth := "geboren am " + german(c.Born)
	if c.Born.IsZero() {
		birth = "voraussichtlich geboren am " + german(c.Due)
	}
	words := fmt.Sprintf("# Bescheinigung über die Elternzeit\n\n**%s** arbeitet bei uns und nimmt für das Kind, %s, Elternzeit:\n\n%s\nIn dieser Zeit ruht das Arbeitsverhältnis. Danach geht es weiter wie vorher, mit denselben Stunden.\n\n%s\n\n%s\n\n%s\n", p.Name, birth, b.String(), s.Company, d.signer(), german(d.today()))
	return d.familyPaper(p, "certificate", "certificate", "Bescheinigung über deine Elternzeit", words)
}

// signer names who looks after people, whoever pressed.
func (d *Do) signer() string {
	if d.By.HR && d.By.ID != "" {
		return d.By.Name
	}
	if s, err := d.Settings(); err == nil && len(s.HR) > 0 {
		return d.Name(s.HR[0])
	}
	return ""
}

// ChildSheet is what the payroll office has to know about a birth or a
// protected time, as lines of a mail, and the step it does. It works out the
// money and gets it refunded (section 20 MuSchG, section 1 (2) AAG).
func (d *Do) ChildSheet(id string) (sheet Text, steps []string, err error) {
	if !d.By.HR {
		return sheet, nil, errNotYours
	}
	p, err := d.person(id)
	if err != nil {
		return sheet, nil, err
	}
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind IN ('maternity', 'rest') AND state = 'yes' ORDER BY first DESC LIMIT 1`, p.ID)
	if err != nil {
		return sheet, nil, err
	}
	if !ok {
		return sheet, nil, fault(409, "no-protection", Text{"Dem Lohnbüro ist dazu nichts zu melden.", "There is nothing to tell the payroll office about this."}, Text{"Für " + first(p.Name) + " steht hier kein Mutterschutz.", "There is no protection around a birth in here for " + first(p.Name) + "."}, Text{"Trag zuerst ein, wann das Kind kommt.", "Enter first when the child is due."}, "tellChild")
	}
	line := func(de, en string, v Text) {
		sheet.DE += "\n- " + de + ": " + v.DE
		sheet.EN += "\n- " + en + ": " + v.EN
	}
	line("Name", "Name", Text{p.Name, p.Name})
	line("Personalnummer", "Staff number", Text{p.Number, p.Number})
	if a.Kind == "rest" {
		line("Schutzfrist nach § 3 Absatz 5 Mutterschutzgesetz", "Protected time under section 3 (5) MuSchG", Text{"vom " + german(a.First) + " bis " + german(a.Last), "from " + long(a.First).EN + " to " + long(a.Last).EN})
		return sheet, []string{"rest"}, nil
	}
	c, _, err := d.child(p.ID)
	if err != nil {
		return sheet, nil, err
	}
	steps = []string{"payroll"}
	if c.Born.IsZero() {
		line("Voraussichtlicher Tag der Geburt", "Expected day of birth", Text{german(c.Due), long(c.Due).EN})
	} else {
		steps = append(steps, "born")
		line("Tag der Geburt", "Day of birth", Text{german(c.Born), long(c.Born).EN})
	}
	line("Mutterschutz", "Protection", Text{"vom " + german(a.First) + " bis " + german(a.Last), "from " + long(a.First).EN + " to " + long(a.Last).EN})
	return sheet, steps, nil
}

// StepsDone ticks steps around a child that were carried out.
func (d *Do) StepsDone(person string, keys ...string) error {
	for _, k := range keys {
		if err := d.StepDone(person, familyPaper+k, ""); err != nil {
			return err
		}
	}
	return nil
}

// line is a wish in a few words, as it goes on after "Tom would like to".
func (w Wish) line() Text {
	from := long(w.Since)
	switch w.Kind {
	case "hours":
		h, days := decimal(float64(w.Week.Weekly())/60), daysOff(*w.Week)
		t := Text{h + " Stunden in der Woche" + days.DE, h + " hours a week" + days.EN}
		if w.Until.IsZero() {
			return Text{t.DE + ", ab dem " + from.DE, t.EN + ", from " + from.EN + " on"}
		}
		return Text{t.DE + ", vom " + from.DE + " bis zum " + long(w.Until).DE, t.EN + ", from " + from.EN + " to " + long(w.Until).EN}
	case "return":
		return Text{"schon oder erst am " + from.DE + " aus der Elternzeit zurück", "back from parental leave on " + from.EN}
	case "care":
		t := Text{"Zeit für die Pflege vom " + from.DE + " bis " + long(w.Until).DE, "time for care from " + from.EN + " to " + long(w.Until).EN}
		if w.Week != nil {
			h := decimal(float64(w.Week.Weekly()) / 60)
			t.DE, t.EN = t.DE+", mit "+h+" Stunden Arbeit in der Woche", t.EN+", with "+h+" hours of work a week"
		}
		return t
	}
	return Text{"Elternzeit vom " + from.DE + " bis " + long(w.Until).DE, "parental leave from " + from.EN + " to " + long(w.Until).EN}
}

var weekdays = [7]Text{{"sonntags", "Sundays"}, {"montags", "Mondays"}, {"dienstags", "Tuesdays"}, {"mittwochs", "Wednesdays"}, {"donnerstags", "Thursdays"}, {"freitags", "Fridays"}, {"samstags", "Saturdays"}}

// daysOff names the days between Monday and Friday a week leaves free.
func daysOff(w law.Pattern) Text {
	var de, en []string
	for i := 1; i <= 5; i++ {
		if w[i] == 0 {
			de, en = append(de, weekdays[i].DE), append(en, weekdays[i].EN)
		}
	}
	if len(de) == 0 || len(de) == 5 {
		return Text{}
	}
	return Text{", " + strings.Join(de, " und ") + " frei", ", " + strings.Join(en, " and ") + " off"}
}

// waitWishes are the wishes the asker answers.
func (d *Do) waitWishes() ([]Wait, error) {
	l, err := list(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE state = 'asked' ORDER BY answer_by`)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, w := range l {
		p, err := d.person(w.Person)
		if err != nil {
			return nil, err
		}
		ok, err := d.mayAnswer(p, w)
		if err != nil {
			return nil, err
		}
		// As with leave, who looks after people steps in where the lead stays silent.
		if hours := w.Kind == "hours" && !strings.HasPrefix(w.Rule, "beeg"); !ok || hours && p.Lead != "" && p.Lead != d.By.ID && d.today().Sub(d.date(w.Asked)) < 7 && w.AnswerBy.Sub(d.today()) > 7 {
			continue
		}
		x, err := d.adviseWish(p, w)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// adviseWish recommends an answer, with their own word first.
func (d *Do) adviseWish(p Person, w Wish) (Wait, error) {
	out, err := d.advice(p, w)
	if w.Note != "" {
		out.Why.DE, out.Why.EN = "„"+w.Note+"“ "+out.Why.DE, "“"+w.Note+"” "+out.Why.EN
	}
	return out, err
}

func (d *Do) advice(p Person, w Wish) (Wait, error) {
	name, line, by := first(p.Name), w.Says, long(w.AnswerBy)
	out := Wait{ID: w.ID, Kind: "wish", Person: p.ID, Name: p.Name, Page: "/people/" + p.ID, Title: Text{name + " möchte " + line.DE, name + " would like " + line.EN}}
	yes := Act{Op: "decideWish", Label: Text{"Zusagen", "Say yes"}, In: map[string]any{"id": w.ID, "yes": true}}
	no := Act{Op: "decideWish", Label: Text{"Absagen", "Say no"}, In: map[string]any{"id": w.ID, "yes": false}, Asks: "answer"}
	out.Do, out.Other = &yes, []Act{no}
	until := Text{" Die Antwort ist bis zum " + by.DE + " fällig.", " The answer is due by " + by.EN + "."}
	switch w.Kind {
	case "return":
		out.Title = Text{name + " möchte am " + long(w.Since).DE + " aus der Elternzeit zurückkommen", name + " would like to come back from parental leave on " + long(w.Since).EN}
		out.Why = Text{"Wer die Dauer ändern will, braucht euer Ja. Ist die Vertretung noch nicht fest zugesagt, würde ich es geben." + until.DE, "Changing the length needs your yes. Unless you have promised the job to a stand-in, I would give it." + until.EN}
		return out, nil
	case "parental":
		out.Why = Text{"Das Recht darauf beginnt erst am " + long(w.Holds).DE + ", weil der Wunsch spät kam. Für die Zeit davor braucht es euer Ja. Ich würde es geben." + until.DE, "The right to it only begins on " + long(w.Holds).EN + ", as the wish came late. The time before needs your yes. I would give it." + until.EN}
		if w.Holds == w.Since {
			out.Why = Text{"Drei Abschnitte sind ein Recht, ein vierter braucht euer Ja. Ich würde es geben." + until.DE, "Three sections are a right, a fourth needs your yes. I would give it." + until.EN}
		}
		return out, nil
	case "care":
		out.Why = Text{"In einer kleinen Firma oder mit einigen Stunden Arbeit braucht es euer Ja, und ein Nein einen Grund. Wer in so einer Zeit Rückhalt hat, bleibt. Ich würde zusagen." + until.DE, "In a small company, or with some hours of work, it needs your yes, and a no needs a reason. Who is backed in such a time stays. I would say yes." + until.EN}
		return out, nil
	}
	heads, err := d.heads(false)
	if err != nil {
		return out, err
	}
	j, _, err := d.job(p)
	if err != nil {
		return out, err
	}
	now, _ := j.At(w.Since)
	gap, better, err := d.thinDay(p, now.Pattern, *w.Week, w.Since)
	if err != nil {
		return out, err
	}
	if w.Silence {
		out.Why = Text{fmt.Sprintf("Ihr seid %d Menschen, damit ist es ein Recht. Nur wichtige Gründe im Betrieb sprechen dagegen. Kommt bis zum %s keine Antwort, gilt es als Ja.", heads, by.DE), fmt.Sprintf("You are %d people, which makes it a right. Only weighty reasons in the company speak against it. Without an answer by %s it counts as a yes.", heads, by.EN)}
		if w.Rule == law.HoursTime {
			if n, _, err := one(d, count, `SELECT count(*) FROM wishes WHERE kind = 'hours' AND rule = 'tzbfg-9a' AND state = 'yes' AND since <= ? AND until >= ?`, w.Since, w.Since); err != nil {
				return out, err
			} else if most := law.BridgeMost(heads); most > 0 && n >= most {
				out.Why.DE += fmt.Sprintf(" Bei euch arbeiten schon %d auf Zeit weniger, mehr müsst ihr nicht zusagen.", n)
				out.Why.EN += fmt.Sprintf(" %d already work less for a time here, you need not agree to more.", n)
			}
		}
	} else {
		out.Why = Text{"Ein Recht darauf gibt es hier nicht, aber eines auf eine Antwort mit Grund bis zum " + by.DE + ".", "There is no right to it here, but there is one to an answer with a reason by " + by.EN + "."}
		if w.Rule == law.HoursNew {
			out.Why = until
			out.Why.DE, out.Why.EN = strings.TrimSpace(out.Why.DE), strings.TrimSpace(out.Why.EN)
		}
	}
	switch {
	case gap >= 0:
		day, more := weekdays[gap], ""
		out.Why.DE += " " + strings.ToUpper(day.DE[:1]) + day.DE[1:] + " wäre dann aber zu wenig vom Team da."
		out.Why.EN += " But on " + day.EN + " too few of the team would be there then."
		if better >= 0 && !w.Silence {
			more = weekdays[better].DE
			out.Why.DE += " " + strings.ToUpper(more[:1]) + more[1:] + " ginge es."
			out.Why.EN += " " + weekdays[better].EN + " would work."
			yes.Label = Text{"Trotzdem zusagen", "Say yes anyway"}
			out.Do, out.Other = &Act{Op: "decideWish", Label: Text{"Anderen Tag vorschlagen", "Suggest another day"}, In: map[string]any{"id": w.ID, "yes": false,
				"answer": strings.ToUpper(day.DE[:1]) + day.DE[1:] + " wären wir zu wenige. " + strings.ToUpper(more[:1]) + more[1:] + " würde es gehen, hilft dir das auch?"}}, []Act{yes, no}
			return out, nil
		}
		out.Why.DE += " Redet darüber, bevor du antwortest."
		out.Why.EN += " Talk about it before you answer."
	case w.Week.Weekly() > now.Pattern.Weekly():
		out.Why.DE += " Wenn die Arbeit da ist, würde ich zusagen, das ist leichter, als jemanden zu suchen."
		out.Why.EN += " If the work is there I would say yes, that is easier than finding someone."
	default:
		out.Why.DE += " Das Team bleibt an allen Tagen besetzt. Ich würde zusagen."
		out.Why.EN += " Enough of the team stays on every day. I would say yes."
	}
	return out, nil
}

// thinDay looks for a day the wish leaves free on which less than half of the
// team would be there, and for another day of theirs that would do. -1: none.
func (d *Do) thinDay(p Person, was, want law.Pattern, on civil.Date) (thin, better int, err error) {
	thin, better = -1, -1
	if p.Team == "" {
		return
	}
	team, err := list(d, func(r scanner) (w law.Pattern, err error) { return w, r.Scan(js[law.Pattern]{&w}) },
		`SELECT coalesce((SELECT week FROM terms t WHERE t.person = p.id AND since <= ?1 ORDER BY since DESC LIMIT 1), '') FROM people p WHERE team = ?2 AND id <> ?3 AND start <> '' AND start <= ?1 AND (end = '' OR end >= ?1)`, on, p.Team, p.ID)
	if err != nil {
		return
	}
	there := func(i int) (n int) {
		for _, w := range team {
			if w[i] > 0 {
				n++
			}
		}
		return n
	}
	for i := range 7 {
		enough := there(i)*2 >= len(team)+1
		if was[i] > 0 && want[i] == 0 && !enough {
			thin = i
		}
		if want[i] > 0 && enough && (better < 0 || there(i) > there(better)) {
			better = i
		}
	}
	return
}

// wishes answers for the company where silence counts as a yes, and reminds
// who decides a week before.
func (r *round) wishes() error {
	l, err := list(r.Do, scanWish, `SELECT `+wishCols+` FROM wishes WHERE state = 'asked' AND answer_by <= ? ORDER BY answer_by`, r.day.Add(7))
	if err != nil {
		return err
	}
	for _, w := range l {
		p, err := r.person(w.Person)
		if err != nil {
			return err
		}
		line, name := w.Says, first(p.Name)
		if w.Silence && r.day.After(w.AnswerBy) {
			if _, err := r.grant(p, w, civil.Max(w.Holds, r.day), "rule", ""); err != nil {
				return err
			}
			if err := r.once(Note{Key: "wish-" + w.ID, Person: p.ID, About: p.ID, Kind: "wish", Words: Text{"Dein Wunsch gilt, die Frist für eine Antwort ist um", "Your wish holds, the time for an answer is over"}},
				&Letter{To: p, Subject: Text{"Dein Wunsch gilt", "Your wish holds"}, Page: "/leave", Button: Text{"Ansehen", "Have a look"},
					Body: Text{"Hallo " + name + ",\n\ndu hast gefragt: " + line.DE + ". Bis zum " + long(w.AnswerBy).DE + " kam keine Antwort. Nach dem Gesetz ist das ein Ja. Ich habe alles umgestellt, den Text dazu bekommst du noch.", "Hello " + name + ",\n\nyou asked for: " + line.EN + ". No answer came by " + long(w.AnswerBy).EN + ". By law that is a yes. I changed everything, the paper for it follows."}}); err != nil {
				return err
			}
			if p.Lead != "" {
				if err := r.once(Note{Key: "wish-lead-" + w.ID, Person: p.Lead, About: p.ID, Kind: "wish", Words: Text{"Der Wunsch von " + name + " gilt, weil bis zum " + long(w.AnswerBy).DE + " keine Antwort kam", "The wish of " + name + " holds, as no answer came by " + long(w.AnswerBy).EN}}, nil); err != nil {
					return err
				}
			}
			continue
		}
		who, err := r.HRPeople()
		if err != nil {
			return err
		}
		at, err := r.answers(p)
		if err != nil {
			return err
		}
		if at != "" && w.Kind == "hours" && !strings.HasPrefix(w.Rule, "beeg") {
			lead, err := r.person(at)
			if err != nil {
				return err
			}
			who = append([]Person{lead}, slices.DeleteFunc(who, func(x Person) bool { return x.ID == lead.ID })...)
		}
		what := Text{"Danach ist die Antwort überfällig.", "After that the answer is overdue."}
		if w.Silence {
			what = Text{"Kommt bis dahin nichts, gilt es als Ja.", "If nothing comes by then, it counts as a yes."}
		}
		for _, x := range who {
			if err := r.once(Note{Key: "wish-" + w.ID + "-" + x.ID, Person: x.ID, About: p.ID, Kind: "wish-waits", Words: Text{"An den Wunsch von " + p.Name + " erinnert", "Reminded you of the wish by " + p.Name}},
				&Letter{To: x, Subject: Text{name + " braucht eine Antwort bis zum " + short(w.AnswerBy).DE, name + " needs an answer by " + short(w.AnswerBy).EN}, Page: "/", Button: Text{"Antworten", "Answer"},
					Body: Text{"Hallo " + first(x.Name) + ",\n\n" + p.Name + " möchte " + line.DE + ". Die Antwort ist bis zum " + long(w.AnswerBy).DE + " fällig. " + what.DE + " Was ich empfehle, steht dabei.", "Hello " + first(x.Name) + ",\n\n" + p.Name + " would like " + line.EN + ". The answer is due by " + long(w.AnswerBy).EN + ". " + what.EN + " What I recommend is next to it."}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// paperOut ticks the step a letter around a child was for.
func (d *Do) paperOut(p Paper) error {
	switch key := strings.TrimPrefix(p.Terms, familyPaper); {
	case p.Terms == key:
		return nil
	case key == "talk":
		return d.StepsDone(p.Person, "place")
	default:
		return d.StepsDone(p.Person, key)
	}
}

// careWords is what a contract says about days at home for a child or a
// relative. Without a word the law's "not a considerable time" holds (section
// 616 BGB); an apprentice always has six weeks (section 19 BBiG).
func careWords(paid int, kind string) string {
	switch {
	case kind == "trainee":
		return "(4) Musst du zu Hause bleiben, weil dein Kind krank ist oder ein naher Angehöriger plötzlich Pflege braucht, wird die Vergütung nach dem Gesetz weitergezahlt."
	case paid == 0:
		return "(4) Musst du zu Hause bleiben, weil dein Kind krank ist oder ein naher Angehöriger plötzlich Pflege braucht, bekommst du frei, aber keine Vergütung. § 616 BGB gilt insoweit nicht. Oft zahlt dann die Kranken- oder Pflegekasse."
	case paid == 1:
		return "(4) Musst du zu Hause bleiben, weil dein Kind krank ist oder ein naher Angehöriger plötzlich Pflege braucht, wird die Vergütung jedes Mal für einen Arbeitstag weitergezahlt. § 616 BGB ist damit abschließend geregelt."
	}
	return fmt.Sprintf("(4) Musst du zu Hause bleiben, weil dein Kind krank ist oder ein naher Angehöriger plötzlich Pflege braucht, wird die Vergütung jedes Mal für bis zu %d Arbeitstage weitergezahlt. § 616 BGB ist damit für diese Fälle abschließend geregelt.", paid)
}

// Long is a day in a sentence, for the mails.
func Long(d civil.Date) Text { return long(d) }

// Or is the person named, or the asker.
func (d *Do) Or(id string) string {
	if id == "" || id == "me" {
		return d.By.ID
	}
	return id
}
