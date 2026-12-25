package hr

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// settled is a question whether somebody can step in that needs no answer any more.
type settled struct {
	person string
	shift  Shift
}

// again keeps that a shift is back with who had it, and whom that spares an answer.
func (d *Do) again(s Shift) error {
	d.back = append(d.back, s)
	if d.begins(s) < 0 {
		return nil
	}
	l, err := list(d, scanAsk, `SELECT shift, person, at, no FROM x_asks WHERE shift = ? AND no = 0`, s.ID)
	if s.Wish != "" && !slices.ContainsFunc(l, func(a ask) bool { return a.person == s.Wish }) {
		l = append(l, ask{person: s.Wish})
	}
	for _, a := range l {
		d.spared = append(d.spared, settled{a.person, s})
	}
	return err
}

// Settled are the mails to who was asked to step in and need not any more. They say that the shift has somebody, and not
// who is there again or why.
func (d *Do) Settled() ([]Letter, error) {
	out, at := []Letter{}, map[string]int{}
	for _, x := range d.spared {
		if i, ok := at[x.person]; ok {
			out[i].Body = Text{out[i].Body.DE + "\n" + x.shift.When().DE, out[i].Body.EN + "\n" + x.shift.When().EN}
			continue
		}
		p, err := d.person(x.person)
		if err != nil {
			return nil, err
		}
		w := x.shift.When()
		at[x.person] = len(out)
		out = append(out, Letter{To: p, Subject: Text{"Erledigt: " + w.DE, "Settled: " + w.EN}, Page: "/plan?week=" + x.shift.Day.Monday().String(), Button: Text{"Zum Plan", "To the plan"},
			Body: Text{"Hallo " + first(p.Name) + ",\n\ndu musst nicht einspringen, die Schicht ist wieder besetzt. Danke, dass wir dich fragen durften.\n\n" + w.DE,
				"Hello " + first(p.Name) + ",\n\nyou need not step in, the shift has somebody again. Thank you for letting us ask.\n\n" + w.EN}})
	}
	d.spared = nil
	return out, nil
}

// backSays is what somebody being well again changes: was is the sick note before, a as it stands now.
func (d *Do) backSays(p Person, was, a Absence, kept bool) (out []Text, err error) {
	n, mine := first(p.Name), p.ID == d.By.ID
	say := func(de, en string) { out = append(out, Text{de, en}) }
	pick := func(his, my Text) { // about them, or to them
		if mine {
			his = my
		}
		say(his.DE, his.EN)
	}
	switch from := short(a.First); {
	case a.State == "off":
		pick(Text{"Die Krankmeldung ab dem " + from.DE + " ist damit ganz aufgehoben, kein Tag zählt als krank. War " + n + " doch krank, nenn mir den letzten Tag.", "With this the sick note from " + from.EN + " is gone, no day counts as sick. If " + n + " was sick after all, name the last day."},
			Text{"Deine Krankmeldung ab dem " + from.DE + " ist damit ganz aufgehoben, kein Tag zählt als krank. Warst du doch krank, nenn mir den letzten Tag.", "With this your sick note from " + from.EN + " is gone, no day counts as sick. If you were sick after all, name the last day."})
	case kept:
		say("Der "+from.DE+" bleibt als kranker Tag stehen, denn da beginnt die Krankschreibung. War die ganze Krankmeldung falsch, nimm sie zurück.", noStop(from.EN)+" stays a sick day, as the doctor's note begins then. If the whole sick note was wrong, take it back.")
	}

	whose := Text{"gehört wieder " + n, "is " + n + "'s again"}
	if mine {
		whose = Text{"ist wieder deine", "is yours again"}
	}
	slices.SortStableFunc(d.back, func(a, b Shift) int { return a.Day.Sub(b.Day) })
	days := []civil.Date{}
	for _, s := range d.back {
		days = append(days, s.Day)
	}
	switch len(days) {
	case 0:
	case 1:
		at := d.back[0].When()
		say("Die Schicht am "+at.DE+", "+whose.DE+".", "The shift on "+at.EN+", "+whose.EN+".")
	default:
		at := onDays(days)
		whose = Text{"gehören wieder " + n, "are " + n + "'s again"}
		if mine {
			whose = Text{"sind wieder deine", "are yours again"}
		}
		say("Die Schichten "+at.DE+" "+whose.DE+".", "The shifts "+at.EN+" "+whose.EN+".")
	}
	// Who took one keeps it.
	taken, err := list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE was LIKE '%"' || ? || '"%' AND person NOT IN ('', ?) AND day >= ? AND (? = '' OR day <= ?) AND `+isOut+` ORDER BY day`, p.ID, p.ID, civil.Max(d.today(), a.Last.Add(1)), was.Last, was.Last)
	if err != nil {
		return out, err
	}
	for _, s := range taken {
		who := first(d.Name(s.Person))
		say("Die Schicht am "+s.When().DE+", hat inzwischen "+who+" übernommen. Dabei bleibt es.", who+" has taken the shift on "+s.When().EN+". It stays that way.")
	}
	if !mine && len(d.spared) > 0 {
		who := []string{}
		for _, x := range d.spared {
			if m := first(d.Name(x.person)); !slices.Contains(who, m) {
				who = append(who, m)
			}
		}
		if len(who) == 1 {
			say(who[0]+" muss dafür nicht mehr einspringen und bekommt eine Mail.", who[0]+" need not step in for it any more and gets a mail.")
		} else {
			say(and(who, "und")+" müssen dafür nicht mehr einspringen und bekommen eine Mail.", and(who, "and")+" need not step in for it any more and get a mail.")
		}
	}
	// A doctor's note says how long it will probably take (section 5 (1) EntgFG) and forbids nobody to work. Who works is
	// insured (section 2 (1) no. 1 SGB VII), and nobody may ask them to.
	if to := long(a.DoctorTo); a.State == "yes" && a.DoctorTo.After(a.Last) && !a.DoctorTo.Before(d.today()) {
		pick(Text{"Die Krankschreibung geht noch bis zum " + to.DE + ". " + n + " darf trotzdem arbeiten und ist dabei versichert, muss aber nicht. Das entscheidet nur " + n + ".", "The doctor's note goes on until " + to.EN + ". " + n + " may work all the same and is insured, but does not have to. Only " + n + " decides that."},
			Text{"Deine Krankschreibung geht noch bis zum " + to.DE + ". Du darfst trotzdem arbeiten und bist dabei versichert, musst aber nicht.", "Your doctor's note goes on until " + to.EN + ". You may work all the same and are insured, but you do not have to."})
	}
	return out, nil
}
