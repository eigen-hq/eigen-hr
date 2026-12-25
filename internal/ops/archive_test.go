package ops

import (
	"archive/zip"
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"
)

func unzip(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("no archive: %v: %.300s", err, b)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		c, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if out[f.Name] != "" || strings.Contains(f.Name, "..") || strings.HasPrefix(f.Name, "/") {
			t.Errorf("a bad name: %q", f.Name)
		}
		out[f.Name] = string(c)
	}
	return out
}

// Everyone gets all about themselves and nothing about others, and a company gets everything.
func TestArchive(t *testing.T) {
	s := open(t)
	get := func(user, who string) (int, []byte) { return s.get(user, "/api/archive/"+who+".zip?lang=de") }
	mia, tom, lena := s.id("Mia Novak"), s.id("Tom Brandt"), s.id("Lena Vogt")

	code, b := get("tom.brandt", tom)
	if code != 200 {
		t.Fatalf("Tom's own: %d %.200s", code, b)
	}
	own := unzip(t, b)
	page, raw := own["Zum Lesen.html"], own["Für Programme.json"]
	for _, want := range []string{"Tom Brandt", "3.150,00", "DE02120300000000202051", "Rita Sommer", `href="Abrechnungen/`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if !strings.HasPrefix(own["Dokumente/Arbeits- und Verdienstbescheinigung "+strings.Split(strings.Split(raw, `"made": "`)[1], "T")[0]+".pdf"], "%PDF") {
		t.Errorf("the confirmation is missing: %v", len(own))
	}
	for name, c := range own {
		if !strings.HasSuffix(name, ".pdf") && (strings.Contains(c, "Mia Novak") || strings.Contains(c, "Carla") || strings.Contains(c, "why_wait")) {
			t.Errorf("%s says something about others", name)
		}
	}

	for _, c := range []struct {
		user, who string
		want      int
	}{{"lena.vogt", tom, 403}, {"tom.brandt", mia, 403}, {"tom.brandt", "company", 403}, {"lena.vogt", "company", 403}, {"rita.sommer", lena, 200}, {"rita.sommer", "nobody", 404}} {
		if got, b := get(c.user, c.who); got != c.want {
			t.Errorf("%s takes %s: %d instead of %d: %.200s", c.user, c.who, got, c.want, b)
		}
	}

	_, b = get("rita.sommer", "company")
	all := unzip(t, b)
	if n := strings.Count(all["Tabellen/Angaben.csv"], "\r\n"); n != 18 {
		t.Errorf("%d lines for seventeen people", n)
	}
	for name, c := range all {
		if strings.HasSuffix(name, ".csv") && !strings.HasPrefix(c, "\ufeff") {
			t.Errorf("%s has no mark", name)
		}
	}
	if !strings.Contains(all["Tabellen/Dokumente.csv"], "Akten/Tom Brandt 105/Dokumente/") || all["Lies mich.txt"] == "" {
		t.Error("the company's archive does not say where the papers are")
	}
	// It stands in the log, once for each time.
	var log struct {
		Acts []struct{ Title, Note string }
	}
	s.as("rita.sommer", "listLog", m{"ref": "person/" + tom}, &log)
	if len(log.Acts) == 0 || !strings.Contains(log.Acts[0].Title, "ata along") && !strings.Contains(log.Acts[0].Title, "Daten mitgenommen") {
		t.Errorf("the log does not say it: %+v", log.Acts)
	}
}

// One click brings everybody all about themselves, their file and their talks, and nobody else opens it.
func TestOwnCopy(t *testing.T) {
	s := open(t)
	s.as("tom.brandt", "addRoutine", m{"title": "Every morning", "task": "TOMS-ORDER", "time": "08:00"}, nil)
	var c struct {
		File  struct{ ID int64 }
		Parts []struct{ What string }
	}
	s.as("tom.brandt", "exportMe", m{}, &c)
	at := "/api/files/" + strconv.FormatInt(c.File.ID, 10)
	code, b := s.get("tom.brandt", at)
	if code != 200 {
		t.Fatalf("Tom's copy: %d %.200s", code, b)
	}
	z := unzip(t, b)
	page := z["Zum Lesen.html"]
	for _, want := range []string{"3.150,00", "DE02120300000000202051", "Rita Sommer und du selbst sehen deine ganze Akte", "TOMS-ORDER", "Krankmeldungen gehen nach drei Jahren"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	papers := 0
	for name, c := range z {
		if strings.HasPrefix(c, "%PDF") {
			papers++
		}
		if !strings.HasSuffix(name, ".pdf") && (strings.Contains(c, "Mia Novak") || strings.Contains(c, "Carla") || strings.Contains(c, "why_wait")) {
			t.Errorf("%s says something about others", name)
		}
	}
	if papers < 3 || !strings.Contains(z["Dateien/Akte.json"], `"iban": "DE02120300000000202051"`) {
		t.Errorf("%d papers, and the file for programs: %.80s", papers, z["Dateien/Akte.json"])
	}
	for _, other := range []string{"rita.sommer", "lena.vogt"} {
		if code, _ := s.get(other, at); code != 404 {
			t.Errorf("%s opens Tom's copy: %d", other, code)
		}
	}
	var periods struct{ Periods []struct{ What string } }
	if s.as("tom.brandt", "listPeriods", m{}, &periods); len(periods.Periods) != 15 {
		t.Errorf("%d periods: %+v", len(periods.Periods), periods.Periods)
	}
	if s.as("rita.sommer", "listPeriods", m{}, &periods); len(periods.Periods) != 16 || periods.Periods[0].What != "Zuletzt gelöscht" {
		t.Errorf("who looks after people is not told what went: %+v", periods.Periods)
	}
}
