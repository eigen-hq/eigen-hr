package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Mia asks, Lena decides: she reads the note and what it does to the plan, her
// yes holds, and what she needs back she can only ask for.
func TestAYesHolds(t *testing.T) {
	o := newOffice(t)
	o.bakes(t)
	lena, mia, ali := o.as("lena"), o.as("mia"), o.as("ali")
	must(lena.KeepNeed("", must(lena.Need(""))(t).Needs))(t)
	all := func(l []Text) (out string) {
		for _, x := range l {
			out += x.DE + " "
		}
		return out
	}
	ask := Ask{Kind: "leave", First: day("2027-01-14"), Last: day("2027-01-20"), Note: "Meine Schwester zieht um."}
	a := must(mia.AskLeave(ask))(t)
	if a.State != "asked" || strings.Contains(all(a.Behind), "Schicht") {
		t.Errorf("the plan is not out, so it is not hers to know: %+v", a)
	}
	// Looking before deciding: the wish itself is not in its own way.
	ask.Person = o.id["mia"]
	l := must(lena.LookAtLeave(ask))(t)
	if l.Days != 5 || *l.Left != 25 || !strings.Contains(all(l.Behind), "Im Plan sind dann 3 Schichten offen.") {
		t.Errorf("Lena looks at the wish: %+v %s", l, all(l.Behind))
	}
	w := must(lena.waitLeave())(t)
	if len(w) != 1 || !strings.HasPrefix(w[0].Why.DE, "mia schreibt: „Meine Schwester zieht um“. ") || !strings.Contains(w[0].Why.DE, "3 Schichten offen") || !strings.HasSuffix(w[0].Why.DE, "Eine Zusage gilt dann fest.") {
		t.Errorf("what stands on the card: %+v", w)
	}
	if f := must(lena.File(o.id["mia"]))(t); f.Absences[0].Note != ask.Note || all(f.Absences[0].Behind) == "" {
		t.Errorf("and in the file: %+v", f.Absences[0])
	}
	// Asking for the same days once more: it is about Mia, and there is a step.
	_, err := lena.AskLeave(Ask{Person: o.id["mia"], Kind: "comp", First: day("2027-01-15")})
	if f := kf.Of(err); code(err) != "overlap" || strings.Contains(f.Says.De, " du ") || !strings.Contains(f.Says.De, "wartet schon ein Wunsch von mia") || f.Op != "decideLeave" {
		t.Errorf("whose days they are: %+v", f)
	}
	if b := must(lena.DecideLeave(a.ID, true, ""))(t); b.Days != 5 || !strings.Contains(all(b.Behind), "3 Schichten offen") {
		t.Errorf("what the yes was: %+v", b)
	}

	// The way out names a step, and that step works.
	_, err = lena.CancelAbsence(Back{ID: a.ID})
	if f := kf.Of(err); f.Code != "binding" || f.Op != "askForDaysBack" {
		t.Errorf("a yes holds: %+v", f)
	}
	back := AskBack{ID: a.ID, First: day("2027-01-19"), Last: day("2027-01-25"), Why: "Zwei sind krank."}
	for user, want := range map[string]string{"mia": "own", "ali": "not-yours"} {
		if _, _, err := o.as(user).AskForDaysBack(back); code(err) != want {
			t.Errorf("%s asks: %v", user, err)
		}
	}
	x, m, err := lena.AskForDaysBack(back)
	if err != nil || m.To.ID != o.id["mia"] || !strings.Contains(m.Body.DE, "sag einfach Nein") || x.Wanted.Last != day("2027-01-20") {
		t.Fatalf("%+v %+v %v", x.Wanted, m, err)
	}
	if w = must(ali.waitWanted())(t); len(w) != 0 {
		t.Errorf("nobody else is asked: %+v", w)
	}
	if w = must(mia.waitWanted())(t); len(w) != 1 || w[0].Title.DE != "lena fragt, ob du vom 19.1. bis 20.1. doch arbeiten kannst" || len(w[0].Other) != 2 {
		t.Fatalf("Mia's question: %+v", w)
	}
	// No: it stays, and Lena reads so. Asked once more, yes: only those days go.
	must(0, mia.PutOff(w[0].ID))(t)
	if n := must(lena.Notes(day("2027-01-13"), 9))(t); len(n) != 1 || n[0].Words.DE != "mia behält die freien Tage vom 19.1. bis 20.1." || len(must(mia.waitWanted())(t)) != 0 {
		t.Errorf("a no: %+v", n)
	}
	o.at = o.at.Add(time.Minute)
	lena, mia = o.as("lena"), o.as("mia")
	must(x, func() error { _, _, err := lena.AskForDaysBack(back); return err }())(t)
	w = must(mia.waitWanted())(t)
	must(mia.CancelAbsence(Back{ID: a.ID, First: w[0].Other[0].In["first"].(civil.Date), Last: w[0].Other[0].In["last"].(civil.Date)}))(t)
	if y := must(mia.LeaveOf("me", 2027))(t); y.Planned != 3 || len(must(mia.waitWanted())(t)) != 0 {
		t.Errorf("a yes: %+v", y)
	}

	// Lena leaves things behind herself.
	l = must(lena.LookAtLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-12")}))(t)
	if s := all(l.Behind); !strings.Contains(s, "In der Zeit antwortet rita für dich.") || !strings.Contains(s, "Die Pläne für die Wochen ab ") || !strings.Contains(s, "Schichten offen") {
		t.Errorf("a lead goes on leave: %s", s)
	}
}
