package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Tom works on a day of his leave. The day is not lost, nothing is booked twice,
// and giving back never takes another day than the one asked for.
func TestWorkedOnLeave(t *testing.T) {
	o := newOffice(t)
	off := must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-12")}))(t)
	o.at = time.Date(2027, 2, 9, 18, 0, 0, 0, time.UTC)
	tom, lena := o.as("tom"), o.as("lena")
	tell := func(d *Do, on string) Day {
		return must(d.TellDay(Tell{Person: o.id["tom"], Day: day(on), Work: []law.Stretch{{From: 420, To: 660}, {From: 690, To: 930}}}))(t)
	}
	found := func(x Day) (out string) {
		for _, f := range x.Findings {
			out += string(f.Code) + ": " + f.Says.DE
		}
		return out
	}
	taken := func() float64 {
		y := must(o.as("tom").LeaveOf("me", 2027))(t)
		return y.Taken + y.Planned
	}
	// A day that is over stays that day: nothing is taken instead.
	_, err := tom.CancelAbsence(Back{ID: off.ID, First: day("2027-02-08"), Last: day("2027-02-08")})
	refused(t, err, "past")
	_, err = lena.CancelAbsence(Back{ID: off.ID, First: day("2027-02-08")})
	refused(t, err, "binding")
	_, err = tom.CancelAbsence(Back{ID: off.ID, First: day("2027-03-08")})
	if refused(t, err, "days"); strings.Contains(kf.Of(err).Says.De, "..") {
		t.Errorf("two full stops: %v", err)
	}
	if taken() != 10 {
		t.Errorf("%v days of leave, ten were taken", taken())
	}

	x := tell(tom, "2027-02-08")
	if x.Moves != 480 || !strings.HasPrefix(found(x), "on-leave: Für diesen Tag steht Urlaub.") || !strings.Contains(found(x), "entscheidet lena") {
		t.Errorf("he is told and she is asked: %d %q", x.Moves, found(x))
	}
	if w := must(tom.waitWorked())(t); len(w) != 0 {
		t.Errorf("he does not decide himself: %+v", w)
	}
	w := must(lena.waitWorked())(t)
	if len(w) != 1 || w[0].Title.DE != "tom hat am 8.2. im Urlaub gearbeitet. Den Tag zurückgeben?" || w[0].Do.In["first"] != day("2027-02-08") {
		t.Fatalf("Lena's question: %+v", w)
	}
	if _, err := o.as("ali").CancelAbsence(Back{ID: off.ID, First: day("2027-02-08")}); code(err) != "not-yours" {
		t.Errorf("a colleague gives it back: %v", err)
	}
	must(lena.CancelAbsence(Back{ID: w[0].Do.In["id"].(string), First: day("2027-02-08")}))(t)
	s := must(tom.Days("me", civil.Span{From: day("2027-02-05"), To: day("2027-02-09")}, nil))(t)
	if x = s.Days[3]; x.Away != "" || x.Due != 480 || x.Moves != 0 || found(x) != "" || s.Days[0].Away != "leave" || s.Days[4].Away != "leave" || taken() != 9 {
		t.Errorf("a day like any other, the days around it stay leave: %+v, %v taken", s.Days, taken())
	}

	// Lena enters a day herself: it is back at once, and he reads so.
	if x = tell(lena, "2027-02-02"); x.Moves != 0 || !strings.HasPrefix(found(x), "leave-back: ") || taken() != 8 {
		t.Errorf("the lead's word is enough: %+v", x)
	}
	if n := must(tom.Notes(day("2027-02-01"), 9))(t); len(n) != 2 || !strings.Contains(n[0].Words.DE, "zurückgegeben") {
		t.Errorf("Tom reads: %+v", n)
	}
	// She says no: it stays leave, and he reads that too.
	tell(tom, "2027-02-03")
	must(0, lena.PutOff("worked-"+o.id["tom"]+"-2027-02-03"))(t)
	if s = must(tom.Days("me", civil.Span{From: day("2027-02-03"), To: day("2027-02-03")}, nil))(t); len(must(lena.waitWorked())(t)) != 0 || !strings.Contains(found(s.Days[0]), "Dabei bleibt es") || taken() != 8 {
		t.Errorf("answered with no: %q", found(s.Days[0]))
	}
	refused(t, o.as("ali").PutOff("worked-"+o.id["tom"]+"-2027-02-04"), "not-yours")
}
