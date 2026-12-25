package hr

import "testing"

// Whoever asked for something sees with whom it lies, and nobody else does.
func TestWhatIWaitFor(t *testing.T) {
	o := newOffice(t)
	tom, lena, mia := o.as("tom"), o.as("lena"), o.as("mia")
	if l := must(tom.asked())(t); len(l) != 0 {
		t.Fatalf("nothing asked yet: %+v", l)
	}
	must(tom.AskLeave(Ask{Kind: "unpaid", First: day("2027-06-07")}))(t)
	must(tom.AskHours(Hours{Since: day("2027-06-01"), Hours: 30, Days: 4}))(t)
	must(tom.AskHR("Darf ich aus Spanien arbeiten? Meine Mutter ist krank."))(t)
	must(tom.AskForConfirmation(WantConfirmation{For: "home"}))(t)
	must(tom.AskForTalk(""))(t)
	today := tom.today()
	want := map[string][2]string{
		"leave":        {"Unbezahlt frei am 7.6.", "lena"},
		"wish":         {"30 Stunden in der Woche, freitags frei, ab dem 1. Juni 2027", "lena"},
		"question":     {"Deine Frage: Darf ich aus Spanien arbeiten?", "rita"},
		"confirmation": {"Bescheinigung für die Wohnung", "rita"},
		"talk":         {"Ein Tag für euer Gespräch", "lena"},
	}
	l := must(tom.asked())(t)
	for _, a := range l {
		if w := want[a.Kind]; w[0] != a.Title.DE || w[1] != a.Who || a.Since != today || a.Page == "" {
			t.Errorf("%s: %+v", a.Kind, a)
		}
		if a.Kind == "wish" && a.By.IsZero() {
			t.Error("the law names the last day for an answer")
		}
	}
	if len(l) != len(want) {
		t.Errorf("%+v", l)
	}
	for _, d := range []*Do{lena, mia, o.as("rita")} {
		if l := must(d.asked())(t); len(l) != 0 {
			t.Errorf("%s sees what Tom asked for: %+v", d.By.Name, l)
		}
	}
	if tom.By.ID = ""; len(must(tom.asked())(t)) != 0 {
		t.Error("an app asks for nobody")
	}
}
