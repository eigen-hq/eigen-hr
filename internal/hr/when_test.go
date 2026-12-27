package hr

import (
	"testing"
	"time"
)

// "Can I have a week off in March?" in one sentence: the rule reads the days,
// and what it is not sure of it leaves to somebody who can ask back.
func TestDaysInWords(t *testing.T) {
	o := newOffice(t) // today is Wednesday, 13 January 2027
	tom, rita := o.as("tom"), o.as("rita")
	for _, who := range []string{"mia", "ali"} {
		must(o.as(who).AskLeave(Ask{Kind: "leave", First: day("2027-03-01"), Last: day("2027-03-05")}))(t)
	}
	for words, want := range map[string]string{
		"8. bis 12. März":                         "2027-03-08 2027-03-12",
		"Vom 8. bis zum 12. März bitte":           "2027-03-08 2027-03-12",
		"vom 8.3. bis 12.3.":                      "2027-03-08 2027-03-12",
		"8.–12.3.":                                "2027-03-08 2027-03-12",
		"8.3.2028 bis 10.3.2028":                  "2028-03-08 2028-03-10",
		"8 to 12 March":                           "2027-03-08 2027-03-12",
		"28. Dezember bis 5. Januar":              "2027-12-28 2028-01-05",
		"Ich möchte am 8. März frei haben":        "2027-03-08 2027-03-08",
		"eine Woche ab dem 8. März":               "2027-03-08 2027-03-12",
		"Im März eine Woche, ab dem 8.":           "2027-03-08 2027-03-12",
		"die Woche vom 8. März":                   "2027-03-08 2027-03-12",
		"zwei Wochen ab 10.3.":                    "2027-03-10 2027-03-23",
		"3 Tage ab dem 11. März":                  "2027-03-11 2027-03-15",
		"a week from 8 March":                     "2027-03-08 2027-03-12",
		"morgen":                                  "2027-01-14 2027-01-14",
		"übermorgen Nachmittag":                   "2027-01-15 2027-01-15 afternoon",
		"heute und morgen":                        "2027-01-13 2027-01-14",
		"am Freitag":                              "2027-01-15 2027-01-15",
		"nächste Woche":                           "2027-01-18 2027-01-22",
		"nächste Woche Montag bis Mittwoch":       "2027-01-18 2027-01-20",
		"nächsten Freitag":                        "2027-01-22 2027-01-22",
		"KW 10":                                   "2027-03-08 2027-03-12",
		"zweite Woche im März":                    "2027-03-08 2027-03-12",
		"letzte Märzwoche":                        "2027-03-29 2027-04-02",
		"Eine Woche im März":                      "2027-03-08 2027-03-12 best", // on the 1st two of the team are away
		"I would like a week off in early May":    "2027-05-03 2027-05-07 best",
		"Ich möchte Ende März eine Woche frei":    "2027-03-22 2027-03-26 best",
		"zwei Wochen im Juli":                     "2027-07-05 2027-07-16 best",
		"am 14. Januar Überstunden abbauen":       "2027-01-14 2027-01-14 comp",
		"ab dem 8. März":                          "until",
		"Urlaub im März":                          "words",
		"31. April":                               "words",
		"Mein Kind ist krank":                     "words",
		"eine Woche im März, aber nicht mit Tom":  "words",
		"jeden Freitag im März":                   "words",
		"am 8. März oder am 9. März":              "words",
		"Sonderurlaub für die Hochzeit am 8. Mai": "words",
		"": "words",
	} {
		w, err := tom.When(Ask{}, words)
		got := w.First.String() + " " + w.Last.String()
		if w.Part != "" {
			got += " " + w.Part
		}
		if w.Best {
			got += " best"
		}
		if w.Kind == "comp" {
			got += " comp"
		}
		if err != nil {
			got = code(err)
		}
		if got != want {
			t.Errorf("%q: %s, want %s", words, got, want)
		}
	}
	// Who looks after people also enters what is just behind.
	if w := must(rita.When(Ask{Person: o.id["tom"]}, "4. bis 5. Januar"))(t); w.First != day("2027-01-04") {
		t.Errorf("entered afterwards: %+v", w)
	}
	// What stands in the way is said with the days it is about.
	must(tom.AskLeave(Ask{Kind: "leave", First: day("2027-03-08"), Last: day("2027-03-12")}))(t)
	if l := must(tom.LookAtWords(Ask{}, "10. März"))(t); l.Took == nil || l.Took.First != day("2027-03-10") || len(l.Snags) != 1 || l.Snags[0].Says.DE != "Da bist du schon weg. Eingetragen ist schon: Urlaub vom 8.3. bis 12.3." {
		t.Errorf("away already: %+v", l)
	}
	if l := must(tom.LookAtWords(Ask{}, "eine Woche im April"))(t); l.Took == nil || !l.Took.Best || len(l.Snags) != 0 || l.Days == 0 {
		t.Errorf("a week in April: %+v", l)
	}
}

// Just after midnight a stamp, in UTC, still says the day before. What counts is the day at the company.
func TestTheDayOfAStamp(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	d := &Do{In: berlin}
	for stamp, want := range map[string]string{
		"2026-12-26T23:30:00Z": "2026-12-27", "2027-07-01T22:10:00Z": "2027-07-02",
		"2026-12-26T12:00:00Z": "2026-12-26", "2026-12-26": "2026-12-26", "": "",
	} {
		if got := d.date(stamp).String(); got != want {
			t.Errorf("%q is %q, not %q", stamp, got, want)
		}
	}
}
