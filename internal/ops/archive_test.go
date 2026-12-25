package ops

import (
	"archive/zip"
	"bytes"
	"io"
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
