package hr

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Nobody is ill and at work on one day: confirmed work is not covered up, no
// overtime comes of it, and hours that were wrong go out when they say so.
func TestSickOverWork(t *testing.T) {
	o := newOffice(t).on("2027-01-22") // a Friday
	tom, lena := o.as("tom"), o.as("lena")
	tell := func(d *Do, on string, hours int) Day {
		return must(d.TellDay(Tell{Person: o.id["tom"], Day: day(on), Work: []law.Stretch{{From: 480, To: 480 + 60*hours}}}))(t)
	}
	see := func(on string) Day {
		return must(o.as("tom").Days("me", civil.Span{From: day(on), To: day(on)}, nil))(t).Days[0]
	}
	for _, on := range []string{"2027-01-18", "2027-01-19", "2027-01-20"} {
		tell(tom, on, 8)
	}
	before := see("2027-01-20")
	_, err := tom.SaySick(Sick{First: day("2027-01-19"), Last: day("2027-01-21")})
	refused(t, err, "worked")
	if says := kf.Of(err).Says.De; !strings.HasPrefix(says, "Am 19.1. und 20.1. stehen schon Arbeitsstunden.") {
		t.Errorf("it names the days: %q", says)
	}
	_, err = tom.SickChild(SickChild{First: day("2027-01-20"), Last: day("2027-01-20")})
	refused(t, err, "worked")
	_, err = lena.AskLeave(Ask{Person: o.id["tom"], Kind: "leave", First: day("2027-01-18")})
	refused(t, err, "worked")
	if see("2027-01-20").Moves != before.Moves || see("2027-01-21").Away != "" {
		t.Error("a refusal changes nothing")
	}
	must(tom.SaySick(Sick{First: day("2027-01-19"), Last: day("2027-01-21"), Clear: true}))(t)
	if x := see("2027-01-19"); x.Minutes != 0 || x.State != "away" || x.Moves != 0 || see("2027-01-18").Minutes != 480 {
		t.Errorf("the wrong hours are gone, the day before stays: %+v", x)
	}
	row, _, _, err := o.as("rita").monthOf(must(o.as("rita").person(o.id["tom"]))(t), span("2027-01-19", "2027-01-21"))
	if err != nil || row.Worked != 0 || row.Sick != 3 {
		t.Errorf("the payroll has them once: %+v %v", row, err)
	}

	// Home at eleven: the day is neither overtime nor short of hours.
	tell(tom, "2027-01-22", 3)
	must(tom.SaySick(Sick{Half: true}))(t)
	if x := see("2027-01-22"); x.Moves != 0 || x.State != "done" {
		t.Errorf("went home during the day: %+v", x)
	}
	// Back on Monday, and nobody had said so: the day stands out, no hours are made up.
	o.on("2027-01-26")
	for _, hours := range []int{5, 8} {
		if x := tell(o.as("tom"), "2027-01-25", hours); x.Moves != 0 || len(x.Findings) == 0 || x.Findings[len(x.Findings)-1].Code != onSick {
			t.Errorf("at work for %d hours while down as sick: %+v", hours, x)
		}
	}
	must(o.as("tom").Recovered("", day("2027-01-24")))(t)
	if x := see("2027-01-25"); x.Away != "" || x.Moves != 0 {
		t.Errorf("a day like any other: %+v", x)
	}
	// His child was better too: the day he worked is none at home, also when Lena enters it.
	must(o.as("tom").SickChild(SickChild{First: day("2027-01-26"), Last: day("2027-01-28")}))(t)
	o.on("2027-01-28")
	if x := tell(o.as("lena"), "2027-01-27", 8); x.Away != "" || x.Moves != 0 || strings.Contains(x.Findings[len(x.Findings)-1].Says.DE, "Kind") {
		t.Errorf("Lena enters it and does not learn why: %+v", x)
	}
	if see("2027-01-26").Away != "child" || see("2027-01-28").Away != "child" {
		t.Error("the days around it stay")
	}
}

// Nobody knows until when Mia is sick: the shifts to come are named and whoever
// leads her is asked. Pay ends with her job, and with the same illness sooner.
func TestSickWithoutEnd(t *testing.T) {
	o := newOffice(t)
	lena := o.as("lena")
	must(lena.KeepNeed("", []Need{{From: 480, To: 990, Week: [7]int{0, 1, 1, 1, 1, 1, 0}}}))(t)
	for d := range 4 {
		must(lena.AddShift(NewShift{Day: day("2027-01-19").Add(d), From: 600, To: 960, Person: o.id["mia"], Anyway: true}))(t)
	}
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	mia := o.on("2027-01-18").as("mia")
	must(mia.SaySick(Sick{First: day("2027-01-12"), Last: day("2027-01-14")}))(t)
	must(0, o.as("rita").exec(`UPDATE people SET end = '2027-01-31' WHERE id = ?`, o.id["mia"]))(t)
	mia = o.as("mia")
	all := func(s SickState) (out string) {
		for _, x := range s.Says {
			out += x.DE + "\n"
		}
		return out
	}
	s := must(mia.SaySick(Sick{}))(t)
	if len(s.Shifts) != 3 || s.PaidTo != day("2027-01-31") || !s.AtMost || !strings.Contains(all(s), "bis zum letzten Tag im Job weiter, dem 31. Januar 2027") || !strings.Contains(all(s), "Du stehst noch am 20.1., 21.1. und 22.1. im Plan") {
		t.Fatalf("until when, and what hangs on it: %+v\n%s", s, all(s))
	}
	if w, ok := o.waits("lena", "sick-"); !ok || w.Do.Asks != "last" || !strings.Contains(w.Why.DE, "am 20.1., 21.1. und 22.1.") {
		t.Errorf("Lena is asked: %+v", w)
	}
	if _, ok := o.waits("ali", "sick-"); ok {
		t.Error("a colleague is not")
	}
	// The same as last week: only she says so, never which, and Lena does not learn it.
	_, err := o.as("lena").SaySick(Sick{Person: o.id["mia"], SameAs: day("2027-01-13")})
	refused(t, err, "not-yours")
	_, err = mia.SaySick(Sick{SameAs: day("2027-01-05")})
	refused(t, err, "before")
	must(0, o.as("rita").exec(`UPDATE people SET end = '' WHERE id = ?`, o.id["mia"]))(t)
	s = must(mia.SaySick(Sick{SameAs: day("2027-01-13")}))(t)
	if s.PaidTo != day("2027-02-25") || s.AtMost || !strings.Contains(all(s), "zählen 3 Tage von vorher mit") {
		t.Errorf("three days of the six weeks are gone: %s\n%s", s.PaidTo, all(s))
	}
	// A doctor's note to Friday gives her shifts free at once.
	s = must(o.as("lena").SaySick(Sick{Person: o.id["mia"], DoctorTo: day("2027-01-22")}))(t)
	if s.Last != day("2027-01-22") || len(s.Shifts) != 0 || s.PaidTo != day("2027-02-28") || !s.AtMost || strings.Contains(all(s), "dieselbe Krankheit ist") {
		t.Errorf("signed off to Friday, as Lena sees it: %+v\n%s", s, all(s))
	}
	if _, ok := o.waits("lena", "sick-"); ok {
		t.Error("the end is known, the question is gone")
	}
	if p := must(o.as("lena").Plan("", day("2027-01-18")))(t); of(p, o.id["mia"], "2027-01-22") != nil {
		t.Error("her shift on Friday is not open")
	}
}
