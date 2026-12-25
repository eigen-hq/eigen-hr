package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
)

// say leaves out what nobody said, as the page and the assistant do.
func say(what string) AccidentIn { return AccidentIn{What: &what} }

func accidentCards(l []Wait) (out []Wait) {
	for _, w := range l {
		if w.Kind == "accident" {
			out = append(out, w)
		}
	}
	return out
}

// Somebody from outside is never filed as the one who writes it down.
func TestAccidentOutside(t *testing.T) {
	o := newOffice(t)
	lena, rita := o.as("lena"), o.as("rita")
	a := must(lena.NoteAccident(AccidentIn{Outside: ptr("Max Huber"), What: ptr("Von der Leiter gefallen"), Place: ptr("Lager")}))(t)
	if a.Person != "" || a.Name != "Max Huber" || !a.Outside {
		t.Errorf("filed as %+v", a)
	}
	p := must(lena.AccidentPaper(a.ID))(t)
	if p.Asks[0].Field != "firm" || !strings.Contains(p.Says.DE, "Max Huber, niemand aus eurem Betrieb") || !strings.Contains(p.Says.DE, "liegt auch bei rita") {
		t.Errorf("it says %q and asks %+v", p.Says.DE, p.Asks)
	}
	must(lena.NoteAccident(AccidentIn{ID: a.ID, Firm: ptr("Spedition Nord")}))(t)
	if p = must(lena.AccidentPaper(a.ID))(t); !strings.Contains(p.Says.DE, "der eigene Arbeitgeber, Spedition Nord, nicht ihr") || !p.Due.IsZero() {
		t.Errorf("a driver: %q, due %s", p.Says.DE, p.Due)
	}
	c := must(lena.NoteAccident(AccidentIn{Outside: ptr("Frau Kranz"), Firm: ptr("none"), What: ptr("Im Laden ausgerutscht")}))(t)
	if p = must(lena.AccidentPaper(c.ID))(t); !strings.Contains(p.Says.DE, "Haftpflichtversicherung: Sie muss bis Mittwoch, 20. Januar wissen") {
		t.Errorf("a customer: %q", p.Says.DE)
	}
	for _, in := range []AccidentIn{{Outside: ptr("Max"), Person: o.id["tom"], What: ptr("x")}, {Firm: ptr("Nord"), What: ptr("x")}} {
		if _, err := lena.NoteAccident(in); code(err) != "outsider" {
			t.Errorf("%+v: %v", in, err)
		}
	}
	// Who wrote it down and who looks after people read it, and nobody else.
	if l := must(lena.Accidents("", false))(t); len(l) != 2 || l[0].What == "" {
		t.Errorf("Lena finds %+v", l)
	}
	if _, err := o.as("tom").AccidentPaper(a.ID); code(err) != "not-yours" {
		t.Errorf("Tom reads it: %v", err)
	}
	if l := must(rita.Accidents(o.id["lena"], false))(t); len(l) != 0 {
		t.Errorf("they stand in Lena's file: %+v", l)
	}
	w := accidentCards(must(rita.Waits())(t))
	if len(w) != 2 || w[0].Due != day("2027-01-20") || !strings.HasPrefix(w[1].Title.DE, "Spedition Nord von dem Unfall") || len(accidentCards(must(lena.Waits())(t))) != 0 {
		t.Errorf("Rita is told: %+v", w)
	}
	must(rita.ReportedAccident(a.ID, day("2027-01-13")))(t)
	if w = accidentCards(must(rita.Waits())(t)); len(w) != 1 {
		t.Errorf("one is done: %+v", w)
	}
	if h := must(rita.Search("huber"))(t); len(h) != 1 || h[0].Kind != "accident" || len(must(o.as("tom").Search("huber"))(t)) != 0 {
		t.Errorf("found: %+v", h)
	}
	must(lena.LearnFrom(Lesson{ID: a.ID, Words: "Die Leiter ist gesperrt."}))(t)
	o.at = o.at.AddDate(5, 0, 1)
	if g := must(o.as("rita").Due())(t); len(g.Rows["accidents"]) != 2 {
		t.Errorf("five years later: %+v", g.Rows)
	}
}

func TestAccident(t *testing.T) {
	o := newOffice(t) // Wednesday, 13 January 2027
	tom, lena, rita := o.as("tom"), o.as("lena"), o.as("rita")
	if _, err := o.as("ali").NoteAccident(AccidentIn{Person: o.id["tom"], What: ptr("fell")}); code(err) != "not-yours" {
		t.Errorf("a colleague writes about Tom: %v", err)
	}
	if _, err := tom.NoteAccident(AccidentIn{What: ptr("x"), Day: day("2027-01-14")}); code(err) != "day" {
		t.Errorf("tomorrow: %v", err)
	}
	a := must(tom.NoteAccident(say("Am Blech verbrannt")))(t)
	if _, err := lena.NoteAccident(AccidentIn{Person: o.id["tom"], What: ptr("Tom hat sich verbrannt")}); code(err) != "noted-already" {
		t.Errorf("the same one twice: %v", err)
	}
	if p := must(tom.AccidentPaper(a.ID))(t); len(p.Asks) != 5 || p.Asks[0].Field != "injury" || len(p.Lines) > 0 || p.Minute != nil {
		t.Errorf("what is open: %+v", p.Asks)
	}
	a = must(tom.NoteAccident(AccidentIn{ID: a.ID, Injury: ptr("linker Unterarm"), Place: ptr("Backstube"), Minute: ptr(450)}))(t)
	if a.What != "Am Blech verbrannt" || *a.Minute != 450 {
		t.Errorf("adding keeps the rest: %+v", a)
	}

	// The lead reads that it happened and where, and says what helps.
	seen := must(lena.Accidents(o.id["tom"], false))(t)[0]
	if !seen.Closed || seen.Injury+seen.What != "" || seen.Place != "Backstube" {
		t.Errorf("the lead reads %+v", seen)
	}
	if _, err := lena.NoteAccident(AccidentIn{ID: a.ID, Injury: ptr("nichts")}); code(err) != "closed-record" {
		t.Errorf("the lead changes the injury: %v", err)
	}
	if w := accidentCards(must(lena.Waits())(t)); len(w) != 1 || w[0].Do.Op != "learnFromAccident" {
		t.Errorf("the lead is asked what helps: %+v", w)
	}
	must(rita.KeepTrade(TradeIn{Trades: []string{"food", "shop"}}))(t)
	if x := must(lena.LearnFrom(Lesson{ID: a.ID, Words: "Lange Handschuhe hängen neben dem Ofen."}))(t); x.Learned != "taught" {
		t.Errorf("it stands in the briefing: %+v", x)
	}
	b, _, _ := one(rita, text, `SELECT words FROM briefing_texts t JOIN briefings b ON b.id = t.briefing AND b.no = t.no WHERE b.key = 'safety'`)
	if !strings.HasSuffix(b, "- Lange Handschuhe hängen neben dem Ofen.") {
		t.Errorf("the points end with %q", b[max(0, len(b)-120):])
	}
	if _, err := tom.LearnFrom(Lesson{ID: a.ID}); code(err) != "not-yours" {
		t.Errorf("Tom says there is nothing to change: %v", err)
	}

	// Two days away are nothing to report, and nobody guesses.
	s := must(tom.SaySick(Sick{Last: day("2027-01-15")}))(t)
	if s.Accident == nil || !strings.Contains(s.Accident.Asks.DE, "heute") {
		t.Fatalf("the sick note brings up the question: %+v", s.Accident)
	}
	if s := must(lena.SaySick(Sick{Person: o.id["tom"], Last: day("2027-01-15")}))(t); s.Accident != nil {
		t.Error("a lead learns why somebody is sick")
	} else if says := inDE(s.Says) + must(lena.AccidentPaper(a.ID))(t).Says.DE; strings.Count(says, "frage ich nur tom") != 2 || strings.Contains(says, "Geht morgen") {
		t.Errorf("who is asked about it: %s", says)
	}
	if w := accidentCards(must(rita.Waits())(t)); len(w) != 0 {
		t.Errorf("two days: nothing for HR yet, %+v", w)
	}
	o.at = o.at.AddDate(0, 0, 2) // on Friday the doctor says: until Wednesday
	tom, lena, rita = o.as("tom"), o.as("lena"), o.as("rita")
	must(tom.SaySick(Sick{First: day("2027-01-13"), Last: day("2027-01-20"), DoctorTo: day("2027-01-20")}))(t)
	if w := accidentCards(must(rita.Waits())(t)); len(w) != 1 || w[0].Do != nil || !strings.Contains(w[0].Why.DE, "Montag, 18. Januar") {
		t.Errorf("HR is asked, with the day it would be due: %+v", w)
	}
	if _, err := lena.LinkAccident(Link{ID: a.ID, Yes: true}); code(err) != "not-yours" || !strings.Contains(err.Error(), "tom") {
		t.Errorf("the lead answers for Tom: %v", err)
	}
	a = must(tom.LinkAccident(Link{ID: a.ID, Yes: true}))(t)
	if a.Due != day("2027-01-18") || a.Days != 7 {
		t.Errorf("due %s after %d days", a.Due, a.Days)
	}
	if w := accidentCards(must(rita.Waits())(t)); len(w) != 1 || w[0].Title.DE != "Den Unfall von tom melden, bis Montag, 18. Januar" {
		t.Errorf("the report waits: %+v", w)
	}
	p := must(rita.AccidentPaper(a.ID))(t)
	fields := ""
	for _, x := range p.Asks {
		fields += x.Field + " "
	}
	if fields != "insurer aid witness doctor stopped traits file hours " || p.Asks[0].Known != "" || p.Asks[0].Options[0].Key != "BGN" {
		t.Errorf("HR is asked %s: %+v", fields, p.Asks[0])
	}
	open, all := 0, ""
	for _, l := range p.Lines {
		if all += l.Label.DE + ": " + l.Value.DE + "\n"; l.Open {
			open++
		}
	}
	if open == 0 || !strings.Contains(all, "Mittwoch, 13. Januar 2027, 7:30 Uhr") || !strings.Contains(all, "ja, längstens bis zum 23. Februar 2027") {
		t.Errorf("the report:\n%s", all)
	}
	letters := must(rita.Round())(t)
	n := 0
	for _, l := range letters {
		if strings.HasPrefix(l.Subject.DE, "Bis Montag, 18. Januar") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d mails about the report", n)
	}
	// The payroll office hears that it was an accident, and not which.
	row, _, _, err := rita.monthOf(must(rita.person(o.id["tom"]))(t), civil.Span{From: day("2027-01-01"), To: day("2027-01-31")})
	if err != nil || len(row.Away) != 1 || !row.Away[0].Work {
		t.Errorf("the month: %+v %v", row.Away, err)
	}
	if x := string((payroll.Month{First: day("2027-01-01"), Rows: []payroll.Row{row}}).Table()); !strings.Contains(x, "(Arbeitsunfall)") || strings.Contains(x, "Blech") {
		t.Errorf("the table: %s", x)
	}
	if x := must(lena.AccidentPaper(a.ID))(t); len(x.Lines)+len(x.Away) > 0 || !x.Due.IsZero() {
		t.Errorf("the lead reads the report: %+v", x)
	}
	if _, err := tom.ReportedAccident(a.ID, day("2027-01-15")); code(err) != "not-yours" {
		t.Errorf("Tom reports for the company: %v", err)
	}
	must(rita.ReportedAccident(a.ID, day("2027-01-15")))(t)
	must(rita.NoteAccident(AccidentIn{ID: a.ID, What: ptr("anders erzählt")}))(t)
	if x := must(tom.AccidentPaper(a.ID))(t); len(x.Lines) != len(p.Lines) || len(x.Asks) != 0 {
		t.Errorf("what was reported stays as it was: %d lines, asks %+v", len(x.Lines), x.Asks)
	}

	// The record stays five years to the day, longer than the sick note.
	for _, c := range []struct {
		at   string
		left int
	}{{"2032-01-13", 1}, {"2032-01-14", 0}} {
		o.at = day(c.at).Time().Add(10 * time.Hour)
		g := must(o.as("rita").Due())(t)
		if n := 1 - len(g.Rows["accidents"]); n != c.left || len(g.Rows["accident_away"]) != 1-c.left {
			t.Errorf("%s: %d left, %v", c.at, n, g.Rows)
		}
	}
}

// What a lead writes about someone they read again, until the person or HR
// says what was hurt.
func TestAccidentOfSomeone(t *testing.T) {
	o := newOffice(t)
	a := must(o.as("lena").NoteAccident(AccidentIn{Person: o.id["tom"], What: ptr("Tom ist auf der Treppe gestürzt"), Day: day("2027-01-12")}))(t)
	if a.Closed || a.What == "" {
		t.Errorf("her own words: %+v", a)
	}
	if _, err := o.as("lena").NoteAccident(AccidentIn{ID: a.ID, Doctor: ptr("Dr. X")}); code(err) != "not-yours" {
		t.Errorf("the doctor is between Tom and HR: %v", err)
	}
	must(o.as("tom").NoteAccident(AccidentIn{ID: a.ID, Injury: ptr("Knie verdreht")}))(t)
	if x := must(o.as("lena").AccidentPaper(a.ID))(t); !x.Closed || x.What+x.Injury != "" {
		t.Errorf("after Tom said what was hurt: %+v", x)
	}
	// Told only once the person was away for a week: three days from then on.
	must(o.as("mia").SaySick(Sick{First: day("2027-01-05"), Last: day("2027-01-12")}))(t)
	b := must(o.as("mia").NoteAccident(AccidentIn{What: ptr("Auf dem Rad gestürzt"), Way: ptr(true), Day: day("2027-01-04")}))(t)
	if len(b.Away) != 1 {
		t.Fatalf("the sickness before is found: %+v", b)
	}
	if b = must(o.as("mia").LinkAccident(Link{ID: b.ID, Yes: true}))(t); b.Due != day("2027-01-16") {
		t.Errorf("due %s", b.Due)
	}
	must(o.as("ali").SaySick(Sick{}))(t)
	if x := must(o.as("ali").NoteAccident(say("Heute früh in den Finger geschnitten")))(t); len(x.Away) != 1 {
		t.Errorf("sick first, told of the accident after it: %+v", x)
	}
	must(o.as("ali").Recovered("", day("2027-01-12")))(t)
	if w := accidentCards(must(o.as("lena").Waits())(t)); len(w) != 1 || w[0].Person != o.id["ali"] {
		t.Errorf("one at a time, the newest first, and none for the way to work: %+v", w)
	}
	c := must(o.as("ali").NoteAccident(AccidentIn{What: ptr("Mit dem Messer in den Daumen"), Second: true}))(t)
	if s := must(o.as("ali").SaySick(Sick{Accident: c.ID}))(t); s.Accident != nil {
		t.Errorf("asked although it was said: %+v", s.Accident)
	}
	if c = must(o.as("ali").accident(c.ID))(t); len(c.Away) != 1 || c.Away[0].Answer != "yes" {
		t.Errorf("sick because of it: %+v", c.Away)
	}
}
