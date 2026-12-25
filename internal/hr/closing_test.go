package hr

import (
	"strings"
	"testing"
)

func (o *office) lines(user string) string {
	out := []string{}
	for _, a := range must(o.as("rita").File(o.id[user]))(o.t).Absences {
		if a.State != "off" {
			out = append([]string{a.Kind + " " + a.First.String()[5:] + ".." + a.Last.String()[5:] + " " + a.State}, out...)
		}
	}
	return strings.Join(out, ", ")
}

// The company shuts from Friday, December 24, 2027 to New Year's Day: six
// working days for a week of five.
func TestClosing(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	shut := Closing{Name: "Weihnachten", First: day("2027-12-24"), Last: day("2028-01-01")}
	if _, err := o.as("lena").LookAtClosing(shut); code(err) != "not-yours" {
		t.Errorf("a lead shuts nothing: %v", err)
	}
	// ali has four days left, and 20 hours of overtime. mia has four and none.
	// lena is away for a part of it anyway.
	for _, u := range []string{"ali", "mia"} {
		must(0, hr.KeepBalance(Balance{Person: o.id[u], Left: ptr(4.0)}))(t)
	}
	must(0, hr.KeepBalance(Balance{Person: o.id["ali"], Overtime: ptr(20.0)}))(t)
	must(o.as("lena").AskLeave(Ask{Kind: "leave", First: day("2027-12-29"), Last: day("2028-01-05")}))(t)

	look := must(hr.LookAtClosing(shut))(t)
	got := map[string]ClosedFor{}
	for _, x := range look.People {
		got[x.Name] = x
	}
	if len(look.People) != 5 || look.Soon || look.Much {
		t.Errorf("%+v", look)
	}
	if x := got["tom"]; x.Days != 6 || x.Short != 0 || x.Left != 24 {
		t.Errorf("tom: %+v", x)
	}
	if x := got["lena"]; x.Days != 3 {
		t.Errorf("lena is off from the 29th on anyway: %+v", x)
	}
	if x := got["ali"]; x.Short != 2 || x.Fill != "comp" {
		t.Errorf("ali has overtime for it: %+v", x)
	}
	if x := got["mia"]; x.Short != 2 || x.Fill != "unpaid" {
		t.Errorf("mia is asked: %+v", x)
	}

	done, letters, err := hr.KeepClosing(shut)
	if err != nil || len(letters) != 5 || !strings.Contains(letters[0].Subject.DE, "vom 24.12. bis 1.1.2028") {
		t.Fatal(letters, err)
	}
	if got := o.lines("mia"); got != "leave 12-24..12-29 yes, unpaid 12-30..01-01 asked" {
		t.Error(got)
	}
	if got := o.lines("ali"); got != "leave 12-24..12-29 yes, comp 12-30..01-01 yes" {
		t.Error(got)
	}
	if got := o.lines("lena"); got != "leave 12-24..12-28 yes, leave 12-29..01-05 yes" {
		t.Error(got)
	}
	if _, _, err := hr.KeepClosing(shut); code(err) != "overlap" {
		t.Errorf("twice: %v", err)
	}
	// Nobody else decides on it, and nobody else sees who lacks days.
	mia := o.as("mia")
	w := must(mia.waitClosing())(t)
	if len(w) != 1 || w[0].Do.Op != "answerClosing" {
		t.Fatalf("%+v", w)
	}
	if w := must(o.as("lena").waitLeave())(t); len(w) > 0 {
		t.Errorf("a lead does not answer for mia: %+v", w)
	}
	if l := must(mia.Closings())(t); len(l) != 1 || l[0].Fill != nil {
		t.Errorf("%+v", l)
	}
	id := w[0].Do.In["id"].(string)
	if _, err := o.as("tom").AnswerClosing(id, true); code(err) != "not-yours" {
		t.Errorf("tom answers for mia: %v", err)
	}
	_, err = mia.CancelAbsence(Back{ID: must(mia.File("me"))(t).Absences[1].ID})
	refused(t, err, "closed-then")
	if a := must(mia.AnswerClosing(id, false))(t); a.Kind != "special" || a.State != "yes" {
		t.Errorf("without a yes it is paid: %+v", a)
	}

	// Somebody new gets the days on the next round, once.
	n := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5, Leave: ptr(24.0)}, Name: "Nele Neu", OwnMail: "nele@post.test", Team: "Backstube", Start: day("2027-10-01")}))(t).Person.ID
	o.id["nele"] = n
	o.at = day("2027-10-01").Time()
	for range 2 {
		must(o.app().Round())(t)
	}
	if got := o.lines("nele"); got != "leave 12-24..01-01 yes" {
		t.Error(got)
	}

	// Who gives back a leave in it is off all the same, as everyone else.
	lena := o.as("lena")
	for _, x := range must(lena.File("me"))(t).Absences {
		if x.Closing == "" && x.State == "yes" {
			must(lena.CancelAbsence(Back{ID: x.ID}))(t)
		}
	}
	if got := o.lines("lena"); got != "leave 12-24..12-28 yes, leave 12-29..01-01 yes" {
		t.Error(got)
	}

	// Taken back with one press, all of it.
	hr = o.as("rita")
	if _, letters, err = hr.CancelClosing(done.Closing.ID); err != nil || len(letters) != 6 {
		t.Fatal(len(letters), err)
	}
	for user, want := range map[string]string{"tom": "", "ali": "", "nele": "", "mia": "", "lena": ""} {
		if got := o.lines(user); got != want {
			t.Errorf("%s: %s", user, got)
		}
	}
	if y := must(hr.LeaveOf(o.id["tom"], 2027))(t); y.Left != 30 {
		t.Errorf("the days are back: %+v", y)
	}
}

// The old year has two days left for its four, the new one enough for its
// three: only the old one is short, and only its days wait for a yes.
func TestClosingOverNewYear(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	must(0, hr.KeepBalance(Balance{Person: o.id["mia"], Left: ptr(2.0)}))(t)
	must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-12-28"), Half: true, Part: "morning"}))(t)
	shut := Closing{First: day("2027-12-27"), Last: day("2028-01-05")}
	for _, x := range must(hr.LookAtClosing(shut))(t).People {
		if x.Name == "mia" && (x.Days != 8 || x.Short != 3) {
			t.Errorf("%+v", x)
		}
	}
	if _, _, err := hr.KeepClosing(shut); err != nil {
		t.Fatal(err)
	}
	if got := o.lines("mia"); got != "leave 12-27..12-28 yes, unpaid 12-29..12-31 asked, leave 01-01..01-05 yes" {
		t.Error(got)
	}
	if got := o.lines("tom"); got != "leave 12-27..01-05 yes" {
		t.Errorf("half a day is part of the whole one: %s", got)
	}
}
