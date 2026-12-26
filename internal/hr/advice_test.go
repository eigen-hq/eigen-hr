package hr

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// press turns a call that is ready to go into the terms it enters.
func press(t *testing.T, a Act) (n NewTerms) {
	t.Helper()
	b, _ := json.Marshal(a.In)
	if a.Op != "setTerms" || json.Unmarshal(b, &n) != nil {
		t.Fatalf("not a call for new terms: %+v", a)
	}
	return n
}

// What does not hold about new terms is said with one change that mends it.
func TestAdviceOnTerms(t *testing.T) {
	o := newOffice(t) // Wednesday, January 13, 2027
	hr := o.as("rita")
	// What changes is said before it holds and once it is entered, and that less takes their yes.
	carla := must(hr.Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5, Leave: ptr(30.0), Pay: ptr(int64(360000))}, Name: "Carla Cut", Start: day("2024-01-01")}))(t).Person.ID
	for _, x := range []struct {
		in   NewTerms
		want string
	}{
		{NewTerms{Pay: ptr(int64(295000)), Leave: ptr(28.0)}, "Ab dem 1. Februar 2027 bekommt Carla 2.950 Euro im Monat statt 3.600 Euro, also 650 Euro weniger. Carla hat 28 Tage Urlaub im Jahr statt 30, also 2 weniger. Das gilt nur, wenn Carla zustimmt. Ohne das Ja bleibt es, wie es war."},
		{NewTerms{Pay: ptr(int64(380000)), Leave: ptr(31.0)}, "Ab dem 1. Februar 2027 bekommt Carla 3.800 Euro im Monat statt 3.600 Euro, also 200 Euro mehr. Carla hat 31 Tage Urlaub im Jahr statt 30, also 1 mehr."},
		{NewTerms{Hours: 32, Days: 4}, "Ab dem 1. Februar 2027 bleibt das Gehalt bei 3.600 Euro im Monat. Auf die Stunde gerechnet sind das 25,96 Euro statt 20,77 Euro. Die Woche hat 32 Stunden statt 40, also 8 weniger. Carla arbeitet Montag bis Donnerstag statt Montag bis Freitag. Carla hat 24 Tage Urlaub im Jahr statt 30. Das sind genauso viele Wochen wie bisher. Das gilt nur, wenn Carla zustimmt. Ohne das Ja bleibt es, wie es war."},
		{NewTerms{Week: &law.Pattern{0, 480, 480, 480, 480}}, // day by day, as the form sends it
			"Ab dem 1. Februar 2027 bleibt das Gehalt bei 3.600 Euro im Monat. Auf die Stunde gerechnet sind das 25,96 Euro statt 20,77 Euro. Die Woche hat 32 Stunden statt 40, also 8 weniger. Carla arbeitet Montag bis Donnerstag statt Montag bis Freitag. Carla hat 24 Tage Urlaub im Jahr statt 30. Das sind genauso viele Wochen wie bisher. Das gilt nur, wenn Carla zustimmt. Ohne das Ja bleibt es, wie es war."},
		{NewTerms{Pay: ptr(int64(2000)), PayPer: "hour"}, "Ab dem 1. Februar 2027 bekommt Carla 20 Euro die Stunde statt 3.600 Euro im Monat. Auf die Stunde gerechnet sind das 20,00 Euro statt 20,77 Euro. Das gilt nur, wenn Carla zustimmt. Ohne das Ja bleibt es, wie es war."},
		{NewTerms{Why: "ein Wort"}, ""},
	} {
		x.in.Person, x.in.Since = carla, day("2027-02-01")
		if got := must(hr.LookAtTerms(x.in, "", civil.Date{}))(t).Says.DE; got != x.want {
			t.Errorf("before it holds:\n%s\nwant\n%s", got, x.want)
		}
		d := o.as("rita")
		must(d.SetTerms(x.in))(t)
		if got := d.Said().DE; got != x.want {
			t.Errorf("once it is entered:\n%s\nwant\n%s", got, x.want)
		}
		must(o.db.Exec(`DELETE FROM terms WHERE person = ? AND since = '2027-02-01'`, carla))(t)
	}
	new := func(name string, born string, n NewTerms) string {
		h := Hire{NewTerms: n, Name: name, Title: "Bäckerin", Start: n.Since}
		if born != "" {
			h.Born = day(born)
		}
		return must(hr.Hire(h))(t).Person.ID
	}
	fixed := func(from, to string) NewTerms {
		return NewTerms{Since: day(from), Until: day(to), Hours: 40, Days: 5, Pay: ptr(int64(300000))}
	}
	year := new("Finn Frist", "", fixed("2026-04-01", "2027-03-31"))
	often := new("Olga Oft", "", fixed("2025-10-01", "2026-01-31"))
	for _, x := range [][2]string{{"2026-02-01", "2026-05-31"}, {"2026-06-01", "2026-09-30"}, {"2026-10-01", "2027-02-28"}} {
		must(hr.SetTerms(NewTerms{Person: often, Since: day(x[0]), Until: day(x[1])}))(t)
	}
	learned := new("Lia Lehr", "", NewTerms{Since: day("2024-08-01"), Kind: "trainee", Until: day("2027-01-31"), Pay: ptr(int64(110000)), Hours: 40, Days: 5})
	was := new("Eva Ende", "1990-05-05", NewTerms{Since: day("2020-01-01"), Hours: 40, Days: 5})
	must(o.db.Exec(`UPDATE people SET end = '2022-12-31' WHERE id = ?`, was))(t)
	again := new("Eva Ende", "1990-05-05", NewTerms{Since: day("2027-02-01"), Hours: 40, Days: 5})
	mini := new("Mara Mini", "", NewTerms{Since: day("2026-01-01"), Kind: "mini", Hours: 9, Days: 3, Pay: ptr(int64(1500)), PayPer: "hour"})
	student := new("Timo Teil", "", NewTerms{Since: day("2026-01-01"), Kind: "mini", Hours: 8, Days: 2, Pay: ptr(int64(55000))})

	for name, c := range map[string]struct {
		in   NewTerms
		want string // the codes
		do   string // the label of the first one
	}{
		"extended for the first time":     {NewTerms{Person: year, Since: day("2027-04-01"), Until: day("2028-03-31")}, "", ""},
		"past two years in all":           {NewTerms{Person: year, Since: day("2027-04-01"), Until: day("2028-04-01")}, "too-long", "Bis 31.03.2028 befristen"},
		"extended with a raise":           {NewTerms{Person: year, Since: day("2027-04-01"), Until: day("2027-12-31"), Pay: ptr(int64(320000))}, "changed", "Nur verlängern"},
		"a raise in the running term":     {NewTerms{Person: year, Since: day("2027-02-01"), Pay: ptr(int64(320000))}, "", ""},
		"a new one after a gap":           {NewTerms{Person: year, Since: day("2027-05-01"), Until: day("2027-12-31")}, "before", "Unbefristet machen"},
		"a gap, but to stand in":          {NewTerms{Person: year, Since: day("2027-05-01"), Until: day("2027-12-31"), Reason: ptr("Vertretung für Mia")}, "", ""},
		"the fourth extension":            {NewTerms{Person: often, Since: day("2027-03-01"), Until: day("2027-04-30")}, "too-often", "Unbefristet machen"},
		"no end any more":                 {NewTerms{Person: often, Since: day("2027-03-01"), Kind: "open"}, "", ""},
		"a fixed term after the training": {NewTerms{Person: learned, Since: day("2027-02-01"), Kind: "fixed", Until: day("2028-01-31"), Pay: ptr(int64(280000))}, "", ""},
		"worked here years ago":           {NewTerms{Person: again, Until: day("2027-12-31")}, "before", "Unbefristet machen"},
		"open ended from the first day":   {NewTerms{Person: again}, "", ""},
		"the trial as long as the term":   {NewTerms{Person: again, Until: day("2027-07-31"), Reason: ptr("Saison"), TrialTo: ptr(day("2027-07-31"))}, "trial", "Bis 28.02.2027 verkürzen"},
		// 633 euros in 2027: ten hours at 14.60.
		"a Minijob at its limit":        {NewTerms{Person: mini, Hours: 10, Days: 3, Pay: ptr(int64(1460))}, "", ""},
		"a Minijob with too many hours": {NewTerms{Person: mini, Hours: 11, Days: 3}, "minijob", "Auf 9,5 Stunden in der Woche gehen"},
		"a Minijob with a raise":        {NewTerms{Person: student, Pay: ptr(int64(66000))}, "minijob", "Auf 7,5 Stunden in der Woche gehen"},
		// 724 euros in 2026 and 18 percent more in the second year.
		"too little for the third year": {NewTerms{Person: learned, Since: day("2026-08-01"), Pay: ptr(int64(80000))}, "trainee-pay", "Auf 876,00 Euro anheben"},
	} {
		look := must(hr.LookAtTerms(c.in, "", civil.Date{}))(t)
		codes := []string{}
		for _, a := range look.Advice {
			codes = append(codes, a.Code)
		}
		if got := strings.Join(codes, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
			continue
		}
		if c.want == "" {
			continue
		}
		if a := look.Advice[0]; a.Do.Label.DE != c.do {
			t.Errorf("%s: recommends %q, want %q", name, a.Do.Label.DE, c.do)
		} else {
			fix, in := press(t, a.Do), c.in
			in.Since = look.Terms.Since
			if fix.Kind != "" {
				in.Kind, in.Until = fix.Kind, fix.Until
			}
			if !fix.Until.IsZero() {
				in.Until = fix.Until
			}
			if fix.TrialTo != nil {
				in.TrialTo = fix.TrialTo
			}
			if fix.Pay != nil {
				in.Pay, in.PayPer = fix.Pay, fix.PayPer
			}
			if fix.Week != nil {
				in.Week, in.Hours, in.Days = fix.Week, 0, 0
			}
			if l := must(hr.LookAtTerms(in, "", civil.Date{}))(t); len(l.Advice) > 0 {
				t.Errorf("%s: still wrong after the change: %+v", name, l.Advice)
			}
		}
	}
}

// What is entered already waits as a card until it is mended.
func TestWaitForTerms(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	card := func() string {
		out := []string{}
		for _, w := range must(hr.waitTerms())(t) {
			out = append(out, w.Name+": "+w.Do.Label.DE)
			must(hr.SetTerms(press(t, *w.Do)))(t)
		}
		return strings.Join(out, ", ")
	}
	if got := card(); got != "" {
		t.Fatalf("waits for nothing: %s", got)
	}
	// Hourly at the limit, and every day longer than agreed.
	must(hr.SetTerms(NewTerms{Person: o.id["mia"], Since: day("2026-01-01"), Kind: "mini", Hours: 9, Days: 3, Pay: ptr(int64(1500)), PayPer: "hour"}))(t)
	must(hr.SetTerms(NewTerms{Person: o.id["ali"], Since: day("2025-08-01"), Kind: "trainee", Pay: ptr(int64(100000)), PayPer: "month", TrialTo: ptr(day("2025-12-31"))}))(t)
	if got := card(); got != "" {
		t.Errorf("a Minijob inside its limit and an apprentice in the second year: %s", got)
	}
	o.at = day("2027-07-05").Time().Add(12 * 3600e9)
	hr = o.as("rita")
	for d := range (civil.Span{From: day("2027-02-01"), To: day("2027-06-30")}).Each {
		if w := d.Weekday(); w == 1 || w == 2 || w == 3 {
			must(o.db.Exec(`INSERT INTO days (person, day, work, confirmed, changed) VALUES (?, ?, '[{"from":480,"to":720}]', 'x', 'x')`, o.id["mia"], d))(t)
		}
	}
	if got := card(); got != "ali: Auf 1.144,00 Euro anheben, mia: Auf 8 Stunden in der Woche gehen" {
		t.Errorf("got %s", got)
	}
	if got := card(); got != "" {
		t.Errorf("mended, but still: %s", got)
	}
}

// An apprenticeship and somebody under 18 have rules of their own.
func TestTermsOfTheYoung(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	// Before there is a file the same can be asked for somebody new.
	if x := must(hr.LookAtTerms(NewTerms{Kind: "trainee", Hours: 40, Days: 5, Since: day("2027-08-01"), Until: day("2030-07-31"), Pay: ptr(int64(50000))}, "", day("2010-05-01")))(t); x.Terms.TrialTo != day("2027-11-30") ||
		x.Terms.Leave < 22.5 || len(x.Advice) != 1 || x.Advice[0].Do.Op != "hirePerson" || x.Advice[0].Do.In["person"] != nil {
		t.Errorf("terms for somebody new: %+v", x)
	}
	// What is easily overlooked is said before and with the hiring: August 1, 2027 is a Sunday.
	young := NewTerms{Kind: "trainee", Hours: 40, Days: 5, Since: day("2027-08-01")}
	want := "Für den Vertrag fehlt noch: das Gehalt und das Ende der Ausbildung. ali arbeitet schon hier. Ist es derselbe Mensch, ändere dort den Vertrag, statt neu einzustellen. " +
		"Ali ist dann noch keine 18: Die Eltern unterschreiben den Vertrag mit, auf Papier. Vor dem ersten Tag muss die Bescheinigung über die erste Untersuchung beim Arzt da sein. " +
		"Erlaubt sind höchstens acht Stunden am Tag und 40 in der Woche, an fünf Tagen. Die meisten Ausbildungen dauern drei Jahre, das wäre bis zum 31. Juli 2030. " +
		"Im ersten Jahr sind mindestens 764 Euro im Monat nötig. Der 1. August 2027 ist ein Sonntag. Der Vertrag kann da beginnen, zum ersten Mal da ist Ali wohl am Montag, 2. August."
	if x := must(hr.LookAtTerms(young, "Ali", day("2010-05-01")))(t); x.Says.DE != want {
		t.Errorf("before the hiring:\n%s\nwant\n%s", x.Says.DE, want)
	}
	if f := must(hr.Hire(Hire{NewTerms: young, Name: "Ali", Start: young.Since, Born: day("2010-05-01")}))(t); !strings.Contains(f.Says.DE, "Für den Vertrag fehlt noch: die Stelle, die Anschrift, das Gehalt und das Ende der Ausbildung. ") || !strings.HasSuffix(f.Says.DE, want[strings.Index(want, "ali arbeitet"):]) {
		t.Errorf("with the hiring: %+v", f.Says)
	}
	// Somebody grown up on a plain Monday: nothing to say.
	if x := must(hr.LookAtTerms(NewTerms{Hours: 40, Days: 5, Since: day("2027-02-01"), Pay: ptr(int64(300000))}, "Nora Neu", civil.Date{}))(t); x.Says.DE != "" {
		t.Errorf("nothing to look out for: %s", x.Says.DE)
	}
	_, err := hr.SetTerms(NewTerms{Hours: 30})
	refused(t, err, "whom")
	_, err = hr.End(Leaving{Last: day("2027-08-01")})
	refused(t, err, "whom")
	f := must(hr.Hire(Hire{NewTerms: NewTerms{Kind: "trainee", Hours: 40, Days: 5, Until: day("2030-07-31"), Leave: ptr(27.0)}, Name: "Kim Klein", Title: "Bäckerin", Start: day("2027-08-01"), Born: day("2010-05-01")}))(t)
	if x := f.Terms[0]; x.TrialTo != day("2027-11-30") || x.Leave != 27 {
		t.Errorf("four months of trial and 27 days: %+v", x)
	}
	_, err = hr.SetTerms(NewTerms{Person: f.Person.ID, Leave: ptr(22.0)})
	refused(t, err, "leave") // 16 on January 1, 2027: 27 workdays, 22.5 days in a week of five
	_, err = hr.SetTerms(NewTerms{Person: f.Person.ID, Hours: 42})
	refused(t, err, "minor-hours")
	if x := must(hr.SetTerms(NewTerms{Person: f.Person.ID, TrialTo: ptr(day("2028-07-31"))}))(t); x.TrialTo != day("2027-11-30") {
		t.Errorf("no trial over four months: %v", x.TrialTo)
	}
	o.at = day("2028-02-01").Time()
	hr = o.as("rita")
	_, err = hr.LookAtLeaving(Leaving{Person: f.Person.ID, By: law.Company})
	refused(t, err, "apprentice")
	if x := must(hr.LookAtLeaving(Leaving{Person: f.Person.ID, By: law.Person}))(t); x.Last != day("2028-02-29") {
		t.Errorf("four weeks: %v", x.Last)
	}
}
