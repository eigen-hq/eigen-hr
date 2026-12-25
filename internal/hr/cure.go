package hr

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// A cure or a rehab an insurer approved, or for who is privately insured a
// doctor, is a right like being sick: nobody decides on it, pay goes on for up
// to six weeks (section 9 EntgFG), and as far as it does the days cost no leave
// (section 10 BUrlG). The approval stays with the person: it often says what it
// is for. They show it, and here stands only that it is there.

// approval stops a cure nobody has approved yet: only the approval makes it one.
func (d *Do) approval(p Person) error {
	next := Text{"Hast du sie, trag die Tage ein und sag dazu, dass sie bewilligt sind. Ohne Bewilligung geht Urlaub.", "Once you have it, enter the days and say that they are approved. Without an approval there is leave."}
	if p.ID != d.By.ID {
		n := first(p.Name)
		next = Text{"Lass sie dir von " + n + " zeigen, dann trag die Tage ein. Ohne Bewilligung geht Urlaub.", "Have " + n + " show it to you, then enter the days. Without an approval there is leave."}
	}
	return bad("approval", Text{"Ist die Kur schon bewilligt?", "Is the cure approved yet?"},
		Text{"Nur mit der Zusage der Krankenkasse oder der Rentenversicherung läuft das Gehalt weiter, und es kostet keinen Urlaub. Wer privat versichert ist, braucht die Verordnung vom Arzt.", "Only with the approval of the health or pension insurer does pay go on, and no leave is spent. Who is privately insured needs a doctor's order."}, next)
}

// cured is what a cure means for the pay, worked out like a sickness.
func (d *Do) cured(p Person, c calendar, a Absence) (law.Sick, error) {
	ill, _, err := d.illBefore(p, a)
	return law.SickFrom(c.job, c.state, a.span(d.today()), 0, ill, nil), err
}

func (d *Do) cureSays(p Person, c calendar, a Absence, approved bool) ([]Text, error) {
	r, err := d.cured(p, c, a)
	if err != nil {
		return nil, err
	}
	out := []Text{}
	say := func(de, en string) { out = append(out, Text{de, en}) }
	if !approved {
		say("Das gilt, wenn die Krankenkasse oder die Rentenversicherung die Kur bewilligt hat und sie in einer Klinik oder Reha-Einrichtung stattfindet.", "This holds if the health or pension insurer has approved the cure and it takes place in a clinic or another institution for it.")
	}
	to := r.PaidTo
	if !p.End.IsZero() {
		to = civil.Min(to, p.End)
	}
	switch from := r.PaidFrom; {
	case from.After(a.Last):
		say("In den ersten vier Wochen im Job zahlt nicht die Firma, sondern die Versicherung.", "In the first four weeks of a job not the company pays but the insurer.")
	case from.After(a.First):
		say("In den ersten vier Wochen im Job zahlt die Versicherung, ab dem "+long(from).DE+" läuft das Gehalt.", "In the first four weeks of a job the insurer pays, from "+long(from).EN+" on pay goes on.")
	case to.Before(a.Last):
		say("Das Gehalt läuft bis zum "+long(to).DE+" weiter, danach zahlt die Versicherung.", "Pay goes on until "+long(to).EN+", then the insurer pays.")
	default:
		say("Das Gehalt läuft in der ganzen Zeit weiter, und es kostet keinen Urlaub.", "Pay goes on all the time, and no leave is spent.")
	}
	if r.AskInsurer() {
		say("Ist es dieselbe Krankheit wie bei einer Krankmeldung davor, kann es weniger sein. Das weiß die Krankenkasse.", "If it is for the same illness as a sick note before, it can be less. The health insurer knows.")
	}
	if n := first(p.Name); p.ID == d.By.ID {
		say("Zeig der Personalstelle gleich die Bewilligung, und sag Bescheid, wenn es länger dauert. Alle anderen sehen nur, dass du nicht da bist.", "Show the approval to who looks after people at once, and say so if it takes longer. Everyone else only sees that you are away.")
	} else {
		say("Lass dir die Bewilligung zeigen. Alle anderen sehen nur, dass "+n+" nicht da ist.", "Have the approval shown to you. Everyone else only sees that "+n+" is away.")
	}
	return out, nil
}

// goToCure enters it. Told again with other days, or with more right after it,
// it is the same one; leave that lies in it comes back.
func (d *Do) goToCure(p Person, c calendar, k Ask) (Absence, error) {
	if !k.Approved {
		return Absence{}, d.approval(p)
	}
	s := civil.Span{From: k.First, To: k.Last}
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'cure' AND state = 'yes' AND first <= ? AND last >= ? ORDER BY first`, p.ID, s.To, s.From.Add(-8))
	if err != nil {
		return Absence{}, err
	}
	id := newID("a")
	for _, old := range l {
		if goesOn := old.Last.Before(s.From); goesOn && !law.Joins(c.job, c.state, old.Last, s.From) {
			continue
		} else if goesOn {
			s.From = old.First
		}
		id = old.ID
		if err := d.roomBack(id); err != nil {
			return old, err
		}
		break
	}
	a, err := d.ruled(id, p.ID, "cure", s)
	if err != nil {
		return a, err
	}
	if err := d.makeRoom(p.ID, s, id, timeOff...); err != nil {
		return a, err
	}
	a.Days = c.days(a, s)
	if a.Says, err = d.cureSays(p, c, a, true); err != nil {
		return a, err
	}
	a.Behind, err = d.behind(p, a)
	return a, err
}
