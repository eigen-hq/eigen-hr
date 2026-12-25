package ops

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// One search finds what a few words or a whole question name, and only what the asker sees anyway.
func TestSearch(t *testing.T) {
	s := open(t)
	_, baker := s.applicants("Bäcker")
	kim := baker[0]
	s.as("rita.sommer", "keepHouseRule", m{"question": "Darf ich meinen Hund mitbringen?", "answer": "In die Büros gern, in die Backstube nie."}, nil)
	find := func(user, q string) (out []string) {
		var got found
		if code, body := s.as(user, "search", m{"query": q}, &got); code != 200 {
			t.Fatalf("%s: %s", q, body)
		}
		for _, h := range got.Results {
			if !strings.HasSuffix(h.URL, "/to/"+h.Kind+"/"+h.ID) || !strings.HasPrefix(h.URL, "http") {
				t.Errorf("%s opens at %q", h.Title, h.URL)
			}
			out = append(out, h.Kind+" "+h.Title)
		}
		return out
	}
	last := kim.Name[strings.LastIndex(kim.Name, " ")+1:]
	for _, c := range []struct{ user, q, want string }{
		{"tom.brandt", "nov", "person Mia Novak"},
		{"tom.brandt", "mia novak", "person Mia Novak"},
		{"tom.brandt", "Was gibt es Neues bei Novak?", "person Mia Novak"},
		{"tom.brandt", "Kann mein Hund mit ins Büro?", "rule Darf ich meinen Hund mitbringen?"},
		{"tom.brandt", "Hunde", "rule Darf ich meinen Hund mitbringen?"},
		{"tom.brandt", "Fahrrad", "rule Kann ich mein Fahrrad im Hof abstellen?"}, // „links neben der Rampe“
		{"tom.brandt", "neue rezepte", "project Neue Rezepte"},
		{"rita.sommer", "Wie lange ist die Kündigungsfrist?", "paper Arbeitsvertrag"}, // by what stands in it
		{"rita.sommer", last, "applicant " + kim.Name},
		{"rita.sommer", kim.Mail, "applicant " + kim.Name},
	} {
		if got := find(c.user, c.q); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s finds for %q: %q, not %q", c.user, c.q, got, c.want)
		}
	}
	for user, q := range map[string]string{"tom.brandt": last, "lena.vogt": "Kündigungsfrist", "carla.weiss": "Nebenjob", "klara.busch": kim.Mail, "paul.winter": "  "} {
		if got := find(user, q); len(got) > 0 {
			t.Errorf("%s finds for %q what is not theirs: %q", user, q, got)
		}
	}
	var all found
	s.as("rita.sommer", "search", m{"query": "Arbeitsvertrag"}, &all)
	if len(all.Results) == 0 {
		t.Fatal("who looks after people finds no contract")
	}
	for _, h := range all.Results {
		if h.Title != "Arbeitsvertrag" {
			continue // one that only speaks of it
		}
		if got := find("tom.brandt", "Arbeitsvertrag "+h.Text.DE); h.Kind != "paper" || strings.Contains(strings.Join(got, " "), "paper") {
			t.Errorf("a colleague finds for the contract of %s: %q", h.Text.DE, got)
		}
	}
	var letter hr.Paper
	s.as("rita.sommer", "keepPaper", m{"person": s.id("Tom Brandt"), "kind": "letter", "title": "Dank für zehn Jahre", "words": "Danke, Tom."}, &letter)
	if got := find("tom.brandt", "zehn jahre"); len(got) > 0 {
		t.Errorf("a draft is found before it is sent: %q", got)
	}
	s.as("rita.sommer", "sendPaper", m{"id": letter.ID}, nil)
	if got := find("tom.brandt", "zehn jahre"); len(got) != 1 || got[0] != "paper Dank für zehn Jahre" {
		t.Errorf("one's own letter: %q", got)
	}
	if got := find("tom.brandt", "danke"); len(got) != 1 || got[0] != "paper Dank für zehn Jahre" {
		t.Errorf("one's own letter by its words: %q", got)
	}
	if got := find("lena.vogt", "zehn jahre"); len(got) > 0 {
		t.Errorf("a lead finds a letter: %q", got)
	}
}
