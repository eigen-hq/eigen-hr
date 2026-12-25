package hr

import (
	"fmt"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// low is someone who earns less than the law allows from a day on.
type low struct {
	p     Person
	pay   int64
	least int64
	hour  bool
}

// tooLow finds who falls below the minimum wage: today, or from the day it
// next rises when that is within ten weeks. Apprentices, interns and people
// under 18 have rules of their own and are left out (section 22 MiLoG).
func (d *Do) tooLow() (from civil.Date, out []low, err error) {
	today := d.today()
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, today)
	if err != nil {
		return from, nil, err
	}
	days := []civil.Date{today}
	if _, next := law.MinWage(today); !next.IsZero() && next.Sub(today) <= 70 {
		days = append(days, next)
	}
	for _, day := range days {
		for _, p := range l {
			j, ts, err := d.job(p)
			if err != nil {
				return from, nil, err
			}
			on := civil.Max(day, p.Start)
			i := -1
			for n, t := range ts {
				if !t.Since.After(on) {
					i = n
				}
			}
			if i < 0 || !p.End.IsZero() && p.End.Before(on) || j.MinorOn(on) {
				continue
			}
			t := ts[i]
			hour := t.PayPer == "hour"
			least := law.LeastPay(on, t.Week.Weekly(), hour, t.Kind == "mini")
			if t.Pay == 0 || t.Pay >= least || t.Kind == "trainee" || t.Kind == "intern" {
				continue
			}
			out = append(out, low{p, t.Pay, least, hour})
		}
		if len(out) > 0 {
			return day, out, nil
		}
	}
	return from, nil, nil
}

// waitPay says in time whose pay the law no longer allows.
func (d *Do) waitPay() ([]Wait, error) {
	if !d.By.HR || d.By.App {
		return nil, nil
	}
	from, l, err := d.tooLow()
	if err != nil || len(l) == 0 {
		return nil, err
	}
	wage, _ := law.MinWage(from)
	w := Wait{ID: "wage-" + from.String(), Kind: "month", law: true, Other: []Act{}}
	now := !from.After(d.today())
	names := make([]string, len(l))
	for i, x := range l {
		names[i] = x.p.Name
	}
	who := join(names)
	is := Text{fmt.Sprintf("%d Menschen bekommen", len(l)), fmt.Sprintf("%d people earn", len(l))}
	then := Text{fmt.Sprintf("bekommen %d Menschen", len(l)), is.EN}
	if len(l) == 1 {
		is, then = Text{who + " bekommt", who + " earns"}, Text{"bekommt " + who, who + " earns"}
		w.Person, w.Name = l[0].p.ID, who
		w.Page = "/people/" + l[0].p.ID + "/terms"
		w.Other = []Act{{Label: Text{"Selbst festlegen", "Set it myself"}, Page: w.Page}}
	}
	w.Title = Text{is.DE + " weniger als den Mindestlohn", is.EN + " less than the minimum wage"}
	w.Why = Text{"Er liegt bei " + euro(wage) + " die Stunde.", "It is " + pounds(wage) + " an hour."}
	if !now {
		w.Due = from
		w.Title = Text{"Ab " + short(from).DE + " " + then.DE + " zu wenig", "From " + short(from).EN + " " + then.EN + " too little"}
		w.Why = Text{"Der Mindestlohn steigt dann auf " + euro(wage) + " die Stunde.", "The minimum wage then rises to " + pounds(wage) + " an hour."}
	}
	if x := l[0]; len(l) == 1 {
		per := Text{"im Monat", "a month"}
		if x.hour {
			per = Text{"die Stunde", "an hour"}
		}
		w.Why.DE += " Bei " + first(x.p.Name) + " sind es " + euro(x.pay) + " " + per.DE + ", mindestens nötig sind " + euro(x.least) + "."
		w.Why.EN += " " + first(x.p.Name) + " has " + pounds(x.pay) + " " + per.EN + ", the least is " + pounds(x.least) + "."
		w.Do = &Act{Op: "raiseToMinimumWage", Label: Text{"Auf " + euro(x.least) + " anheben", "Raise to " + pounds(x.least)}}
	} else {
		w.Why.DE += " Darunter liegen " + who + "."
		w.Why.EN += " Below it are " + who + "."
		w.Do = &Act{Op: "raiseToMinimumWage", Label: Text{"Alle anheben", "Raise them all"}}
	}
	return []Wait{w}, nil
}

// pounds is money as English writes it; the money itself stays euros.
func pounds(cents int64) string { return fmt.Sprintf("€%d.%02d", cents/100, cents%100) }

// Lifted is somebody whose pay went up to the minimum wage.
type Lifted struct {
	Person string     `json:"person"`
	Name   string     `json:"name"`
	Was    int64      `json:"was" jsonschema:"gross in cents, until then"`
	Pay    int64      `json:"pay" jsonschema:"and from since on"`
	Per    string     `json:"per" jsonschema:"month or hour"`
	Since  civil.Date `json:"since"`
	Says   Text       `json:"says"`
}

// RaiseToMinimum gives everyone below the minimum wage what the law asks for,
// from the day it does. It answers whom, how much and since when.
func (d *Do) RaiseToMinimum() ([]Lifted, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	from, l, err := d.tooLow()
	if err != nil {
		return nil, err
	}
	out := []Lifted{}
	for _, x := range l {
		t, err := d.SetTerms(NewTerms{Person: x.p.ID, Since: civil.Max(from, x.p.Start), Pay: &x.least, Why: "Mindestlohn"})
		if err != nil {
			return nil, err
		}
		per := Text{" im Monat", " a month"}
		if x.hour {
			per = Text{" die Stunde", " an hour"}
		}
		out = append(out, Lifted{x.p.ID, x.p.Name, x.pay, x.least, t.PayPer, t.Since,
			Text{x.p.Name + " bekommt ab dem " + long(t.Since).DE + " " + Money(x.least).DE + per.DE + " statt " + Money(x.pay).DE + ".", x.p.Name + " gets " + Money(x.least).EN + per.EN + " from " + long(t.Since).EN + " instead of " + Money(x.pay).EN + "."}})
	}
	return out, nil
}
