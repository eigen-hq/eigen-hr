package hr

import (
	"strings"
	"testing"
)

// In a bakery of five in Berlin: who asks early and with the paper has a right,
// and silence is a yes.
func TestCourse(t *testing.T) {
	o := newOffice(t)
	tom, lena, id := o.as("tom"), o.as("lena"), o.id["tom"]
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
	if w := must(tom.waitCourses())(t); len(w) != 1 || w[0].Do.Page != "/leave?course="+a.ID {
		t.Errorf("he is asked for the paper: %+v", w)
	}
	o.on("2027-01-20")
	tom, lena = o.as("tom"), o.as("lena")
	if _, err := lena.ShowCourse(a.ID, 7); code(err) != "gone" {
		t.Errorf("the paper is his to show: %v", err)
	}
	a = must(tom.ShowCourse(a.ID, 7))(t)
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
	_ = id
}
