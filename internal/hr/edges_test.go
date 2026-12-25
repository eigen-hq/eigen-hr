package hr

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Two halves make a day, and only the same half is taken twice.
func TestHalfDays(t *testing.T) {
	o := newOffice(t) // a team of four with room for two at a time
	half := func(user, part string) (Absence, error) {
		return o.as(user).AskLeave(Ask{Kind: "leave", First: day("2027-03-10"), Half: true, Part: part})
	}
	if a := must(half("tom", "morning"))(t); a.State != "yes" || a.Days != .5 || a.Part != "morning" {
		t.Fatalf("%+v", a)
	}
	must(half("ali", "morning"))(t)
	if a := must(half("mia", "afternoon"))(t); a.State != "yes" {
		t.Errorf("the others are back by noon: %+v", a)
	}
	if a := must(half("lena", "morning"))(t); a.State != "asked" || a.Waits[0].Code != "team" {
		t.Errorf("three in the same morning: %+v", a)
	}
	_, err := half("tom", "morning")
	refused(t, err, "overlap")
	must(half("tom", "afternoon"))(t)
	for _, b := range must(o.as("mia").Calendar(spanOf("2027-03-10", "2027-03-10")))(t) {
		if b.Part == "" || b.Person != o.id["mia"] && b.Kind != "" {
			t.Errorf("a colleague sees when, not why: %+v", b)
		}
	}
}

// What the company gives days for is agreed on at once, up to those days.
func TestSpecialLeave(t *testing.T) {
	o := newOffice(t)
	tom := o.as("tom")
	wish := func(first, last string, what string) Ask {
		return Ask{Kind: "special", First: day(first), Last: day(last), Occasion: what}
	}
	if x := must(tom.LookAtLeave(wish("2027-01-14", "2027-01-15", "death")))(t); len(x.Snags) > 0 || x.Gives != 2 {
		t.Errorf("two days for a death, tomorrow already: %+v", x)
	}
	must(tom.AskLeave(wish("2027-01-14", "2027-01-15", "death")))(t)
	if a := must(tom.AskLeave(wish("2027-01-21", "2027-01-21", "death")))(t); a.State != "asked" || a.Answers != "lena" {
		t.Errorf("a third day is for a person to decide: %+v", a)
	}
	if x := must(tom.LookAtLeave(wish("2027-05-03", "2027-05-04", "wedding")))(t); x.Gives != 1 || len(x.Snags) == 0 {
		t.Errorf("one day for the wedding, not two: %+v", x)
	}
	if x := must(tom.LookAtLeave(wish("2027-05-03", "2027-05-03", "marathon")))(t); x.Gives != 0 || len(x.Snags) == 0 {
		t.Errorf("not on the list: %+v", x)
	}
	for user, want := range map[string]string{"rita": "death", "lena": ""} {
		if a := must(o.as(user).File(o.id["tom"]))(t).Absences[0]; a.Occasion != want {
			t.Errorf("%s sees %q", user, a.Occasion)
		}
	}
}

func TestLeaveAtTheEdges(t *testing.T) {
	o := newOffice(t)
	hr, tom := o.as("rita"), o.as("tom")
	must(0, hr.KeepBalance(Balance{Person: tom.By.ID, Left: ptr(5.0)}))(t)
	hr = o.as("rita")
	must(hr.SetTerms(NewTerms{Person: tom.By.ID, Since: day("2028-01-01"), Leave: ptr(20.0)}))(t)
	// December 27 to January 21: five days of 2027, which are all there are,
	// and fifteen of the twenty of 2028. What 2027 pays does not come along.
	x := must(tom.LookAtLeave(Ask{Kind: "leave", First: day("2027-12-27"), Last: day("2028-01-21")}))(t)
	if x.Days != 20 || len(x.Snags) != 0 || *x.Left != 5 {
		t.Errorf("five days of this year and fifteen of the next: %+v", x)
	}
	if x = must(tom.LookAtLeave(Ask{Kind: "leave", First: day("2027-12-23"), Last: day("2028-01-07")}))(t); x.Snags[0].Code != "few-days" || x.Snags[0].Left != 5 {
		t.Errorf("seven days of a year that has five: %+v", x)
	}
	if a := must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-12-23"), Last: day("2028-01-07")}))(t); a.State != "asked" {
		t.Errorf("below zero a person decides: %+v", a)
	}

	// Some days back: from the middle, from the end, and none that are over.
	mia := o.as("mia")
	a := must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-05")}))(t)
	must(mia.CancelAbsence(Back{ID: a.ID, First: day("2027-02-03")}))(t)
	o.at = day("2027-02-04").Time()
	mia = o.as("mia")
	must(mia.CancelAbsence(Back{ID: must(mia.File("me"))(t).Absences[0].ID, First: day("2027-02-05"), Last: day("2027-02-09")}))(t)
	_, err := mia.CancelAbsence(Back{ID: a.ID, First: day("2027-02-01")})
	refused(t, err, "past")
	if got := o.lines("mia"); got != "leave 02-01..02-02 yes, leave 02-04..02-04 yes" {
		t.Error(got)
	}
	_, err = o.as("rita").CancelAbsence(Back{ID: a.ID, First: day("2027-03-01")})
	refused(t, err, "days")
}

// While a lead is away, somebody else answers, and the asker sees who.
func TestStandIn(t *testing.T) {
	o := newOffice(t)
	asked := func(user string) string {
		a := must(o.as(user).AskLeave(Ask{Kind: "unpaid", First: day("2027-06-07")}))(t)
		must(o.as(user).CancelAbsence(Back{ID: a.ID}))(t)
		return a.Answers
	}
	if got := asked("tom"); got != "lena" {
		t.Error(got)
	}
	must(o.as("lena").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-12")}))(t)
	if _, err := o.as("tom").KeepStandIn(o.id["lena"], o.id["tom"]); code(err) != "not-yours" {
		t.Errorf("tom names himself: %v", err)
	}
	if s := must(o.as("lena").StandInOf("me"))(t); s.Leads != 3 || s.Answers != "rita" || s.Now {
		t.Errorf("who leads the lead, without a word: %+v", s)
	}
	o.at = day("2027-02-03").Time()
	if got := asked("tom"); got != "rita" {
		t.Error(got)
	}
	must(o.as("lena").KeepStandIn("me", o.id["ali"]))(t)
	if a, b := asked("tom"), asked("ali"); a != "ali" || b != "rita" {
		t.Errorf("ali answers for lena, but not on his own wish: %s, %s", a, b)
	}
	a := must(o.as("tom").AskLeave(Ask{Kind: "unpaid", First: day("2027-06-07")}))(t)
	w := must(o.as("ali").waitLeave())(t)
	if len(w) != 1 || !strings.HasPrefix(w[0].Why.DE, "Du antwortest für lena") {
		t.Fatalf("%+v", w)
	}
	if f := must(o.as("ali").File(o.id["tom"]))(t); f.Terms[0].Pay != 0 {
		t.Error("a stand-in sees no pay")
	}
	must(o.as("ali").DecideLeave(a.ID, true, ""))(t)
	_, err := o.as("mia").File(o.id["tom"])
	refused(t, err, "not-yours")
	o.at = day("2027-02-15").Time()
	_, err = o.as("ali").File(o.id["tom"])
	refused(t, err, "not-yours") // lena is back
}

func spanOf(from, to string) civil.Span { return civil.Span{From: day(from), To: day(to)} }
