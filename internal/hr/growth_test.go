package hr

import (
	"strings"
	"testing"
)

// In a bakery of five in Berlin: who asks early and with the paper has a right,
// and silence is a yes.
func TestCourse(t *testing.T) {
	o := newOffice(t)
	tom, lena := o.as("tom"), o.as("lena")
	ask := Ask{Kind: "education", First: day("2027-04-19"), Last: day("2027-04-21"), Course: "Rhetorik"}

	l := must(tom.LookAtLeave(ask))(t)
	if l.Study == nil || l.Study.Right || strings.Join(l.Study.Lacks, " ") != "proof" || !strings.Contains(l.Study.Says.DE, "5 Tage im Jahr") || !strings.Contains(l.Study.Says.DE, "Foto") {
		t.Fatalf("only the paper is missing: %+v", l.Study)
	}
	before := must(tom.LeaveOf("", 2027))(t)
	a := must(tom.AskLeave(ask))(t)
	if a.State != "asked" || a.Days != 3 || a.Course == nil || a.Course.Silence {
		t.Fatalf("without the paper no time runs: %+v %+v", a, a.Course)
	}
	if after := must(tom.LeaveOf("", 2027))(t); after != before {
		t.Errorf("it costs no leave: %+v, was %+v", after, before)
	}
	if w := must(tom.waitTalks())(t); len(w) != 1 || w[0].Do.Page != "/leave?course="+a.ID {
		t.Errorf("he is asked for the paper: %+v", w)
	}
	o.on("2027-01-20")
	tom, lena = o.as("tom"), o.as("lena")
	if _, err := lena.ShowCourse(a.ID, 7, ""); code(err) != "gone" {
		t.Errorf("the paper is his to show: %v", err)
	}
	a = must(tom.ShowCourse(a.ID, 7, ""))(t)
	if !a.Course.Silence || a.Course.AnswerBy != day("2027-02-03") {
		t.Errorf("section 4 (3) BiZeitG, from the day the paper is there: %+v", a.Course)
	}
	for who, want := range map[string]bool{"tom": true, "lena": true, "rita": true, "ali": false} {
		if ok := must(o.as(who).MayFile("7"))(t); ok != want {
			t.Errorf("%s and the paper: %v", who, ok)
		}
	}
	w := must(lena.waitLeave())(t)
	if len(w) != 1 || !strings.Contains(w[0].Why.DE, "hat tom ein Recht") || !strings.Contains(w[0].Why.DE, "3. Februar 2027 gilt es als Ja") || w[0].Do.In["yes"] != true {
		t.Errorf("Lena reads what the law says: %+v", w)
	}
	if n := len(must(o.app().Round())(t)); n == 0 {
		t.Error("Lena is reminded")
	}

	// Nobody answers: on the day after it is a yes, and a no comes too late.
	o.on("2027-02-04")
	if _, err := o.as("lena").DecideLeave(a.ID, false, "Zu viel los."); code(err) != "too-late" {
		t.Errorf("section 4 (3) BiZeitG: %v", err)
	}
	must(o.app().Round())(t)
	if a = must(o.as("tom").absence(a.ID))(t); a.State != "yes" || a.DecidedBy != "rule" {
		t.Errorf("silence is a yes: %+v", a)
	}

	// Three days are used, and this year's and next year's five are what there is.
	l = must(o.as("tom").LookAtLeave(Ask{Kind: "education", First: day("2027-06-07"), Last: day("2027-06-18"), File: 8}))(t)
	if strings.Join(l.Study.Lacks, " ") != "few" || !strings.Contains(l.Study.Says.DE, "sind noch 2 Tage frei") {
		t.Errorf("ten days are too many: %+v", l.Study)
	}
	// A small company gives a tenth of all days: two and a half of 25, so Ali's
	// wish is no right this year.
	if l = must(o.as("ali").LookAtLeave(Ask{Kind: "education", First: day("2027-06-07"), File: 8}))(t); strings.Join(l.Study.Lacks, " ") != "full" {
		t.Errorf("section 4 (4) BiZeitG: %+v", l.Study)
	}

	// In Bavaria the way does not show, and who asks hears of another one.
	hr := o.as("rita")
	s := must(hr.Settings())(t)
	s.Region = "BY"
	must(hr.KeepSettings(s))(t)
	if r := must(hr.Rules())(t); r.Study != "" {
		t.Errorf("Bavaria: %q", r.Study)
	}
	if _, err := o.as("ali").LookAtLeave(Ask{Kind: "education", First: day("2027-06-07")}); code(err) != "no-study" {
		t.Errorf("Bavaria: %v", err)
	}

	// Three years after the year the paper goes, with the course.
	o.on("2031-01-02")
	if g := must(o.app().Due())(t); len(g.Rows["courses"]) != 1 || len(g.Files) != 1 || g.Files[0] != "7" {
		t.Errorf("it forgets: %+v", g)
	}
}

// talkFor is whose yearly talk waits on somebody's start page.
func talkFor(t *testing.T, d *Do) (id string, w Wait) {
	t.Helper()
	for _, w := range must(d.waitTalks())(t) {
		if id, ok := strings.CutPrefix(w.ID, "talk-"); ok {
			return id, w
		}
	}
	return "", w
}

// The rule finds a quiet time: not in the first months, not while somebody is
// away, one a week for each lead, and a day both are here.
func TestWhenToTalk(t *testing.T) {
	o := newOffice(t).on("2027-02-15") // a Monday, five weeks after the app came
	if id, w := talkFor(t, o.as("lena")); id != o.id["tom"] || w.Do.In["day"] != day("2027-02-23") || w.Title.DE != "Zeit für ein Gespräch mit tom" {
		t.Fatalf("Tom has been here longest, on Tuesday in a week: %+v", w)
	}
	if id, _ := talkFor(t, o.as("rita")); id != o.id["lena"] {
		t.Errorf("Rita talks with Lena, and nobody with Rita: %s", id)
	}
	if l := must(o.as("tom").waitTalks())(t); len(l) != 0 {
		t.Errorf("Tom hears nothing before: %+v", l)
	}

	// Sick or away: not now, and not said why. Ali is next.
	must(o.as("tom").SaySick(Sick{First: day("2027-02-15")}))(t)
	must(o.as("ali").AskLeave(Ask{Kind: "leave", First: day("2027-02-22"), Last: day("2027-02-26")}))(t)
	if id, w := talkFor(t, o.as("lena")); id != o.id["ali"] || w.Do.In["day"] != day("2027-03-02") {
		t.Errorf("Ali, after his leave: %+v", w)
	}
	a := must(o.as("lena").ProposeTalk(NewTalk{Person: o.id["ali"], Yearly: true}))(t)
	if a.Day != day("2027-03-02") {
		t.Errorf("the same day without naming it: %+v", a)
	}
	if id, _ := talkFor(t, o.as("lena")); id != "" {
		t.Errorf("one a week: %s", id)
	}
	o.on("2027-02-22")
	if id, w := talkFor(t, o.as("lena")); id != o.id["mia"] || w.Do.In["day"] != day("2027-03-09") {
		t.Errorf("Mia, and not in the week of Ali: %+v", w)
	}
	must(0, o.as("lena").PutOff("talk-"+o.id["mia"]))(t)
	if id, _ := talkFor(t, o.as("lena")); id != "" {
		t.Errorf("put off: %s", id)
	}

	// The first months, the time right after the app came, and the switch.
	if id, _ := talkFor(t, o.on("2027-02-01").as("rita")); id != "" {
		t.Errorf("three weeks after the app came: %s", id)
	}
	hr := o.on("2027-02-22").as("rita")
	s := must(hr.Settings())(t)
	s.Talks = false
	must(hr.KeepSettings(s))(t)
	if id, _ := talkFor(t, hr); id != "" {
		t.Errorf("turned off: %s", id)
	}
	if _, err := hr.ProposeTalk(NewTalk{Person: o.id["lena"], Yearly: true}); code(err) != "talks-off" {
		t.Errorf("nor by hand: %v", err)
	}
}

// Called off is called off for four weeks, and who leads somebody no more
// reads nothing new about them, though the talk they had set is still there.
func TestTalkThatWillNotBe(t *testing.T) {
	o := newOffice(t).on("2027-02-15")
	tom, none, ali := o.id["tom"], "", o.id["ali"]
	a := must(o.as("lena").ProposeTalk(NewTalk{Person: tom, Yearly: true}))(t)
	must(o.as("lena").DropTalk(a.ID))(t)
	if id, _ := talkFor(t, o.as("lena")); id != tom {
		t.Errorf("undone, so it is asked again: %s", id)
	}
	a = must(o.as("lena").ProposeTalk(NewTalk{Person: tom, Yearly: true}))(t)
	must(o.as("tom").DropTalk(a.ID))(t)
	if _, err := o.as("lena").OneTalk(a.ID); code(err) != "gone" {
		t.Errorf("called off: %v", err)
	}
	must(o.on("2027-03-08").app().Round())(t)
	if id, _ := talkFor(t, o.as("lena")); id == tom {
		t.Error("asked again after three weeks")
	}
	must(o.on("2027-03-17").app().Round())(t)
	if id, _ := talkFor(t, o.as("lena")); id != tom {
		t.Errorf("four weeks later it is time: %s", id)
	}

	a = must(o.as("lena").ProposeTalk(NewTalk{Person: tom, Day: day("2027-03-24"), Yearly: true}))(t)
	if x := must(o.as("lena").OneTalk(a.ID))(t); len(x.Facts) == 0 {
		t.Error("she leads him: the facts are there")
	}
	for _, next := range []*string{&none, &ali} {
		must(o.as("rita").ChangePerson(Change{ID: tom, Lead: next}))(t)
		for _, who := range []string{"lena", "tom"} {
			if x := must(o.as(who).OneTalk(a.ID))(t); len(x.Facts) != 0 {
				t.Errorf("Lena leads him no more, %s reads %+v", who, x.Facts)
			}
		}
	}
	// What she promised goes on to who leads him now, and says whose word it was.
	must(o.on("2027-03-24").as("lena").KeepAgreements(a.ID, []Point{{Words: "Lena fragt nach dem Ofen", Who: "lead", Day: day("2027-03-26")}}))(t)
	must(o.as("tom").ConfirmAgreements(a.ID))(t)
	if w := must(o.as("ali").waitTalks())(t); len(w) != 1 || !strings.Contains(w[0].Why.DE, "hat lena bis zum 26. März 2027 zugesagt. Du leitest tom jetzt") {
		t.Errorf("Ali has it now: %+v", w)
	}
	if s := asJSON(must(o.app().Round())(t)); !strings.Contains(s, "das hat lena tom zugesagt") {
		t.Errorf("and his mail says so: %s", s)
	}
}

// A talk that is not the yearly one has a time, says what it is about and stays
// out of what is counted once a year. A thought for that one can be kept before
// there is a day.
func TestAnotherTalk(t *testing.T) {
	o := newOffice(t).on("2027-02-15")
	tom := o.id["tom"]
	l := must(o.as("tom").Talks(""))(t)
	if l.Next != day("2027-02-10") || l.Due == nil || l.Due.DE != "Das jährliche Gespräch ist jetzt dran. lena kann jederzeit einen Tag vorschlagen. Du kannst auch selbst danach fragen." {
		t.Errorf("when the next one is: %+v %+v", l.Next, l.Due)
	}
	x := must(o.as("tom").ThinkAhead("", Thoughts{Next: "Mehr Verantwortung"}))(t)
	if x.State != "ahead" || !strings.Contains(x.Says.DE, "Das liest nur du") {
		t.Errorf("kept for later: %+v", x)
	}
	must(o.as("lena").ThinkAhead(tom, Thoughts{Well: "Das Brot", Shared: true}))(t)
	if _, err := o.as("rita").ThinkAhead(tom, Thoughts{Well: "x"}); code(err) != "not-with-them" {
		t.Errorf("Rita has no part in it: %v", err)
	}

	// He asked, she names a day: that is one talk. At an hour, and about something.
	asked := must(o.as("tom").AskForTalk(""))(t)
	a := must(o.as("lena").ProposeTalk(NewTalk{Person: tom, Day: day("2027-03-02"), At: 14 * 60, About: "der neue Ofen"}))(t)
	if a.ID != asked.ID || a.Yearly || a.When().DE != "am Dienstag, 2. März um 14:00 Uhr" {
		t.Errorf("a talk at two: %+v", a)
	}
	if y := must(o.as("tom").MoveTalk(a.ID, day("2027-03-03"), 0))(t); y.At != 14*60 || y.Day != day("2027-03-03") {
		t.Errorf("another day, the same hour: %+v", y)
	}
	if s := asJSON(must(o.on("2027-03-02").app().Round())(t)); strings.Count(s, "morgen um 14:00 Uhr sprecht ihr") != 2 {
		t.Errorf("the day before: %s", s)
	}
	for who, want := range map[string]string{"ali": "not-yours", "mia": "not-yours"} {
		if _, err := o.as(who).ProposeTalk(NewTalk{Person: tom}); code(err) != want {
			t.Errorf("%s: %v", who, err)
		}
	}
	if _, err := o.as("rita").ProposeTalk(NewTalk{Person: tom}); code(err) != "not-with-them" { // who looks after people is asked, and does not ask
		t.Error(err)
	}
	if l := must(o.as("lena").Talks(tom))(t); !l.Last.IsZero() || len(l.Now) != 1 || l.Ahead == nil || l.Ahead.Well != "Das Brot" {
		t.Errorf("it is not the yearly one, and Rita's is not Lena's: %+v", l)
	}

	// The yearly one goes beside it and has what both noted. Called off, each keeps their own.
	y := must(o.as("lena").ProposeTalk(NewTalk{Person: tom, Yearly: true, Day: day("2027-03-10")}))(t)
	mine := must(o.as("tom").OneTalk(y.ID))(t)
	if mine.Mine == nil || mine.Mine.Next != "Mehr Verantwortung" || mine.Theirs == nil || mine.Theirs.Well != "Das Brot" {
		t.Errorf("what was noted before: %+v %+v", mine.Mine, mine.Theirs)
	}
	if s := asJSON(must(o.as("lena").OneTalk(y.ID))(t)); strings.Contains(s, "Verantwortung") {
		t.Errorf("Lena reads what he keeps: %s", s)
	}
	must(o.as("lena").DropTalk(y.ID))(t)
	if l := must(o.as("tom").Talks(""))(t); l.Ahead == nil || l.Ahead.Next != "Mehr Verantwortung" || !l.Next.Before(day("2027-03-02")) {
		t.Errorf("for the next one: %+v", l.Ahead)
	}

	// Written down before the day: the answer says that the day is off.
	k := must(o.as("lena").KeepAgreements(a.ID, []Point{{Words: "Tom macht den Lehrgang", Who: "person"}}))(t)
	if k.Says == nil || !strings.Contains(k.Says.DE, "der Termin am Mittwoch, 3. März entfällt") || k.At != 0 {
		t.Errorf("the date is gone without a word: %+v", k.Says)
	}
	must(o.on("2028-06-05").app().Due())(t)
	if n, _, _ := one(o.as("rita"), count, `SELECT count(*) FROM x_ahead`); n != 0 {
		t.Errorf("fifteen months later %d thoughts are still kept", n)
	}
}

// One talk from the first word to the next year, and who reads what of it.
func TestTalk(t *testing.T) {
	o := newOffice(t).on("2027-02-15")
	id := o.id["tom"]
	talk := must(o.as("lena").ProposeTalk(NewTalk{Person: id, Day: day("2027-02-24"), Yearly: true}))(t)
	if _, err := o.as("lena").ProposeTalk(NewTalk{Person: id, Day: day("2027-02-25"), Yearly: true}); code(err) != "one-already" {
		t.Errorf("one at a time: %v", err)
	}
	for who, want := range map[string]string{"rita": "not-with-them", "ali": "not-yours"} {
		if _, err := o.as(who).ProposeTalk(NewTalk{Person: id, Day: day("2027-02-25"), Yearly: true}); code(err) != want {
			t.Errorf("%s: %v", who, err)
		}
	}
	if w := must(o.on("2027-02-18").as("tom").waitTalks())(t); len(w) != 1 || !strings.Contains(w[0].Title.DE, "Mittwoch, 24. Februar") {
		t.Errorf("Tom thinks about it before: %+v", w)
	}
	must(o.as("tom").KeepThoughts(talk.ID, Thoughts{Well: "Das Brot.", Change: "NUR-FUER-MICH"}))(t)
	must(o.as("lena").KeepThoughts(talk.ID, Thoughts{Next: "Eine Lehrprobe?", Shared: true}))(t)
	if x := must(o.as("lena").OneTalk(talk.ID))(t); x.Theirs != nil || x.Mine == nil {
		t.Errorf("his own notes stay his: %+v", x.Theirs)
	}
	x := must(o.as("tom").OneTalk(talk.ID))(t)
	if x.Theirs == nil || x.Theirs.Next != "Eine Lehrprobe?" || x.Mine.Change != "NUR-FUER-MICH" {
		t.Errorf("Lena lets him read hers: %+v", x)
	}
	y := must(o.as("lena").OneTalk(talk.ID))(t)
	if len(x.Facts) == 0 || asJSON(x.Facts) != asJSON(y.Facts) {
		t.Errorf("both see the same facts: %+v and %+v", x.Facts, y.Facts)
	}
	if s := asJSON(x.Facts); strings.Contains(s, "krank") || strings.Contains(s, "sick") || strings.Contains(s, "3.200") {
		t.Errorf("no sick days, no pay for a lead: %s", s)
	}
	if n := len(must(o.on("2027-02-23").app().Round())(t)); n < 2 {
		t.Errorf("both hear of it the day before: %d", n)
	}

	// After it: Lena writes it down, Tom adds something, Lena agrees to that.
	o.on("2027-02-25")
	if w := must(o.as("lena").waitTalks())(t); len(w) != 1 || !strings.HasPrefix(w[0].Title.DE, "Wie war") {
		t.Errorf("Lena is asked how it was: %+v", w)
	}
	points := []Point{{Words: "Tom zeigt Mia die Brezeln", Who: "person", Day: day("2027-03-31")}, {Words: "SAGE-ICH-NUR-DIR", Who: "lead"}}
	must(o.as("lena").KeepAgreements(talk.ID, points))(t)
	if _, err := o.as("lena").ConfirmAgreements(talk.ID); code(err) != "not-your-turn" {
		t.Errorf("nobody agrees with themselves: %v", err)
	}
	if l := must(o.as("rita").Talks(id))(t); len(l.Open) != 0 || !l.Last.IsZero() {
		t.Errorf("it does not count yet: %+v", l)
	}
	points = append(points, Point{Words: "KURS-VON-DER-FIRMA", Who: "company"})
	must(o.as("tom").KeepAgreements(talk.ID, points))(t)
	done := must(o.as("lena").ConfirmAgreements(talk.ID))(t)
	if done.State != "done" || len(done.Points) != 3 {
		t.Errorf("agreed: %+v", done)
	}
	if _, err := o.as("tom").KeepAgreements(talk.ID, nil); code(err) != "agreed" {
		t.Errorf("nobody changes it alone: %v", err)
	}

	// Who looks after people reads the day and what the company is to do.
	l := must(o.as("rita").Talks(id))(t)
	if s := asJSON(l); l.Last != day("2027-02-24") || len(l.Before)+len(l.Now) != 0 || len(l.Open) != 1 || strings.Contains(s, "SAGE-ICH") || strings.Contains(s, "NUR-FUER-MICH") {
		t.Errorf("Rita reads %s", s)
	}
	if _, err := o.as("rita").OneTalk(talk.ID); code(err) != "gone" {
		t.Errorf("Rita and the talk itself: %v", err)
	}
	if w := must(o.as("rita").waitTalks())(t); !strings.Contains(asJSON(w), "KURS-VON-DER-FIRMA") {
		t.Errorf("the company has something to do: %+v", w)
	}
	if _, err := o.as("rita").TickAgreement(done.Points[1].ID, true); code(err) != "gone" {
		t.Errorf("Rita ticks what is not hers: %v", err)
	}
	must(o.as("rita").TickAgreement(done.Points[2].ID, true))(t)
	for who, d := range map[string]*Do{"rita": o.as("rita"), "tom": o.as("tom")} {
		k := must(d.Take(id, "de"))(t)
		all := ""
		for i := range k.Parts() {
			all += asJSON(must(k.Read(d, i, id))(t))
		}
		if own := who == "tom"; strings.Contains(all, "SAGE-ICH") != own || strings.Contains(all, "NUR-FUER-MICH") != own || !strings.Contains(all, "KURS-VON-DER-FIRMA") {
			t.Errorf("what %s takes along of Tom's talks", who)
		}
	}

	// The day before it is due it comes back to whom it belongs, with a mail.
	o.on("2027-03-30")
	if w := must(o.as("tom").waitTalks())(t); len(w) != 1 || !strings.Contains(w[0].Why.DE, "Brezeln") || w[0].Do.Op != "tickAgreement" {
		t.Errorf("Tom is reminded: %+v", w)
	}
	if w := must(o.as("lena").waitTalks())(t); strings.Contains(asJSON(w), "Brezeln") {
		t.Errorf("and only he: %+v", w)
	}
	if s := asJSON(must(o.app().Round())(t)); !strings.Contains(s, "Brezeln") {
		t.Error("no mail about it")
	}

	// Ali leads Tom now: he reads what is open, and Lena nothing any more.
	ali := o.id["ali"]
	must(o.as("rita").ChangePerson(Change{ID: id, Lead: &ali}))(t)
	l = must(o.as("ali").Talks(id))(t)
	if s := asJSON(l); len(l.Open) != 2 || len(l.Before) != 0 || strings.Contains(s, "NUR-FUER-MICH") || strings.Contains(s, "KURS") {
		t.Errorf("Ali reads %s", s)
	}
	if _, err := o.as("lena").OneTalk(talk.ID); code(err) != "gone" {
		t.Errorf("Lena leads him no more: %v", err)
	}
	if l := must(o.as("tom").Talks(""))(t); len(l.Before) != 1 || len(l.Before[0].Points) != 3 || l.Next != day("2028-02-24") || !strings.Contains(l.Due.DE, "um den 24. Februar 2028 an. ali bekommt") {
		t.Errorf("Tom keeps all of it, and knows when the next one is: %+v %+v", l, l.Due)
	}

	// A year later the thoughts are gone, three years after the year the rest.
	left := func(table string) int {
		n, _, err := one(o.as("rita"), count, `SELECT count(*) FROM `+table)
		return must(n, err)(t)
	}
	must(o.on("2028-02-25").app().Due())(t)
	if left("x_thoughts") != 0 || left("x_talks") != 1 {
		t.Errorf("after a year: %d thoughts, %d talks", left("x_thoughts"), left("x_talks"))
	}
	must(o.on("2030-12-31").app().Due())(t)
	if left("x_talks") != 1 {
		t.Error("too early")
	}
	must(o.on("2031-01-01").app().Due())(t)
	if left("x_talks") != 0 || left("x_agreements") != 0 {
		t.Error("three years after the year it goes")
	}
}

// Anyone may ask for a talk, with who leads them or who looks after people,
// and nobody else learns of it.
func TestAskForTalk(t *testing.T) {
	o := newOffice(t)
	l := must(o.as("tom").Talks(""))(t)
	if len(l.Ask) != 2 || l.Ask[0].ID != o.id["lena"] || l.Ask[1].ID != o.id["rita"] || !strings.Contains(l.Says.DE, "rita sieht nur") {
		t.Fatalf("whom Tom may ask: %+v", l)
	}
	if _, err := o.as("tom").AskForTalk(o.id["ali"]); code(err) != "whom" {
		t.Errorf("Ali: %v", err)
	}
	a := must(o.as("tom").AskForTalk(o.id["rita"]))(t)
	w := must(o.as("rita").waitTalks())(t)
	if len(w) != 1 || w[0].Title.DE != "tom möchte mit dir sprechen" || w[0].Do.In["day"] != day("2027-01-14") {
		t.Fatalf("Rita gets a day to propose: %+v", w)
	}
	if s := asJSON(must(o.as("lena").Talks(o.id["tom"]))(t)); strings.Contains(s, a.ID) || len(must(o.as("lena").waitTalks())(t)) != 0 {
		t.Errorf("Lena learns nothing of it: %s", s)
	}
	must(o.as("rita").MoveTalk(a.ID, day("2027-01-14"), 0))(t)
	b := must(o.as("tom").AskForTalk(""))(t)
	if s := asJSON(must(o.as("rita").Talks(o.id["tom"]))(t)); strings.Contains(s, b.ID) {
		t.Errorf("nor Rita of the one with Lena: %s", s)
	}
	must(o.as("tom").DropTalk(b.ID))(t)
	// Two weeks after it closes by itself, and it is no yearly talk.
	must(o.on("2027-01-29").app().Round())(t)
	l = must(o.as("tom").Talks(""))(t)
	if len(l.Now) != 0 || len(l.Before) != 1 || !l.Last.IsZero() {
		t.Errorf("it is over: %+v", l)
	}
}

func TestByWhen(t *testing.T) {
	for s, want := range map[string]string{
		"Tom übernimmt bis zum 31.3. die Brezeln": "2027-03-31", "bis 5.1.": "2028-01-05", "am 12.04.2028": "2028-04-12", "Der Kurs ist im März": "2027-03-31", "bis Ende April": "2027-04-30",
		"Mitte Mai reden wir wieder": "2027-05-15", "Anfang Juni": "2027-06-10", "ab September 32 Stunden": "2027-09-01", "in zwei Wochen": "2027-01-27", "in drei Monaten": "2027-04-13", "nächste Woche": "2027-01-22", "bis Jahresende": "2027-12-31",
		"by the end of March": "2027-03-31", "in two weeks": "2027-01-27", "You may ask": "", "Tom zeigt Mia die 3 Brezeln": "", "bis Januar 2028": "2028-01-31",
	} {
		if got := ByWhen(s, day("2027-01-13")); got.String() != want {
			t.Errorf("%s: %s, want %s", s, got, want)
		}
	}
}
