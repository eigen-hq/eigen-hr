package hr

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	kf "github.com/eigen-hq/eigen-kit/fault"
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

	// March 8 is a holiday in Berlin, and nobody works on March 6 and 7. Alone
	// none of them is leave, before what comes back or after it.
	ali := o.as("ali")
	a = must(ali.AskLeave(Ask{Kind: "leave", First: day("2027-03-08"), Last: day("2027-03-12")}))(t)
	must(ali.CancelAbsence(Back{ID: a.ID, First: day("2027-03-09")}))(t)
	a = must(ali.AskLeave(Ask{Kind: "leave", First: day("2027-03-04"), Last: day("2027-03-07")}))(t)
	must(ali.CancelAbsence(Back{ID: a.ID, First: day("2027-03-05")}))(t)
	if got := o.lines("ali"); got != "leave 03-04..03-04 yes, leave 03-10..03-12 yes" {
		t.Error(got)
	}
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
	if s := must(o.as("lena").StandInOf("me", civil.Date{}, civil.Date{}))(t); s.Leads != 3 || s.Answers != "rita" || s.Now ||
		s.Says.DE != "Vom 1.2. bis 12.2. gehen Fragen aus deinem Team an rita. Eine Vertretung ist nicht festgelegt, und rita leitet auch dich." {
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

	// The one she named is away for a part of it: who answers when, and why.
	if a := must(o.as("rita").AskLeave(Ask{Person: o.id["ali"], Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-05")}))(t); a.State != "yes" {
		t.Fatalf("%+v", a)
	}
	if s := must(o.as("lena").StandInOf("me", day("2027-03-02"), day("2027-03-10")))(t); s.Answers != "rita" ||
		s.Says.DE != "Vom 2.3. bis 5.3. gehen Fragen aus deinem Team an rita. ali ist deine Vertretung, ist aber bis 5.3. auch nicht da. Vom 6.3. bis 10.3. gehen sie an ali." {
		t.Errorf("%+v", s)
	}

	// She leaves. Who leads her team afterwards is asked at once, with a name,
	// and comes about by itself on the day after.
	hr := o.as("rita")
	f := must(hr.End(Leaving{Person: o.id["lena"], Last: day("2027-03-31")}))(t)
	i := slices.IndexFunc(f.Steps, func(s Step) bool { return s.Key == "team" })
	if i < 0 || !f.Steps[i].Yours || f.Steps[i].State != "open" || f.Steps[i].Title.DE != "Festlegen, wer das Team danach leitet" {
		t.Fatalf("%+v", f.Steps)
	}
	x, ok := o.waits("rita", f.Steps[i].ID)
	if !ok || x.Do.Op != "keepStandIn" || x.Do.In["standIn"] != o.id["rita"] || x.Title.DE != "Wer leitet ab dem 1. April 2027 ali, mia und tom?" || !strings.Contains(x.Why.DE, "Ohne Antwort mache ich es so.") {
		t.Fatalf("%+v", x)
	}
	if s := must(hr.KeepStandIn(o.id["lena"], o.id["ali"]))(t); !strings.HasSuffix(s.Says.DE, "Ab dem 1. April 2027 leitet ali das Team.") {
		t.Error(s.Says.DE)
	}
	if _, ok := o.waits("rita", f.Steps[i].ID); ok {
		t.Error("it is settled and asked all the same")
	}
	must(o.as("lena").KeepStandIn("me", o.id["mia"]))(t) // for her last weeks, and no longer
	o.at = day("2027-04-01").Time()
	l := must(o.app().Round())(t)
	lead := func(who string) string { return must(hr.person(o.id[who]))(t).Lead }
	if lead("tom") != o.id["ali"] || lead("mia") != o.id["ali"] || lead("ali") != o.id["rita"] {
		t.Errorf("tom: %s, mia: %s, ali: %s", lead("tom"), lead("mia"), lead("ali"))
	}
	if !slices.ContainsFunc(l, func(l Letter) bool { return l.To.ID == o.id["ali"] && l.Subject.DE == "Du leitest jetzt mia und tom" }) {
		t.Errorf("nobody tells him: %+v", l)
	}
}

func spanOf(from, to string) civil.Span { return civil.Span{From: day(from), To: day(to)} }

// Whoever has left gets nothing new, and the answer says since when they are gone. A permit for the wrong person names
// the right one.
func TestNothingNewForWhoLeft(t *testing.T) {
	o := newOffice(t)
	hr, ali := o.as("rita"), o.id["ali"]
	must(0, hr.exec(`UPDATE people SET end = '2026-12-31' WHERE id = ?`, ali))(t)
	must(hr.KeepProof(Proof{Person: o.id["mia"], Kind: "right", Until: day("2027-02-10")}))(t)
	try := func(_ any, err error) error { return err }
	for what, err := range map[string]error{
		"a permit":     try(hr.KeepProof(Proof{Person: ali, Kind: "right", Until: day("2029-06-30")})),
		"terms":        try(hr.SetTerms(NewTerms{Person: ali, Pay: ptr(int64(400000))})),
		"a contract":   try(hr.Hire(Hire{NewTerms: NewTerms{Person: ali}, Name: "ali", Start: day("2027-03-01")})),
		"an account":   try(hr.ForNewAccount(ali)),
		"a key":        try(hr.HandThings(ali, []string{"Key"}, day("2027-01-13"))),
		"a sick day":   try(hr.SaySick(Sick{Person: ali})),
		"leave":        try(hr.AskLeave(Ask{Person: ali, Kind: "leave", First: day("2027-02-01")})),
		"home":         try(hr.WorkFromHome(SayHome{Person: ali, Weekdays: &[]int{1}})),
		"a stand-in":   try(hr.KeepStandIn(o.id["lena"], ali)),
		"who leads":    try(hr.ChangePerson(Change{ID: o.id["tom"], Lead: &ali})),
		"a child":      try(hr.TellChild(TellChild{Person: ali, Role: "parent", Due: day("2027-05-01")})),
		"a clock code": try(hr.NewClockCode(ali, "x")),
	} {
		x := kf.Of(err)
		if err == nil || x.Code != "left" || !strings.Contains(x.Error(), "31 December 2026") {
			t.Errorf("%s: %v", what, err)
		}
		if what == "a permit" && !strings.Contains(x.Error(), "Do you mean mia? Theirs runs out on 10 February 2027.") {
			t.Error(x)
		}
	}
	// What held while they were here can still be put right.
	must(hr.SetTerms(NewTerms{Person: ali, Since: day("2026-12-01"), Pay: ptr(int64(330000))}))(t)
	must(hr.KeepExtra(Extra{Person: ali, Month: day("2027-01-01"), Title: "Prämie", Cents: 5000}))(t)
}
