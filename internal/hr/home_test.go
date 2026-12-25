package hr

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Working from home is said once and seen where it matters. It is no absence.
func TestWorkFromHome(t *testing.T) {
	o := newOffice(t)
	rita, lena, tom, mia := o.as("rita"), o.as("lena"), o.as("tom"), o.as("mia") // a Wednesday
	home := func(d *Do) *HomeToday { return must(d.Today())(t).Home }
	if home(rita) != nil || home(tom) != nil {
		t.Error("nobody said anything, and it shows")
	}
	due := must(mia.Today())(t).Day.Due
	// A rule about it stands in the answer, and whoever writes one hears that nobody is told.
	must(rita.KeepHouseRule(HouseRule{Question: "Darf mein Hund mit?", Answer: "Freitags, zu Hause ist er lieber."}))(t)
	if r := must(rita.KeepHouseRule(HouseRule{Question: "Wie ist das mit Homeoffice?", Answer: "Nach Absprache, höchstens zwei Tage die Woche."}))(t); r.Next == nil || r.Next.Op != "giveBriefing" || r.Next.In["words"] != r.Answer || !strings.Contains(r.Says.DE, "Eine Nachricht hat niemand bekommen.") {
		t.Errorf("%+v", r)
	}
	h := must(mia.WorkFromHome(SayHome{Weekdays: &[]int{3, 5, 3}, Home: []civil.Date{day("2027-01-14"), day("2027-01-15")}, Here: []civil.Date{day("2027-01-22")}}))(t)
	if !slices.Equal(h.Weekdays, []int{3, 5}) || !slices.Equal(h.Days, []HomeDay{{day("2027-01-14"), true}, {day("2027-01-22"), false}}) {
		t.Errorf("what is kept: %+v", h)
	}
	if h.Rule != "Nach Absprache, höchstens zwei Tage die Woche." {
		t.Errorf("the house rule is not named: %q", h.Rule)
	}
	if x := home(mia); x == nil || !x.Now || len(x.Mates) != 0 {
		t.Errorf("Mia's own day: %+v", x)
	}
	if x := home(tom); x == nil || x.Now || len(x.Mates) != 1 || x.Mates[0].Name != "mia" {
		t.Errorf("Tom's day: %+v", x)
	}
	if v := must(mia.Today())(t); v.Day.Due != due || v.Day.Away != "" || len(must(tom.Today())(t).Away) != 0 {
		t.Errorf("it counts as away: %+v", v.Day)
	}
	// The calendar: away and holidays win, and a birth ahead leaves no trace.
	ahead := func(d *Do) (out []string) {
		s := civil.Span{From: day("2027-01-04"), To: day("2027-04-30")}
		for _, x := range must(d.Homes(s, must(d.Calendar(s))(t), must(d.Rules())(t)))(t) {
			for _, d := range x.Days {
				out = append(out, d.String()[5:])
			}
		}
		return out
	}
	all := ahead(tom)
	if want := []string{"01-13", "01-14", "01-15", "01-20", "01-27"}; !slices.Equal(all[:5], want) || all[len(all)-1] != "03-24" {
		t.Errorf("ahead: %v", all)
	}
	must(rita.AskLeave(Ask{Person: o.id["mia"], Kind: "leave", First: day("2027-01-20")}))(t)
	if l := ahead(tom); slices.Contains(l, "01-20") || len(l) != len(all)-1 {
		t.Errorf("on leave and at home: %v", l)
	}
	must(mia.TellChild(TellChild{Role: "mother", Due: day("2027-03-26")}))(t)
	if l := ahead(tom); len(l) != len(all)-1 {
		t.Errorf("Tom reads the birth from the days that are missing: %v", l)
	}
	if l := ahead(lena); len(l) != len(all)-1 {
		t.Errorf("Lena was not told either: %v", l)
	}
	if l := ahead(mia); len(l) >= len(all)-1 {
		t.Errorf("Mia herself is off then: %v", l)
	}
	for what, err := range map[string]error{
		"a colleague": second(tom.WorkFromHome(SayHome{Person: o.id["mia"], Home: []civil.Date{day("2027-01-19")}})),
		"yesterday":   second(tom.WorkFromHome(SayHome{Home: []civil.Date{day("2027-01-12")}})),
		"no weekday":  second(tom.WorkFromHome(SayHome{Weekdays: &[]int{7}})),
	} {
		if err == nil {
			t.Errorf("%s goes through", what)
		}
	}
	// A day that is over goes in the night. It still shows that she does so now
	// and then, until she ends it.
	o.at = o.at.AddDate(0, 0, 5)
	g := must(o.as("").Due())(t)
	if len(g.Rows["homes"]) != 1 {
		t.Errorf("what goes: %+v", g)
	}
	must(o.as("mia").WorkFromHome(SayHome{Weekdays: &[]int{}, Here: []civil.Date{day("2027-01-22")}}))(t)
	if home(o.as("tom")) != nil {
		t.Error("it still shows although nobody works from home")
	}
}
