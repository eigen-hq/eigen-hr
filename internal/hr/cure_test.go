package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// A cure is like being sick for the pay and gives leave back (section 9 EntgFG,
// section 10 BUrlG). Who leads somebody reads only that they are away.
func TestCure(t *testing.T) {
	o := newOffice(t)
	tom, id := o.as("tom"), o.id["tom"]
	must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-02-15"), Last: day("2027-02-19")}))(t)
	ask := Ask{Kind: "cure", First: day("2027-02-01"), Last: day("2027-02-19")}
	if l := must(tom.LookAtLeave(ask))(t); l.Days != 15 || l.Left != nil || len(l.Snags) != 0 || !strings.HasPrefix(l.Says.DE, "Das gilt, wenn die Krankenkasse oder die Rentenversicherung die Kur bewilligt hat") {
		t.Errorf("what it would mean: %+v %s", l, l.Says)
	}
	_, err := tom.AskLeave(ask)
	refused(t, err, "approval")
	ask.Approved = true
	_, err = o.as("lena").LookAtLeave(Ask{Person: id, Kind: "cure", First: ask.First, Last: ask.Last})
	refused(t, err, "not-yours")
	a := must(tom.AskLeave(ask))(t)
	if a.State != "yes" || !strings.Contains(inDE(a.Says), "Das Gehalt läuft in der ganzen Zeit weiter, und es kostet keinen Urlaub.") || !strings.Contains(inDE(a.Says), "Zeig der Personalstelle gleich die Bewilligung") {
		t.Errorf("entered at once: %+v", a)
	}
	same(t, "the leave in it is back", away(t, tom, id), "cure 2027-02-01 2027-02-19 yes")
	same(t, "Lena reads only that he is away", away(t, o.as("lena"), id), "away 2027-02-01 2027-02-19 yes")
	if y := must(tom.LeaveOf("me", 2027))(t); y.Free != 30 {
		t.Errorf("no leave is spent: %+v", y)
	}
	// Three weeks more: the same one, and the company pays six weeks of it.
	b := must(tom.AskLeave(Ask{Kind: "cure", First: day("2027-02-22"), Last: day("2027-03-19"), Approved: true}))(t)
	if b.ID != a.ID || b.First != ask.First || !strings.Contains(inDE(b.Says), "bis zum 14. März 2027 weiter, danach zahlt die Versicherung") {
		t.Errorf("it goes on: %+v", b)
	}
	o.at = time.Date(2027, 3, 31, 9, 0, 0, 0, time.UTC)
	if x := must(o.as("tom").Days(id, civil.Span{From: day("2027-02-01"), To: day("2027-02-05")}, nil))(t); x.Due != 0 || x.Days[0].State != "away" {
		t.Errorf("nothing is due, nothing is lost: %+v", x)
	}
	m := must(o.as("rita").Month(day("2027-03-01")))(t)
	for _, r := range m.Rows {
		if r.Person == id && (r.Sick != 9 || r.SickNo != 5 || r.Away[0].Kind != "cure" || r.Away[1].Kind != "cure-unpaid") {
			t.Errorf("the payroll office reads pay going on for two weeks of March, less a holiday: %+v", r)
		}
	}
	if files, _, _ := o.as("rita").PayrollFiles(m); !strings.Contains(string(files[0].Data), "Kur oder Reha mit Lohnfortzahlung 01.03.2027 bis 14.03.2027") {
		t.Errorf("the table: %s", files[0].Data)
	}
	// It is off after all: his leave is there again.
	o.on("2027-01-14")
	must(o.as("tom").CancelAbsence(Back{ID: a.ID}))(t)
	same(t, "as before", away(t, o.as("tom"), id), "leave 2027-02-15 2027-02-19 yes")
}
