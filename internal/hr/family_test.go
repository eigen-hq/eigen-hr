package hr

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

func span(from, to string) civil.Span { return civil.Span{From: day(from), To: day(to)} }

// on moves the clock to a morning.
func (o *office) on(s string) *office {
	o.at = day(s).Time().Add(10 * time.Hour)
	return o
}

// away are someone's days off as whoever asks reads them.
func away(t *testing.T, d *Do, person string) (out []string) {
	t.Helper()
	for _, a := range must(d.File(person))(t).Absences {
		out = append(out, a.Kind+" "+a.First.String()+" "+a.Last.String()+" "+a.State)
	}
	slices.Sort(out)
	return out
}

func todo(t *testing.T, d *Do) (out []string) {
	t.Helper()
	for _, w := range must(d.waitFamily())(t) {
		op := ""
		if w.Do != nil {
			op = w.Do.Op
		}
		out = append(out, w.Kind+": "+w.Title.DE+" ("+op+")")
	}
	return out
}

func inDE(l []Text) (out string) {
	for _, x := range l {
		out += x.DE + "\n"
	}
	return out
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\ngot  %q\nwant %q", what, got, want)
	}
}

func TestAChildComes(t *testing.T) {
	o := newOffice(t)
	mia, lena, rita := o.as("mia"), o.as("lena"), o.as("rita")
	id := o.id["mia"]
	must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-05-17"), Last: day("2027-05-28")}))(t)

	if _, err := mia.TellChild(TellChild{Role: "mother"}); code(err) != "due" {
		t.Errorf("the day is missing: %v", err)
	}
	// She may look first, and nobody learns of it.
	changed := func() int {
		return must(func() (int, error) { n, _, err := one(mia, count, `SELECT total_changes()`); return n, err }())(t)
	}
	was := changed()
	see := must(mia.LookAtChild(day("2027-07-01"), "mother"))(t)
	says := inDE(see.Says)
	if *see.Rests != span("2027-05-20", "2027-08-26") || see.SafeTo != day("2027-11-01") || see.ParentalBy != day("2027-07-08") || see.TellBy != day("2027-01-13") ||
		!strings.Contains(says, "Vom 20. Mai 2027 bis zum 26. August 2027 bist du im Mutterschutz") || !strings.Contains(says, "innerhalb von zwei Wochen") || !strings.Contains(says, "niemand erfährt") {
		t.Errorf("only for her: %+v\n%s", see, says)
	}
	if x := must(mia.LookAtChild(day("2027-10-01"), "mother"))(t); x.TellBy != day("2027-03-19") {
		t.Errorf("twelve weeks: %s", x.TellBy)
	}
	k0 := must(mia.LookAtParental(ParentalAsk{Born: day("2027-07-01"), Role: "mother", Sections: []Section{{To: day("2028-06-30")}}}))(t)
	if k0.Sections[0].Span != span("2027-08-27", "2028-06-30") {
		t.Errorf("parental leave of a child ahead: %+v", k0)
	}
	if _, err := mia.TakeParental(ParentalAsk{Born: day("2027-07-01"), Sections: []Section{{To: day("2028-06-30")}}}); code(err) != "not-told" {
		t.Errorf("to take it the child has to be told of: %v", err)
	}
	if n := changed(); n != was || len(todo(t, rita)) != 0 {
		t.Errorf("a look wrote %d rows", n-was)
	}
	x := must(mia.TellChild(TellChild{Role: "mother", Due: day("2027-07-01")}))(t)
	if *x.Rests != span("2027-05-20", "2027-08-26") || x.SafeTo != day("2027-11-01") || x.ParentalBy != day("2027-07-08") || !x.News || x.ToLead {
		t.Errorf("sections 3 and 17 MuSchG: %+v rests %v", x, *x.Rests)
	}
	same(t, "her leave ends where the protection begins", away(t, mia, id), "leave 2027-05-17 2027-05-19 yes", "maternity 2027-05-20 2027-08-26 yes")
	same(t, "nobody told Lena", away(t, lena, id), "leave 2027-05-17 2027-05-28 yes")
	for _, who := range []*Do{lena, o.as("tom")} {
		if l := must(who.Calendar(span("2027-05-01", "2027-09-30")))(t); len(l) != 1 || l[0].Last != day("2027-05-28") {
			t.Errorf("nor does the calendar say so to %s: %+v", who.By.Name, l)
		}
	}
	if l := must(rita.Calendar(span("2027-05-01", "2027-09-30")))(t); len(l) != 2 {
		t.Errorf("Rita sees the days: %+v", l)
	}
	same(t, "what is up at once", todo(t, rita), "family: mia: Der Behörde Bescheid sagen (draftFamilyLetter)", "family: mia: Arbeitsplatz prüfen, Gespräch anbieten (draftFamilyLetter)")
	if l := must(rita.FamilyLetter(id, "authority", ""))(t); l.Kind != "office" || !strings.Contains(l.Words, "§ 27") || !strings.Contains(l.Words, "vom 20.05.2027 bis voraussichtlich 26.08.2027") || !strings.Contains(l.Words, "________________") {
		t.Errorf("the notice to the authority: %s", l.Words)
	}
	// Where it goes: Berlin has one office, and a town no list names is asked about.
	for _, x := range []struct{ region, town, pick, has string }{{"BE", "10999 Berlin", "", "Turmstraße 21\n10559 Berlin"}, {"NW", "50667 Köln", "", "Zeughausstraße"}, {"NI", "49377 Vechta", "", "An die Behörde"}, {"NI", "49377 Vechta", "Staatliches Gewerbeaufsichtsamt Oldenburg", "26122 Oldenburg"}} {
		s := must(rita.Settings())(t)
		s.Region, s.Town = civil.State(x.region), x.town
		must(rita.KeepSettings(s))(t)
		l := must(rita.FamilyLetter(id, "authority", x.pick))(t)
		if at := must(rita.Safety(l))(t); !strings.Contains(l.Words, x.has) || (len(at.Offices) > 0) != strings.Contains(l.Words, "An die Behörde") || (at.Online != "") != (x.region == "NW") {
			t.Errorf("%s %q: %+v %.200s", x.town, x.pick, at, l.Words)
		}
	}

	// The company cannot give notice, she can.
	if _, err := rita.LookAtLeaving(Leaving{Person: id, By: law.Company}); code(err) != "protected" {
		t.Errorf("section 17 MuSchG: %v", err)
	}
	must(rita.LookAtLeaving(Leaving{Person: id, By: law.Company, Allowed: true}))(t)
	must(mia.LookAtLeaving(Leaving{Person: id, By: "person"}))(t)
	if _, err := lena.LookAtLeaving(Leaving{Person: id, By: law.Company}); code(err) != "not-yours" {
		t.Errorf("a no would tell Lena why: %v", err)
	}

	// Another expected day, and she wants to work a little longer.
	must(0, rita.StepsDone(id, "payroll"))(t)
	if x := must(mia.TellChild(TellChild{Due: day("2027-06-24")}))(t); x.Before != day("2027-07-01") ||
		x.Says.DE != "Erwartet ist das Kind jetzt am 24. Juni 2027, bisher stand hier der 1. Juli 2027. Der Mutterschutz geht vom 13. Mai 2027 bis zum 19. August 2027, bisher war es vom 20. Mai 2027 bis zum 26. August 2027." {
		t.Errorf("what moved: %v %s", x.Before, x.Says.DE)
	}
	if n, _, _ := one(rita, count, `SELECT count(*) FROM papers p, steps s WHERE p.person = ?1 AND p.terms = 'family/authority' AND p.words LIKE '%24.06.2027%vom 13.05.2027 bis voraussichtlich 19.08.2027%' AND s.person = ?1 AND s.key = 'payroll' AND s.done = ''`, id); n != 1 {
		t.Error("the draft has the old days, or nobody tells the payroll office of the new ones")
	}
	if x := must(rita.TellChild(TellChild{Person: id, Due: day("2027-06-24")}))(t); x.Says.DE != "" || !x.Before.IsZero() {
		t.Errorf("nothing moved: %+v", x)
	}
	must(mia.TellChild(TellChild{WorksTo: ptr(day("2027-05-21")), LeadKnows: ptr(true)}))(t)
	same(t, "the days moved, the leave came back", away(t, lena, id), "leave 2027-05-17 2027-05-21 yes", "maternity 2027-05-22 2027-08-19 yes")

	// Parental leave right after the protection, for the first year.
	k := must(mia.TakeParental(ParentalAsk{Sections: []Section{{To: day("2028-06-23")}}}))(t)
	if s := k.Sections[0]; s.Span != span("2027-08-20", "2028-06-23") || s.Holds != s.From || len(k.Wishes) != 0 || k.Binds != day("2029-06-23") || k.Back != day("2028-06-26") {
		t.Errorf("section 16 BEEG: %+v", k)
	}

	if x := must(mia.TellChild(TellChild{Due: day("2027-06-26")}))(t); !strings.HasSuffix(x.Says.DE, " Die Elternzeit rückt mit, auf den 22. August 2027.") || (must(mia.parentalOf(id))(t))[0] != span("2027-08-22", "2028-06-25") {
		t.Errorf("the parental leave moves with the day: %s %v", x.Says.DE, must(mia.parentalOf(id))(t))
	}
	must(mia.TellChild(TellChild{Due: day("2027-06-24")}))(t)

	// It comes two weeks early, and those days are not lost.
	o.on("2027-06-10")
	mia, rita, lena = o.as("mia"), o.as("rita"), o.as("lena")
	b := must(mia.ChildBorn(Birth{}))(t)
	if b.Rests.To != day("2027-08-19") || b.Born != day("2027-06-10") {
		t.Errorf("eight weeks and what was missing before: %+v", *b.Rests)
	}
	same(t, "everything moved along", away(t, mia, id), "leave 2027-05-17 2027-05-21 yes", "maternity 2027-05-22 2027-08-19 yes", "parental 2027-08-20 2028-06-09 yes")
	if b = must(mia.ChildBorn(Birth{Longer: ptr(true)}))(t); b.Rests.To != day("2027-09-16") || b.News {
		t.Errorf("twelve weeks: %+v", *b.Rests)
	}
	same(t, "Lena reads that Mia is away", away(t, lena, id), "away 2027-09-17 2028-06-09 yes", "leave 2027-05-17 2027-05-21 yes", "maternity 2027-05-22 2027-09-16 yes")
	paper, _, _ := one(rita, text, `SELECT words FROM papers WHERE terms = 'family/certificate'`)
	if !strings.Contains(paper, "vom 17.09.2027 bis zum 09.06.2028") || !strings.Contains(paper, "geboren am 10.06.2027") {
		t.Errorf("the certificate follows: %s", paper)
	}
	same(t, "the payroll office", todo(t, rita), "family: mia: Dem Lohnbüro die Geburt melden (tellPayrollOfChild)", "family: mia: Elternzeit bescheinigen (sendPaper)")

	// Six weeks before the return both sides hear of it.
	o.on("2028-04-28")
	same(t, "Lena", todo(t, o.as("lena")), "away: mia: Vertretung planen (tickStep)", "away: mia: Über die Rückkehr sprechen (tickStep)")
	same(t, "Mia", todo(t, o.as("mia")), "family: Bald bist du wieder da ()")
	if _, err := o.as("mia").CancelAbsence(Back{ID: must(o.as("mia").File(id))(t).Absences[0].ID}); code(err) != "parental-binds" {
		t.Errorf("section 16 (3) BEEG: %v", err)
	}
	w := must(o.as("mia").MoveReturn("", day("2028-05-15")))(t)
	if _, err := o.as("lena").DecideWish(w.ID, true, ""); code(err) != "not-yours" {
		t.Errorf("around a child only who looks after people decides: %v", err)
	}
	must(o.as("rita").DecideWish(w.ID, true, ""))(t)
	if a := away(t, o.as("rita"), id); !slices.Contains(a, "parental 2027-09-17 2028-05-14 yes") {
		t.Errorf("back sooner: %q", a)
	}
	w = must(o.as("mia").MoveReturn("", day("2028-07-01")))(t)
	must(o.as("rita").DecideWish(w.ID, true, ""))(t)
	if a := away(t, o.as("rita"), id); !slices.Contains(a, "parental 2027-09-17 2028-06-30 yes") {
		t.Errorf("and longer after all: %q", a)
	}
}

func TestALoss(t *testing.T) {
	o := newOffice(t)
	mia, rita := o.as("mia"), o.as("rita")
	id := o.id["mia"]
	must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-06-01"), Last: day("2027-06-10")}))(t)
	must(mia.TellChild(TellChild{Role: "mother", Due: day("2027-06-23")}))(t)
	must(mia.TakeParental(ParentalAsk{Sections: []Section{{To: day("2028-06-22")}}}))(t)
	must(rita.FamilyLetter(id, "authority", ""))(t)

	// Misheard, and put right: she is expecting herself after all.
	must(mia.TellChild(TellChild{Role: "parent"}))(t)
	same(t, "nothing of the protection stays", away(t, mia, id), "leave 2027-06-01 2027-06-10 yes")
	must(mia.TellChild(TellChild{Role: "mother"}))(t)
	must(mia.TakeParental(ParentalAsk{Sections: []Section{{To: day("2028-06-22")}}}))(t)
	must(rita.FamilyLetter(id, "authority", ""))(t)

	// The 17th week: six weeks at home, and nothing is left that asks for it.
	q := must(mia.ChildLost(Loss{}))(t)
	if q.Rest != day("2027-02-24") || !q.Cancelled {
		t.Errorf("section 3 (5) MuSchG: %+v", q)
	}
	same(t, "all as before", away(t, mia, id), "leave 2027-06-01 2027-06-10 yes", "rest 2027-01-13 2027-02-24 yes")
	same(t, "nothing for her to do", todo(t, mia))
	same(t, "one word to the payroll office", todo(t, rita), "family: mia: Dem Lohnbüro eine Schutzzeit melden (tellPayrollOfChild)")
	if f := must(mia.Family(""))(t); f.Child != nil {
		t.Errorf("no trace: %+v", f.Child)
	}
	if n, _, _ := one(rita, count, `SELECT count(*) FROM papers WHERE terms LIKE 'family/%'`); n != 0 {
		t.Errorf("%d drafts are left", n)
	}
	if _, err := rita.LookAtLeaving(Leaving{Person: id, By: law.Company}); code(err) != "protected" {
		t.Errorf("four months without a notice (section 17 MuSchG): %v", err)
	}

	// She would rather work. The time ends, and nobody asks.
	o.on("2027-01-20")
	if q = must(o.as("mia").ChildLost(Loss{Works: true}))(t); !q.Rest.IsZero() {
		t.Errorf("her wish: %+v", q)
	}
	same(t, "back at work", away(t, o.as("mia"), id), "leave 2027-06-01 2027-06-10 yes", "rest 2027-01-13 2027-01-19 yes")

	// Before the 13th week a doctor helps, and the app has only kind words.
	must(o.as("mia").TellChild(TellChild{Role: "mother", Due: day("2027-09-20")}))(t)
	if q = must(o.as("mia").ChildLost(Loss{}))(t); !q.Rest.IsZero() || q.Person != id {
		t.Errorf("the 5th week: %+v", q)
	}
	// Someone who never told the app of a child is not asked anything either.
	must(o.as("tom").ChildLost(Loss{}))(t)

	o.on("2027-06-20")
	if g := must(o.app().Due())(t); len(g.Rows["children"]) != 3 {
		t.Errorf("it is forgotten once it no longer protects: %v", g.Rows)
	}
}

// A child that lived for two weeks: what the birth gave her stays, and the
// parental leave of the other ends within three.
func TestALossAfterTheBirth(t *testing.T) {
	o := newOffice(t)
	must(o.as("mia").TellChild(TellChild{Role: "mother", Due: day("2027-02-10")}))(t)
	must(o.as("ali").TellChild(TellChild{Role: "parent", Due: day("2027-02-10")}))(t)
	must(o.as("ali").TakeParental(ParentalAsk{Sections: []Section{{From: day("2027-03-15"), To: day("2027-09-30")}}}))(t)
	o.on("2027-02-10")
	must(o.as("mia").ChildBorn(Birth{}))(t)
	must(o.as("ali").ChildBorn(Birth{}))(t)
	o.on("2027-03-20")
	if q := must(o.as("mia").ChildLost(Loss{}))(t); q.Rest != day("2027-04-07") {
		t.Errorf("eight weeks after the birth: %+v", q)
	}
	must(o.as("ali").ChildLost(Loss{}))(t)
	same(t, "nothing reminds her, and no day is lost", away(t, o.as("mia"), o.id["mia"]), "rest 2026-12-30 2027-03-19 yes", "rest 2027-03-20 2027-04-07 yes")
	same(t, "three weeks (section 16 (4) BEEG)", away(t, o.as("ali"), o.id["ali"]), "parental 2027-03-15 2027-04-10 yes", "special 2027-02-10 2027-02-10 yes")
	if _, err := o.as("rita").LookAtLeaving(Leaving{Person: o.id["mia"], By: law.Company}); code(err) != "protected" {
		t.Errorf("four months after the birth: %v", err)
	}
}

// Asked for too early it protects nobody from a notice yet: whoever asks reads
// when it does, and nobody stops them (section 18 (1) BEEG).
func TestParentalAskedTooEarly(t *testing.T) {
	o := newOffice(t)
	ali := o.as("ali")
	due, ask := day("2027-05-12"), ParentalAsk{Sections: []Section{{To: day("2027-07-11")}}}
	if x := must(ali.LookAtChild(due, "parent"))(t); !strings.Contains(x.Says[0].DE, "melde sie am besten vom 17.3. bis 23.3. an.") || !strings.Contains(x.Says[1].DE, "erst ab dem 17. März 2027") {
		t.Errorf("a child ahead: %q", x.Says)
	}
	// No pay from here then, but from the state, and both at once only for a month (sections 4 and 7 BEEG).
	if x := inDE(must(ali.LookAtChild(due, "parent"))(t).Says); !strings.Contains(x, "zahlt die Firma kein Gehalt") || !strings.Contains(x, "rückwirkend gibt es nur drei Monate") || !strings.Contains(x, "nur in einem der ersten zwölf Monate") || !strings.Contains(x, "gibt dir die Firma einen Tag bezahlt frei") {
		t.Errorf("what he lives on: %s", x)
	}
	if x := inDE(must(ali.LookAtParental(ParentalAsk{Born: day("2024-02-01"), Sections: []Section{{From: day("2027-06-01"), To: day("2027-07-31")}}}))(t).Says); !strings.Contains(x, "so lange nach der Geburt meist nicht mehr") {
		t.Errorf("a child of three: %s", x)
	}
	ali.TellChild(TellChild{Role: "parent", Due: due})
	l := must(ali.LookAtParental(ask))(t)
	if l.Sections[0].Best != span("2027-03-17", "2027-03-23") || len(l.Says) == 0 || !strings.HasPrefix(l.Says[0].DE, "Am besten meldest du sie erst vom 17.3. bis 23.3. an.") || !strings.HasSuffix(l.Says[0].DE, "Ich erinnere dich daran.") {
		t.Errorf("not yet: %+v", l)
	}
	same(t, "nothing to do before", todo(t, ali))
	o.on("2027-03-17")
	ali = o.as("ali")
	if w := must(ali.waitFamily())(t); len(w) != 1 || !strings.Contains(w[0].Why.DE, "melde sie vom 17.3. bis 23.3. an. Ab dann darf dir die Firma auch nicht mehr kündigen") {
		t.Errorf("reminded on the first good day: %+v", w)
	}
	if l = must(ali.LookAtParental(ask))(t); !strings.HasPrefix(l.Says[0].DE, "Jetzt ist die beste Zeit dafür") {
		t.Errorf("now: %q", l.Says)
	}
	o.on("2027-01-13")
	if l = must(o.as("ali").TakeParental(ask))(t); l.Sections[0].Holds != due || l.Says[0].DE != "Vor einer Kündigung schützt dich die Elternzeit ab dem 17. März 2027." {
		t.Errorf("it is his right all the same: %+v", l)
	}
}

func TestParentalLeaveOfTheOther(t *testing.T) {
	o := newOffice(t)
	ali, id := o.as("ali"), o.id["ali"]
	x := must(ali.TellChild(TellChild{Role: "parent", Due: day("2027-02-10")}))(t)
	if x.Rests != nil || x.ParentalBy != day("2026-12-22") {
		t.Errorf("no protection for him: %+v", x.Kid)
	}
	// Four weeks before is too late for the birth, not for the time after.
	k := must(ali.TakeParental(ParentalAsk{Sections: []Section{{To: day("2027-04-09")}}}))(t)
	if s := k.Sections[0]; s.From != day("2027-02-10") || s.Holds != day("2027-03-04") || len(k.Wishes) != 1 || k.Wishes[0].Until != day("2027-03-03") {
		t.Errorf("seven weeks: %+v %+v", k.Sections, k.Wishes)
	}
	same(t, "what holds without a yes", away(t, ali, id), "parental 2027-03-04 2027-04-09 yes")
	must(o.as("rita").DecideWish(k.Wishes[0].ID, true, ""))(t)
	same(t, "all of it", away(t, o.as("lena"), id), "away 2027-02-10 2027-03-03 yes", "away 2027-03-04 2027-04-09 yes")
	if _, err := ali.TakeParental(ParentalAsk{Sections: []Section{Section(span("2027-05-01", "2030-05-01"))}}); code(err) != law.ParentalOver {
		t.Errorf("three years are the most: %v", err)
	}

	must(o.as("tom").TellChild(TellChild{Role: "parent", Due: day("2027-02-10")}))(t)
	if _, err := o.as("tom").MoveReturn("", day("2027-05-03")); code(err) != "no-parental" {
		t.Errorf("nothing to come back from: %v", err)
	}
	o.on("2027-02-11")
	must(o.as("ali").ChildBorn(Birth{}))(t)
	must(o.as("tom").ChildBorn(Birth{}))(t)
	same(t, "the leave begins with the birth", away(t, o.as("ali"), id), "parental 2027-02-11 2027-03-03 yes", "parental 2027-03-04 2027-04-10 yes")
	same(t, "the day of the birth is free", away(t, o.as("tom"), o.id["tom"]), "special 2027-02-11 2027-02-11 yes")
}

func TestOtherHours(t *testing.T) {
	o := newOffice(t)
	hr, tom, id := o.as("rita"), o.as("tom"), o.id["tom"]
	fri := law.Even(30*60, 4)
	ask := Hours{Since: day("2027-05-01"), Week: &fri}

	// Five people: no right, but an answer with a reason within a month.
	if l := must(tom.LookAtHours(ask))(t); l.Open != nil || !strings.HasPrefix(l.Says.DE, "Das ist ein Wunsch, kein Recht. Ein Recht auf weniger Stunden gibt es erst mit mehr als 15 Leuten in der Firma. lena entscheidet") {
		t.Errorf("a wish and no right: %s", l.Says.DE)
	}
	w := must(tom.AskHours(ask))(t)
	if w.Rule != law.HoursWish || w.Silence || w.AnswerBy != day("2027-02-13") {
		t.Errorf("section 7 (3) TzBfG: %+v", w)
	}
	if l := must(tom.LookAtHours(ask))(t); l.Open == nil || l.Open.ID != w.ID || !strings.HasPrefix(l.Says.DE, "Dein Wunsch (30 Stunden in der Woche, freitags frei, ab dem 1. Mai 2027) wartet noch auf eine Antwort, bis zum 13. Februar 2027.") {
		t.Errorf("the open one is named: %+v %s", l.Open, l.Says.DE)
	}
	if _, err := tom.AskHours(Hours{Since: ask.Since, Hours: 20}); code(err) != "asked" || !strings.Contains(kf.Of(err).Says.De, "freitags frei") {
		t.Errorf("one at a time: %v", err)
	}
	if _, err := tom.DecideWish(w.ID, true, ""); code(err) != "not-yours" {
		t.Errorf("nobody decides on their own: %v", err)
	}
	if _, err := o.as("lena").DecideWish(w.ID, false, " "); code(err) != "why" {
		t.Errorf("a no needs a reason: %v", err)
	}
	must(o.as("lena").DecideWish(w.ID, false, "Freitags backen wir für das Wochenende."))(t)
	if l := must(tom.File(id))(t).Papers; len(l) != 1 || l[0].Title != answerTitle {
		t.Errorf("he gets it in writing: %+v", l)
	}

	// Sixteen people: a right, and silence is a yes.
	for i := range 12 {
		sub := "s-" + string(rune('a'+i))
		p := must(hr.KeepAccount(Account{Sub: sub, Username: sub, Name: sub, Active: true}))(t)
		must(hr.Hire(Hire{NewTerms: NewTerms{Person: p.ID, Hours: 20, Days: 5, Leave: ptr(30.0), Pay: ptr(int64(160000))}, Name: sub, Start: day("2025-01-01")}))(t)
	}
	l := must(tom.LookAtHours(ask))(t)
	if l.Rule != law.HoursGood || !l.Silence || l.AnswerBy != day("2027-03-31") || l.Pay != 240000 || l.Leave != 24 || !strings.Contains(l.Says.DE, "gilt es als Ja") {
		t.Errorf("section 8 TzBfG: %+v", l)
	}
	if l := must(hr.LookAtHours(Hours{Person: id, Since: ask.Since, Week: &fri}))(t); !strings.HasPrefix(l.Says.DE, "Darauf hat tom ein Recht. ") {
		t.Errorf("Rita reads about Tom: %s", l.Says.DE)
	}
	if _, err := o.as("ali").LookAtHours(Hours{Person: o.id["mia"], Since: ask.Since, Hours: 20}); !strings.Contains(saysDE(err), "Zuständig für mia ist lena. | Frag lena.") {
		t.Errorf("it does not say who leads her: %v", saysDE(err))
	}
	if err := o.as("lena").Named(errNotYours); !strings.Contains(saysDE(err), "Frag rita.") {
		t.Errorf("it does not say who looks after people: %v", saysDE(err))
	}
	if _, err := o.as("lena").LookAtHours(Hours{Person: id, Since: ask.Since, Hours: 20}); code(err) != "not-yours" {
		t.Errorf("which right it is may tell of a child: %v", err)
	}
	w = must(tom.AskHours(ask))(t)
	o.on("2027-04-02")
	if _, err := o.as("lena").DecideWish(w.ID, false, "Nein."); code(err) != "too-late" {
		t.Errorf("section 8 (5) TzBfG: %v", err)
	}
	must(o.app().Round())(t)
	terms := must(o.as("rita").File(id))(t).Terms
	if n := terms[len(terms)-1]; n.Since != day("2027-05-01") || n.Week != fri || n.Pay != 240000 || n.Leave != 24 {
		t.Errorf("nobody answered, so it holds: %+v", n)
	}
	if l := must(o.as("rita").waitLetters())(t); len(l) != 1 || !strings.Contains(l[0].Title.DE, "schriftlich") {
		t.Errorf("the change of the contract is drafted: %+v", l)
	}
}

func TestSomeoneNeedsMe(t *testing.T) {
	o := newOffice(t)
	hr, tom, id := o.as("rita"), o.as("tom"), o.id["tom"]
	s := must(hr.Settings())(t)
	s.CarePaid = 2
	must(hr.KeepSettings(s))(t)

	a := must(tom.SickChild(SickChild{Last: day("2027-01-15")}))(t)
	if a.Days != 3 || a.PaidTo != day("2027-01-14") || a.Year.One != 10 || a.Year.All != 25 {
		t.Errorf("section 616 BGB and section 45 SGB V in 2027: %+v", a)
	}
	// Longer: the same time goes on, and the two paid days are used up.
	if b := must(tom.SickChild(SickChild{First: day("2027-01-18")}))(t); b.ID != a.ID || b.Days != 4 || b.PaidTo != day("2027-01-14") || b.Year.Used != 4 {
		t.Errorf("one time at home: %+v", b)
	}
	paid := []string{}
	for _, r := range must(hr.Month(day("2027-01-01")))(t).Rows {
		for _, x := range r.Away {
			if r.Person == id {
				paid = append(paid, fmt.Sprint(x.Kind, " ", x.From, " ", x.To))
			}
		}
	}
	same(t, "what the payroll office reads", paid, "child-paid 2027-01-13 2027-01-14", "child 2027-01-15 2027-01-18")

	if f := must(tom.Family(""))(t); !strings.HasPrefix(f.Sick.Says.DE, "In den ersten 2 Arbeitstagen läuft das Gehalt weiter, jedes Mal neu. Danach zahlt die Krankenkasse, meist 90 Prozent vom Netto: 2027 bis zu 10 Tage für ein Kind") || !strings.HasSuffix(f.Sick.Says.DE, "Bisher waren es in dem Jahr 4 Tage.") {
		t.Errorf("is it paid: %s", f.Sick.Says.DE)
	}
	// Off anyway: nothing to enter, and no leave is taken back for it.
	mia := o.as("mia")
	must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-03-22"), Last: day("2027-03-31")}))(t)
	_, err := mia.SickChild(SickChild{First: day("2027-03-25"), Last: day("2027-03-29")})
	if f := kf.Of(err); code(err) != "free-anyway" || f.Says.De != "Du musst nichts melden. | Du hast ohnehin frei: Urlaub vom 22.3. bis 31.3., Feiertag am 26.3. und Feiertag am 29.3. Urlaubstage kommen für ein krankes Kind nicht zurück, nur wenn man selbst krank ist. | Bleib einfach bei deinem Kind. Gute Besserung." {
		t.Errorf("on leave over Easter: %v", f.Says.De)
	}
	if x := must(mia.SickChild(SickChild{First: day("2027-03-30"), Last: day("2027-04-02")}))(t); x.First != day("2027-04-01") || x.Days != 2 || x.Says == nil || !strings.HasPrefix(x.Says.DE, "Eingetragen ist vom 1.4. bis 2.4. An den anderen Tagen hast du ohnehin frei") {
		t.Errorf("only what is not free: %+v %v", x.Absence, x.Says)
	}

	// Ten working days at once for a relative; five people make a longer time a wish.
	c := must(tom.CareFor(Care{First: day("2027-01-19"), Last: day("2027-03-31")}))(t)
	if c.Last != day("2027-02-01") || c.Days != 10 || c.Wish == nil || c.Wish.Since != day("2027-02-02") {
		t.Errorf("sections 2 and 3 PflegeZG: %+v %+v", c.Absence, c.Wish)
	}
	if _, err := o.as("lena").DecideWish(c.Wish.ID, true, ""); code(err) != "not-yours" {
		t.Errorf("care is not Lena's: %v", err)
	}
	if _, err := hr.LookAtLeaving(Leaving{Person: id, By: law.Company, Arrives: day("2027-01-25")}); code(err) != "protected" {
		t.Errorf("section 5 PflegeZG: %v", err)
	}

	// Planned ahead and agreed on late: a time at home, and not a paid one.
	c = must(o.as("ali").CareFor(Care{First: day("2027-02-15"), Last: day("2027-02-26")}))(t)
	o.on("2027-02-12")
	must(o.as("rita").DecideWish(c.Wish.ID, true, ""))(t)
	for _, r := range must(o.as("rita").Month(day("2027-02-01")))(t).Rows {
		if r.Person == o.id["ali"] && (len(r.Away) != 1 || r.Away[0].Kind != "care" || r.Unpaid != 10) {
			t.Errorf("section 3 PflegeZG: %+v", r)
		}
	}
}
