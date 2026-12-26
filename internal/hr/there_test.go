package hr

import (
	"slices"
	"strings"
	"testing"
	"time"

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

// Many who work here never open an account. They count as everybody does: who
// is there, who leads somebody, whose mail is not that of an applicant.
func TestNobodyNeedsAnAccountToCount(t *testing.T) {
	o := newOffice(t)
	rita, ali := o.as("rita"), o.as("ali")
	week := civil.Span{From: day("2027-01-18"), To: day("2027-01-24")}
	count := func() There { return must(rita.Strength(week, must(rita.Calendar(week))(t)))(t)[0] }
	of := count().Of
	if must(ali.IsLead())(t) {
		t.Fatal("ali leads somebody already")
	}
	nina := must(rita.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nina Roth", Start: day("2026-03-02"), Lead: o.id["ali"], OwnMail: "nina@example.org"}))(t).Person
	if nina.Active {
		t.Fatal("nobody opened an account for her")
	}
	must(rita.AskLeave(Ask{Person: nina.ID, Kind: "leave", First: week.From, Last: week.To}))(t)
	if x := count(); x.Of != of+1 || x.Here != of || len(x.Away) != 1 || x.Away[0].Name != "Nina Roth" {
		t.Errorf("Nina is on leave: %+v", x)
	}
	if !must(ali.IsLead())(t) || must(rita.ByMail("Nina@example.org"))(t) != nina.ID {
		t.Error("Ali leads Nina, and she writes from her own address")
	}
	must(rita.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Kim Bald", Start: day("2027-03-01"), OwnMail: "kim@example.org"}))(t)
	if must(rita.ByMail("kim@example.org"))(t) != "" {
		t.Error("Kim starts in March and writes as an applicant until then")
	}
	must(rita.End(Leaving{Person: nina.ID, Last: day("2027-01-20")}))(t)
	o.at = o.at.AddDate(0, 0, 14)
	if must(o.as("ali").IsLead())(t) || must(o.as("rita").ByMail("nina@example.org"))(t) != "" {
		t.Error("she is gone")
	}
}

// Whoever has done what is due today is done: what has time says so, stands
// last and is not on the list all apps share.
func TestWhatHasTimeSaysSo(t *testing.T) {
	o := newOffice(t)
	w := must(o.as("rita").Waits())(t)
	i := slices.IndexFunc(w, func(w Wait) bool { return w.ID == "trade" })
	if i < 0 || !w[i].Later || slices.ContainsFunc(w[i:], func(w Wait) bool { return !w.Later }) {
		t.Errorf("what the company does can be said any day: %+v", w)
	}
	today := day("2027-01-13")
	for name, x := range map[string]struct {
		w    Wait
		want bool
	}{
		"a proof in ten days":           {Wait{Kind: "proof", Due: today.Add(10)}, true},
		"the same in a week":            {Wait{Kind: "proof", Due: today.Add(7)}, false},
		"a report the law wants":        {Wait{Kind: "accident", Due: today.Add(10), law: true}, false},
		"a contract that ends":          {Wait{Kind: "term", Due: today.Add(25)}, false},
		"the same in three months":      {Wait{Kind: "term", Due: today.Add(90)}, true},
		"a wish for the summer":         {Wait{Kind: "leave", Due: today.Add(90)}, false},
		"nothing says that it has time": {Wait{Kind: "mail"}, false},
		"urgent whatever it says":       {Wait{Kind: "plan", Later: true, Urgent: true}, false},
	} {
		if x.w.spare(today) != x.want {
			t.Errorf("%s: has time %v", name, !x.want)
		}
	}
}

// The payroll office often waits before a month is over. What goes out then does not hold the days that are left: they
// are told as ever, and what they change goes along with the next month.
func TestAnEarlyHandOverLeavesTheLastDaysOpen(t *testing.T) {
	o := newOffice(t)
	o.at = time.Date(2027, 2, 24, 9, 0, 0, 0, time.UTC)
	m := must(o.as("rita").HandOver(day("2027-02-01"), "buero@steuer.test"))(t)
	if !strings.Contains(m.Says.DE, "Februar läuft noch bis zum 28. Februar 2027. Was bis dahin noch kommt, steht im nächsten Monat dabei.") {
		t.Error(m.Says.DE)
	}
	o.at = time.Date(2027, 2, 25, 9, 0, 0, 0, time.UTC)
	tom := o.as("tom")
	if x := must(tom.StartWork())(t); x.State != "running" || x.Sent {
		t.Errorf("the clock on the day after: %+v", x)
	}
	must(tom.StopWork())(t)
	work := []law.Stretch{{From: 480, To: 960}}
	must(tom.TellDay(Tell{Day: day("2027-02-24"), Work: work}))(t)
	_, err := tom.TellDay(Tell{Day: day("2027-02-23"), Work: work})
	refused(t, err, "handed-over")
	// What came after goes along with March, once, and from then on February is closed whole.
	rita := o.as("rita")
	must(rita.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Otto Neu", Start: day("2027-02-26")}))(t)
	iban := "DE02120300000000202051"
	must(rita.ChangePerson(Change{ID: o.id["tom"], IBAN: &iban}))(t)
	news := func(m Month) (out []string) {
		for _, n := range m.News {
			out = append(out, n.Kind+" "+n.Name)
		}
		slices.Sort(out)
		return out
	}
	o.at = time.Date(2027, 3, 31, 9, 0, 0, 0, time.UTC)
	rita = o.as("rita")
	want := []string{"came Otto Neu", "facts tom", "terms Otto Neu"}
	if got := news(must(rita.HandOver(day("2027-03-01"), "buero@steuer.test"))(t)); !slices.Equal(got, want) {
		t.Errorf("goes along: %q, want %q", got, want)
	}
	_, err = o.as("tom").TellDay(Tell{Day: day("2027-02-25"), Work: work})
	refused(t, err, "handed-over")
	if must(o.as("tom").TellDay(Tell{Day: day("2027-03-31"), Work: work}))(t); len(news(must(rita.Month(day("2027-04-01")))(t))) != 0 {
		t.Error("told twice", news(must(rita.Month(day("2027-04-01")))(t)))
	}
	// Whoever takes March back and hands it over again tells all of it again.
	must(rita.TellDay(Tell{Person: o.id["tom"], Day: day("2027-02-26"), Work: []law.Stretch{{From: 1080, To: 1440}}}))(t)
	for range 2 {
		must(rita.TakeBack(day("2027-03-01")))(t)
		if got := news(must(rita.HandOver(day("2027-03-01"), "buero@steuer.test"))(t)); !slices.Equal(got, append(want[:2:2], "late tom", "terms Otto Neu")) {
			t.Errorf("after taking it back: %q", got)
		}
	}
}

// Who runs the payroll is put forward only when one account from outside looks like it.
func TestMaybeThePayrollOffice(t *testing.T) {
	o := newOffice(t)
	rita := o.as("rita")
	for i, x := range []struct{ name, mail, want string }{{"Carla Lohn", "carla@lohnbuero.test", "carla@lohnbuero.test"}, {"IT", "it@firma.test", "carla@lohnbuero.test"}, {"Kanzlei Berg", "post@berg.test", ""}} {
		if err := rita.exec(`INSERT INTO people (id, sub, username, name, mail, active, aside, changed) VALUES (?1, ?1, ?1, ?2, ?3, 1, 1, '')`, "x"+itoa(i), x.name, x.mail); err != nil {
			t.Fatal(err)
		}
		if got := must(rita.MaybePayroll())(t); got != x.want {
			t.Errorf("after %s: %q, want %q", x.name, got, x.want)
		}
	}
}
