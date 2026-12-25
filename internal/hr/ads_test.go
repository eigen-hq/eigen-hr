package hr

import (
	"slices"
	"strings"
	"testing"
)

func TestReadPay(t *testing.T) {
	for _, c := range []struct {
		in, words, rest string
		want            PayRange
	}{
		{"3.000 bis 3.300 Euro im Monat", "3.000 bis 3.300 Euro im Monat", "", PayRange{300000, 330000, "month"}},
		{"2.800-3.200 € brutto, plus Zuschläge nachts", "2.800 bis 3.200 Euro im Monat", "plus Zuschläge nachts", PayRange{280000, 320000, "month"}},
		{"14,60 bis 16 Euro in der Stunde", "14,60 bis 16 Euro in der Stunde", "", PayRange{1460, 1600, "hour"}},
		{"15,50 € / Stunde", "15,50 Euro in der Stunde", "", PayRange{1550, 1550, "hour"}},
		{"€42,000 to €48,000 a year plus bonus", "42.000 bis 48.000 Euro im Jahr", "plus bonus", PayRange{4200000, 4800000, "year"}},
		{"ab 3.000 Euro im Monat", "ab 3.000 Euro im Monat", "", PayRange{300000, 0, "month"}},
		{"14,50 Euro die Stunde", "14,50 Euro in der Stunde", "", PayRange{1450, 1450, "hour"}},
		{"15 €/Std., Sonntag mehr", "15 Euro in der Stunde", "Sonntag mehr", PayRange{1500, 1500, "hour"}},
		{"3.100 Euro monatlich", "3.100 Euro im Monat", "", PayRange{310000, 310000, "month"}},
		{"600 Euro die Woche", "", "600 Euro die Woche", PayRange{}},
		{"120 € pro Tag plus Trinkgeld", "", "120 € pro Tag plus Trinkgeld", PayRange{}},
		{"nach Tarif", "", "nach Tarif", PayRange{}},
		{"13 Gehälter", "", "13 Gehälter", PayRange{}},
		{"", "", "", PayRange{}},
	} {
		got, rest := readPay(c.in)
		if got != c.want || rest != c.rest {
			t.Errorf("%q: %+v and %q", c.in, got, rest)
		}
		if w := got.Words().DE; w != c.words {
			t.Errorf("%q reads %q", c.in, w)
		}
	}
}

func TestAds(t *testing.T) {
	// Measured by the minimum wage of the day the job begins: 13.90 until the end of 2026, then 14.60.
	hour := Job{PayRange: PayRange{1450, 1450, "hour"}, Start: day("2027-01-15")}
	if n := adPay(hour, day("2026-12-20")); len(n) != 1 || n[0].words().DE != "Das liegt unter dem Mindestlohn, der am 15. Januar 2027 gilt. Für diese Stunden sind es dann mindestens 14,60 Euro." {
		t.Errorf("14.50 for a job from January: %+v", n)
	}
	if hour.Start = day("2026-12-28"); len(adPay(hour, day("2026-12-20"))) != 0 {
		t.Error("14.50 is enough in December")
	}
	o := newOffice(t)
	rita := o.as("rita")
	codes := func(j Job) (out []string) {
		for _, n := range j.Notes {
			out = append(out, n.Code)
		}
		return out
	}
	// What is missing or not allowed is said by rule.
	j := must(rita.KeepJob(Job{Title: "Bäcker (m/w/d)", Hours: "20 bis 30 Stunden", Pay: "10 bis 12 Euro in der Stunde", Words: "Schick uns deine letzte Lohnabrechnung mit."}))(t)
	if got := codes(j); !slices.Equal(got, []string{"history", "wage", "address"}) {
		t.Errorf("%v", got)
	}
	// Numbers count before words, and what comes with them stays.
	j.Pay, j.PayRange, j.Words, j.Street, j.Town, j.Until = "plus Brot für zu Hause", PayRange{150000, 180000, "month"}, "Komm zu uns.", "Beispielweg 12", "10999 Berlin", day("2027-01-31")
	j = must(rita.KeepJob(j))(t)
	if j.Pay != "1.500 bis 1.800 Euro im Monat, plus Brot für zu Hause" || len(j.Notes) != 0 {
		t.Errorf("%q, %v", j.Pay, codes(j))
	}
	must(rita.OpenJob(j.ID))(t)
	out := o.as("rita")
	out.By = Actor{}
	p := must(out.PublicJobs())(t)
	if len(p) != 1 || p[0].Postcode != "10999" || p[0].Town != "Berlin" || !slices.Equal(p[0].Employment, []string{"PART_TIME"}) {
		t.Fatalf("%+v", p)
	}
	if x := must(rita.JobText(j.ID, "https://krume.test/join/"))(t); !strings.Contains(x, "Arbeitsort: Beispielweg 12, 10999 Berlin\n") || !strings.Contains(x, "Bewerben bis: 31. Januar 2027\n") || !strings.HasSuffix(x, "https://krume.test/join/baecker\n") {
		t.Error(x)
	}
	// After its last day it is gone from the page at once, and closed by the next round.
	o.at = day("2027-02-01").Time()
	out = o.as("rita")
	if p := must(out.PublicJobs())(t); len(p) != 0 {
		t.Errorf("%+v", p)
	}
	must(o.app().Round())(t)
	if j := must(o.as("rita").Jobs())(t)[0]; j.State != "closed" {
		t.Error(j.State)
	}

	// A range from those with the same work, by the month for the hours of the job; a lead does not get it.
	if p := must(o.as("rita").OfferPay(Job{Title: "Bäcker (m/w/d)", Hours: "40 Stunden", Team: "Backstube"}))(t); p == nil || p.Per != "month" || p.From%5000 != 0 || p.To <= p.From {
		t.Errorf("%+v", p)
	}
	_, err := o.as("lena").OfferPay(Job{Title: "Bäcker"})
	refused(t, err, "not-yours")
}
