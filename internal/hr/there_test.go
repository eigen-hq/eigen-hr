package hr

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Are there enough of us next week? A number and names per day, and to
// colleagues no more than they may know.
func TestEnoughNextWeek(t *testing.T) {
	o := newOffice(t)
	rita, lena, tom, ali := o.as("rita"), o.as("lena"), o.as("tom"), o.as("ali")
	must(rita.SetTerms(NewTerms{Person: o.id["mia"], Since: day("2027-01-14"), Hours: 24, Days: 3}))(t) // Monday to Wednesday
	must(tom.SaySick(Sick{}))(t)
	must(ali.AskLeave(Ask{Kind: "leave", First: day("2027-01-19"), Last: day("2027-01-19"), Half: true, Part: "morning"}))(t)
	week := civil.Span{From: day("2027-01-18"), To: day("2027-01-24")}
	count := func(d *Do) []There { return must(d.Strength(week, must(d.Calendar(week))(t)))(t) }
	l := count(lena)
	if x := l[0]; x.Of != 5 || x.Here != 5 || x.Least != 4 || len(x.Away) != 1 || !x.Away[0].Open || x.Away[0].Name != "tom" {
		t.Errorf("Monday, Tom may still be sick: %+v", x)
	}
	if x := l[1]; x.Least != 4 || len(x.Away) != 2 || x.Away[0].Part != "morning" {
		t.Errorf("half a day is not a day: %+v", x)
	}
	if l[3].Of != 4 || l[5].Of != 0 {
		t.Errorf("Mia works three days, nobody on Saturday: %+v", l)
	}
	if x := count(ali)[0]; x.Of != 5 || x.Least != 5 || len(x.Away) != 0 {
		t.Errorf("a colleague hears that Tom is sick without an end: %+v", x)
	}
}

// Whoever is asked whether days are right sees them on the card.
func TestEnteredDaysAreNamed(t *testing.T) {
	o := newOffice(t)
	lena, tom := o.as("lena"), o.as("tom")
	for _, d := range []string{"2027-01-08", "2027-01-11", "2027-01-12"} {
		must(lena.TellDay(Tell{Person: o.id["tom"], Day: day(d), Work: []law.Stretch{{From: 480, To: 1020}}, Break: 60}))(t)
	}
	w := must(tom.waitChanged())(t)[0]
	if want := "Freitag, 8.1.: 8:00 bis 17:00 Uhr mit einer Stunde Pause; Montag und Dienstag, 11.1. und 12.1.: je 8:00 bis 17:00 Uhr mit einer Stunde Pause. So zählen sie auch. Stimmt etwas nicht, ändere den Tag."; w.Why.DE != want || w.Title.DE != "lena hat 3 Tage für dich eingetragen" {
		t.Errorf("%s\n%s", w.Title.DE, w.Why.DE)
	}
}

// Leave of next year is another account than the one today's page shows.
func TestNextYearsLeaveSaysSo(t *testing.T) {
	o := newOffice(t)
	tom := o.as("tom")
	must(0, o.as("rita").KeepBalance(Balance{Person: o.id["tom"], Left: ptr(6.0)}))(t)
	if l := must(tom.LookAtLeave(Ask{Kind: "leave", First: day("2027-03-15"), Last: day("2027-03-19")}))(t); l.Year != 0 || l.From != nil || *l.Left != 1 {
		t.Errorf("this year: %+v", l)
	}
	l := must(tom.LookAtLeave(Ask{Kind: "leave", First: day("2028-03-13"), Last: day("2028-03-17")}))(t)
	if l.Year != 2028 || *l.Left != 31 || l.From == nil || l.From.DE != "Für 2028 hast du 30 Tage, dazu 6 aus 2027." {
		t.Errorf("next year: %+v %v", l, l.From)
	}
}

// What a contract settles stands beside it, as long as nobody rewrote it.
func TestContractAtAGlance(t *testing.T) {
	o := newOffice(t)
	rita := o.as("rita")
	f := must(rita.Hire(Hire{NewTerms: NewTerms{Hours: 30, Days: 5, Leave: ptr(28.0), Pay: ptr(int64(260000))}, Name: "Nina Roth", Title: "Bürokauffrau", Start: day("2027-02-01"), Street: "Gartenstraße 4", Town: "50674 Köln", Born: day("1996-05-14")}))(t)
	p, lacks, err := rita.Contract(f.Person.ID, "")
	if err != nil || len(lacks) > 1 { // the company's own address
		t.Fatal(lacks, err)
	}
	p = must(rita.Paper(p.ID))(t)
	got := ""
	for _, x := range must(rita.Facts(p))(t) {
		got += x.What.DE + ": " + x.Is.DE + "\n"
	}
	if want := "Name: Nina Roth\nAufgabe: Bürokauffrau\nErster Tag: 1. Februar 2027\nVertrag: unbefristet\nArbeitszeit: 30 Stunden an 5 Tagen in der Woche\nGehalt: 2.600,00 Euro brutto im Monat\nUrlaub: 28 Tage im Jahr\nAnschrift: Gartenstraße 4, 50674 Köln\n"; got != want {
		t.Error(got)
	}
	p = must(rita.KeepPaper(Paper{ID: p.ID, Words: p.Words + "\n\nAnders."}))(t)
	if l := must(rita.Facts(must(rita.Paper(p.ID))(t)))(t); len(l) > 0 {
		t.Errorf("words changed by hand may say something else: %+v", l)
	}
}
