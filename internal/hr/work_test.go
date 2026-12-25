package hr

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

func TestContract(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	f := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 30, Days: 4, Pay: ptr(int64(260050))}, Name: "Nele Neu", Title: "Konditorin", Team: "Backstube", Start: day("2027-02-01"), Street: "Weg 1", Town: "10115 Berlin", Born: day("1999-04-02")}))(t)
	if f.Person.Lead != o.id["lena"] {
		t.Error("the team's lead leads the new one:", f.Person.Lead)
	}
	c, lacks, err := hr.Contract(f.Person.ID)
	if err != nil || strings.Join(lacks, ",") != "companyAddress" {
		t.Fatal(lacks, err)
	}
	for _, want := range []string{"2.600,50 Euro brutto im Monat", "30 Stunden in der Woche, verteilt auf 4 Tage: Montag bis Donnerstag je 7,5 Stunden", "beginnt am 01.02.2027", "Konditorin", "drei Wochen"} {
		if !strings.Contains(c.Words, want) {
			t.Errorf("%q is missing in\n%s", want, c.Words)
		}
	}
	_, err = hr.SendPaper(c.ID)
	refused(t, err, "gaps")
	s := must(hr.Settings())(t)
	s.Street, s.Town = "Ofenweg 3", "10117 Berlin"
	must(hr.KeepSettings(s))(t)
	c2, lacks, err := hr.Contract(f.Person.ID)
	if err != nil || len(lacks) != 0 || c2.ID != c.ID {
		t.Fatal(lacks, err, c2.ID, c.ID)
	}
	step := func() (w Wait) {
		for _, x := range must(o.as("rita").Waits())(t) {
			if x.Do != nil && (x.Do.Op == "draftContract" || x.Do.Op == "sendPaper") {
				w = x
			}
		}
		return w
	}
	if w := step(); w.Do == nil || w.Do.Op != "draftContract" {
		t.Errorf("nobody says that the contract has to go out: %+v", w)
	}
	must(hr.SendPaper(c.ID))(t)
	if w := step(); w.Do != nil {
		t.Errorf("it lies with her now and waits for HR all the same: %+v", w)
	}
	now := o.at
	o.at = now.AddDate(0, 0, 4)
	if w := step(); w.Do == nil || w.Do.Op != "sendPaper" || w.Page != "/papers/"+c.ID {
		t.Errorf("four days later nobody says that she has not answered: %+v", w)
	}
	o.at = now
	_, err = hr.AgreePaper(c.ID)
	refused(t, err, "theirs")
	_, err = o.as("tom").Paper(c.ID)
	refused(t, err, "gone")
	her := o.as("rita")
	her.By = Actor{ID: f.Person.ID}
	if p := must(her.AgreePaper(c.ID))(t); p.State != "agreed" {
		t.Error(p.State)
	}
	for _, s := range must(hr.File(f.Person.ID))(t).Steps {
		if s.Key == "contract" && s.Done == "" {
			t.Error("the step is still open")
		}
	}
	// A fixed term needs ink.
	f = must(hr.Hire(Hire{NewTerms: NewTerms{Until: day("2027-08-31"), Pay: ptr(int64(1460)), PayPer: "hour", Hours: 20, Days: 5}, Name: "Finn Frist", Title: "Aushilfe", Start: day("2027-03-01"), Street: "Weg 2", Town: "Berlin"}))(t)
	c, _, err = hr.Contract(f.Person.ID)
	if err != nil || !c.OnPaper || !strings.Contains(c.Words, "endet am 31.08.2027") || !strings.Contains(c.Words, "14,60 Euro brutto je Stunde") {
		t.Fatal(c, err)
	}
	must(hr.SendPaper(c.ID))(t)
	her.By = Actor{ID: f.Person.ID}
	_, err = her.AgreePaper(c.ID)
	refused(t, err, "by-hand")
}

func TestJobs(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	j := must(hr.KeepJob(Job{Title: "Bäcker", Words: "Komm in unser junges Team.", Needs: []string{"Gesellenbrief als Bäcker", "Frühaufsteher"}, Team: "Backstube", Lead: o.id["lena"]}))(t)
	if j.Slug != "baecker" || len(j.Notes) != 3 {
		t.Fatalf("%+v", j)
	}
	out := o.as("rita")
	out.By = Actor{}
	_, err := out.Apply(Application{Job: j.Slug, Name: "Kim", Mail: "kim@post.test"}, true)
	refused(t, err, "closed")
	must(hr.OpenJob(j.ID))(t)
	a := must(out.Apply(Application{Job: j.Slug, Name: "Kim Klein", Mail: "kim@post.test", Words: "Ich habe 2019 meinen Gesellenbrief als Bäcker gemacht."}, true))(t)
	must(out.Apply(Application{Job: j.Slug, Name: "Kim Klein", Mail: "KIM@post.test", Words: "Nachtrag.", Keep: true}, true))(t)
	_, err = o.as("tom").Applicants(j.ID)
	refused(t, err, "not-yours")
	lena := o.as("lena")
	if l := must(lena.Applicants(j.ID))(t); len(l) != 1 {
		t.Fatalf("%+v", l)
	}
	// Only what stands in the application stays.
	a = must(lena.KeepReading(a.ID, []NeedMet{{Need: "Gesellenbrief als Bäcker", Quote: "2019 meinen Gesellenbrief"}, {Need: "Frühaufsteher", Quote: "Ich stehe gern um drei auf"}}))(t)
	if a.Read[0].Quote == "" || a.Read[1].Quote != "" {
		t.Errorf("%+v", a.Read)
	}
	o.at = o.at.AddDate(0, 0, 8)
	if w := must(o.as("lena").Waits())(t); len(w) == 0 || w[len(w)-1].Kind != "days" && w[0].Kind != "applicants" {
		t.Errorf("%+v", w)
	}
	hr = o.as("rita")
	no := must(hr.MoveApplicant(Move{ID: a.ID, Stage: "no", Why: "Kommt erst im Herbst."}))(t)
	// What came again over the form stands beside it, marked, and changes nothing they agreed to.
	if no.GoneOn != day("2027-07-21") || no.Keep || len(no.Said) != 2 || no.Said[0].Words != "Nachtrag." || no.Said[0].Unsure != "form" || strings.Contains(no.Words, "Nachtrag") {
		t.Errorf("%+v", no)
	}
	// An application nobody decided on goes too, once the job is closed.
	ina := must(out.Apply(Application{Job: j.Slug, Name: "Ina", Mail: "ina@post.test"}, true))(t)
	must(hr.CloseJob(j.ID))(t)
	if ina = must(hr.Applicant(ina.ID))(t); ina.GoneOn != day("2027-07-21") {
		t.Errorf("%+v", ina)
	}
	if w := must(hr.Waits())(t); !slices.ContainsFunc(w, func(w Wait) bool { return w.ID == "unanswered-"+j.ID }) {
		t.Errorf("%+v", w)
	}
	must(hr.OpenJob(j.ID))(t)
	if ina = must(hr.Applicant(ina.ID))(t); !ina.GoneOn.IsZero() {
		t.Errorf("%+v", ina)
	}
	must(hr.CloseJob(j.ID))(t)
	must(hr.MoveApplicant(Move{ID: a.ID, Stage: "offer"}))(t)
	f := must(hr.HireApplicant(a.ID, Hire{Start: day("2027-03-01"), NewTerms: NewTerms{Hours: 40, Days: 5}}))(t)
	if f.Person.Title != "Bäcker" || f.Person.OwnMail != "kim@post.test" || f.Person.Lead != o.id["lena"] || f.Stage != "coming" {
		t.Errorf("%+v", f.Person)
	}
	// The account that comes later is the same person.
	p := must(hr.KeepAccount(Account{Sub: "s-kim", Username: "kim", Name: "Kim Klein", Mail: "kim@krume.test", Active: true}))(t)
	if p.ID != f.Person.ID {
		t.Error("there twice")
	}
	if !must(o.app().Due())(t).Empty() {
		t.Error("too early to forget")
	}
	o.at = o.at.AddDate(0, 7, 0)
	g := must(o.app().Due())(t)
	if len(g.Rows["applicants"]) == 0 || g.Refs[0] != "applicant/"+a.ID {
		t.Errorf("%+v", g)
	}
	for table, ids := range g.Rows {
		for _, id := range ids {
			if err := o.app().exec(`DELETE FROM `+table+` WHERE rid = ?`, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	if l := must(o.as("rita").Applicants(j.ID))(t); len(l) != 0 {
		t.Errorf("still there: %+v", l)
	}
}

// app is the program at its own work.
func (o *office) app() *Do {
	d := o.as("rita")
	d.By = Actor{HR: true, App: true}
	return d
}

func TestMonth(t *testing.T) {
	o := newOffice(t)
	o.at = time.Date(2027, 2, 26, 9, 0, 0, 0, time.UTC)
	hr, tom := o.as("rita"), o.as("tom")
	_, err := tom.Month(day("2027-02-01"))
	refused(t, err, "not-yours")
	must(tom.ConfirmDays("me", civil.Span{From: day("2027-02-01")}, nil))(t)
	must(hr.SetTerms(NewTerms{Person: o.id["ali"], Since: day("2027-02-15"), Pay: ptr(int64(350000))}))(t)
	must(hr.KeepExtra(Extra{Person: o.id["mia"], Month: day("2027-02-01"), Title: "Prämie", Cents: 50000}))(t)
	// Sick for seven weeks: the company pays six.
	mia := o.as("mia")
	must(mia.SaySick(Sick{First: day("2027-01-11"), Last: day("2027-02-26"), DoctorTo: day("2027-02-26")}))(t)
	m := must(hr.Month(day("2027-02-01")))(t)
	row := map[string]int{}
	for i, r := range m.Rows {
		row[r.Name] = i
	}
	if r := m.Rows[row["tom"]]; r.Worked != 19*480 || r.Due != 20*480 || r.Number == "" {
		t.Errorf("tom %+v", r)
	}
	if r := m.Rows[row["mia"]]; r.Sick != 15 || r.SickNo != 5 || len(r.Away) != 2 {
		t.Errorf("mia %+v", r)
	}
	if len(m.News) != 1 || m.News[0].Pay != 350000 {
		t.Errorf("news %+v", m.News)
	}
	files, lacks, err := hr.PayrollFiles(m)
	if err != nil || len(files) != 1 || len(lacks) != 0 || !strings.Contains(string(files[0].Data), "tom") {
		t.Fatal(files, lacks, err)
	}
	m = must(hr.HandOver(day("2027-02-01"), "buero@steuer.test"))(t)
	if m.Sent == "" || len(m.Late) != 0 {
		t.Errorf("sent %q late %v", m.Sent, m.Late)
	}
	_, err = tom.TellDay(Tell{Day: day("2027-02-26"), Work: []law.Stretch{{From: 480, To: 960}}})
	refused(t, err, "handed-over")
	must(hr.TellDay(Tell{Person: o.id["tom"], Day: day("2027-02-26"), Work: []law.Stretch{{From: 480, To: 960}}}))(t)
	if m = must(hr.Month(day("2027-02-01")))(t); len(m.Late) != 1 || m.Late[0] != "tom" {
		t.Errorf("late %v", m.Late)
	}
	w := must(hr.Waits())(t)
	kinds := []string{}
	for _, x := range w {
		kinds = append(kinds, x.Kind)
	}
	if got := strings.Join(kinds, " "); !strings.Contains(got, "return") {
		t.Errorf("mia needs a talk: %v", got)
	}
	must(hr.OfferReturnTalk(o.id["mia"]))(t)
}

func TestAWishThatWorksNow(t *testing.T) {
	o := newOffice(t)
	first, last := day("2027-03-08"), day("2027-03-12")
	s := must(o.as("rita").Settings())(t)
	s.Away = 34
	must(o.as("rita").KeepSettings(s))(t)
	a := must(o.as("tom").AskLeave(Ask{Kind: "leave", First: first, Last: last}))(t)
	b := must(o.as("mia").AskLeave(Ask{Kind: "leave", First: first, Last: last}))(t)
	if a.State != "yes" || b.State != "asked" {
		t.Fatalf("%s, %s", a.State, b.State)
	}
	must(o.app().Round())(t)
	if x := must(o.as("mia").absence(b.ID))(t); x.State != "asked" {
		t.Fatal("agreed while tom is still away")
	}
	must(o.as("tom").CancelAbsence(a.ID))(t)
	l := must(o.app().Round())(t)
	if x := must(o.as("mia").absence(b.ID))(t); x.State != "yes" || x.DecidedBy != "rule" {
		t.Errorf("%+v", x)
	}
	if len(l) != 1 || l[0].To.ID != o.id["mia"] {
		t.Errorf("%+v", l)
	}
}

func TestRound(t *testing.T) {
	o := newOffice(t)
	l := must(o.app().Round())(t)
	if len(l) != 5 || l[0].Subject.DE != "Dein Urlaub 2027" || !strings.Contains(l[0].Body.DE, "30 Tage Urlaub.") {
		t.Fatalf("%d letters: %+v", len(l), l)
	}
	if l = must(o.app().Round())(t); len(l) != 0 {
		t.Errorf("twice: %+v", l)
	}
	if y := must(o.as("tom").LeaveOf("me", 2027))(t); y.Told == "" {
		t.Error("nobody noted that tom was told")
	}
	hr := o.as("rita")
	must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", Team: "Backstube", Start: day("2027-01-18")}))(t)
	must(hr.SetTerms(NewTerms{Person: o.id["mia"], Kind: "fixed", Until: day("2027-04-15")}))(t)
	o.at = o.at.AddDate(0, 0, 2) // a Friday
	l = must(o.app().Round())(t)
	subjects := map[string]int{}
	for _, x := range l {
		subjects[x.Subject.DE]++
	}
	if subjects["Nele Neu fängt bei euch an"] != 4 || subjects["Bitte melde dich rechtzeitig arbeitsuchend"] != 1 {
		t.Errorf("%v", subjects)
	}
	o.at = o.at.AddDate(0, 0, 3)
	l = must(o.app().Round())(t)
	n := 0
	for _, x := range l {
		if strings.HasPrefix(x.Subject.DE, "Stimmt das so?") {
			n++
		}
	}
	if n != 5 {
		t.Errorf("%d were asked about their days", n)
	}
	if notes := must(o.as("tom").Notes(day("2027-01-01"), 9))(t); len(notes) != 3 {
		t.Errorf("%+v", notes)
	}
}

func TestAdvice(t *testing.T) {
	o := newOffice(t)
	for _, u := range []string{"ali", "mia"} {
		must(o.as(u).AskLeave(Ask{Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-05")}))(t)
	}
	a := must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-05")}))(t)
	if a.State != "asked" {
		t.Fatal(a)
	}
	w := must(o.as("lena").Waits())(t)
	if len(w) == 0 || w[0].Kind != "leave" || w[0].Do.Op != "decideLeave" || w[0].Do.In["yes"] != false || !strings.Contains(w[0].Why.DE, "ginge es") {
		t.Fatalf("%+v", w)
	}
	w[0].Why.Speak("en")
	raw, _ := json.Marshal(w[0].Why)
	if !strings.Contains(string(raw), "would work") {
		t.Error(string(raw))
	}
	// The way clears by itself: the advice changes.
	must(o.as("ali").CancelAbsence(must(o.as("ali").File("me"))(t).Absences[0].ID))(t)
	w = must(o.as("lena").Waits())(t)
	if len(w) == 0 || w[0].Do.In["yes"] != true {
		t.Fatalf("%+v", w[0])
	}
	x := must(o.as("tom").Today())(t)
	if x.Next == nil || x.Day.State != "open" || x.Leave.Left != 30 {
		t.Errorf("%+v", x)
	}
}

func TestTimeInLieu(t *testing.T) {
	o := newOffice(t)
	tom := o.as("tom")
	must(tom.TellDay(Tell{Day: day("2027-01-13"), Work: []law.Stretch{{From: 420, To: 960}}, Break: 0}))(t)
	must(tom.AskLeave(Ask{Kind: "comp", First: day("2027-01-18")}))(t)
	o.at = o.at.AddDate(0, 0, 6)
	s := must(o.as("tom").Days("me", civil.Span{From: day("2027-01-18"), To: day("2027-01-18")}, nil))(t)
	if s.Days[0].State != "away" || s.Balance != 60-480 {
		t.Errorf("%s %d", s.Days[0].State, s.Balance)
	}
}

func refused(t *testing.T, err error, want string) {
	t.Helper()
	if got := code(err); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTheMinimumWageRises(t *testing.T) {
	o := newOffice(t)
	o.at = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	hr := o.as("rita")
	must(hr.SetTerms(NewTerms{Person: o.id["mia"], Pay: ptr(int64(1420)), PayPer: "hour", Hours: 10, Days: 2}))(t)
	must(hr.SetTerms(NewTerms{Person: o.id["ali"], Pay: ptr(int64(250000)), PayPer: "month"}))(t) // 40 hours: 2,530.67 from January
	card := func(who string) *Wait {
		for _, w := range must(o.as(who).Today())(t).Waits {
			if strings.HasPrefix(w.ID, "wage-") {
				return &w
			}
		}
		return nil
	}
	w := card("rita")
	if w == nil || w.Title.DE != "Ab 1.1. bekommen 2 Menschen zu wenig" || !strings.Contains(w.Why.DE, "14,60 Euro") || !strings.Contains(w.Why.DE, "ali, mia") {
		t.Fatalf("%+v", w)
	}
	if card("lena") != nil {
		t.Error("a lead reads who earns too little")
	}
	if l := must(hr.RaiseToMinimum())(t); len(l) != 2 {
		t.Errorf("%+v", l)
	}
	f := must(hr.File(o.id["ali"]))(t)
	if x := f.Terms[len(f.Terms)-1]; x.Since != day("2027-01-01") || x.Pay != 253067 || f.Terms[len(f.Terms)-2].Pay != 250000 {
		t.Errorf("%+v", f.Terms)
	}
	if w := card("rita"); w != nil {
		t.Errorf("still there: %+v", w)
	}
	if _, err := o.as("lena").RaiseToMinimum(); err == nil {
		t.Error("a lead raised pay")
	}
}
