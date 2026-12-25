package hr

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

func TestContract(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	f := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 30, Days: 4, Pay: ptr(int64(260050))}, Name: "Nele Neu", Title: "Konditorin", Team: "Backstube", Start: day("2027-02-01"), Street: "Weg 1", Town: "10115 Berlin", Born: day("1999-04-02")}))(t)
	if f.Person.Lead != o.id["lena"] {
		t.Error("the team's lead leads the new one:", f.Person.Lead)
	}
	c, lacks, err := hr.Contract(f.Person.ID, "")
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
	if x := kf.Of(err); x.Op != "keepRules" || !strings.Contains(x.Error(), "the address of your company") {
		t.Errorf("which fact is missing, and where does it go: %v, %s", err, x.Op)
	}
	s := must(hr.Settings())(t)
	s.Street, s.Town = "Ofenweg 3", "10117 Berlin"
	must(hr.KeepSettings(s))(t)
	c2, lacks, err := hr.Contract(f.Person.ID, "")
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
	// Whoever sends it late is late from the first day on, wherever one looks.
	of := func(d *Do) (s Step, says string) {
		f := must(d.File(f.Person.ID))(t)
		return f.Steps[slices.IndexFunc(f.Steps, func(s Step) bool { return s.Key == "contract" })], f.Says.DE
	}
	if s, says := of(hr); s.State != "open" || s.Due != day("2027-02-01") || step().Due != s.Due || !strings.Contains(says, "Vertrag schicken (muss am ersten Tag da sein)") {
		t.Errorf("%+v, due %s in the list, %s", s, step().Due, says)
	}
	must(hr.SendPaper(c.ID))(t)
	if w := step(); w.Do != nil {
		t.Errorf("it lies with her now and waits for HR all the same: %+v", w)
	}
	if s, says := of(hr); s.State != "sent" || s.Yours || s.Since != hr.today() || strings.Contains(says, "Vertrag schicken") || !strings.Contains(says, "Der Vertrag liegt bei Nele, seit dem 13. Januar 2027.") {
		t.Errorf("the file does not say with whom it lies: %+v, %s", s, says)
	}
	if l := must(hr.asked())(t); len(l) != 1 || l[0].Kind != "paper" || l[0].Who != "Nele Neu" || l[0].Since != hr.today() || l[0].Page != "/papers/"+c.ID {
		t.Errorf("nobody says that it waits for her: %+v", l)
	}
	if l := must(o.as("lena").asked())(t); len(l) != 0 {
		t.Errorf("her lead reads of it: %+v", l)
	}
	nele := o.as("rita")
	nele.By = Actor{ID: f.Person.ID}
	if s, says := of(nele); !s.Yours || !strings.Contains(says, "Von dir fehlt noch: Vertrag lesen und zustimmen") {
		t.Errorf("she does not read that it waits for her: %+v, %s", s, says)
	}
	now := o.at
	o.at = now.AddDate(0, 0, 4)
	if w := step(); w.Do == nil || w.Do.Op != "sendPaper" || w.Page != "/papers/"+c.ID {
		t.Errorf("four days later nobody says that she has not answered: %+v", w)
	}
	if l := must(o.as("rita").asked())(t); len(l) != 0 {
		t.Errorf("it is said twice: %+v", l)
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
	c, _, err = hr.Contract(f.Person.ID, "")
	if err != nil || !c.OnPaper || !strings.Contains(c.Words, "endet am 31.08.2027") || !strings.Contains(c.Words, "14,60 Euro brutto je Stunde") {
		t.Fatal(c, err)
	}
	must(hr.SendPaper(c.ID))(t)
	her.By = Actor{ID: f.Person.ID}
	_, err = her.AgreePaper(c.ID)
	refused(t, err, "by-hand")
	// An internship needs it too, and an apprentice under 18 the parents. An
	// apprenticeship has words of its own.
	for _, x := range []struct {
		in      NewTerms
		born    string
		title   string
		onPaper bool
		words   []string
	}{
		{NewTerms{Kind: "intern", Pay: ptr(int64(60000))}, "2005-01-01", "Praktikumsvertrag", true, []string{"Ziele des Praktikums", "auf Papier vereinbart"}},
		{NewTerms{Kind: "trainee", Until: day("2030-07-31"), Pay: ptr(int64(90000))}, "2010-05-01", "Ausbildungsvertrag", true,
			[]string{"den Beruf Bäcker", "bis zum 30.11.2027", "900,00 Euro im ersten Ausbildungsjahr, 1.063,00 Euro im zweiten, 1.215,00 Euro im dritten.", "höchstens acht Stunden am Tag", "aus einem wichtigen Grund", "vier Wochen", "Gesetzliche Vertreter"}},
		{NewTerms{Kind: "trainee", Until: day("2030-07-31"), Pay: ptr(int64(90000))}, "2005-01-01", "Ausbildungsvertrag", false, []string{"Ausbildungsplan"}},
	} {
		x.in.Hours, x.in.Days = 40, 5
		f = must(hr.Hire(Hire{NewTerms: x.in, Name: "Kim Klein", Title: "Auszubildender zum Bäcker", Start: day("2027-08-01"), Born: day(x.born), Street: "Weg 2", Town: "Berlin"}))(t)
		c, lacks, err = hr.Contract(f.Person.ID, "")
		if err != nil || len(lacks) > 0 || c.Title != x.title || c.OnPaper != x.onPaper {
			t.Errorf("%s born %s: %s, on paper %v, lacks %v, %v", x.in.Kind, x.born, c.Title, c.OnPaper, lacks, err)
		}
		for _, want := range x.words {
			if !strings.Contains(c.Words, want) {
				t.Errorf("%q is missing in\n%s", want, c.Words)
			}
		}
		must(hr.SendPaper(c.ID))(t)
	}
}

// More pay is one sentence, and a reference with nobody's word in it stays here.
func TestPapersSayWhatIsNewAndNoMore(t *testing.T) {
	o := newOffice(t)
	hr, tom := o.as("rita"), o.id["tom"]
	for _, x := range []struct {
		in    NewTerms
		words string
		not   []string
	}{
		{NewTerms{Pay: ptr(int64(335000))}, "Ab dem 01.02.2027 gilt: Du bekommst 3.350,00 Euro brutto im Monat. Bisher waren es 3.200,00 Euro im Monat.\n\nAlles andere bleibt, wie es vereinbart ist.", []string{"§", "Überstunden", "Urlaub", "____"}},
		{NewTerms{Hours: 32, Days: 4}, "## § 1 Arbeitszeit\n\nDie Arbeitszeit beträgt 32 Stunden in der Woche, verteilt auf 4 Tage", []string{"Vergütung", "Überstunden", "____"}},
	} {
		x.in.Person, x.in.Since = tom, day("2027-02-01")
		must(hr.SetTerms(x.in))(t)
		c, lacks, err := hr.Contract(tom, "change")
		if err != nil || len(lacks) > 0 || !strings.Contains(c.Words, x.words) || slices.ContainsFunc(x.not, func(s string) bool { return strings.Contains(c.Words, s) }) {
			t.Errorf("%v, lacks %v:\n%s", err, lacks, c.Words)
		}
		// He has been here for years and the file holds no contract: he can have a whole one, with what holds today.
		must(0, hr.exec(`DELETE FROM papers`))(t)
		c, _, err = hr.Contract(tom, "")
		if err != nil || c.Kind != "contract" || !strings.Contains(c.Words, "besteht seit dem 01.01.2022. Dieser Vertrag hält fest, was heute gilt.") || !strings.Contains(c.Words, "3.200,00 Euro") || strings.Contains(c.Words, "Probezeit") ||
			strings.Contains(c.Words, "Mündliche") || !strings.Contains(c.Says.DE, "innerhalb von sieben Tagen") || !strings.Contains(c.Says.DE, "liegt kein Vertrag") {
			t.Errorf("%v, %s:\n%s", err, c.Says.DE, c.Words)
		}
		if o.at = o.at.AddDate(0, 0, 30); o.as("rita").Outdated(c).DE != "" {
			t.Error("the draft is out of date though nothing changed that is in it")
		}
		o.at = o.at.AddDate(0, 0, -30)
		must(0, hr.exec(`DELETE FROM terms WHERE since = '2027-02-01'`))(t)
	}
	must(0, hr.exec(`UPDATE people SET title = 'Filialleitung' WHERE id = ?`, tom))(t)
	r := must(hr.Reference(tom, false))(t)
	if !strings.Contains(r.Words, "bei Bäckerei Krume als Filialleitung beschäftigt") {
		t.Error(r.Words)
	}
	_, err := hr.SendPaper(r.ID)
	refused(t, err, "gaps")
	// Lena leads him: she is asked for what only she knows, and her words go into the draft that is begun.
	if r.Says.DE != "Im Entwurf fehlt noch: die Aufgaben und das Urteil über Leistung und Verhalten. Das weiß lena, ich kann danach fragen." {
		t.Error(r.Says.DE)
	}
	if x := must(hr.Reference(tom, true))(t); x.ID != r.ID || x.Says.DE != "lena ist gefragt: die Aufgaben und das Urteil über Leistung und Verhalten. Die Antwort steht danach im Entwurf." {
		t.Errorf("a second draft, or nobody is asked: %s %s", x.ID, x.Says.DE)
	}
	asks := func() (l []Wait) {
		return slices.DeleteFunc(must(o.as("lena").waitSteps())(t), func(w Wait) bool { return w.Do.Asks != "said" })
	}
	if l := asks(); len(l) != 2 || l[0].Title.DE != "tom: Welche Aufgaben gehören ins Zeugnis?" || slices.ContainsFunc(must(o.as("tom").File("me"))(t).Steps, func(s Step) bool { return s.Plan == "reference" }) {
		t.Fatalf("what Lena is asked: %+v", l)
	}
	_, err = o.as("lena").TickStep(asks()[0].ID, " ", false)
	refused(t, err, "words")
	if x := must(o.as("lena").TickStep(asks()[0].ID, "Er führte die Filiale.", false))(t); x.Said != "" || !strings.Contains(must(hr.Paper(r.ID))(t).Words, "## Aufgaben\n\nEr führte die Filiale.\n\n## Leistung") {
		t.Errorf("her words are not in the draft: %+v", x)
	}
	// Other words in brackets are no judgement either.
	must(hr.KeepPaper(Paper{ID: r.ID, Words: strings.Replace(must(hr.Paper(r.ID))(t).Words, noWord, "(Hier fehlt noch das Urteil von Lena.)", 1)}))(t)
	if _, err := hr.SendPaper(r.ID); !strings.Contains(kf.Of(err).Error(), "the judgement") || strings.Contains(kf.Of(err).Error(), "tasks") {
		t.Error(err)
	}
	if len(asks()) != 0 {
		t.Error("Lena is still asked for what somebody else wrote on")
	}
	must(hr.KeepPaper(Paper{ID: r.ID, Words: "Er führte die Filiale stets sehr gut."}))(t)
	if x := must(hr.SendPaper(r.ID))(t); !strings.Contains(x.Says.DE, "unterschreib es von Hand") {
		t.Errorf("%+v", x.Says)
	}
	ask := func(who string) (l []string) {
		for _, w := range must(o.as(who).Waits())(t) {
			if w.ID == r.ID {
				l = append(l, w.Title.DE)
			}
		}
		return l
	}
	if got := strings.Join(append(ask("rita"), ask("tom")...), " | "); got != "Hat tom das Zeugnis auf Papier? | Dein Zeugnis ist zum Lesen da" {
		t.Error(got)
	}
	if x := must(o.as("tom").AgreePaper(r.ID))(t); x.State != "agreed" {
		t.Error(x)
	}
}

// Who leads a team and needs somebody writes the ad; whether it goes out is up to who looks after people.
func TestALeadNeedsSomebody(t *testing.T) {
	o := newOffice(t)
	_, err := o.as("tom").KeepJob(Job{Title: "Bäcker (m/w/d)", Words: "Komm."})
	refused(t, err, "not-yours")
	must(o.as("rita").KeepSettings(func() Settings {
		s := must(o.as("rita").Settings())(t)
		s.Street, s.Town = "Beispielweg 1", "10999 Berlin"
		return s
	}()))(t)
	running := must(o.as("rita").KeepJob(Job{Title: "Bäcker (w/m/d)", Words: "Komm."}))(t)
	must(o.as("rita").OpenJob(running.ID))(t)
	ad := Job{Title: "Bäcker (m/w/d)", Words: "Komm in die Backstube.", Hours: "Vollzeit, 40 Stunden", Start: day("2027-03-01"), Seats: 2, Lead: o.id["tom"]}
	j := must(o.as("lena").KeepJob(ad))(t)
	if j.State != "draft" || j.Lead != o.id["lena"] || len(j.Notes) != 0 || j.Asks != "lena" || j.Team == "" || j.Says.DE != "Der Entwurf liegt jetzt bei rita. Das Gehalt kommt dort dazu. Im Internet steht er erst mit einem Ja von dort. Du bekommst dann Bescheid. Für Bäcker läuft schon eine Anzeige." {
		t.Fatalf("%+v", j)
	}
	_, err = o.as("lena").OpenJob(j.ID)
	refused(t, err, "needs-hr")
	w, _ := o.waits("rita", "wanted-")
	if w.Title.DE != "lena sucht jemanden: Bäcker" || w.Do.Op != "" || !strings.HasPrefix(w.Why.DE, "2 Stellen, ab 1. März 2027, Vollzeit, 40 Stunden. Für Bäcker läuft schon eine Anzeige, noch ohne Bewerbung. Ohne Gehalt bewerben sich deutlich weniger") {
		t.Errorf("%+v", w)
	}
	// With the pay in it, one yes is enough.
	j.Pay = "3.000 bis 3.400 Euro im Monat"
	must(o.as("rita").KeepJob(j))(t)
	if w, _ := o.waits("rita", "wanted-"); w.Do.Op != "openJob" || w.Other[1].Op != "closeJob" || w.Due != ad.Start {
		t.Errorf("%+v", w)
	}
	// After a no it is still not the lead's to publish.
	must(o.as("rita").CloseJob(j.ID))(t)
	_, err = o.as("lena").OpenJob(j.ID)
	refused(t, err, "needs-hr")
	must(o.as("rita").OpenJob(j.ID))(t)
	must(o.as("lena").CloseJob(j.ID))(t) // from here on it is a job like any other
	must(o.as("lena").OpenJob(j.ID))(t)
	out := o.as("rita")
	out.By = Actor{}
	p := must(out.PublicJobs())(t)
	i := slices.IndexFunc(p, func(p PublicJob) bool { return p.Slug == j.Slug })
	if i < 0 || p[i].Seats != 2 || p[i].Begins.DE != "1. März 2027" {
		t.Errorf("%+v", p)
	}
	if ad := must(o.as("lena").JobText(j.ID, "https://hr.test/join/"))(t); !strings.Contains(ad, "Beginn: 1. März 2027") || !strings.Contains(ad, "Offene Stellen: 2") {
		t.Error(ad)
	}
}

func TestJobs(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	j := must(hr.KeepJob(Job{Title: "Bäcker", Words: "Komm in unser junges Team.", Needs: []string{"Gesellenbrief als Bäcker", "Frühaufsteher"}, Team: "Backstube", Lead: o.id["lena"]}))(t)
	if j.Slug != "baecker" || len(j.Notes) != 5 {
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
	if no.GoneOn != day("2027-09-21") || no.Keep || len(no.Said) != 2 || no.Said[0].Words != "Nachtrag." || no.Said[0].Unsure != "form" || strings.Contains(no.Words, "Nachtrag") {
		t.Errorf("%+v", no)
	}
	// An application nobody decided on goes too, once the job is closed.
	ina := must(out.Apply(Application{Job: j.Slug, Name: "Ina", Mail: "ina@post.test"}, true))(t)
	must(hr.CloseJob(j.ID))(t)
	if ina = must(hr.Applicant(ina.ID))(t); ina.GoneOn != day("2027-09-21") {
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
	if x, _, err := o.as("rita").Deleted(); err != nil || x.Until.DE != "nichts" || !strings.Contains(x.Why.DE, "Als Nächstes sind am 22.09.2027 dran: Bewerbungen.") {
		t.Errorf("what goes next: %+v %v", x, err)
	}
	o.at = o.at.AddDate(0, 9, 0)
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
	if x, _, err := o.as("rita").Deleted(); err != nil || x.Until.DE != "am "+german(o.as("rita").today()) || !strings.Contains(x.Why.DE, "alte Bewerbungen gelöscht, die Frist war um. Ich sehe jede Nacht nach.") {
		t.Errorf("what went last: %+v %v", x, err)
	}
	if _, ok, _ := o.as("lena").Deleted(); ok {
		t.Error("a lead reads what was deleted")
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
	// Of a month before this app nothing is known, and no row says 0 hours.
	if m := must(hr.Month(day("2026-12-01")))(t); len(m.Rows) != 0 || len(m.Unknown) != 5 || !strings.Contains(m.Says.DE, "weiß ich nichts") {
		t.Errorf("before the app: %d rows, unknown %v, %q", len(m.Rows), m.Unknown, m.Says.DE)
	}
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
	if !strings.Contains(m.Says.DE, "Februar läuft noch bis zum 28. Februar 2027. ") || !strings.Contains(m.Says.DE, " Arbeitstage sind noch nicht bestätigt: ") || strings.Count(m.Says.DE, "Für den Lohn fehlt bei ") != 1 {
		t.Errorf("says %q", m.Says.DE)
	}
	files, lacks, err := hr.PayrollFiles(m)
	if err != nil || len(files) != 1 || len(lacks) != 0 || !strings.Contains(string(files[0].Data), "tom") {
		t.Fatal(files, lacks, err)
	}
	m = must(hr.HandOver(day("2027-02-01"), "buero@steuer.test"))(t)
	if m.Sent == "" || len(m.Late) != 0 || m.Says.DE == "" {
		t.Errorf("sent %q late %v says %q", m.Sent, m.Late, m.Says.DE)
	}
	_, err = tom.TellDay(Tell{Day: day("2027-02-26"), Work: []law.Stretch{{From: 480, To: 960}}})
	refused(t, err, "handed-over")
	must(hr.TellDay(Tell{Person: o.id["tom"], Day: day("2027-02-26"), Work: []law.Stretch{{From: 480, To: 960}}}))(t)
	if m = must(hr.Month(day("2027-02-01")))(t); len(m.Late) != 1 || m.Late[0] != "tom" {
		t.Errorf("late %v", m.Late)
	}
	// What matters for the pay goes along with the next month, once.
	must(hr.TellDay(Tell{Person: o.id["tom"], Day: day("2027-02-25"), Work: []law.Stretch{{From: 1080, To: 1440}}}))(t)
	next := must(hr.Month(day("2027-03-01")))(t)
	if len(next.News) != 1 || next.News[0].Kind != "late" || next.News[0].Late.DE != "nachts 4:00 h statt 0:00 h" {
		t.Errorf("goes along %+v", next.News)
	}
	o.at = time.Date(2027, 3, 31, 9, 0, 0, 0, time.UTC)
	hr = o.as("rita")
	if next = must(hr.HandOver(day("2027-03-01"), "buero@steuer.test"))(t); len(next.News) != 1 {
		t.Errorf("the mail lacks it: %+v", next.News)
	}
	if m = must(hr.Month(day("2027-02-01")))(t); len(m.Late) != 0 {
		t.Errorf("told and still late %v", m.Late)
	}
	must(hr.TakeBack(day("2027-03-01")))(t)
	o.at = time.Date(2027, 2, 26, 9, 0, 0, 0, time.UTC)
	hr = o.as("rita")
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
	must(o.as("tom").CancelAbsence(Back{ID: a.ID}))(t)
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
	toms := l[4].Body.DE
	if l = must(o.app().Round())(t); len(l) != 0 {
		t.Errorf("twice: %+v", l)
	}
	if y := must(o.as("tom").LeaveOf("me", 2027))(t); y.Told == "" {
		t.Error("nobody noted that tom was told")
	}
	// The letter and the account name the same last day.
	if y := must(o.as("tom").LeaveOf("me", 2028))(t); !strings.Contains(toms, "bis zum "+german(y.Lapses)+" nehmen") || y.Lapses != day("2028-03-31") {
		t.Errorf("%v, but the letter says: %s", y.Lapses, toms)
	}
	hr := o.as("rita")
	must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", OwnMail: "nele@post.test", Team: "Backstube", Start: day("2027-01-18")}))(t)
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
	n, word := 0, ""
	for _, x := range l {
		if strings.HasPrefix(x.Subject.DE, "Stimmt das so?") {
			n++
		}
		if x.Subject.DE == "Dein Urlaub 2027" {
			word += x.To.Name
		}
	}
	if n != 5 {
		t.Errorf("%d were asked about their days", n)
	}
	if word != "Nele Neu" {
		t.Errorf("on the first day, whoever is new hears about the leave: %q", word)
	}
	// What was only asked of someone is not told them as done, and who leads
	// them or looks after people hears what they need not do.
	must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-02")}))(t)
	for who, want := range map[string]string{
		"tom":  "Nele Neu fängt am 18.1. an | Dir gesagt, wie viel Urlaub du noch hast",
		"lena": "tom hat vom 1.3. bis 2.3. frei, es kommt niemandem in die Quere | ali, mia und tom an offene Stunden erinnert | Nele, ali und 2 weiteren gesagt, wie viel Urlaub noch da ist | Nele Neu fängt am 18.1. an | Dir gesagt, wie viel Urlaub du noch hast",
	} {
		said := []string{}
		for _, n := range must(o.as(who).did())(t) {
			said = append(said, n.Words.DE)
		}
		if got := strings.Join(said, " | "); got != want {
			t.Errorf("%s reads %s", who, got)
		}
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
	must(o.as("ali").CancelAbsence(Back{ID: must(o.as("ali").File("me"))(t).Absences[0].ID}))(t)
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
	// An hour is there and the day takes eight: the rule does not say yes to
	// that, whoever leads does, and reads what it means.
	wish := Ask{Kind: "comp", First: day("2027-01-18")}
	l := must(tom.LookAtLeave(wish))(t)
	if l.Costs != 480 || l.Holds == nil || *l.Holds != 60-480 || l.Left != nil || len(l.Snags) != 1 || l.Snags[0].Code != "few-hours" || !strings.Contains(l.Says.DE, "8:00 h") {
		t.Errorf("a day of eight hours with one on the account: %+v", l)
	}
	a := must(tom.AskLeave(wish))(t)
	if a.State != "asked" || snags(a) != "few-hours " {
		t.Fatalf("overtime that is not there: %+v", a)
	}
	w := must(o.as("lena").waitLeave())(t)
	if len(w) != 1 || !strings.Contains(w[0].Why.DE, "da sind aber nur 1:00 h") || w[0].Do.In["yes"] != false {
		t.Errorf("Lena reads: %+v", w)
	}
	must(o.as("lena").DecideLeave(a.ID, true, ""))(t)
	if l = must(tom.LookAtLeave(Ask{Kind: "comp", First: day("2027-01-19")}))(t); !strings.Contains(l.Says.DE, "da fehlen aber schon 7:00 h.") {
		t.Errorf("below zero is said as hours that lack: %+v", l.Says)
	}
	// What is planned already is not there a second time.
	must(o.as("rita").CorrectHours(Correct{Person: o.id["tom"], Minutes: 660, Why: "Übertrag fehlte."}))(t)
	if l = must(tom.LookAtLeave(Ask{Kind: "comp", First: day("2027-01-20")}))(t); *l.Holds != 720-960 || l.Says.DE != "Das kostet 8:00 h vom Zeitkonto, da sind aber nur 4:00 h. Die freien Tage, die schon geplant sind, habe ich abgezogen." {
		t.Errorf("two days with hours for one and a half: %+v", l)
	}
	if l = must(tom.LookAtLeave(Ask{Kind: "comp", First: day("2027-01-20"), Half: true}))(t); *l.Holds != 0 || len(l.Snags) != 0 {
		t.Errorf("half a day is there: %+v", l)
	}
	must(o.as("rita").CorrectHours(Correct{Person: o.id["tom"], Minutes: -660, Why: "Doch nicht."}))(t)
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
	must(hr.SetTerms(NewTerms{Person: o.id["ali"], Pay: ptr(int64(250000)), PayPer: "month"}))(t) // 40 hours: 2,540.40 from January
	card := func(who string) *Wait {
		for _, w := range must(o.as(who).Today())(t).Waits {
			if strings.HasPrefix(w.ID, "wage-") {
				return &w
			}
		}
		return nil
	}
	w := card("rita")
	if w == nil || w.Title.DE != "Ab 1.1. bekommen 2 Menschen zu wenig" || !strings.Contains(w.Why.DE, "14,60 Euro") || !strings.Contains(w.Why.DE, "ali, mia") || w.Due != day("2027-01-01") {
		t.Fatalf("%+v", w)
	}
	if card("lena") != nil {
		t.Error("a lead reads who earns too little")
	}
	// In the last two weeks its day puts it before what has none.
	must(o.as("mia").AskHR("Gibt es Jobräder?"))(t)
	before := func() bool {
		l := must(o.as("rita").Waits())(t)
		return slices.IndexFunc(l, func(w Wait) bool { return strings.HasPrefix(w.ID, "wage-") }) < slices.IndexFunc(l, func(w Wait) bool { return strings.HasPrefix(w.Title.DE, "mia fragt") })
	}
	if before() {
		t.Error("six weeks ahead it stands before a question")
	}
	o.at = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	if !before() {
		t.Error("two weeks ahead it stands behind a question")
	}
	if l := must(hr.RaiseToMinimum())(t); len(l) != 2 || l[0].Says.DE != "ali bekommt ab dem 1. Januar 2027 2.540,40 Euro im Monat statt 2.500,00 Euro." {
		t.Errorf("%+v", l)
	}
	f := must(hr.File(o.id["ali"]))(t)
	if x := f.Terms[len(f.Terms)-1]; x.Since != day("2027-01-01") || x.Pay != 254040 || f.Terms[len(f.Terms)-2].Pay != 250000 {
		t.Errorf("%+v", f.Terms)
	}
	if w := card("rita"); w != nil {
		t.Errorf("still there: %+v", w)
	}
	if _, err := o.as("lena").RaiseToMinimum(); err == nil {
		t.Error("a lead raised pay")
	}
}

// drop does what the program does with what has to go.
func (o *office) drop(t *testing.T, g Gone) {
	t.Helper()
	for table, ids := range g.Rows {
		for _, id := range ids {
			if err := o.app().exec(`DELETE FROM `+table+` WHERE rowid = ?`, id); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWhatStaysOfAFile(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	must(hr.ChangePerson(Change{ID: o.id["mia"], Phone: ptr("030 1"), Street: ptr("Weg 1")}))(t)
	must(hr.KeepSevere(Severe{Person: o.id["mia"], Since: day("2026-01-01")}))(t)
	must(hr.KeepExtra(Extra{Person: o.id["mia"], Month: day("2027-02-01"), Title: "Prämie", Cents: 50000}))(t)
	must(o.as("mia").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Note: "Hochzeit meiner Schwester"}))(t)
	must(hr.End(Leaving{Person: o.id["mia"], Last: day("2027-03-31")}))(t)
	n := func(table string) int {
		v, _, err := one(o.app(), count, `SELECT count(*) FROM `+table+` WHERE person = ?`, o.id["mia"])
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		at                                  string
		people, steps, severe, terms, extra int
	}{{"2030-12-31", 1, n("steps"), 1, 1, 1}, {"2031-01-02", 1, 0, 0, 1, 1}, {"2033-12-31", 1, 0, 0, 1, 1}, {"2034-01-02", 0, 0, 0, 0, 0}} {
		o.at = day(c.at).Time().Add(9 * time.Hour)
		o.drop(t, must(o.app().Due())(t))
		p, ok, err := one(o.app(), scanPerson, `SELECT `+personCols+` FROM people WHERE id = ?`, o.id["mia"])
		if err != nil || ok != (c.people == 1) || n("steps") != c.steps || n("severe") != c.severe || n("terms") != c.terms || n("extras") != c.extra {
			t.Errorf("%s: there %v, %d steps, %d severe, %d terms, %d extras", c.at, ok, n("steps"), n("severe"), n("terms"), n("extras"))
		}
		if a := must(list(o.app(), scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ?`, o.id["mia"]))(t); c.at == "2031-01-02" && (p.Phone+p.Street+p.Lead != "" || p.Number == "" || len(a) != 1 || a[0].Note != "") {
			t.Errorf("%s: %+v, %+v", c.at, p, a)
		}
	}
}

// Working time goes after two years. What it added up to does not, and the
// leave account does not start anew either.
func TestTheHoursAccountOutlivesItsDays(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	must(0, hr.KeepBalance(Balance{Person: o.id["tom"], Overtime: ptr(5.0)}))(t)
	must(0, hr.exec(`UPDATE people SET start = '2020-01-01' WHERE id = ?`, o.id["ali"]))(t)
	must(o.as("tom").TellDay(Tell{Day: day("2027-01-13"), Work: []law.Stretch{{From: 420, To: 960}}}))(t)
	must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-05")}))(t)
	at := func(who string) (int, float64) {
		s := must(o.as(who).Days("me", civil.Span{From: o.as(who).today(), To: o.as(who).today()}, nil))(t)
		return s.Balance, must(o.as(who).LeaveOf("me", o.at.Year()))(t).Left
	}
	o.at = time.Date(2030, 1, 7, 9, 0, 0, 0, time.UTC)
	hours, leave := map[string]int{}, map[string]float64{}
	// Ali's record began later than a day he told of himself.
	must(0, o.as("rita").exec(`UPDATE people SET time_from = '2028-03-01' WHERE id = ?`, o.id["ali"]))(t)
	must(0, o.as("rita").exec(`INSERT INTO days (person, day, work, confirmed, changed) VALUES (?, '2027-01-13', '[{"from":480,"to":600}]', 'x', 'x')`, o.id["ali"]))(t)
	for _, who := range []string{"tom", "ali"} {
		hours[who], leave[who] = at(who)
	}
	if hours["tom"] != 5*60+60 {
		t.Fatalf("before: %d minutes", hours["tom"])
	}
	for range 2 { // the next night changes nothing
		o.drop(t, must(o.app().Due())(t))
	}
	if n, _, _ := one(o.app(), count, `SELECT count(*) FROM days`); n != 0 {
		t.Errorf("%d days are still there", n)
	}
	for who := range hours {
		if h, l := at(who); h != hours[who] || l != leave[who] {
			t.Errorf("%s: %d minutes and %v days became %d and %v", who, hours[who], leave[who], h, l)
		}
	}
}
