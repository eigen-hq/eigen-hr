package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// adds says that an account is exactly what one sees of it, and what the
// other pages call the balance.
func adds(t *testing.T, d *Do, person string) HoursAccount {
	t.Helper()
	a := must(d.HoursAccount(person))(t)
	sum := a.Before
	for _, m := range a.Months {
		sum += m.Worked - m.Due
		for _, e := range m.Entries {
			sum += e.Minutes
		}
		if m.Balance != sum {
			t.Errorf("%s: %d after the month, its parts say %d", m.Month, m.Balance, sum)
		}
	}
	if s := must(d.Days(person, civil.Span{From: d.today(), To: d.today()}, nil))(t); a.Balance != sum || s.Balance != sum {
		t.Errorf("the account says %d, its parts %d, the days %d", a.Balance, sum, s.Balance)
	}
	return a
}

func nine(from int) []law.Stretch {
	return []law.Stretch{{From: from, To: from + 240}, {From: from + 270, To: from + 570}}
}

func TestHoursAccount(t *testing.T) {
	o := newOffice(t)
	hr, tom := o.as("rita"), o.as("tom")
	// Mia has to tell nothing from before today. The day she tells counts, and
	// opens none of the others.
	mia := o.as("mia")
	if x := must(mia.TellDay(Tell{Day: day("2027-01-11"), Work: []law.Stretch{{From: 480, To: 720}}}))(t); x.Moves != -240 {
		t.Errorf("a day before the record: %+v", x)
	}
	if a := adds(t, mia, "me"); a.Balance != -240 || len(a.Months) != 1 || a.Months[0].Open != 0 {
		t.Errorf("four hours less: %+v", a)
	}

	must(0, hr.KeepBalance(Balance{Person: o.id["tom"], Overtime: ptr(50.0)}))(t)
	must(tom.TellDay(Tell{Work: nine(360)}))(t)
	if a := adds(t, tom, "me"); a.Balance != 51*60 || a.Before != 3000 || a.Limit != 2400 {
		t.Errorf("fifty hours and one more: %+v", a)
	}

	// What is paid out leaves the account at once, also with next month's pay.
	x := must(hr.KeepExtra(Extra{Person: o.id["tom"], Month: day("2027-02-01"), Title: "Überstunden", Minutes: 1200}))(t)
	if a := adds(t, tom, "me"); a.Balance != 31*60 || a.Advice != nil {
		t.Errorf("twenty hours paid out: %+v", a)
	}
	// With its id only what is new is said, and nothing new takes it back.
	for _, c := range []struct {
		in   Extra
		want string
	}{
		{Extra{Minutes: 1320}, "Überstunden: 22 Stunden statt 20 Stunden, mit dem Lohn für Februar 2027."},
		{Extra{Title: "Mehrarbeit", Month: day("2027-03-01")}, "Mehrarbeit: 22 Stunden, mit dem Lohn für März 2027."},
		{Extra{Cents: 40000}, "Mehrarbeit: 400 Euro statt 22 Stunden, mit dem Lohn für März 2027."},
		{Extra{}, "Mehrarbeit über 400 Euro zurückgenommen."},
	} {
		if c.in.ID = x.ID; must(hr.KeepExtra(c.in))(t).Says.DE != c.want {
			t.Errorf("%+v does not say %q", c.in, c.want)
		}
	}

	// Put right by who looks after people, with a reason the person reads.
	if _, err := o.as("lena").CorrectHours(Correct{Person: o.id["tom"], Minutes: 60, Why: "x"}); code(err) != "not-yours" {
		t.Errorf("a lead corrects: %v", err)
	}
	if _, err := hr.CorrectHours(Correct{Person: o.id["tom"], Minutes: 60, Why: " "}); code(err) != "why" {
		t.Errorf("without a reason: %v", err)
	}
	must(hr.CorrectHours(Correct{Person: o.id["tom"], Day: day("2027-01-12"), Minutes: -90, Why: "Am 12. war Inventur, die ist bezahlt."}))(t)
	a := adds(t, tom, "me")
	if e := a.Months[0].Entries; a.Balance != 51*60-90 || len(e) != 1 || e[0].By != "rita" || e[0].Why == "" {
		t.Errorf("corrected: %+v", a)
	}
	if n := must(tom.Notes(day("2027-01-01"), 5))(t); len(n) != 1 || n[0].Kind != "hours" {
		t.Errorf("nobody told Tom: %+v", n)
	}
	if _, err := o.as("ali").HoursAccount(o.id["tom"]); code(err) != "not-yours" {
		t.Errorf("a colleague reads the account: %v", err)
	}

	// Far over: two days beside a weekend that the team can spare, for him and
	// for Lena, until they are taken.
	if v := a.Advice; v == nil || v.Kind != "off" || *v.Days != (civil.Span{From: day("2027-01-28"), To: day("2027-01-29")}) || v.Minutes != 960 {
		t.Fatalf("what to do: %+v", a.Advice)
	}
	waits := func(user string) (out []Wait) {
		for _, w := range must(o.as(user).waitHours())(t) {
			out = append(out, w)
		}
		return out
	}
	must(hr.Round())(t)
	if l := waits("lena"); len(l) != 1 || l[0].Do.Op != "askLeave" || l[0].Do.In["person"] != o.id["tom"] {
		t.Errorf("Lena is not asked: %+v", l)
	}
	if len(waits("tom")) != 1 || len(waits("rita")) != 0 || len(waits("ali")) != 0 {
		t.Error("only Tom and who leads him decide on days off")
	}
	must(0, o.as("lena").PutOff("hours-"+o.id["tom"]))(t)
	if len(waits("lena")) != 0 || len(waits("tom")) != 1 {
		t.Error("Lena put it off, for herself")
	}
	off := must(tom.AskLeave(Ask{Kind: "comp", First: day("2027-01-28"), Last: day("2027-01-29")}))(t)
	if a := adds(t, tom, "me"); off.State != "yes" || a.Planned != 960 || a.Advice != nil {
		t.Errorf("planned: %s %+v", off.State, a)
	}
	must(tom.CancelAbsence(Back{ID: off.ID}))(t)

	// Nobody can be spared: then it is money, and who looks after people decides.
	for _, u := range []string{"ali", "mia", "lena"} {
		must(hr.AskLeave(Ask{Person: o.id[u], Kind: "leave", First: day("2027-01-25"), Last: day("2027-04-02")}))(t)
	}
	if l := waits("rita"); len(l) != 1 || l[0].Do.Op != "keepExtra" || l[0].Do.In["month"] != "2026-12" || l[0].Do.In["minutes"] != 1770 {
		t.Errorf("paying out: %+v", l)
	}
	if len(waits("tom")) != 0 {
		t.Error("Tom cannot pay himself out")
	}
	his, hers := must(tom.ShowHours("me"))(t), must(hr.ShowHours(o.id["tom"]))(t)
	if his.Suggest == nil || his.Suggest.Do != nil || !his.PayMonth.IsZero() || hers.Suggest.Do == nil || hers.PayMonth.IsZero() {
		t.Errorf("the page reads it to Tom as %+v, to Rita as %+v", his.Suggest, hers.Suggest)
	}

	// Far under: a little more a day, and no debt for days without work.
	must(hr.CorrectHours(Correct{Person: o.id["tom"], Minutes: -100 * 60, Why: "Übertrag war falsch."}))(t)
	if v := adds(t, tom, "me").Advice; v == nil || v.Kind != "more" || v.Minutes != 30 || v.Until.Before(day("2027-06-01")) {
		t.Errorf("short of hours: %+v", v)
	}

	// Paid by the hour, every hour is in the pay and none on the account.
	must(hr.SetTerms(NewTerms{Person: o.id["ali"], Since: day("2027-01-01"), Pay: ptr(int64(1500)), PayPer: "hour", Hours: 20, Days: 5}))(t)
	must(o.as("ali").TellDay(Tell{Work: nine(360)}))(t)
	if a := adds(t, hr, o.id["ali"]); a.Balance != 0 || !a.Hourly || a.Months[0].Worked != 540 {
		t.Errorf("by the hour: %+v", a)
	}

	// With a mini job, hours nearly a year old are made up for, however few, and
	// never more than there are. How old those are that she brought along shows
	// only once the account is that old itself.
	must(hr.SetTerms(NewTerms{Person: o.id["mia"], Kind: "mini", Since: day("2027-01-01"), Pay: ptr(int64(60300)), Hours: 10, Days: 5}))(t)
	for since, want := range map[string]int{"2026-01-01": 90, "2026-06-01": 0} {
		must(0, hr.exec(`UPDATE people SET time_before = 90, time_from = ? WHERE id = ?`, since, o.id["mia"]))(t)
		if a := adds(t, hr, o.id["mia"]); (a.Advice != nil) != (want > 0) || want > 0 && (a.Advice.Kind != "pay" || a.Advice.Minutes != want) {
			t.Errorf("a mini job since %s: %+v %+v", since, a.Balance, a.Advice)
		}
	}

	// Leads see their team, by name.
	must(hr.CorrectHours(Correct{Person: o.id["ali"], Minutes: -90, Why: "Nachtrag"}))(t)
	must(hr.CorrectHours(Correct{Person: o.id["lena"], Minutes: 2700, Why: "Nachtrag"}))(t)
	l, sum := must(o.as("lena").TeamHours())(t), 0
	for _, p := range l.People {
		if !p.Hourly {
			sum += p.Balance
		}
	}
	if len(l.People) != 3 || l.People[0].Name != "ali" || l.People[2].Name != "tom" || len(must(tom.TeamHours())(t).People) != 0 || len(must(hr.TeamHours())(t).People) != 4 {
		t.Errorf("the team: %+v", l)
	}
	if l.Total != sum || l.Me == nil || !l.Me.Over || l.People[0].Over {
		t.Errorf("together %d, want %d, and Lena herself is over: %+v", l.Total, sum, l.Me)
	}
	says := ""
	for _, x := range l.Says {
		says += x.DE + "\n"
	}
	if !strings.Contains(says, "ist niemand") || !strings.Contains(says, "Du selbst bist mit 45:00 h über deiner Grenze") {
		t.Errorf("in words:\n%s", says)
	}
}

// Two years on, what was corrected goes and the balance stays.
func TestForgetCorrections(t *testing.T) {
	o := newOffice(t)
	must(o.as("rita").CorrectHours(Correct{Person: o.id["tom"], Minutes: 300, Why: "Nachtrag"}))(t)
	was := must(o.as("tom").HoursAccount("me"))(t).Balance
	o.at = time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)
	for range 2 {
		if g := must(o.as("rita").Due())(t); len(g.Rows["corrections"]) != 1 {
			t.Errorf("stays: %v", g.Rows)
		}
	}
	if a := adds(t, o.as("tom"), "me"); a.Balance != was || a.Before != 300 {
		t.Errorf("%d after forgetting, was %d", a.Balance, was)
	}
}

// Who else changed a day is said, with how the person had it.
func TestChangedByOthers(t *testing.T) {
	o := newOffice(t)
	tom, lena := o.as("tom"), o.as("lena")
	must(tom.TellDay(Tell{Work: nine(360)}))(t)
	for _, from := range []int{420, 480} {
		must(lena.TellDay(Tell{Person: o.id["tom"], Work: nine(from)}))(t)
	}
	if x := must(lena.TellDay(Tell{Person: o.id["tom"], Day: day("2027-01-12"), Work: []law.Stretch{{From: 240, To: 540}, {From: 600, To: 960}}}))(t); len(x.Findings) != 1 || !strings.Contains(x.Findings[0].Says.DE, "nach zehn Stunden ist Schluss. Die Stunden zählen trotzdem") {
		t.Errorf("eleven hours: it says what now: %+v", x.Findings)
	}
	must(tom.AgreeDays(nil))(t)
	must(tom.TellDay(Tell{Work: nine(360)}))(t)
	must(lena.TellDay(Tell{Person: o.id["tom"], Work: nine(480)}))(t)
	x := must(tom.day(o.id["tom"], day("2027-01-13")))(t)
	if !x.Look || x.ByName != "lena" || x.Was == nil || x.Was.Work[0].From != 360 || x.Was.Minutes != 540 {
		t.Errorf("changed twice: %+v", x)
	}
	if w := must(tom.waitChanged())(t); len(w) != 1 || w[0].Do.Op != "agreeDays" {
		t.Errorf("nobody asks Tom: %+v", w)
	}
	if n := must(tom.AgreeDays([]civil.Date{day("2027-01-12")}))(t); n != 0 {
		t.Errorf("agreed to another day: %d", n)
	}
	if n := must(tom.AgreeDays(nil))(t); n != 1 || len(must(tom.waitChanged())(t)) != 0 {
		t.Errorf("agreed to %d", n)
	}
	must(tom.TellDay(Tell{Work: nine(360)}))(t)
	if x := must(tom.day(o.id["tom"], day("2027-01-13")))(t); x.Look || x.By != "" || x.Was != nil {
		t.Errorf("his own word again: %+v", x)
	}
	// Lena hears of it only where it is not what she said herself.
	if x := must(tom.TellDay(Tell{Day: day("2027-01-12"), Work: []law.Stretch{{From: 240, To: 540}, {From: 600, To: 960}}}))(t); x.Over != nil {
		t.Errorf("the same hours: %+v", x.Over)
	}
	must(lena.TellDay(Tell{Person: o.id["tom"], Work: nine(480)}))(t)
	if x := must(tom.TellDay(Tell{Work: nine(360)}))(t); x.Over == nil {
		t.Error("nobody knows that Lena had it otherwise")
	} else if says, l, err := tom.ToldAgain(x, false); err != nil || l != nil || !strings.Contains(says.Says.DE, "erfährt davon nicht von selbst") {
		t.Errorf("no mail can go out: %v %v %v", says, l, err)
	}
}

// Nobody stopped the clock yesterday: today starts all the same, and the
// usual end is proposed.
func TestForgottenStop(t *testing.T) {
	o := newOffice(t)
	for _, d := range []string{"2027-01-13", "2027-01-14"} {
		o.at = time.Date(2027, 1, civil.Must(d).Day(), 20, 0, 0, 0, time.UTC)
		must(o.as("tom").TellDay(Tell{Day: day(d), Work: nine(360)}))(t)
	}
	o.at = time.Date(2027, 1, 15, 6, 0, 0, 0, time.UTC)
	must(o.as("tom").StartWork())(t)
	o.at = time.Date(2027, 1, 16, 5, 30, 0, 0, time.UTC)
	tom := o.as("tom")
	x := must(tom.day(o.id["tom"], day("2027-01-15")))(t)
	if x.State != "open" || x.Proposed == nil || x.Proposed.Work[0].To != 930 || !x.Proposed.Usual || x.Proposed.Break != 45 {
		t.Fatalf("the end he usually has: %+v", x.Proposed)
	}
	if _, err := tom.StopWork(); code(err) != "forgot" {
		t.Errorf("stopped a day later: %v", err)
	}
	must(tom.StartWork())(t)
	w := must(tom.waitDays())(t)
	if len(w) != 1 || w[0].Do.Op != "tellDay" {
		t.Fatalf("nobody asks him: %+v", w)
	}
	// Who leads him is asked too, with the same hours: he may be off today.
	l := must(o.as("lena").waitClocks())(t)
	if len(l) != 1 || l[0].Do.Op != "tellDay" || l[0].Do.In["person"] != o.id["tom"] || l[0].Title.DE != "tom hat sich am Freitag, 15.1. nicht abgemeldet" || !strings.HasPrefix(l[0].Why.DE, "Die Uhr läuft seit 6:00 Uhr weiter.") {
		t.Errorf("Lena reads: %+v", l)
	}
	if len(must(o.as("ali").waitClocks())(t)) != 0 || len(must(tom.waitClocks())(t)) != 0 {
		t.Error("a colleague is not, and he not twice")
	}
	must(tom.ConfirmDays("me", civil.Span{}, nil))(t)
	if x = must(tom.day(o.id["tom"], day("2027-01-15")))(t); x.State != "done" || x.Minutes != 525 {
		t.Errorf("confirmed: %+v", x)
	}
	// Over midnight is no forgotten clock.
	o.at = time.Date(2027, 1, 18, 21, 0, 0, 0, time.UTC)
	must(o.as("mia").StartWork())(t)
	o.at = o.at.Add(8 * time.Hour)
	if x := must(o.as("mia").StopWork())(t); x.Day != day("2027-01-18") || x.Minutes != 480 {
		t.Errorf("a night: %+v", x)
	}
	// All of them are all of them, also after a long time.
	o.at = o.at.AddDate(0, 0, 100)
	if s := must(o.as("tom").ConfirmDays("me", civil.Span{}, nil))(t); s.Open != 0 || len(s.Days) < 90 {
		t.Errorf("%d days are left open without a word", s.Open)
	}
}
