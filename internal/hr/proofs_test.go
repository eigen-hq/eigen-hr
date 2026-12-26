package hr

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func (o *office) need(who, topic string) Duty {
	o.t.Helper()
	h := must(o.as("rita").Holding(o.id[who]))(o.t)
	for _, n := range append(h.Proofs, h.Briefs...) {
		if n.Topic == topic || n.Key == topic {
			return n
		}
	}
	return Duty{}
}

func (o *office) waits(who, id string) (Wait, bool) {
	o.t.Helper()
	l := must(o.as(who).Waits())(o.t)
	i := slices.IndexFunc(l, func(w Wait) bool { return strings.HasPrefix(w.ID, id) })
	if i < 0 {
		return Wait{}, false
	}
	return l[i], true
}

func TestTrade(t *testing.T) {
	o := newOffice(t)
	if w, ok := o.waits("rita", "trade"); !ok || w.Do.Page != "/proofs?trade=1" || !strings.HasPrefix(w.Title.DE, "In welcher Branche seid ihr? ") { // the list shows the title alone, so it says what is meant and why
		t.Error("nobody is asked what the company does")
	}
	if _, ok := o.waits("lena", "trade"); ok {
		t.Error("a lead is asked too")
	}
	refused(t, second(o.as("lena").KeepTrade(TradeIn{Trades: []string{"food"}})), "not-yours")
	refused(t, second(o.as("rita").KeepTrade(TradeIn{})), "no-trade")
	look := must(o.as("rita").KeepTrade(TradeIn{Trades: []string{"hospitality"}, Without: []string{"youth"}}))(t)
	if !look.AtOnce || !must(o.as("rita").Settings())(t).AtOnce || !slices.Equal(look.Watch.NoFood, []string{"Büro"}) || slices.Contains(look.Watch.Proofs, "youth") {
		t.Errorf("%+v", look.Watch)
	}
	if _, ok := o.waits("rita", "trade"); ok {
		t.Error("asked again after the answer")
	}
	// The trade reaches the contract and the plan of whoever comes next.
	f := must(o.as("rita").Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5, Pay: ptr(int64(280000))}, Name: "Nele Neu", Team: "Backstube", Lead: o.id["lena"], Start: day("2027-01-25")}))(t)
	if !slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Key == "atonce" && s.Due == day("2027-01-22") }) { // the Friday before
		t.Errorf("%+v", f.Steps)
	}
	if c, _, err := o.as("rita").Contract(f.Person.ID, ""); err != nil || !c.OnPaper || !strings.Contains(c.Words, "§ 2a des Schwarzarbeitsbekämpfungsgesetzes") || strings.Contains(c.Words, "befristet ist, müssen") {
		t.Errorf("%v %+v", err, c)
	}
	// Another answer takes the old one's place; what was switched off ends.
	must(o.as("rita").KeepTrade(TradeIn{Trades: []string{"office"}, Without: []string{"text-equal"}}))(t)
	if must(o.as("rita").Settings())(t).AtOnce || o.need("tom", "hygiene").Topic != "" || o.need("tom", "equal").Topic != "" || o.need("tom", "privacy").Topic == "" {
		t.Error("the old trade is still asked for")
	}
	if b := must(o.as("rita").Briefing(o.need("tom", "safety").Topic))(t); b.No != 2 || !strings.Contains(b.Words, "Bildschirm") || strings.Contains(b.Words, "Fett") {
		t.Errorf("the points are those of the old trade: %+v", b)
	}
}

func second[T any](_ T, err error) error { return err }

func TestProofs(t *testing.T) {
	o := newOffice(t)
	must(o.as("rita").KeepTrade(TradeIn{Trades: []string{"food", "logistics"}}))(t)
	p := func(who string, x Proof) {
		t.Helper()
		x.Person = o.id[who]
		must(o.as("rita").KeepProof(x))(t)
	}
	p("ali", Proof{Kind: "right", Until: day("2027-06-30")})
	p("mia", Proof{Kind: "firstaid", Issued: day("2025-03-11")}) // two years: section 26 (3) DGUV Vorschrift 1
	p("ali", Proof{Kind: "driver", Issued: day("2022-08-01")})   // five years: section 5 BKrFQG
	must(o.as("lena").KeepProof(Proof{Person: o.id["tom"], Kind: "licence"}))(t)
	must(o.as("mia").KeepProof(Proof{Kind: "hygiene", Issued: day("2023-12-20"), File: "7"}))(t)
	for _, c := range []struct {
		on, who, topic, state string
		stuck                 bool // who looks after people hears of it
	}{
		{"2027-01-13", "tom", "hygiene", "open", false},
		{"2027-01-27", "tom", "hygiene", "open", false}, // two weeks after the company began to ask
		{"2027-01-28", "tom", "hygiene", "late", true},
		{"2030-01-01", "mia", "hygiene", "ok", false}, // never runs out: section 43 (1) IfSG
		{"2027-01-28", "rita", "hygiene", "", false},  // the office has no open food
		{"2027-05-04", "ali", "right", "ok", false},
		{"2027-05-05", "ali", "right", "soon", false}, // eight weeks ahead
		{"2027-06-15", "ali", "right", "soon", false},
		{"2027-06-16", "ali", "right", "soon", true},
		{"2027-06-30", "ali", "right", "soon", true},
		{"2027-07-01", "ali", "right", "late", true},
		{"2027-01-13", "mia", "firstaid", "ok", false},
		{"2027-01-14", "mia", "firstaid", "soon", false},
		{"2027-03-11", "mia", "firstaid", "soon", true},
		{"2027-03-12", "mia", "firstaid", "late", true},
		{"2027-02-01", "ali", "driver", "ok", false},
		{"2027-02-02", "ali", "driver", "soon", false}, // half a year: five days of courses take time
		{"2027-06-28", "tom", "licence", "ok", false},
		{"2027-06-29", "tom", "licence", "soon", false}, // twice a year, seen by the lead
		{"2027-07-14", "tom", "licence", "late", false},
		{"2027-01-13", "tom", "right", "", false}, // who was here before is not picked out
	} {
		o.on(c.on)
		n := o.need(c.who, c.topic)
		if n.State != c.state {
			t.Errorf("%s: %s of %s is %q, not %q (%+v)", c.on, c.topic, c.who, n.State, c.state, n)
		}
		if s := must(o.as("rita").shelf(""))(t); c.state != "" && s.stuck(n) != c.stuck {
			t.Errorf("%s: %s of %s stuck: %v", c.on, c.topic, c.who, !c.stuck)
		}
	}
	o.on("2027-06-20")
	// The person is asked, kindly; the lead only sees what someone may do.
	if w, ok := o.waits("ali", "proof-right"); !ok || !strings.Contains(w.Why.DE, "bevor sie endet") {
		t.Errorf("%+v", w)
	}
	if w, ok := o.waits("rita", "right-"); !ok || w.Do.Op != "remindAbout" || w.Due != day("2027-06-30") {
		t.Errorf("%+v", w)
	}
	// What runs out is one list: papers, trial periods, fixed terms, last days.
	must(o.as("rita").Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Start: day("2027-08-01"), Name: "nina", OwnMail: "nina@example.org", Lead: o.id["lena"]}))(t)
	must(o.as("rita").End(Leaving{Person: o.id["mia"], Last: day("2027-07-31")}))(t)
	ends := func(who string) (out []string) {
		for _, e := range must(o.as(who).Proofs())(t).Ends {
			out = append(out, e.Name+" "+e.Title.DE+" "+e.Day.String())
		}
		return out
	}
	want := []string{"mia Erste Hilfe 2027-03-11", "ali Erlaubnis zu arbeiten 2027-06-30", "tom Führerschein 2027-07-13", "mia Letzter Tag 2027-07-31", "ali Schlüsselzahl 95 für Berufskraftfahrer 2027-08-01", "nina Probezeit 2028-01-31"}
	if got := ends("rita"); !slices.Equal(got, want) {
		t.Errorf("runs out: %q", got)
	}
	if got := ends("lena"); slices.ContainsFunc(got, func(s string) bool { return !strings.Contains(s, "Letzter Tag") && !strings.Contains(s, "Probezeit") }) || len(got) != 2 {
		t.Errorf("a lead sees when papers run out: %q", got)
	}
	lena := must(o.as("lena").Proofs())(t)
	if !strings.HasPrefix(lena.Hidden.DE, "Nicht dabei: ") || !strings.Contains(lena.Hidden.DE, "Bescheinigung vom Gesundheitsamt") || strings.Contains(lena.Hidden.DE, "Führerschein") || must(o.as("rita").Proofs())(t).Hidden.DE != "" {
		t.Errorf("a lead hears what is left out: %+v", lena.Hidden)
	}
	for _, x := range lena.Topics {
		for _, m := range x.People {
			if m.State == "soon" && !m.Seen || x.ID == "right" || x.ID == "hygiene" || x.Sort == "proof" && (!m.Until.IsZero() || m.File != "" || !m.On.IsZero()) {
				t.Errorf("a lead sees %+v", x)
			}
		}
	}
	if h := must(o.as("lena").Holding(o.id["ali"]))(t); len(h.Proofs) != 0 || !slices.Contains(h.May, mayText["driver"]) {
		t.Errorf("a lead sees %+v", h)
	}
	if ok := must(o.as("lena").MayFile("7"))(t); ok {
		t.Error("a lead opens a certificate")
	}
	refused(t, second(o.as("tom").Proofs()), "not-yours")
	refused(t, second(o.as("tom").Holding(o.id["mia"])), "not-yours")
	// Who enters what.
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "licence"})), "show-it")
	refused(t, second(o.as("lena").KeepProof(Proof{Person: o.id["tom"], Kind: "hygiene", Issued: day("2027-06-01")})), "not-yours")
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "hygiene", State: "none"})), "not-yours")
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "firstaid"})), "no-day")
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "firstaid", Issued: day("2028-01-01")})), "ahead")
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "firstaid", Issued: day("2024-01-01")})), "over")
	refused(t, second(o.as("tom").KeepProof(Proof{Kind: "own", Until: day("2028-01-01")})), "no-title")
	// A new one takes the old one's place, and dropping it brings that back.
	n := must(o.as("ali").KeepProof(Proof{Kind: "right", Until: day("2029-06-30")}))(t)
	if x := o.need("ali", "right"); x.State != "ok" || x.Until != day("2029-06-30") {
		t.Errorf("%+v", x)
	}
	refused(t, second(o.as("lena").DropProof(n.ID)), "gone")
	must(o.as("ali").DropProof(n.ID))(t)
	if x := o.need("ali", "right"); x.Until != day("2027-06-30") {
		t.Errorf("%+v", x)
	}
	// Whoever leaves before the permit ends: the immigration office is told
	// within four weeks (section 4a (5) no. 3 AufenthG).
	f := must(o.as("rita").End(Leaving{Person: o.id["ali"], Last: day("2027-06-29")}))(t)
	if !slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Key == "permit" && s.Due == day("2027-07-18") }) {
		t.Errorf("%+v", f.Steps)
	}
	if f := must(o.as("lena").File(o.id["ali"]))(t); slices.ContainsFunc(f.Steps, func(s Step) bool { return s.Key == "permit" }) {
		t.Error("the lead reads of the permit in the plan")
	}
	// And the permit goes four weeks after the job, long before the file.
	o.on("2027-07-27")
	if g := must(o.app().Due())(t); len(g.Rows["proofs"]) != 0 {
		t.Errorf("the permit went too early: %+v", g)
	}
	o.on("2027-07-28")
	if g := must(o.app().Due())(t); len(g.Rows["proofs"]) != 1 {
		t.Errorf("%+v", g)
	}
}

func TestBriefings(t *testing.T) {
	o := newOffice(t)
	hr, lena, tom := o.as("rita"), o.as("lena"), o.as("tom")
	must(hr.ChangePerson(Change{ID: o.id["mia"], Born: ptr(day("2010-02-01"))}))(t)
	must(hr.KeepTrade(TradeIn{Trades: []string{"food"}, Without: []string{"text-equal", "text-hygiene"}}))(t)
	safety, privacy := o.need("tom", "safety"), o.need("tom", "privacy")
	if safety.Sort != "held" || safety.State != "open" || safety.Due != day("2027-02-10") || privacy.Due != day("2027-01-20") {
		t.Errorf("%+v %+v", safety, privacy)
	}
	// Who is new hears it before the first work (section 12 (1) ArbSchG).
	nele := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", Team: "Backstube", Lead: o.id["lena"], Start: day("2027-01-18")}))(t)
	o.id["nele"] = nele.Person.ID
	if n := o.need("nele", "safety"); n.Due != day("2027-01-18") {
		t.Errorf("%+v", n)
	}
	// Her lead hears early what is theirs, that it is the lead's own day off, and
	// not a word of what the payroll lacks. Every step has a name and a state.
	must(hr.AskLeave(Ask{Person: o.id["lena"], Kind: "leave", First: day("2027-01-18")}))(t)
	her := must(lena.File(nele.Person.ID))(t)
	if her.Missing != nil || nele.Missing == nil || her.Says.DE == "" || her.Says.DE != "Nele fängt am Montag, 18. Januar an. Von dir fehlt noch: Den ersten Tag planen (bis 13.1.), „Sicher arbeiten“ durchgehen (vor der ersten Arbeit)." || her.Away == nil || her.Away.DE != "Am ersten Tag bist du nicht da. Bitte jemanden aus dem Team, Nele in Empfang zu nehmen." {
		t.Errorf("%v %+v %+v", her.Missing, her.Says, her.Away)
	}
	for _, s := range her.Steps {
		if s.Title.DE == "" || s.State != "open" || s.Yours != (s.Who == "lead") {
			t.Errorf("%+v", s)
		}
	}
	o.on("2027-01-15")
	her = must(o.as("lena").File(nele.Person.ID))(t)
	if i := slices.IndexFunc(her.Steps, func(s Step) bool { return s.Key == "contract" }); her.Steps[i].State != "open" || her.Steps[i].Due != day("2027-01-18") {
		t.Errorf("the contract is late before the first day: %+v", her.Steps[i])
	}
	if says := her.Says.DE; !strings.Contains(says, "Bei anderen fehlt noch: Vertrag schicken (Personalstelle), ") || !strings.Contains(says, "(überfällig seit 13.1.)") {
		t.Error(says)
	}
	o.on("2027-01-13")
	// Nobody confirms what was not held, or for somebody else.
	refused(t, second(tom.Say(safety.Topic, "")), "not-held")
	refused(t, second(tom.Hold(safety.Topic, []string{o.id["mia"]}, civil.Date{}, false)), "not-yours")
	refused(t, second(lena.Hold(privacy.Topic, []string{o.id["tom"]}, civil.Date{}, false)), "to-read")
	refused(t, second(lena.Hold(safety.Topic, []string{o.id["lena"]}, civil.Date{}, false)), "not-yours")
	must(lena.Hold(safety.Topic, []string{o.id["tom"], o.id["mia"]}, civil.Date{}, false))(t)
	if n := o.need("tom", "safety"); n.State != "said" {
		t.Errorf("%+v", n)
	}
	// A question first: it is open until it is answered.
	must(tom.Say(safety.Topic, "Wo hängt der Feuerlöscher?"))(t)
	if w, ok := o.waits("lena", "asks-"); !ok || !strings.Contains(w.Why.DE, "Feuerlöscher") {
		t.Errorf("%+v", w)
	}
	if err := lena.Cleared(safety.Topic, o.id["tom"]); err != nil {
		t.Fatal(err)
	}
	must(tom.Say(safety.Topic, ""))(t)
	if n := o.need("tom", "safety"); n.Asks != "" {
		t.Errorf("the question is still open: %+v", n)
	}
	must(o.as("mia").Say(safety.Topic, ""))(t)
	for _, c := range []struct{ on, who, state string }{
		{"2027-06-28", "mia", "ok"}, {"2027-06-29", "mia", "soon"}, {"2027-07-14", "mia", "late"}, // under 18 every half year: section 29 (2) JArbSchG
		{"2027-12-29", "tom", "ok"}, {"2027-12-30", "tom", "soon"}, {"2028-01-13", "tom", "soon"}, {"2028-01-14", "tom", "late"},
	} {
		if n := o.on(c.on).need(c.who, "safety"); n.State != c.state {
			t.Errorf("%s %s: %+v", c.on, c.who, n)
		}
	}
	// A new version asks everyone again, the same words nobody.
	o.on("2027-02-01")
	hr, tom = o.as("rita"), o.as("tom")
	must(tom.Say(privacy.Topic, ""))(t)
	was := must(tom.Briefing(privacy.Topic))(t)
	must(hr.KeepBriefing(Give{ID: privacy.Topic, Title: "Datenschutz", Words: was.Words}))(t)
	if n := o.need("tom", "privacy"); n.State != "ok" || n.Title.DE != "Datenschutz" {
		t.Errorf("%+v", n)
	}
	must(hr.KeepBriefing(Give{ID: privacy.Topic, Words: was.Words + "\n\nNeu."}))(t)
	if n := o.need("tom", "privacy"); n.State != "open" || n.Due != day("2027-02-08") {
		t.Errorf("%+v", n)
	}
	if b := must(hr.Briefing(privacy.Topic))(t); len(b.Old) != 1 || b.Old[0].Words != was.Words {
		t.Errorf("%+v", b)
	}
	// A lead gives something to their own people only.
	mine := must(o.as("lena").KeepBriefing(Give{Title: "Backstubenplan", Words: "Um vier geht es los.", Aim: &Aim{Teams: []string{"Büro"}}}))(t)
	if o.need("tom", mine.ID).State != "open" || o.need("rita", mine.ID).State != "" {
		t.Error("a lead's text went to the wrong people")
	}
	refused(t, second(tom.KeepBriefing(Give{Title: "x", Words: "y"})), "not-yours")

	// A rule that starts on a Saturday is read by Friday, by who starts later
	// before the first work, and whoever gave it hears who has it and who not.
	must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Omar Neu", Team: "Backstube", Lead: o.id["lena"], Start: day("2027-02-10")}))(t)
	must(hr.AskLeave(Ask{Person: o.id["ali"], Kind: "leave", First: day("2027-02-02"), Last: day("2027-02-08")}))(t)
	o.on("2027-02-01")
	lena, oven := o.as("lena"), Give{Title: "Der neue Ofen", Words: "Er ist heiß.", Due: ptr(day("2027-02-05"))}
	refused(t, second(lena.KeepBriefing(Give{Title: "x", Words: "y", Due: ptr(day("2027-01-31"))})), "past-due")
	if x := must(lena.Giving(oven))(t); x.DE != "Zum Lesen geben: Der neue Ofen, bis Freitag, 5. Februar" {
		t.Error(x)
	}
	if x := must(lena.Giving(Give{Title: "Ofen", Words: "x"}))(t); x.DE != "Zum Lesen geben: Ofen, bis Montag, 8. Februar" {
		t.Error(x) // a yes shows the day nobody named, too
	}
	b := must(lena.KeepBriefing(oven))(t)
	const who = "Zeit bis Freitag, 5. Februar: ali, mia, Nele und tom. Vor der ersten Arbeit am Mittwoch, 10. Februar: Omar. Ohne Konto, also auf Papier: Nele und Omar. Bis dahin nicht da: ali."
	if x := must(lena.Given(b, oven))(t); x.Says.DE != "Es steht jetzt bei allen auf der Startseite, und eine Mail kommt morgen früh. "+who || x.Words != "" || x.People != nil {
		t.Errorf("%+v", x)
	}
	mails := func(on, to string) (out string) {
		o.on(on)
		for _, x := range must(o.app().Round())(t) {
			if x.To.ID == o.id[to] && x.Page == "/read" && strings.Contains(x.Body.DE, "Ofen") {
				out += x.Body.DE
			}
		}
		return out
	}
	if x := mails("2027-02-02", "mia"); !strings.Contains(x, "- Der neue Ofen (bis Freitag, 5. Februar)") {
		t.Error(x)
	}
	must(o.as("tom").Say(b.ID, ""))(t)
	if mails("2027-02-03", "mia") != "" || mails("2027-02-04", "mia") == "" || mails("2027-02-05", "mia") != "" {
		t.Error("the second mail goes the day before, and only then")
	}
	if x := must(o.as("tom").Briefing(b.ID))(t); x.Says != nil || x.People != nil {
		t.Errorf("a reader saw who has read it: %+v", x)
	}
	if _, ok := o.waits("lena", "unread-"); ok {
		t.Error("the day is not over yet")
	}
	o.on("2027-02-06")
	if x := must(o.as("lena").Briefing(b.ID))(t); len(x.People) != 5 || x.People[4].State != "ok" || !strings.HasPrefix(x.Says.DE, "1 von 5 hat es bestätigt. Überfällig, Zeit war bis Freitag, 5. Februar: ali, mia und Nele. Vor der") {
		t.Error(x.Says)
	}
	if w, ok := o.waits("lena", "unread-"); !ok || w.Title.DE != "Der neue Ofen: noch nicht bestätigt von mia und Nele" {
		t.Errorf("%+v", w)
	}
	// New points of a briefing wait for the next time, unless a day is named.
	hr = o.as("rita")
	points := must(hr.KeepBriefing(Give{ID: safety.Topic, Words: "Neue Punkte."}))(t)
	if x := must(hr.Given(points, Give{ID: safety.Topic, Words: "Neue Punkte."}))(t); o.need("tom", "safety").State != "ok" || !strings.HasPrefix(x.Says.DE, "Gespeichert. Wer es schon gehört hat, hört das Neue beim nächsten Mal.") {
		t.Errorf("%+v", x.Says)
	}
	must(hr.KeepBriefing(Give{ID: safety.Topic, Words: "Noch neuere Punkte.", Due: ptr(day("2027-02-12"))}))(t)
	if n := o.need("tom", "safety"); n.State != "open" || n.Due != day("2027-02-12") {
		t.Errorf("%+v", n)
	}
	if w, ok := o.waits("lena", "hold-"); !ok || !strings.HasPrefix(w.Why.DE, "Bitte bis Freitag, 12. Februar. Die Stichpunkte") {
		t.Errorf("%+v", w)
	}
	refused(t, second(o.as("lena").EndBriefing(privacy.Topic)), "not-yours")
}

// The person first, twice; then who looks after people, and never more than a
// mail a day.
func TestReminders(t *testing.T) {
	o := newOffice(t)
	must(o.app().Round())(t)
	must(o.as("rita").KeepTrade(TradeIn{Trades: []string{"food"}, Without: []string{"text-safety", "text-hygiene", "text-equal"}}))(t)
	got := func(d string) (out []string) {
		t.Helper()
		o.on(d)
		for _, x := range must(o.app().Round())(t) {
			if x.To.ID == o.id["tom"] && !strings.HasPrefix(x.Subject.DE, "Stimmt das so?") {
				out = append(out, x.Subject.DE)
			}
		}
		return out
	}
	const ask, read = "Schick mir ein Foto: Bescheinigung vom Gesundheitsamt", "Bitte lies kurz: Was wir über dich speichern"
	for _, c := range []struct {
		on   string
		want []string
	}{
		{"2027-01-14", []string{read, ask}},
		{"2027-01-15", nil},
		{"2027-01-21", []string{read}}, // the week to read it is over
		{"2027-01-24", []string{ask}},  // three days left
		{"2027-02-02", nil},
	} {
		if l := got(c.on); !slices.Equal(l, c.want) {
			t.Errorf("%s: %q", c.on, l)
		}
	}
	w, ok := o.waits("rita", "stuck-hygiene")
	if !ok || w.Do.Op != "remindAbout" || w.ID != "stuck-hygiene-bescheinigung-vom-gesundheitsamt" {
		t.Fatalf("%+v", w)
	}
	_, err := o.as("lena").Remind("hygiene", o.id["tom"])
	refused(t, err, "not-yours")
	_, err = o.as("tom").Remind("hygiene", o.id["mia"])
	refused(t, err, "not-yours")
	if x := must(o.as("rita").Remind("hygiene", ""))(t); len(x.People) != 4 || x.Says.DE != "" {
		t.Errorf("%+v", x)
	}
	if x := must(o.as("rita").Remind("hygiene", o.id["tom"]))(t); len(x.People) != 0 || x.Says.DE != "tom hat heute schon eine Mail bekommen." {
		t.Errorf("twice on one day: %+v", x)
	}
	// Whoever has no account sends the photo back by mail before the first day, not on it, and reads what to do if there
	// never was a sheet.
	nele := must(o.as("rita").Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", OwnMail: "nele@home.test", Title: "Bäckerin", Team: "Backstube", Start: day("2027-02-08")}))(t).Person.ID
	if x := must(o.as("rita").Remind("hygiene", nele))(t); len(x.Letters) != 1 || x.Letters[0].Answer.ID != o.id["rita"] || !strings.Contains(x.Letters[0].Body.DE, "Antworte vor deinem ersten Tag am Montag, 8. Februar mit dem Foto auf diese Mail, rita bekommt es dann.") ||
		!strings.Contains(x.Letters[0].Body.DE, "frag beim Gesundheitsamt") || !strings.Contains(x.Letters[0].Body.DE, "noch nie eine Belehrung") {
		t.Errorf("%+v", x)
	}
	must(o.as("tom").SaySick(Sick{}))(t)
	o.on("2027-02-03")
	if x := must(o.as("rita").Remind("hygiene", ""))(t); slices.Contains(x.People, "tom") || x.Says.DE != "tom ist heute nicht da." {
		t.Errorf("somebody ill was reminded, or it is not said: %+v", x)
	}
	// Hours are asked for from everyone whose days are open, whatever the law wants of their trade.
	if x := must(o.as("rita").Remind("hours", o.id["mia"]))(t); !slices.Equal(x.People, []string{"mia"}) {
		t.Errorf("nobody asks mia for her hours: %+v", x)
	}
}

func TestThings(t *testing.T) {
	o := newOffice(t)
	hr, lena := o.as("rita"), o.as("lena")
	for _, who := range []string{"tom", "ali"} {
		must(hr.ChangePerson(Change{ID: o.id[who], Title: ptr("Bäcker")}))(t)
	}
	refused(t, second(o.as("tom").HandThings(o.id["tom"], []string{"Tresor"}, civil.Date{})), "not-yours")
	refused(t, second(lena.HandThings(o.id["tom"], []string{" "}, civil.Date{})), "nothing")
	must(lena.HandThings(o.id["tom"], []string{"Schlüssel Backstube", "Schürze"}, civil.Date{}))(t)
	if w, ok := o.waits("tom", "things"); !ok || w.Title.DE != "Hast du das bekommen? Schlüssel Backstube und Schürze" || w.Other[0].In["wrong"] == nil {
		t.Errorf("%+v", w)
	}
	must(o.as("tom").Got("Die Schürze fehlt"))(t)
	if w, ok := o.waits("rita", "wrong-"); !ok || w.Person != o.id["tom"] {
		t.Errorf("%+v", w)
	}
	must(o.as("tom").Got(""))(t)
	if _, ok := o.waits("tom", "things"); ok {
		t.Error("asked again after the yes")
	}
	// The next one with this job is to get the same, on the first day.
	f := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", Title: "Bäcker", Team: "Backstube", Lead: o.id["lena"], Start: day("2027-01-13")}))(t)
	i := slices.IndexFunc(f.Steps, func(s Step) bool { return s.Key == "things" })
	if i < 0 || f.Steps[i].Due != day("2027-01-13") {
		t.Fatalf("%+v", f.Steps)
	}
	w, ok := o.waits("lena", f.Steps[i].ID)
	if !ok || w.Do.Op != "handOutThings" || !slices.Equal(w.Do.In["things"].([]string), []string{"Schlüssel Backstube", "Schürze"}) {
		t.Fatalf("%+v", w)
	}
	must(lena.HandThings(f.Person.ID, w.Do.In["things"].([]string), civil.Date{}))(t)
	if _, ok := o.waits("lena", f.Steps[i].ID); ok {
		t.Error("the step is still open")
	}
	// Whoever leaves brings it back, all with one press.
	must(hr.End(Leaving{Person: o.id["tom"], Last: day("2027-01-31")}))(t)
	o.on("2027-01-31")
	l := must(o.as("lena").Waits())(t)
	i = slices.IndexFunc(l, func(w Wait) bool { return w.Do != nil && w.Do.Op == "takeThingsBack" })
	if i < 0 || !strings.HasSuffix(l[i].Title.DE, "Schlüssel Backstube und Schürze") {
		t.Fatalf("%+v", l)
	}
	must(o.as("lena").BackFrom(o.id["tom"], nil))(t)
	if l := must(o.as("rita").Proofs())(t).Things; len(l) != 1 || l[0].Person != f.Person.ID {
		t.Errorf("%+v", l)
	}
}
