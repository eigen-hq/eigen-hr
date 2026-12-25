package hr

import (
	"strings"
	"testing"
)

func TestRaised(t *testing.T) {
	const full = 2400
	for _, c := range []struct {
		pay    int64
		per    string
		weekly int
		in     RaiseFor
		want   int64
	}{
		{315000, "month", 2400, RaiseFor{Percent: 3}, 324500},              // 3,244.50, up to the euro
		{315000, "month", 2400, RaiseFor{Percent: 2.75}, 323700},           // a quarter of a percent counts
		{315000, "month", 2400, RaiseFor{Cents: 10000}, 325000},            //
		{268000, "month", 1920, RaiseFor{Cents: 10000}, 276000},            // four of five days, four fifths of it
		{1550, "hour", 900, RaiseFor{Percent: 3}, 1597},                    // 15.965
		{1550, "hour", 900, RaiseFor{Cents: 10000}, 1608},                  // 100 euros for 173 hours
		{315050, "month", 2400, RaiseFor{}, 315050},                        // nothing asked, nothing rounded
		{300000, "month", 2400, RaiseFor{Percent: 2, Cents: 5000}, 311000}, // both add up
		{300000, "month", 2700, RaiseFor{Cents: 10000}, 310000},            // more hours than usual are no more of a share
	} {
		if got := (Raise{Pay: c.pay, Per: c.per, Weekly: c.weekly}).raised(c.in, full); got != c.want {
			t.Errorf("%d with %+v: %d instead of %d", c.pay, c.in, got, c.want)
		}
	}
}

func TestPayRound(t *testing.T) {
	o := newOffice(t)
	rita := o.as("rita")
	who := func(r PayRound, name string) Raise {
		for _, x := range r.People {
			if x.Name == name {
				return x
			}
		}
		t.Fatal(name + " is not in the round")
		return Raise{}
	}
	// Mia works less for less, which is no change of pay; Ali has something else agreed; Lena is an apprentice.
	must(rita.SetTerms(NewTerms{Person: o.id["mia"], Since: day("2026-06-01"), Hours: 20, Days: 5, Pay: ptr(int64(160000))}))(t)
	must(rita.SetTerms(NewTerms{Person: o.id["ali"], Since: day("2027-04-01"), Pay: ptr(int64(350000))}))(t)
	must(rita.SetTerms(NewTerms{Person: o.id["lena"], Since: day("2026-09-01"), Kind: "trainee", Pay: ptr(int64(110000))}))(t)

	r := must(rita.PayRound(RaiseFor{Percent: 3}))(t)
	if r.Since != day("2027-02-01") || r.Now != 3*320000+160000+110000 || r.New != 2*329600+320000+164800+110000 {
		t.Errorf("%+v", r)
	}
	if m := who(r, "mia"); m.From != day("2024-01-01") || m.New != 164800 || m.Hour != 1846 || m.NewHour != 1902 || who(r, "ali").Hour != 1846 { // both get the same for an hour
		t.Errorf("%+v", m)
	}
	if a, l := who(r, "ali"), who(r, "lena"); a.Why != "later" || a.New != a.Pay || l.Why != "trainee" || l.New != l.Pay {
		t.Errorf("%+v %+v", a, l)
	}
	// On the day it is agreed for, it counts, and what the sum leaves out is said.
	r = must(rita.PayRound(RaiseFor{Since: day("2027-04-01"), Percent: 3}))(t)
	if a := who(r, "ali"); a.Why != "later" || a.New != 350000 || r.New != 2*329600+350000+164800+110000 || !strings.Contains(r.Says.DE, "ab 1. April 2027 12.840,00 Euro. Dazu kommt, was die Firma") {
		t.Errorf("%+v, %d, %s", a, r.New, r.Says.DE)
	}
	for want, in := range map[string]RaiseFor{
		"raise-less": {Own: []OwnPay{{o.id["tom"], 300000}}}, "raise-fixed": {Own: []OwnPay{{o.id["ali"], 330000}}}, "raise-size": {Percent: 30}, "raise-past": {Since: day("2026-12-01"), Percent: 3}, "raise-out": {Own: []OwnPay{{"p_nobody", 330000}}},
	} {
		_, err := rita.PayRound(in)
		refused(t, err, want)
	}
	_, err := rita.RaisePay(RaiseFor{}, "")
	refused(t, err, "no-raise")
	_, err = o.as("lena").PayRound(RaiseFor{})
	refused(t, err, "not-yours")

	// The yes writes the terms and drafts letters; nobody can know yet.
	r = must(rita.RaisePay(RaiseFor{Percent: 3, Own: []OwnPay{{o.id["tom"], 340000}}}, "Danke für ein gutes Jahr."))(t)
	if r.Drafts != 3 {
		t.Fatalf("%+v", r)
	}
	tom := o.as("tom")
	if f := must(tom.File(o.id["tom"]))(t); len(f.Terms) != 1 || len(f.Papers) != 0 {
		t.Errorf("he reads it before he is told: %+v", f.Terms)
	}
	if p := must(rita.Paper(who(r, "tom").Paper))(t); !strings.Contains(p.Words, "ab dem 1. Februar 2027 bekommst du **3.400 Euro** brutto im Monat. Das sind 200 Euro mehr als bisher. Alles andere bleibt, wie es vereinbart ist.\n\nDanke für ein gutes Jahr.") {
		t.Error(p.Words)
	}
	// Seen again it shows what was written; done again the new numbers count, and who gets nothing after all has nothing left of it.
	if r = must(rita.PayRound(RaiseFor{}))(t); who(r, "tom").New != 340000 || r.Drafts != 3 {
		t.Errorf("%+v", r)
	}
	r = must(rita.RaisePay(RaiseFor{Percent: 2, Own: []OwnPay{{o.id["tom"], 320000}}}, ""))(t)
	if n := must(list(rita, count, `SELECT count(*) FROM papers WHERE kind = 'raise'`))(t)[0]; n != 2 || r.Drafts != 2 || who(r, "mia").New != 163200 {
		t.Errorf("%d letters, %+v", n, r)
	}
	if ts := must(rita.terms(o.id["tom"]))(t); len(ts) != 1 {
		t.Errorf("%+v", ts)
	}
	if w := must(rita.waitRaise())(t); len(w) != 1 || w[0].Title.DE != "2 Briefe zum neuen Gehalt liegen bereit" {
		t.Errorf("%+v", w)
	}

	// Handed out, it is said and stays.
	must(rita.HandOutRaises())(t)
	mia := o.as("mia")
	f := must(mia.File(o.id["mia"]))(t)
	if len(f.Terms) != 3 || f.Terms[2].Pay != 163200 || len(f.Papers) != 1 {
		t.Errorf("%+v", f)
	}
	if w := must(mia.waitPapers())(t); len(w) != 1 || w[0].Title.DE != "Du bekommst mehr Gehalt" {
		t.Errorf("%+v", w)
	}
	if r = must(rita.PayRound(RaiseFor{Percent: 5}))(t); who(r, "mia").New != 163200 || who(r, "mia").Why != "told" {
		t.Errorf("%+v", who(r, "mia"))
	}
	// A letter with a wrong number is taken back, and she can get another one.
	w := must(rita.WithdrawPaper(who(r, "mia").Paper))(t)
	if w.State != "withdrawn" || len(must(mia.waitPapers())(t)) != 0 {
		t.Errorf("%+v", w)
	}
	if r = must(rita.RaisePay(RaiseFor{Percent: 2}, ""))(t); who(r, "mia").New != 163200 || r.Drafts != 2 { // Tom had none
		t.Errorf("%+v", r)
	}
	must(rita.HandOutRaises())(t)
	// The next one knows the last.
	o.at = day("2027-11-10").Time()
	if r = must(o.as("rita").PayRound(RaiseFor{}))(t); r.Since != day("2028-01-01") || r.Last == nil || r.Last.Since != day("2027-02-01") || r.Last.Percent != 2 || who(r, "mia").From != day("2027-02-01") {
		t.Errorf("%+v %+v", r, r.Last)
	}
}
