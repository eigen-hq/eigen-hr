package ops

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// talk is the last one somebody had.
func (s *shop) talk(user string) string {
	var l struct{ Before []struct{ ID string } }
	if s.as(user, "getOneOnOnes", m{}, &l); len(l.Before) == 0 {
		s.Fatalf("%s had no talk", user)
	}
	return l.Before[0].ID
}

// A talk is between two people: nothing of it is in the log, on anybody else's
// page or among the mails that did not get out.
func TestATalkStaysBetweenTwo(t *testing.T) {
	s := open(t)
	const secret = "NUR-UNTER-UNS"
	carla := s.id("Carla Weiß")
	var today struct {
		Waits []struct {
			ID string
			Do struct {
				Op string
				In m
			}
		}
	}
	s.as("jonas.reuter", "getToday", m{}, &today)
	i := 0
	for i < len(today.Waits) && today.Waits[i].ID != "talk-"+carla {
		i++
	}
	if i == len(today.Waits) {
		t.Fatalf("Carla's talk is due: %+v", today.Waits)
	}
	var x hr.Talk
	s.as("jonas.reuter", today.Waits[i].Do.Op, today.Waits[i].Do.In, &x)
	if code, body := s.as("carla.weiss", "keepThoughts", m{"id": x.ID, "well": secret}, nil); code != http.StatusOK || !strings.Contains(body, secret) {
		t.Fatalf("Carla writes something down: %d %s", code, body)
	}
	if _, body := s.as("jonas.reuter", "getOneOnOne", m{"id": x.ID}, nil); strings.Contains(body, secret) || !strings.Contains(body, "Carla fragt bei drei Brautpaaren nach") {
		t.Errorf("Jonas reads what was agreed last time, and not what Carla keeps: %s", body)
	}
	var out sortedOut
	s.as("jonas.reuter", "sortAgreements", m{"id": x.ID, "words": "Das Gespräch war gut. Carla macht bis zum 31.3. den Schlüsseldienst. Die Firma zahlt den Kurs, " + secret + "."}, &out)
	if len(out.Points) != 2 || out.Points[0].Who != "person" || out.Points[0].Day.IsZero() || out.Points[1].Who != "company" || len(out.Rest) != 1 {
		t.Fatalf("two points and a rest: %+v", out)
	}
	out.Points[1].Who = "lead"
	s.as("jonas.reuter", "keepAgreements", m{"id": x.ID, "points": out.Points}, &x)
	s.as("carla.weiss", "confirmAgreements", m{"id": x.ID}, &x)
	if x.State != "done" {
		t.Errorf("agreed: %+v", x)
	}
	s.as("carla.weiss", "askForOneOnOne", m{"with": s.id("Jonas Reuter")}, &x)
	if _, _, err := s.k.DB.Exec(t.Context(), `UPDATE kit_job SET state = 'failed' WHERE kind = 'mail'`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		op string
		in m
	}{{"listLog", m{}}, {"getToday", m{}}, {"getPerson", m{"person": carla}}, {"getOneOnOnes", m{"person": carla}}, {"exportPerson", m{"person": carla}}} {
		if code, body := s.as("rita.sommer", c.op, c.in, nil); code != http.StatusOK || strings.Contains(body, secret) || strings.Contains(body, x.ID) || strings.Contains(body, "möchte mit dir sprechen") || strings.Contains(body, "OneOnOne\"") && c.op == "listLog" {
			t.Errorf("Rita reads too much in %s: %d %.1500s", c.op, code, body)
		}
	}
}

// What the model answers counts only if it was said, and the day is read by a rule.
func TestOnlyWhatWasSaid(t *testing.T) {
	s := open(t)
	id := s.talk("tom.brandt")
	s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: answers(`{"points":[{"quote":"Tom backt ab März das Brot, ich besorge das Mehl.","who":"lead"},{"quote":"Tom wird befördert","who":"company"},{"quote":"Tom ist langsam","who":"boss"}]}`)}
	var out sortedOut
	s.as("lena.vogt", "sortAgreements", m{"id": id, "words": "Tom backt ab März das Brot, ich besorge das Mehl. Tom ist langsam"}, &out)
	if p := out.Points; len(p) != 2 || p[0].Words != "Tom backt ab März das Brot" || p[0].Who != "person" || p[0].Day.Time().Month() != 3 || p[1].Words != "ich besorge das Mehl" || p[1].Who != "lead" || !p[1].Day.IsZero() || len(out.Rest) != 1 {
		t.Errorf("%+v", out)
	}
	for q, want := range map[string]string{"Ich zeige dir die Kasse": "lead", "Tom hilft Lena": "person", "Lena hilft Tom": "lead", "Tom bekommt den Samstag frei": "lead", "Die Firma zahlt den Kurs für Tom": "company", "Es war schön": "",
		"Tom macht bis März den Lehrgang, ich melde ihn an": "person lead", "Ich frage nach dem Kurs und die Firma zahlt ihn": "lead company", "Tom übt das Brot, dafür zeigt Lena ihm den Ofen": "person lead",
		"Tom und ich backen die Torte": "lead", "Tom lernt bis März, wie ich den Teig mache": "lead"} {
		var who []string
		for _, p := range splitPoints(q, "Tom", "Lena", false) {
			who = append(who, p.Who)
		}
		got := strings.Join(who, " ")
		if got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}
