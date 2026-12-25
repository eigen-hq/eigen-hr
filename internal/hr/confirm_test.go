package hr

import (
	"strings"
	"testing"
)

// What a confirmation says is what stands in the file on that day, and no more than was chosen.
func TestConfirmations(t *testing.T) {
	o := newOffice(t)
	tom, rita := o.as("tom"), o.as("rita")
	must(rita.ChangePerson(Change{ID: o.id["tom"], Title: ptr("Bäcker"), Born: ptr(day("1990-05-17")), Street: ptr("Weg 5"), Town: ptr("10997 Berlin")}))(t)
	must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-05")}))(t)
	for _, c := range []struct {
		want  WantConfirmation
		title string
		words string
	}{
		{WantConfirmation{For: "home"}, "Arbeits- und Verdienstbescheinigung", "Wir bestätigen, dass **tom** seit dem 1. Januar 2022 als Bäcker bei uns arbeitet.\n\nDer Arbeitsvertrag ist unbefristet. Er ist nicht gekündigt. Das Gehalt beträgt 3.200 Euro brutto im Monat."},
		{WantConfirmation{For: "nursery"}, "Arbeitsbescheinigung", "Wir bestätigen, dass **tom** seit dem 1. Januar 2022 bei uns arbeitet.\n\nDie Arbeitszeit beträgt 40 Stunden in der Woche (Montag bis Freitag)."},
		{WantConfirmation{For: "visa", Lang: "en"}, "Confirmation of employment", "We confirm that **tom**, born on 17 May 1990, has been working for us as Bäcker since 1 January 2022.\n\nThe contract is open ended. Leave is approved from 1 March 2027 to 5 March 2027. Work with us goes on after that."},
		{WantConfirmation{For: "other", Facts: []string{}}, "Arbeitsbescheinigung", "Wir bestätigen, dass **tom** bei uns arbeitet."},
	} {
		got := must(tom.LookAtConfirmation(c.want))(t)
		if got.Title != c.title || got.Words != c.words {
			t.Errorf("%s: %s\n%s", c.want.For, got.Title, got.Words)
		}
	}
	// Every word the question names is understood, and the payslips are the ones that are there.
	for i, months := range []string{"bisher nur die für September", "bisher nur die für September und Oktober", "die für September, Oktober und November"} {
		must(0, o.app().exec(`INSERT INTO payslips (id, month, run, person, file, pages, sums, came, given) VALUES (?1, ?2, ?2, ?3, '1', 1, '[]', ?2, ?2)`, itoa(i), day("2026-09-01").AddMonths(i), o.id["tom"]))(t)
		for _, w := range []string{"Vermieter", "a landlord"} {
			if got := must(tom.LookAtConfirmation(WantConfirmation{For: w}))(t); got.For != "home" || len(got.Hints) != 1 || !strings.Contains(got.Hints[0].DE, months) {
				t.Errorf("%s: %+v", w, got)
			}
		}
	}
	_, err := tom.LookAtConfirmation(WantConfirmation{For: "leave"})
	refused(t, err, "stays")
	_, err = o.as("lena").LookAtConfirmation(WantConfirmation{Person: o.id["tom"], For: "home"})
	refused(t, err, "not-yours")

	// Asked for once, though pressed twice; what changes before the yes stands in it.
	must(tom.AskForConfirmation(WantConfirmation{For: "home", Facts: []string{"since", "open"}}))(t)
	c := must(tom.AskForConfirmation(WantConfirmation{For: "home"}))(t)
	if l := must(tom.Confirmations(""))(t); len(l) != 1 || l[0].ID != c.ID {
		t.Fatalf("%+v", l)
	}
	_, err = rita.HandOutConfirmation(c.ID, "")
	refused(t, err, "no-company")
	s := must(rita.Settings())(t)
	s.Street, s.Town = "Ofenweg 3", "10117 Berlin"
	must(rita.KeepSettings(s))(t)
	must(rita.End(Leaving{Person: o.id["tom"], Last: day("2027-02-28")}))(t)
	p := must(rita.HandOutConfirmation(c.ID, ""))(t)
	if !strings.Contains(p.Words, "Das Arbeitsverhältnis endet am 28. Februar 2027.") || strings.Contains(p.Words, "unbefristet") || !strings.Contains(p.Words, "Berlin, 13. Januar 2027") || !strings.Contains(p.Words, "**rita**") {
		t.Error(p.Words)
	}
	if got := must(tom.Paper(p.ID))(t); got.State != "agreed" {
		t.Error("the person finds it in their file:", got.State)
	}
	_, err = rita.HandOutConfirmation(c.ID, "")
	refused(t, err, "closed")

	// The one about leave asks for itself a week before the last day (section 6 (2) BUrlG).
	o.at = day("2027-02-22").Time()
	must(o.app().Round())(t)
	l := must(o.as("tom").Confirmations(""))(t)
	if len(l) != 1 || l[0].For != "leave" {
		t.Fatalf("%+v", l)
	}
	if got := must(o.as("rita").Confirmation(l[0].ID))(t); !strings.Contains(got.Words, "vom 1. Januar 2027 bis zum 28. Februar 2027 bei uns beschäftigt ist.\n\n- Urlaub für diese Zeit: 5 Tage\n- Davon genommen: 0 Tage\n- Ausgezahlt: 5 Tage") {
		t.Error(got.Words)
	}
}

func TestHouseRules(t *testing.T) {
	o := newOffice(t)
	tom, rita := o.as("tom"), o.as("rita")
	q := must(tom.AskHR("Darf ich aus Spanien arbeiten? Meine Mutter ist krank."))(t)
	if w := must(rita.waitQuestions())(t); len(w) != 1 || w[0].Name != "tom" {
		t.Fatalf("%+v", w)
	}
	_, err := o.as("lena").ReadAnswer(q.ID)
	refused(t, err, "gone")
	must(rita.AnswerQuestion(q.ID, "Bis zu zwei Wochen, sag es vier Wochen vorher.", "Darf ich aus dem Ausland arbeiten?"))(t)
	l := must(o.as("mia").HouseRules())(t)
	if len(l) != 1 || l[0].Question != "Darf ich aus dem Ausland arbeiten?" || l[0].By != "rita" {
		t.Errorf("everyone reads the rule, not who asked: %+v", l)
	}
	if w := must(tom.waitQuestions())(t); len(w) != 1 || !strings.Contains(w[0].Why.DE, "Bis zu zwei Wochen") {
		t.Errorf("%+v", w)
	}
	must(tom.ReadAnswer(q.ID))(t)
	if w := must(tom.waitQuestions())(t); len(w) != 0 {
		t.Errorf("%+v", w)
	}
}

// What someone takes along is there to be read: every table about people has a name and columns of its own.
func TestTakenInWords(t *testing.T) {
	k, _, err := newOffice(t).as("rita").TakeCompany("de")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range k.parts {
		if len(p.cols) == 0 {
			t.Errorf("%s goes along as the database names it: add it to parts", p.table)
		}
	}
}
