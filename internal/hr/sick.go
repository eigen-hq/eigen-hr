package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// onSick is the finding about work while somebody is down as sick: a whole day
// of it, or any on a day after the first.
const onSick = "on-sick"

func (d *Do) onSickWords(p Person) Text {
	if p.ID == d.By.ID {
		return Text{"Für diesen Tag steht krank. Warst du wieder da, sag mir, bis wann du krank warst.", "This day is entered as sick. If you were back, tell me until when you were sick."}
	}
	n := first(p.Name)
	return Text{"Für diesen Tag steht krank. War " + n + " wieder da, trag ein, bis wann " + n + " krank war.", "This day is entered as sick. If " + n + " was back, enter until when " + n + " was sick."}
}

// atWork are days of an absence that are confirmed as worked and that nothing
// of its kind covers yet. Nobody is ill and at work on one day. The first one
// told of a sickness counts only if all of it was worked: otherwise they went
// home.
func (d *Do) atWork(p Person, a Absence, told civil.Date) ([]Day, error) {
	s, ill := a.span(d.today()), slices.Contains([]string{"sick", "child", "care"}, a.Kind)
	l, err := list(d, text, `SELECT day FROM days WHERE person = ?1 AND day BETWEEN ?2 AND ?3 AND confirmed <> '' AND work <> '[]'
		AND NOT EXISTS (SELECT 1 FROM absences a WHERE a.person = ?1 AND a.state = 'yes' AND a.kind = ?4 AND a.first <= day AND (a.last = '' OR a.last >= day)) ORDER BY day`, p.ID, s.From, s.To, a.Kind)
	if err != nil {
		return nil, err
	}
	out := []Day{}
	for _, on := range l {
		day, _ := civil.Parse(on)
		x, err := d.day(p.ID, day)
		if err != nil {
			return nil, err
		}
		if a.Half || day == told && ill && (x.Due == 0 || x.Minutes < x.Due) {
			continue
		}
		out = append(out, x)
	}
	return out, nil
}

// worked refuses an absence over such days. With sick there is a way to take
// the hours out along with it.
func (d *Do) worked(p Person, l []Day, sick bool) error {
	days, de, en := []civil.Date{}, []string{}, []string{}
	for i, x := range l {
		if days = append(days, x.Day); i < 5 {
			de, en = append(de, short(x.Day).DE+" "+clock(x.Minutes)), append(en, short(x.Day).EN+" "+clock(x.Minutes))
		}
	}
	at, hours := onDays(days), Text{join(de), join(en)}
	if n := len(l) - 5; n > 0 {
		hours = Text{hours.DE + " und so weiter", hours.EN + " and so on"}
	}
	head := Text{strings.ToUpper(at.DE[:1]) + at.DE[1:] + " stehen schon Arbeitsstunden.", "There are hours of work " + at.EN + " already."}
	next, op := Text{"Stimmen die Stunden nicht, ändere zuerst den Tag. Sonst nimm nur die anderen Tage.", "If the hours are wrong, change the day first. Otherwise take only the other days."}, "tellDay"
	if sick {
		next, op = Text{"Stimmen die Stunden nicht, nehme ich sie heraus. Sonst nenn mir den ersten Tag ohne Arbeit.", "If the hours are wrong, I take them out. Otherwise name the first day without work."}, "saySick"
	}
	why := Text{"Eingetragen ist: " + hours.DE + ". Krank und bei der Arbeit, beides am selben Tag geht nicht.", "Entered is: " + hours.EN + ". At work and sick do not go together on one day."}
	if !sick {
		why = Text{"Eingetragen ist: " + hours.DE + ". Frei und bei der Arbeit, beides am selben Tag geht nicht.", "Entered is: " + hours.EN + ". At work and off do not go together on one day."}
	}
	return fault(409, "worked", head, why, next, op)
}

// asBefore finds the sickness somebody means with a day of it, and answers to
// the first one of the same illness. Whether it is the same is only theirs to
// say, and which it is stays with them.
func (d *Do) asBefore(p Person, a Absence, day civil.Date) (string, error) {
	if p.ID != d.By.ID && !d.By.HR {
		n := first(p.Name)
		return "", fault(403, "not-yours", Text{"Das sagt nur " + n + ".", "Only " + n + " says that."}, Text{"Ob es dieselbe Krankheit ist, bleibt zwischen " + n + " und wer sich um Personal kümmert.", "Whether it is the same illness stays between " + n + " and who looks after people."}, Text{"Trag die Tage ohne das ein.", "Enter the days without it."}, "saySick")
	}
	b, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND id <> ? AND first <= ? AND last >= ? AND first < ?`, p.ID, a.ID, day, day, a.First)
	if err == nil && !ok {
		err = bad("before", Text{"Für den " + short(day).DE + " steht keine Krankmeldung.", "There is no sick note for " + short(day).EN + "."}, Text{"Nur mit den Tagen von damals lässt sich ausrechnen, wie lange das Gehalt weiterläuft.", "Only with the days from back then can be worked out how long pay goes on."}, Text{"Trag zuerst ein, von wann bis wann es damals war.", "First enter from when to when it was back then."})
	}
	return cmp.Or(b.sameAs, b.ID), err
}

// illBefore are the person's sicknesses of the year before one, and same all
// earlier ones of the same illness. Who leads them hears nothing of that.
func (d *Do) illBefore(p Person, a Absence) (before, same []civil.Span, err error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind IN ('sick', 'cure') AND state = 'yes' AND last <> '' AND last < ? ORDER BY first`, p.ID, a.First)
	for _, x := range l {
		switch s := (civil.Span{From: x.First, To: x.Last}); {
		case a.sameAs != "" && (x.ID == a.sameAs || x.sameAs == a.sameAs) && (d.By.HR || p.ID == d.By.ID):
			same = append(same, s)
		case !x.Last.Before(a.First.AddMonths(-12)):
			before = append(before, s)
		}
	}
	return before, same, err
}

// paySays is who pays while someone is sick, and until when.
func (d *Do) paySays(p Person, a Absence, r law.Sick, st SickState) (out []Text) {
	say := func(de, en string) { out = append(out, Text{de, en}) }
	wait, over := r.PaidFrom.After(a.First), !a.Last.IsZero() && a.Last.Before(d.today()) && !a.Last.After(st.PaidTo)
	switch to := long(st.PaidTo); {
	case st.PaidTo.IsZero() && r.Used > 0:
		say("Die sechs Wochen, in denen die Firma weiterzahlt, sind mit derselben Krankheit schon vorbei. Jetzt zahlt die Krankenkasse.", "The six weeks the company goes on paying are over with the same illness already. The health insurer pays now.")
	case st.PaidTo.IsZero():
		say("In den ersten vier Wochen im Job zahlt die Krankenkasse, nicht die Firma.", "In the first four weeks of a job the health insurer pays, not the company.")
	case wait:
		say("In den ersten vier Wochen im Job zahlt die Krankenkasse, ab dem "+long(r.PaidFrom).DE+" die Firma.", "In the first four weeks of a job the health insurer pays, from "+long(r.PaidFrom).EN+" on the company.")
	case over:
		say("An diesen Tagen läuft das Gehalt weiter.", "Pay goes on for these days.")
	case st.PaidTo == p.End && r.PaidTo.After(p.End):
		say("Das Gehalt läuft bis zum letzten Tag im Job weiter, dem "+to.DE+". Danach zahlt die Krankenkasse. Nur wenn die Firma wegen der Krankheit gekündigt hat, zahlt sie länger.", "Pay goes on until the last day of the job, "+to.EN+". Then the health insurer pays. Only if the company gave notice because of the sickness does it pay for longer.")
	default:
		say("Das Gehalt läuft bis längstens "+to.DE+" weiter, danach zahlt die Krankenkasse.", "Pay goes on until "+to.EN+" at the latest, then the health insurer pays.")
	}
	switch {
	case st.PaidTo.IsZero():
	case r.Used > 0:
		n := daysText(float64(r.Used))
		say("Weil es dieselbe Krankheit ist, zählen "+n.DE+" von vorher mit.", "As it is the same illness, "+n.EN+" from before count too.")
	case r.Before > 0 && !over || r.AskInsurer():
		say("Ist es dieselbe Krankheit wie früher, kann es weniger sein. Das weiß die Krankenkasse.", "If it is the same illness as before, it can be less. The health insurer knows.")
	}
	return out
}

// planned are the days of the next two weeks somebody still stands in a plan the
// team knows, though they are sick and nobody has said until when. The shifts
// of today and tomorrow are open already, see sweep.
func (d *Do) planned(a Absence) ([]civil.Date, error) {
	if !a.Last.IsZero() || a.Kind != "sick" || a.State != "yes" {
		return nil, nil
	}
	l, err := list(d, text, `SELECT DISTINCT day FROM shifts WHERE person = ? AND day > ? AND day <= ? AND `+isOut+` ORDER BY day`, a.Person, d.today(), d.today().Add(14))
	out := []civil.Date{}
	for _, s := range l {
		day, _ := civil.Parse(s)
		out = append(out, day)
	}
	return out, err
}

// onDays names some days: am 29.12., 30.12. und 2.1., or how many it are.
func onDays(l []civil.Date) Text {
	if len(l) > 4 {
		end := short(l[len(l)-1])
		return Text{fmt.Sprintf("an %d Tagen bis zum %s", len(l), end.DE), fmt.Sprintf("on %d days until %s", len(l), end.EN)}
	}
	de, en := []string{}, []string{}
	for _, x := range l {
		de, en = append(de, short(x).DE), append(en, short(x).EN)
	}
	return Text{"am " + and(de, "und"), "on " + and(en, "and")}
}

// openSays asks for the end of a sickness nobody knows the end of, with the
// shifts that hang on it.
func (d *Do) openSays(p Person, shifts []civil.Date) Text {
	mine, n, at := p.ID == d.By.ID, first(p.Name), onDays(shifts)
	switch {
	case mine && len(shifts) > 0:
		return Text{"Du stehst noch " + at.DE + " im Plan. Sag mir den letzten Tag, sobald du ihn weißt, auch ungefähr, dann findet sich rechtzeitig jemand.", "You are still in the plan " + at.EN + ". Tell me the last day as soon as you know it, a guess will do, then somebody is found in time."}
	case mine:
		return Text{"Sag mir den letzten Tag, sobald du ihn weißt.", "Tell me the last day as soon as you know it."}
	case len(shifts) > 0:
		return Text{n + " steht noch " + at.DE + " im Plan. Bis wann ist " + n + " ungefähr krank? Mit dem Tag werden die Schichten frei.", n + " is still in the plan " + at.EN + ". Until when is " + n + " sick, roughly? With that day the shifts open."}
	}
	return Text{"Bis wann, ist noch offen. Trag den letzten Tag ein, sobald er klar ist.", "Until when is open. Enter the last day once it is known."}
}

// waitEnd asks whoever answers for someone until when they are sick, while they
// stand in the plan of the coming week.
func (d *Do) waitEnd() ([]Wait, error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE kind = 'sick' AND state = 'yes' AND last = '' AND first <= ? AND person <> ? ORDER BY first`, d.today(), d.By.ID)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, a := range l {
		days, err := d.planned(a)
		if err != nil {
			return out, err
		}
		days = slices.DeleteFunc(days, func(x civil.Date) bool { return x.Sub(d.today()) > 7 })
		if len(days) == 0 {
			continue
		}
		p, err := d.person(a.Person)
		if err != nil {
			return out, err
		}
		who, err := d.answers(p)
		if err != nil {
			return out, err
		}
		if who != d.By.ID && (who != "" || !d.By.HR) {
			continue
		}
		n, at := first(p.Name), onDays(days)
		out = append(out, Wait{ID: "sick-" + a.ID, Kind: "shift", Person: p.ID, Name: p.Name, Due: days[0], Urgent: days[0].Sub(d.today()) < 3, Page: "/plan?week=" + days[0].Monday().String(),
			Title: Text{n + " ist krank. Bis wann ungefähr?", n + " is sick. Until when, roughly?"},
			Why:   Text{n + " steht noch " + at.DE + " im Plan. Mit einem letzten Tag werden die Schichten bis dahin frei, und du kannst jemanden fragen. Sonst wird jede erst am Tag davor frei.", n + " is still in the plan " + at.EN + ". With a last day the shifts until then open, and you can ask somebody. Otherwise each opens only the day before."},
			Do:    &Act{Op: "saySick", Label: Text{"Letzten Tag eintragen", "Enter the last day"}, In: map[string]any{"person": p.ID, "first": a.First}, Asks: "last"}})
	}
	return out, nil
}
