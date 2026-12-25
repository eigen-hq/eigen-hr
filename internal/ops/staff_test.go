package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/who"
)

// heard is a model that says the same to everything and keeps what it was told.
type heard struct {
	answers
	told *string
}

func (h heard) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	*h.told = string(b)
	return h.answers.RoundTrip(r)
}

type person struct {
	Person, Name, Start, LeadName, Insurer string
	Hours                                  float64
	Left                                   *float64
	Pay                                    int64
}

type line struct {
	person  `json:"entry"`
	Skip    string
	Account bool
	Notes   []struct {
		Field, Words string
		Stops        bool
	}
}

type lines struct {
	People  []json.RawMessage
	Strange []string
	ByEye   bool
	Says    string
}

// entries are what enterStaff takes, as they came.
func (l lines) entries(n int) []json.RawMessage {
	out := []json.RawMessage{}
	for _, p := range l.People[:n] {
		var x struct{ Entry json.RawMessage }
		_ = json.Unmarshal(p, &x)
		out = append(out, x.Entry)
	}
	return out
}

func (l lines) at(t *testing.T, i int) (x line) {
	t.Helper()
	if i >= len(l.People) {
		t.Fatalf("only %d people", len(l.People))
	}
	if err := json.Unmarshal(l.People[i], &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func TestAStaffList(t *testing.T) {
	s := open(t)
	s.k.AI.URL = "" // the rules alone
	const csv = "Bäckerei Krume, Stand heute\r\n\r\nPers.-Nr.;Name, Vorname;Eintritt;Wochenstunden;Arbeitstage;Bruttogehalt;Resturlaub;Krankenkasse;Vorgesetzter;Schuhgröße\r\n" +
		"101;Übel, Björn;01.02.2015;40;5;3.100,00;4,5;AOK;Lena Vogt;44\r\n" +
		"102;Klein, Kim;1.9.2019;zwanzig;3;;;TK;Björn Übel;38\r\n" +
		"3;Brandt, Tom;01.01.2022;40;5;2.900,00;;;;43\r\n" +
		"104;Summe;;;;;;;;\r\n"
	f, err := s.k.Files.Put(t.Context(), "liste.csv", strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := s.as("lena.vogt", "readStaffList", m{"file": f.ID}, nil); c != 403 {
		t.Errorf("a lead reads the list: %d", c)
	}
	var l lines
	s.as("rita.sommer", "readStaffList", m{"file": f.ID}, &l)
	bjoern, kim, tom := l.at(t, 0), l.at(t, 1), l.at(t, 2)
	if bjoern.Name != "Björn Übel" || bjoern.Start != "2015-02-01" || bjoern.Pay != 310000 || bjoern.Left == nil || *bjoern.Left != 4.5 || len(bjoern.Notes) != 0 {
		t.Errorf("%+v", bjoern)
	}
	if want := "Bei Björn Übel steht nicht dabei: die Stelle und das Team. Bei Kim Klein steht nicht dabei: das Gehalt, die Stelle, das Team und der Resturlaub. Das lässt sich später nachtragen. Nach dem Resturlaub frage ich danach in einem Rutsch."; l.Says != want {
		t.Errorf("what the list does not hold: %q", l.Says)
	}
	if !strings.Contains(fmt.Sprint(kim.Notes), "„zwanzig“") || kim.LeadName != "Björn Übel" {
		t.Errorf("%+v", kim)
	}
	if tom.Skip != "here" || fmt.Sprint(l.Strange) != "[Schuhgröße]" || l.ByEye {
		t.Errorf("%+v, %+v", tom, l)
	}
	kept := func() (n int) {
		_ = s.k.DB.Reader(t.Context()).QueryRowContext(t.Context(), `SELECT count(*) FROM x_lists`).Scan(&n)
		return n
	}
	if kept() != 1 {
		t.Error("nobody remembers to delete the list")
	}
	// A line somebody has to look at first stops all of it; without it the rest goes in.
	if c, b := s.as("rita.sommer", "enterStaff", m{"people": l.entries(4)}, nil); c == 200 {
		t.Errorf("the line with the sum went in: %s", b)
	}
	var in struct{ People []hr.Person }
	s.as("rita.sommer", "enterStaff", m{"people": l.entries(3)}, &in)
	if len(in.People) != 2 || kept() != 0 {
		t.Errorf("%d people, %d lists", len(in.People), kept())
	}
	var b struct {
		Person struct{ Lead string }
		Leave  struct {
			Left   float64
			Unsure bool
		}
	}
	s.as("rita.sommer", "getPerson", m{"person": s.id("Björn Übel")}, &b)
	if b.Person.Lead != s.id("Lena Vogt") || b.Leave.Left != 4.5 || b.Leave.Unsure {
		t.Errorf("%+v", b)
	}
	// Whose leave nobody knows is asked about, and one answer ends it.
	var o struct{ People []struct{ ID, Name string } }
	s.as("rita.sommer", "listOpenBalances", m{}, &o)
	if len(o.People) != 1 || o.People[0].Name != "Kim Klein" {
		t.Fatalf("%+v", o)
	}
	// Until then an assistant hears that nobody knows, and no number that looks like it.
	rita := bakery[slices.IndexFunc(bakery, func(p who.Person) bool { return p.Username == "rita.sommer" })]
	rita.Via, rita.Lang = who.Assistant, "de"
	for op, in := range map[string]string{"getLeave": `{"person":"` + o.People[0].ID + `"}`, "getPerson": `{"person":"` + o.People[0].ID + `"}`} {
		_, b, err := s.k.R.Tell(who.With(t.Context(), rita), op, []byte(in))
		if err != nil || !strings.Contains(string(b), "weiß ich deshalb nicht") || strings.Contains(string(b), `"left"`) || strings.Contains(string(b), `"taken"`) {
			t.Errorf("%s: %v %s", op, err, b)
		}
	}
	s.as("rita.sommer", "keepBalances", m{"people": []m{{"person": o.People[0].ID, "left": 0}}}, &struct{}{})
	if s.as("rita.sommer", "listOpenBalances", m{}, &o); len(o.People) != 0 {
		t.Errorf("%+v", o)
	}
	// Rows copied from a spreadsheet, and things that are no list.
	s.as("rita.sommer", "readStaffList", m{"words": "Vorname\tNachname\tSeit\nPia\tPfau\t01.04.2020\n"}, &l)
	if p := l.at(t, 0); p.Name != "Pia Pfau" || p.Start != "2020-04-01" {
		t.Errorf("%+v", p)
	}
	old, err := s.k.Files.Put(t.Context(), "alt.xls", bytes.NewReader([]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")))
	if err != nil {
		t.Fatal(err)
	}
	for want, in := range map[string]m{"old-list": {"file": old.ID}, "no-list": {"words": "Hallo, wie geht es dir?"}} {
		if c, b := s.as("rita.sommer", "readStaffList", in, nil); c != 400 || !strings.Contains(b, want) {
			t.Errorf("%s: %d %s", want, c, b)
		}
	}
}

func TestTheModelReadsAList(t *testing.T) {
	s := open(t)
	told := ""
	model := func(a string) {
		s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: heard{answers(a), &told}}
	}
	// Unusual columns are sorted by their names; nothing about anybody leaves.
	model(`{"header":0,"columns":[{"column":0,"field":"name"},{"column":1,"field":"start"},{"column":2,"field":"shoe"},{"column":9,"field":"pay"}]}`)
	var l lines
	s.as("rita.sommer", "readStaffList", m{"words": "Wer\tDabei ab\tLiebt\nPia Pfau\t01.04.2020\tRoggen\n"}, &l)
	if p := l.at(t, 0); p.Name != "Pia Pfau" || p.Start != "2020-04-01" || fmt.Sprint(l.Strange) != "[Liebt]" {
		t.Errorf("%+v, %v", p, l.Strange)
	}
	if strings.Contains(told, "Pfau") || strings.Contains(told, "2020") || !strings.Contains(told, "Dabei ab") {
		t.Errorf("the model was told %s", told)
	}
	// Running text is copied, and only what stands there counts.
	model(`{"people":[{"values":[{"field":"name","value":"Pia Pfau"},{"field":"start","value":"1. April 2020"},{"field":"hours","value":"40"},{"field":"insurer","value":"AOK"}]}]}`)
	s.as("rita.sommer", "readStaffList", m{"words": "Bei uns arbeitet Pia  Pfau, seit dem 1. April 2020. Sie macht 30 Stunden."}, &l)
	if p := l.at(t, 0); p.Name != "Pia Pfau" || p.Start != "2020-04-01" || p.Hours != 0 || p.Insurer != "" || !l.ByEye {
		t.Errorf("%+v", p)
	}
}
