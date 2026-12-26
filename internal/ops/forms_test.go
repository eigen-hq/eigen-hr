package ops

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-kit/form"
)

// What somebody says to a form, and what stands in its fields then. A day in the answer is written as in the
// sentence's week: the example bakery lives today.
func TestASentenceFillsAForm(t *testing.T) {
	s := open(t)
	tom, mia, lena := s.id("Tom Brandt"), s.id("Mia Novak"), s.id("Lena Vogt")
	today := civil.On(time.Now())
	// Months and weekdays in the sentences are counted from today, so that they mean the same on every day of the year.
	far := civil.Of(today.Year(), today.Month()+2, 1)
	end := civil.Of(far.Year(), far.Month()+1, 1).Add(-1)
	at := func(d int) civil.Date { return far.Add(d - 1) }
	lately := today.Add(-3)
	say := strings.NewReplacer(
		"{month}", []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}[far.Month()-1],
		"{Month}", far.Month().String(),
		"{day}", []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}[lately.Weekday()])
	var file struct {
		Terms []struct {
			Pay  int64
			Week [7]int
		}
	}
	s.as("rita.sommer", "getPerson", m{"person": tom}, &file)
	pay := file.Terms[len(file.Terms)-1].Pay
	var pr struct{ Projects []struct{ ID, Name string } }
	s.as("rita.sommer", "listProjects", m{}, &pr)
	project := func(name string) string {
		for _, p := range pr.Projects {
			if p.Name == name {
				return p.ID
			}
		}
		t.Fatalf("no project %s in %v", name, pr)
		return ""
	}
	week := today.Monday().Add(7)
	for _, x := range []struct{ form, about, words, want string }{
		{"extra", "", "Tom bekommt 500 Euro Prämie für die Messe", "cents=50000 person=" + tom + " title=Prämie für die Messe what=money"},
		{"extra", "", "Mia Novak 5 Stunden Mehrarbeit auszahlen", "minutes=300 person=" + mia + " title=Mehrarbeit what=time"},
		{"extra", "", "1.250,50 € Weihnachtsgeld für Lena", "cents=125050 person=" + lena + " title=Weihnachtsgeld what=money"},
		{"extra", "", "Tom gets a bonus of 300 euros for the fair", "cents=30000 person=" + tom + " title=Bonus, fair what=money"},
		{"extra", "", "Zahl Mia 10 Überstunden aus", "minutes=600 person=" + mia + " title=Überstunden what=time"},
		{"extra", "", "Tom Vorschuss 200 Euro abziehen", "cents=-20000 person=" + tom + " title=Vorschuss what=money"},
		{"extra", "", "300 € für Mia und Tom", "cents=30000 what=money"},

		{"terms", tom, "ab {month} 30 Stunden an vier Tagen", "days=[1 2 3 4] since=" + far.String() + " weekly=1800"},
		{"terms", tom, "200 Euro mehr ab dem 1. {month}", fmt.Sprintf("pay=%d since=%s", pay+20000, far)},
		{"terms", tom, "5 % mehr Gehalt, weil er jetzt ausbildet", fmt.Sprintf("pay=%d why=Weil er jetzt ausbildet", (pay*105+50)/100)},
		{"terms", tom, "3.400 Euro im Monat, 38,5 Stunden, Montag bis Donnerstag", "days=[1 2 3 4] pay=340000 per=month weekly=2310"},
		{"terms", tom, "15,50 Euro die Stunde", "pay=1550 per=hour"},
		{"terms", tom, "freitags frei", "days=[1 2 3 4]"},
		{"terms", tom, "befristet bis Ende {month}", "kind=fixed until=" + end.String()},
		{"terms", tom, "from {Month} 30 hours on four days", "days=[1 2 3 4] since=" + far.String() + " weekly=1800"},
		{"terms", tom, "Gehalt um 200 Euro erhöhen", fmt.Sprintf("pay=%d", pay+20000)},
		{"terms", tom, "Gehalt auf 3.500 Euro erhöhen", "pay=350000"},
		{"terms", tom, "ab sofort 3500 brutto", "pay=350000 since=" + today.String()},
		{"terms", tom, "Gehaltserhöhung 3 % ab {month}", fmt.Sprintf("pay=%d since=%s", (pay*103+50)/100, far)},
		{"terms", tom, "arbeitet ab {month} nur noch 50 Prozent", "since=" + far.String() + " weekly=1200"},
		{"terms", tom, "auf 80 Prozent ab {month}, Gehalt 2.600 Euro", "pay=260000 since=" + far.String() + " weekly=1920"},
		{"terms", tom, "Montag, Mittwoch und Freitag je 6 Stunden", "days=[1 3 5] weekly=1080"},
		{"terms", tom, "5 Stunden weniger", "weekly=2100"},
		{"terms", tom, "von 40 auf 30 Stunden", "weekly=1800"},
		{"terms", tom, "Stunden auf 20 reduzieren", "weekly=1200"},

		{"day", "me/" + today.String(), "8 bis 17 Uhr mit 45 Minuten Pause", "break=45 work=[map[from:480 to:1020]]"},
		{"day", "me/" + today.String(), "8-12 und 13-17", "work=[map[from:480 to:720] map[from:780 to:1020]]"},
		{"day", "me/" + today.String(), "7:30 bis 16 Uhr, davon 3 Stunden für Neue Rezepte", "lines=[map[minutes:180 project:" + project("Neue Rezepte") + "]] work=[map[from:450 to:960]]"},
		{"day", "me/" + today.String(), "9 to 5 pm, no break", "break=0 work=[map[from:540 to:1020]]"},
		{"day", "me/" + today.String(), "8 bis 18 Uhr, der Ofen war kaputt", "note=Ofen war kaputt work=[map[from:480 to:1080]]"},
		{"day", "me/" + today.String(), "von 8 bis halb 5", "work=[map[from:480 to:990]]"},
		{"day", "me/" + today.String(), "gar nicht gearbeitet", "lines=[] work=[]"},

		{"shift", "week/" + week.String(), "Dienstag 8 bis 12 Uhr Tom", "day=" + week.Add(1).String() + " from=480 person=" + tom + " to=720"},
		{"shift", "week/" + week.String(), "Mia am Samstag von 6 bis 14", "day=" + week.Add(5).String() + " from=360 person=" + mia + " to=840"},

		{"fix", tom, "3,5 Stunden dazu am {day}, Inventur hat gefehlt", "day=" + lately.String() + " minutes=210 more=true why=Inventur hat gefehlt"},
		{"fix", tom, "gestern 2 Stunden zu viel, falsch gestempelt", "day=" + today.Add(-1).String() + " minutes=120 more=false why=Falsch gestempelt"},
		{"fix", tom, "gestern fehlen 2:30 wegen der Inventur", "day=" + today.Add(-1).String() + " minutes=150 more=true why=Wegen der Inventur"},

		{"details", tom, "zieht zum 1. {month} in die Gartenstraße 5, 10115 Berlin", "from=" + far.String() + " street=Gartenstraße 5 town=10115 Berlin"},
		{"details", tom, "neue Adresse: Am Alten Markt 12a, 50667 Köln", "street=Am Alten Markt 12a town=50667 Köln"},
		{"details", tom, "neue Nummer 0171 2345678, tom@example.org", "ownMail=tom@example.org phone=0171 2345678"},
		{"details", tom, "wohnt jetzt Hauptstr. 12 in 12043 Berlin", "street=Hauptstr. 12 town=12043 Berlin"},
		{"facts", tom, "IBAN DE89 3704 0044 0532 0130 00, wechselt zur TK", "iban=DE89370400440532013000 insurer=TK"},
		{"facts", tom, "Steuer-ID 12 345 678 901 und 65 170839 J 003", "socialNo=65170839J003 taxId=12345678901"},

		{"end", tom, "hat heute gekündigt", "arrives=" + today.String() + " by=person"},
		{"end", tom, "Aufhebungsvertrag zum 28. {month}", "by= last=" + at(28).String()},
		{"end", tom, "wir kündigen zum Ende {month}", "by=company last=" + end.String()},

		{"closing", "", "Betriebsferien vom 3. bis 14. {month}", "first=" + at(3).String() + " last=" + at(14).String()},
		{"times", "", "freitags ab 14 Uhr nicht", "times=[map[from:840 to:1440 weekday:5]]"},
		{"times", "", "Montag und Mittwoch gar nicht, donnerstags nur bis 12 Uhr", "times=[map[from:0 to:1440 weekday:1] map[from:0 to:1440 weekday:3] map[from:720 to:1440 weekday:4]]"},
		{"times", "", "dienstags erst ab 10 Uhr", "times=[map[from:0 to:600 weekday:2]]"},
		{"times", "", "am Wochenende nie", "times=[map[from:0 to:1440 weekday:6] map[from:0 to:1440 weekday:0]]"},
		{"times", "", "donnerstags zwischen 12 und 14 Uhr nicht", "times=[map[from:720 to:840 weekday:4]]"},
		{"times", "", "dienstags ab halb 3 nicht", "times=[map[from:870 to:1440 weekday:2]]"},
		{"times", "", "am 3. {month} nicht", "day=" + at(3).String()},
	} {
		x.words = say.Replace(x.words)
		var r form.Read
		if code, body := s.as("rita.sommer", "readForm", m{"form": x.form, "about": x.about, "words": x.words}, &r); code != 200 {
			t.Fatalf("%s: %d %s", x.words, code, body)
		}
		var got []string
		for k, v := range r.Fields {
			if v.Quote != "" && !strings.Contains(x.words, v.Quote) {
				t.Errorf("%q: %s quotes %q, which is not in it", x.words, k, v.Quote)
			}
			val := v.Value
			if n, ok := val.(float64); ok {
				val = json.Number(fmt.Sprint(int64(n)))
			}
			got = append(got, fmt.Sprintf("%s=%v", k, val))
		}
		if r.More || r.Alone {
			t.Errorf("%s, %q: a model is asked about what the rules have read", x.form, x.words)
		}
		slices.Sort(got)
		if g := strings.Join(got, " "); g != x.want {
			t.Errorf("%s, %q:\n got %s\nwant %s", x.form, x.words, g, x.want)
		}
	}
	// Wrong is worse than nothing: what can be meant in two ways stays open.
	for _, x := range [][4]string{
		{"terms", tom, "um 5 Stunden", "weekly"},
		{"terms", tom, "80 Prozent", "pay"},
		{"day", "me/" + today.String(), "10 Stunden gearbeitet", "note"},
		{"day", "me/" + today.String(), "22 bis 6 Uhr", "work"},
		{"times", "", "mittwochs 3 Stunden nicht", "times"},
	} {
		var r form.Read
		s.as("rita.sommer", "readForm", m{"form": x[0], "about": x[1], "words": x[2]}, &r)
		if v, ok := r.Fields[x[3]]; ok || !r.More && x[0] != "times" { // a rule alone reads the times
			t.Errorf("%s, %q: %s=%v, more=%v", x[0], x[2], x[3], v.Value, r.More)
		}
	}
	// What somebody earns is read for a form only by who may see it.
	if code, _ := s.as("lena.vogt", "readForm", m{"form": "terms", "about": tom, "words": "200 Euro mehr"}, nil); code != 403 {
		t.Errorf("a lead reads the pay through the form: %d", code)
	}
	if code, body := s.as("tom.brandt", "readForm", m{"form": "day", "about": mia + "/" + today.String(), "words": "bis 18 Uhr"}, nil); code != 403 {
		t.Errorf("a colleague's day is read through the form: %d %s", code, body)
	}
}
