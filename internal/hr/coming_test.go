package hr

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func bodies(l []Letter) (out []string) {
	for _, x := range l {
		out = append(out, x.To.Name+": "+x.Body.DE)
	}
	return out
}

// What starts on a day waits for it: the old address holds until then, and a team hears of its new lead that morning.
func TestFromADayOn(t *testing.T) {
	o := newOffice(t)
	tom, hr, move := o.as("tom"), o.as("rita"), day("2027-02-01")
	must(tom.ChangePerson(Change{Street: ptr("Weg 5"), Town: ptr("10997 Berlin")}))(t) // no id: his own
	p := must(tom.ChangePerson(Change{From: move, Street: ptr("Gasse 3"), Town: ptr("10999 Berlin"), Insurer: ptr("AOK")}))(t)
	if says := tom.Said().DE; p.Street != "Weg 5" || says != "Ab dem 1. Februar 2027: Straße Gasse 3, Ort 10999 Berlin, Krankenkasse AOK. Bis dahin gilt, was jetzt in der Akte steht." {
		t.Errorf("%s: %s", p.Street, says)
	}
	f := must(tom.File(""))(t)
	if len(f.Coming) != 1 || f.Coming[0].Says.DE != "Ab dem 1. Februar 2027: Straße Gasse 3, Ort 10999 Berlin, Krankenkasse AOK" || f.Person.Street != "Weg 5" {
		t.Errorf("%+v", f.Coming)
	}
	if f := must(o.as("lena").File(o.id["tom"]))(t); len(f.Coming) != 0 {
		t.Errorf("a lead sees where he moves: %+v", f.Coming)
	}
	tom = o.as("tom")
	must(tom.ChangePerson(Change{Street: ptr("Weg 5a")}))(t)
	if s := tom.Said().DE; s != "Ab dem 1. Februar 2027: Straße Gasse 3, Ort 10999 Berlin, Krankenkasse AOK. Das bleibt eingetragen." {
		t.Error(s)
	}
	must(tom.ChangePerson(Change{From: move, Insurer: ptr("")}))(t) // as it is today: called off
	_, err := tom.ChangePerson(Change{From: move, TaxID: ptr("12345678901")})
	refused(t, err, "no-day")
	_, err = tom.ChangePerson(Change{From: move, Lead: ptr(o.id["ali"])})
	refused(t, err, "people-only")

	// Ali takes over while Lena stays. Before the day only who looks after people knows.
	must(hr.ChangePerson(Change{ID: o.id["lena"], TeamTo: ptr(o.id["ali"]), From: move}))(t)
	if s := hr.Said().DE; s != "ali leitet ab dem 1. Februar 2027 mia und tom. An dem Tag schreibe ich allen, die es betrifft. Bis dahin sieht es nur das Personal." {
		t.Error(s)
	}
	if a, b := must(o.as("tom").File(""))(t), must(hr.File(o.id["tom"]))(t); len(a.Coming) != 1 || len(a.Coming[0].Change) != 2 || len(b.Coming[0].Change) != 3 || b.Coming[0].Change["lead"] != o.id["ali"] || a.Person.Lead != o.id["lena"] {
		t.Errorf("he sees %+v, she sees %+v", a.Coming, b.Coming)
	}
	_, err = hr.ChangePerson(Change{ID: o.id["tom"], TeamTo: ptr(o.id["ali"])})
	refused(t, err, "no-team")

	leads := func(who, lead string) {
		t.Helper()
		if got := must(o.as("rita").person(o.id[who]))(t).Lead; got != o.id[lead] {
			t.Errorf("%s is led by %s, not by %s", who, got, lead)
		}
	}
	must(o.on("2027-01-31").app().Round())(t)
	leads("tom", "lena")
	l := must(o.on("2027-02-01").app().Round())(t)
	if p := must(o.as("tom").File(""))(t); p.Person.Street != "Gasse 3" || p.Person.Town != "10999 Berlin" || p.PayFacts.Insurer != "" || len(p.Coming) != 0 {
		t.Errorf("%+v %+v", p.Person, p.Coming)
	}
	leads("tom", "ali")
	leads("mia", "ali")
	leads("ali", "rita")
	told := func(who, words string) bool {
		return slices.ContainsFunc(l, func(x Letter) bool { return x.To.ID == o.id[who] && strings.Contains(x.Body.DE, words) })
	}
	if !told("tom", "ab heute ist ali deine Leitung") || !told("ali", "ab heute leitest du mia und tom") || told("lena", "Leitung") {
		t.Error(bodies(l))
	}

	// The same words go out when a lead has left.
	hr = o.as("rita")
	must(hr.End(Leaving{Person: o.id["ali"], Last: day("2027-02-28")}))(t)
	must(hr.KeepStandIn(o.id["ali"], o.id["mia"]))(t)
	l = must(o.on("2027-03-01").app().Round())(t)
	leads("tom", "mia")
	leads("mia", "rita")
	if !told("tom", "ali ist nicht mehr bei uns. Ab heute ist mia deine Leitung.") || !told("mia", "ali ist nicht mehr bei uns. Ab heute leitest du tom") {
		t.Error(bodies(l))
	}

	// Two who change places, and one who is to follow somebody who has left by then.
	if err := o.as("rita").exec(`INSERT INTO coming (person, field, value, day) VALUES (?1, 'lead', ?2, ?4), (?2, 'lead', ?3, ?4), (?5, 'lead', ?6, ?4)`, o.id["mia"], o.id["tom"], o.id["rita"], civil.Of(2027, 3, 2), o.id["lena"], o.id["ali"]); err != nil {
		t.Fatal(err)
	}
	must(o.on("2027-03-02").app().Round())(t)
	leads("mia", "tom")
	leads("tom", "rita")
	leads("lena", "rita")
	if n, _, _ := one(o.app(), count, `SELECT count(*) FROM notes WHERE about = ? AND words LIKE '%das ging nicht%'`, o.id["lena"]); n != 1 {
		t.Error("nobody hears that it did not work")
	}
}
