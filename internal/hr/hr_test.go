package hr

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/table"
)

// office is a small company on a Wednesday in January: Rita looks after
// people, Lena leads the bakery with Tom, Ali and Mia in it.
type office struct {
	t  *testing.T
	db *sql.DB
	at time.Time
	id map[string]string
}

func tables(t *testing.T) string {
	files, err := fs.Glob(Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, f := range files {
		raw, err := Migrations.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all += string(raw)
	}
	return all
}

func day(s string) civil.Date { return civil.Must(s) }

func newOffice(t *testing.T) *office {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("PRAGMA foreign_keys = ON; CREATE TABLE proposal (id INTEGER PRIMARY KEY, op TEXT, input TEXT, kind TEXT, title TEXT, why TEXT, without TEXT, ref TEXT, for_sub TEXT, talk INTEGER, rank INTEGER, state TEXT, by_sub TEXT, at TEXT, decided_at TEXT, first INTEGER); CREATE TABLE kit_now (forget INTEGER NOT NULL); CREATE TABLE kit_job (id INTEGER PRIMARY KEY, kind TEXT, key TEXT, state TEXT, payload TEXT, error TEXT, tries INTEGER, run_at TEXT, at TEXT); INSERT INTO kit_now VALUES (0);" + tables(t)); err != nil {
		t.Fatal(err)
	}
	o := &office{t: t, db: db, at: time.Date(2027, 1, 13, 10, 0, 0, 0, time.UTC), id: map[string]string{}}
	hr := o.as("rita")
	s, _ := hr.Settings()
	for _, p := range []struct{ user, team, lead, start string }{
		{"rita", "Büro", "", "2020-01-01"}, {"lena", "Backstube", "rita", "2021-03-01"},
		{"tom", "Backstube", "lena", "2022-01-01"}, {"ali", "Backstube", "lena", "2023-01-01"}, {"mia", "Backstube", "lena", "2024-01-01"},
	} {
		a := must(hr.KeepAccount(Account{Sub: "s-" + p.user, Username: p.user, Name: p.user, Mail: p.user + "@krume.test", Active: true}))(t)
		o.id[p.user] = a.ID
		f := must(hr.Hire(Hire{NewTerms: NewTerms{Person: a.ID, Hours: 40, Days: 5, Leave: ptr(30.0), Pay: ptr(int64(320000))}, Name: p.user, Team: p.team, Lead: o.id[p.lead], Start: day(p.start)}))(t)
		must(0, hr.KeepBalance(Balance{Person: a.ID, Left: &f.Leave.Left}))(t)
	}
	s.Company, s.Region, s.HR = "Bäckerei Krume", "BE", []string{o.id["rita"]}
	must(hr.KeepSettings(s))(t)
	return o
}

func ptr[T any](v T) *T { return &v }

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func (o *office) as(user string) *Do {
	return &Do{Ctx: context.Background(), DB: o.db, Now: o.at, By: Actor{ID: o.id[user], Username: user, Name: user, HR: user == "rita"}}
}

func code(err error) string {
	var f *kf.Fault
	if errors.As(err, &f) {
		return f.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func snags(a Absence) (out string) {
	for _, s := range a.Waits {
		out += s.Code + " "
	}
	return out
}

func TestLeave(t *testing.T) {
	o := newOffice(t)
	tom, ali, mia, lena := o.as("tom"), o.as("ali"), o.as("mia"), o.as("lena")

	a := must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-03-22"), Last: day("2027-04-02")}))(t)
	if a.State != "yes" || a.DecidedBy != "rule" || a.Days != 8 {
		t.Errorf("a clear wish over Easter: %s, %v days", a.State, a.Days)
	}
	must(ali.AskLeave(Ask{Kind: "leave", First: day("2027-03-30"), Last: day("2027-04-01")}))(t)
	l := must(mia.LookAtLeave(Ask{Kind: "leave", First: day("2027-03-31"), Last: day("2027-04-01")}))(t)
	if len(l.Snags) != 1 || l.Snags[0].Code != "team" || len(l.Snags[0].Who) != 2 || len(l.Better) != 2 || l.Better[0].From != day("2027-04-07") {
		t.Errorf("two of four are away: %+v", l)
	}
	b := must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-03-31"), Last: day("2027-04-01")}))(t)
	if b.State != "asked" {
		t.Errorf("waits for Lena: %s", b.State)
	}
	if _, err := mia.DecideLeave(b.ID, true, ""); code(err) != "not-yours" {
		t.Errorf("nobody decides on their own: %v", err)
	}
	if _, err := ali.DecideLeave(b.ID, true, ""); code(err) != "not-yours" {
		t.Errorf("a colleague does not decide: %v", err)
	}
	if _, err := lena.DecideLeave(b.ID, false, ""); code(err) != "why" {
		t.Errorf("a no needs a reason: %v", err)
	}
	must(lena.DecideLeave(b.ID, true, ""))(t)
	if _, err := lena.CancelAbsence(Back{ID: b.ID}); code(err) != "binding" {
		t.Errorf("a yes binds: %v", err)
	}
	if a := must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-01-14")}))(t); snags(a) != "soon " {
		t.Errorf("tomorrow: %s", snags(a))
	}
	if a := must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-08-02"), Last: day("2027-09-10")}))(t); snags(a) != "few-days " || a.Waits[0].Left != 21 {
		t.Errorf("30 days with 21 left: %+v", a.Waits)
	}
	if _, err := tom.AskLeave(Ask{Kind: "leave", First: day("2027-03-25")}); code(err) != "overlap" {
		t.Errorf("twice the same day: %v", err)
	}
	if _, err := tom.AskLeave(Ask{Kind: "leave", First: day("2027-01-16")}); code(err) != "free-anyway" {
		t.Errorf("a Saturday: %v", err)
	}
	y := must(tom.LeaveOf("me", 2027))(t)
	if y.Days != 30 || y.Planned != 8 || y.Asked != 31 || y.Left != 22 || y.Free != -9 || !strings.HasSuffix(y.Says.DE, "Angefragt hast du schon 31 Tage. Das ist mehr, als da ist.") {
		t.Errorf("account: %+v", y)
	}
	// A look and the account count what is asked for the same way, and say so.
	must(ali.AskLeave(Ask{Kind: "leave", First: day("2027-01-14")}))(t)
	see := must(ali.LookAtLeave(Ask{Kind: "leave", First: day("2027-06-14")}))(t)
	if y = must(ali.LeaveOf("me", 2027))(t); *see.Left != y.Free-1 || !strings.Contains(see.Says.DE, "schon abgezogen, was sonst noch auf ein Ja wartet: einen Tag.") || y.Says.DE != "Übrig hast du noch 27 Tage. Angefragt hast du schon einen Tag. Nach einem Ja hast du noch 26 Tage." {
		t.Errorf("the look says %v left (%v), the account %+v", *see.Left, see.Says, y)
	}
	if _, err := ali.LeaveOf(o.id["tom"], 2027); code(err) != "not-yours" {
		t.Errorf("someone else's account: %v", err)
	}
	// Colleagues see that someone is away, not why, and no open wishes.
	for _, b := range must(ali.Calendar(civil.Span{From: day("2027-01-01"), To: day("2027-12-31")}))(t) {
		if b.Person == o.id["tom"] && (b.Kind != "" || b.State != "yes") {
			t.Errorf("Ali sees %+v", b)
		}
	}
}

func TestCarriedLeave(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	must(0, hr.KeepBalance(Balance{Person: o.id["tom"], Left: ptr(36.0)}))(t)
	y := must(hr.LeaveOf(o.id["tom"], 2027))(t)
	if y.Carried != 6 || !y.Lapses.IsZero() || y.Why != law.KeepNotTold || y.Left != 36 {
		t.Errorf("nobody told Tom, so it stays: %+v", y)
	}
	o.at = time.Date(2027, 11, 2, 9, 0, 0, 0, time.UTC)
	if y = must(o.as("tom").LeaveOf("me", 2027))(t); y.Going != 0 || y.Says.DE != "Was Ende 2027 übrig ist, geht mit ins neue Jahr und verfällt bisher nicht." {
		t.Errorf("not told in November: %+v", y)
	}
	// Told in 2027: what is left of it lapses in March 2028.
	hr.exec(`INSERT INTO told (person, year, at, days, words) VALUES (?, 2027, '2027-10-01T08:00:00Z', 36, '')`, o.id["tom"])
	// The year it is left over from says so too, and what is planned before that day is out of it.
	must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2028-03-27"), Last: day("2028-03-29")}))(t)
	goes := "Was Ende 2027 übrig ist, geht mit ins neue Jahr. 33 Tage davon musst du bis zum 31. März 2028 nehmen, sonst verfallen sie. Was bis dahin geplant ist, ist schon abgezogen."
	if y = must(o.as("tom").LeaveOf("me", 2027))(t); y.Says.DE != goes {
		t.Errorf("in November: %q", y.Says.DE)
	}
	if y = must(o.as("lena").LeaveOf(o.id["tom"], 2028))(t); y.Says.EN != "Tom has to take 33 days from earlier years by 31 March 2028, or they lapse. What is planned until then is already counted." {
		t.Errorf("for who leads him: %q", y.Says.EN)
	}
	a := must(o.as("tom").File("me"))(t).Absences
	must(o.as("tom").CancelAbsence(Back{ID: a[len(a)-1].ID}))(t)
	o.at = time.Date(2028, 2, 1, 9, 0, 0, 0, time.UTC)
	y = must(o.as("rita").LeaveOf(o.id["tom"], 2028))(t)
	if y.Carried != 36 || y.Lapses != day("2028-03-31") || y.Left != 66 {
		t.Errorf("in February: %+v", y)
	}
	// Leaving in summer: the days that lapse in March are not paid out in July,
	// but leaving on the very day they would, they are.
	x := must(o.as("tom").LookAtLeaving(Leaving{Person: o.id["tom"], By: law.Person, Last: day("2028-07-31")}))(t)
	if x.Leave != 26 || x.Going != 36 || x.Lapses != day("2028-03-31") || !x.Court.IsZero() {
		t.Errorf("what lapses before the last day: %+v", x)
	}
	if x = must(o.as("tom").LookAtLeaving(Leaving{Person: o.id["tom"], Last: day("2028-03-31")}))(t); x.Leave != 44 || x.Going != 0 {
		t.Errorf("nothing lapses on the last day: %+v", x)
	}
	o.at = time.Date(2028, 4, 1, 9, 0, 0, 0, time.UTC)
	if y = must(o.as("rita").LeaveOf(o.id["tom"], 2028))(t); y.Lapsed != 36 || y.Left != 30 {
		t.Errorf("in April: %+v", y)
	}
}

func TestSick(t *testing.T) {
	o := newOffice(t)
	tom := o.as("tom")
	must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-12")}))(t)
	o.at = time.Date(2027, 2, 3, 8, 0, 0, 0, time.UTC)
	tom = o.as("tom")
	s := must(tom.SaySick(Sick{}))(t)
	if !s.NeedsWord || s.Back != nil || s.DoctorBy != day("2027-02-08") {
		t.Errorf("sick on leave without a doctor's word: %+v", s)
	}
	s = must(tom.SaySick(Sick{Last: day("2027-02-05"), DoctorTo: day("2027-02-05")}))(t)
	if s.BackDays != 3 || !s.DoctorBy.IsZero() {
		t.Errorf("with one, three days come back: %+v", s)
	}
	if y := must(tom.LeaveOf("me", 2027))(t); y.Taken+y.Planned != 7 {
		t.Errorf("seven days of leave are left of ten: %+v", y)
	}
	// It goes on: the same sickness, not a new one.
	o.at = time.Date(2027, 2, 6, 8, 0, 0, 0, time.UTC)
	s = must(o.as("tom").SaySick(Sick{First: day("2027-02-06"), Last: day("2027-02-09"), DoctorTo: day("2027-02-09")}))(t)
	if s.First != day("2027-02-03") || s.Days != 5 {
		t.Errorf("one sickness: %+v", s.Absence)
	}
	if y := must(o.as("tom").LeaveOf("me", 2027))(t); y.Taken+y.Planned != 5 {
		t.Errorf("two more days come back: %+v", y)
	}
	if _, err := o.as("ali").SaySick(Sick{Person: o.id["tom"]}); code(err) != "not-yours" {
		t.Errorf("a colleague reports someone sick: %v", err)
	}
	o.at = time.Date(2027, 2, 8, 8, 0, 0, 0, time.UTC)
	if s = must(o.as("tom").Recovered("", civil.Date{}))(t); s.Last != day("2027-02-07") {
		t.Errorf("back earlier: %+v", s.Absence)
	}
}

func TestTime(t *testing.T) {
	o := newOffice(t)
	hr, tom := o.as("rita"), o.as("tom")
	p := must(hr.KeepProject(Project{Source: "erp", External: "14", Number: "P-14", Name: "Hochzeitstorten", Customer: "Müller", Billable: true, Open: true, Managers: []string{"lena"}, Activities: []Activity{{Name: "Backen"}}}))(t)
	again := must(hr.KeepProject(Project{Source: "erp", External: "14", Number: "P-14", Name: "Torten", Customer: "Müller", Billable: true, Open: true, Activities: []Activity{{Name: "Backen"}}}))(t)
	if again.ID != p.ID || again.Activities[0].ID != p.Activities[0].ID || again.Managers[0] != "lena" {
		t.Errorf("the same project again: %+v", again)
	}
	// From the day they came in here on, today is open and has a proposal.
	s := must(tom.Days("me", civil.Span{From: day("2027-01-11"), To: day("2027-01-17")}, nil))(t)
	if len(s.Days) != 7 || s.Days[0].Proposed != nil || s.Days[2].State != "open" || s.Days[2].Proposed == nil || s.Days[3].State != "ahead" || s.Days[5].State != "free" {
		t.Errorf("the week: %+v", s.Days)
	}
	// Monday and Tuesday were before the app: no hours are missing there, and it says why.
	if want := s.Days[2].Due * 3; s.Days[0].State != "before" || s.Due != want || !strings.Contains(s.Says.DE, "erst ab dem 13. Januar 2027") {
		t.Errorf("a week the app came in: due %d, want %d, %q", s.Due, want, s.Says.DE)
	}
	if s := must(tom.Days("me", civil.Span{From: day("2027-01-13"), To: day("2027-01-17")}, nil))(t); !s.Says.IsZero() {
		t.Errorf("nothing to say from then on: %q", s.Says.DE)
	}
	work := []law.Stretch{{From: 360, To: 600}, {From: 630, To: 900}}
	x := must(tom.TellDay(Tell{Day: day("2027-01-13"), Work: work, Lines: []TellLine{{Project: p.ID, Activity: p.Activities[0].ID, Minutes: 300}}}))(t)
	if x.State != "done" || x.Minutes != 510 || len(x.Findings) != 0 || len(x.Lines) != 1 {
		t.Errorf("told: %+v", x)
	}
	if _, err := tom.TellDay(Tell{Day: day("2027-01-13"), Work: work, Lines: []TellLine{{Project: p.ID, Minutes: 600}}}); code(err) != "more-than-worked" {
		t.Errorf("more on projects than worked: %v", err)
	}
	if _, err := tom.TellDay(Tell{Day: day("2027-01-14"), Work: work}); code(err) != "ahead" {
		t.Errorf("tomorrow: %v", err)
	}
	if _, err := o.as("ali").ProjectTime(AskTime{Source: "erp", External: "14"}); code(err) != "not-yours" {
		t.Errorf("Ali reads a project he does not run: %v", err)
	}
	l := must(o.as("lena").ProjectTime(AskTime{Source: "erp", External: "14", Unbilled: true, Told: true}))(t)
	if len(l) != 1 || l[0].Minutes != 300 || l[0].Username != "tom" || !l[0].Confirmed {
		t.Fatalf("Lena bills: %+v", l)
	}
	for range 2 {
		if n := must(o.as("lena").MarkBilled(Billed{IDs: []string{l[0].ID}, Invoice: "RE-1"}))(t); n != 1 {
			t.Errorf("billed %d", n)
		}
	}
	if _, err := tom.TellDay(Tell{Day: day("2027-01-13"), Work: work, Lines: []TellLine{}}); code(err) != "billed" {
		t.Errorf("changed after the invoice: %v", err)
	}
	must(o.as("lena").MarkBilled(Billed{IDs: []string{l[0].ID}, Invoice: "RE-1", Release: true}))(t)
	must(tom.TellDay(Tell{Day: day("2027-01-13"), Work: work, Lines: []TellLine{}}))(t)

	// An hour once is no habit. What most days go into is proposed, and the card says so before a yes books it.
	card := func(at time.Time) string {
		o.at = at
		w := must(o.as("mia").waitDays())(t)
		if len(w) != 1 {
			t.Fatalf("her open days: %+v", w)
		}
		return w[0].Why.DE
	}
	book := func(on, minutes int) {
		o.at = time.Date(2027, 1, on, 20, 0, 0, 0, time.UTC)
		must(o.as("mia").TellDay(Tell{Work: work, Lines: []TellLine{{Project: "Torten", Minutes: minutes}}}))(t)
	}
	book(13, 60)
	if why := card(time.Date(2027, 1, 15, 9, 0, 0, 0, time.UTC)); strings.Contains(why, "Torten") {
		t.Errorf("after one hour once: %s", why)
	}
	book(14, 480)
	book(15, 480)
	if why := card(time.Date(2027, 1, 19, 9, 0, 0, 0, time.UTC)); !strings.Contains(why, "stehen 5:15 h auf „Torten“, wie an den meisten") {
		t.Errorf("before her yes: %s", why)
	}

	// The clock, and the account: half an hour more than due.
	o.at = time.Date(2027, 1, 14, 7, 0, 0, 0, time.UTC)
	must(o.as("tom").StartWork())(t)
	if _, err := o.as("tom").StartWork(); code(err) != "running" {
		t.Errorf("started twice: %v", err)
	}
	o.at = o.at.Add(4 * time.Hour)
	x = must(o.as("tom").StopWork())(t)
	if x.Minutes != 240 || x.State != "open" {
		t.Errorf("stopped: %+v", x)
	}
	s = must(o.as("tom").Days("", civil.Span{From: day("2027-01-14"), To: day("2027-01-14")}, nil))(t)
	if s.Balance != 30 {
		t.Errorf("balance %d, want 30", s.Balance)
	}

	// The same as a table to hand over: what was worked, what is open, never why somebody was away.
	o.at = time.Date(2027, 1, 19, 9, 0, 0, 0, time.UTC)
	must(o.as("tom").SaySick(Sick{First: day("2027-01-18"), Last: day("2027-01-19")}))(t)
	must(o.as("rita").SetTerms(NewTerms{Person: o.id["ali"], Kind: "mini", Since: day("2027-01-18"), Hours: 8, Days: 1}))(t)
	must(o.as("ali").TellDay(Tell{Day: day("2027-01-18"), Work: []law.Stretch{{From: 1320, To: 1560}}, Break: 20}))(t)
	rows := func(s table.Sheet, err error) string {
		t.Helper()
		return strings.ReplaceAll(fmt.Sprint(must(s, err)(t).Rows), "<nil>", "-")
	}
	if got, want := rows(o.as("tom").HoursTable(AskHours{}, "de")), "[[tom - - - - - unbefristet Zeiten vor dem 13. Januar 2027 stehen nicht in dieser App] [tom 2027-01-13 6:00 15:00 30 8.5 unbefristet -] "+
		"[tom 2027-01-14 7:00 11:00 0 4 unbefristet noch nicht bestätigt] [tom 2027-01-15 - - - - unbefristet noch nicht eingetragen]]"; got != want {
		t.Errorf("Tom's hours:\n%s\nwant\n%s", got, want)
	}
	if got, want := rows(o.as("rita").HoursTable(AskHours{Kind: "mini"}, "en")), "[[ali 2027-01-18 22:00 2:00 20 3.67 Minijob -]]"; got != want {
		t.Errorf("the Minijobs: %s, want %s", got, want)
	}
	if all := must(o.as("rita").HoursTable(AskHours{All: true, From: day("2027-01-13"), To: day("2027-01-14")}, "de"))(t); all.Name != "Arbeitszeiten aller, 13. Januar 2027 bis 14. Januar 2027" || len(all.Rows) < 4 {
		t.Errorf("everyone: %s %v", all.Name, all.Rows)
	}
	for who, in := range map[string]AskHours{"lena": {Person: o.id["tom"]}, "ali": {Person: o.id["tom"]}, "tom": {All: true}, "mia": {Kind: "mini"}} {
		if _, err := o.as(who).HoursTable(in, "de"); code(err) != "not-yours" {
			t.Errorf("%s takes along %+v: %v", who, in, err)
		}
	}
	if _, err := o.as("rita").HoursTable(AskHours{Kind: "student"}, "de"); code(err) != "no-hours" {
		t.Errorf("nobody of that kind: %v", err)
	}
}

func TestHireAndLeave(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	f := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 30, Days: 4, Pay: ptr(int64(240000))}, Name: "Zoe Bär", OwnMail: "zoe@post.test", Title: "Konditorin", Team: "Backstube", Start: day("2027-02-01")}))(t)
	if f.Stage != "coming" || f.Person.Lead != o.id["lena"] || f.Terms[0].Leave != 22.5 || f.Terms[0].TrialTo != day("2027-07-31") || f.Person.Number != "106" {
		t.Errorf("hired: %+v %+v", f.Person, f.Terms)
	}
	// Her account comes later and finds her entry by her address.
	a := must(hr.KeepAccount(Account{Sub: "s-zoe", Username: "zoe", Name: "Zoe Bär", Mail: "zoe@krume.test", Active: true}))(t)
	if a.ID != f.Person.ID || a.Mail != "zoe@krume.test" {
		t.Errorf("found again: %+v", a)
	}
	if _, err := o.as("lena").Hire(Hire{Name: "x", Start: day("2027-02-01")}); code(err) != "not-yours" {
		t.Errorf("a lead does not hire: %v", err)
	}
	// Lena leads Tom: his file, but not his pay.
	lf := must(o.as("lena").File(o.id["tom"]))(t)
	if lf.Terms[0].Pay != 0 || lf.PayFacts != nil {
		t.Errorf("Lena sees pay: %+v", lf)
	}
	x := must(hr.LookAtLeaving(Leaving{Person: o.id["lena"], By: law.Company}))(t)
	if x.Last != day("2027-03-31") || x.Court != day("2027-02-03") || x.Leave != 8 {
		t.Errorf("after five years two months: %+v", x)
	}
	if _, err := hr.End(Leaving{Person: o.id["tom"], By: law.Person, Last: day("2027-01-20")}); code(err) != "too-soon" {
		t.Errorf("next week: %v", err)
	}
	must(hr.End(Leaving{Person: o.id["tom"], Last: day("2027-01-20")}))(t) // both agreed

	// Lena hears in time that Ali goes: the leave that is left, on the last days, and the ad for his place.
	must(hr.End(Leaving{Person: o.id["ali"], Last: day("2027-03-10")}))(t)
	must(hr.KeepJob(Job{Title: "Bäcker (m/w/d)", Words: "Komm.", Team: "Backstube", Lead: o.id["lena"]}))(t)
	find := func(d *Do, title string) (w Wait) {
		for _, w := range must(d.Waits())(t) {
			if strings.HasPrefix(w.Title.DE, title) {
				return w
			}
		}
		return w
	}
	w := find(o.as("lena"), "ali geht am 10. März und hat noch ")
	if w.Do == nil || w.Do.Op != "askLeave" || w.Do.In["last"] != day("2027-03-10") || w.Due != day("2027-02-08") {
		t.Fatalf("ali's leave: %+v", w)
	}
	if ad := find(o.as("lena"), "Die Anzeige für Bäcker ist noch nicht draußen"); !strings.HasPrefix(ad.Why.DE, "tom geht am 20. Januar. ") {
		t.Errorf("the ad for the place: %+v", ad)
	}
	if ad := find(hr, "Die Anzeige"); ad.ID != "" {
		t.Errorf("it waits for Rita as well: %+v", ad)
	}
	must(o.as("lena").AskLeave(Ask{Person: o.id["ali"], Kind: "leave", First: w.Do.In["first"].(civil.Date), Last: day("2027-03-10")}))(t)
	if w := find(o.as("lena"), "ali geht am 10. März und hat"); w.ID != "" {
		t.Errorf("planned to the last day: %+v", w)
	}
	for _, s := range must(o.as("lena").File(o.id["ali"]))(t).Steps {
		if s.Key == "leave" && s.State != "done" {
			t.Errorf("the step stands %+v", s)
		}
	}
	if _, ok := IBAN("DE89 3704 0044 0532 0130 00"); !ok {
		t.Error("a good IBAN")
	}
	if _, err := o.as("ali").ChangePerson(Change{ID: "me", IBAN: ptr("DE88 3704 0044 0532 0130 00")}); code(err) != "iban" {
		t.Errorf("a bad IBAN: %v", err)
	}
	if _, err := o.as("ali").ChangePerson(Change{ID: "me", Title: ptr("Chef")}); code(err) != "people-only" {
		t.Errorf("promotes himself: %v", err)
	}
}
