package ops

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/who"
)

// eyes is a model that copies one text off every picture and quotes one passage out of every application.
type eyes struct {
	blind      *atomic.Bool // it takes no pictures
	text, read string
}

func (e eyes) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	switch seen := bytes.Contains(b, []byte("image_url")); {
	case seen && e.blind.Load():
		return &http.Response{StatusCode: 400, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"no pictures"}}`)), Request: r}, nil
	case seen:
		return answers(e.text).RoundTrip(r)
	}
	return answers(e.read).RoundTrip(r)
}

// Words on a photo count like others and are said to be read off it. What nobody could open is named, so that
// it is not taken for missing.
func TestFilesOfAnApplication(t *testing.T) {
	s := open(t)
	var jobs struct{ Jobs []hr.Job }
	s.as("rita.sommer", "listJobs", m{}, &jobs)
	job := jobs.Jobs[slices.IndexFunc(jobs.Jobs, func(j hr.Job) bool { return j.Slug == "baecker" })]
	text := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	blind := &atomic.Bool{}
	s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: eyes{blind,
		text(m{"text": "Gesellenbrief\nAda Lorenz hat 2019 die Gesellenprüfung als Bäckerin bestanden."}),
		text(m{"needs": []m{{"need": job.Needs[0], "quote": "hat 2019 die Gesellenprüfung als Bäckerin bestanden", "has": true}, {"need": job.Needs[1], "quote": "und backe gern", "has": false}}})}}
	put := func(name string, data []byte) string {
		t.Helper()
		f, err := s.k.Files.Put(who.With(t.Context(), who.Person{Sub: "rita", Name: "Rita Sommer"}), name, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(f.ID, 10)
	}
	shut, err := os.ReadFile("../../kit/scan/testdata/locked.pdf")
	if err != nil {
		t.Fatal(err)
	}
	photo := append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), make([]byte, 20<<10)...)
	until := func(id string, ok func(hr.Applicant) bool) (a hr.Applicant) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			a = hr.Applicant{}
			if s.as("rita.sommer", "getApplicant", m{"id": id}, &a); ok(a) {
				return a
			}
		}
		t.Fatalf("it never came: %+v", a)
		return a
	}
	apply := func(name string) hr.Applicant {
		t.Helper()
		var a hr.Applicant
		s.as("rita.sommer", "addApplicant", m{"job": job.ID, "name": name, "words": "Hallo, ich bin " + name + " und backe gern.", "files": []m{
			{"id": put("brief.jpg", photo), "name": "brief.jpg"}, {"id": put("zeugnis.pdf", shut), "name": "zeugnis.pdf"}, {"id": put("kaputt.pdf", []byte("%PDF-1.7 nothing")), "name": "kaputt.pdf"}}}, &a)
		return until(a.ID, func(a hr.Applicant) bool { return len(a.Read) > 0 })
	}
	a := apply("Ada")
	if f := a.Files[0]; !f.ByEye || f.Closed != "" || !strings.Contains(f.Text, "Ada Lorenz") {
		t.Errorf("the photo: %+v", f)
	}
	if got := []string{a.Files[1].Closed, a.Files[2].Closed}; !slices.Equal(got, []string{locked, broken}) {
		t.Errorf("closed: %q", got)
	}
	if r := a.Read[0]; r.From != "brief.jpg" || !strings.HasPrefix(r.Quote, "hat 2019") || r.Other {
		t.Errorf("the quote: %+v", r)
	}
	if r := a.Read[1]; r.Quote != "und backe gern" || !r.Other || !strings.Contains(hr.ToAsk(a).DE, r.Need) {
		t.Errorf("a quote that does not say that she has it looks like one that does: %+v", r)
	}
	// Whoever asks about their data is found by name or address, in every job, and nobody found is an answer too.
	var found hr.Found
	if s.as("rita.sommer", "listApplicants", m{"find": "ad"}, &found); len(found.Applicants) == 0 || found.Applicants[0].JobTitle != job.Title || found.Reply != "" {
		t.Errorf("Ada is not found: %+v", found)
	}
	s.as("sofia.marino", "noteAccident", m{"outsider": "Kurt Fuhrmann", "firm": "Mühle Nord", "what": "Von der Leiter gefallen."}, &m{})
	s.as("sofia.marino", "askToHire", m{"name": "Lina Roth", "start": time.Now().AddDate(0, 0, 40).Format(time.DateOnly)}, &m{})
	for _, x := range []struct {
		in          m
		says, reply string // what stands in them; "": there is none
	}{
		{m{"find": "konrad@post.test"}, "innerhalb eines Monats", "nichts gespeichert.\n"},
		{m{"find": "Max Mustermann", "erase": true}, "auch in euren Mails", "nichts zu löschen."},
		{m{"find": "Tom Brandt"}, "Aber es gibt eine Akte: Tom Brandt.", ""}, // he works here
		{m{"find": "Kurt Fuhrmann"}, "Aber es gibt einen Eintrag über einen Unfall: Kurt Fuhrmann.", ""},
		{m{"find": "Lina Roth"}, "Aber eine Leitung wollte Lina Roth einstellen.", ""},
		{m{"find": "Potsdam"}, "„Potsdam“ steht in keiner Bewerbung. Nachgesehen habe ich in Namen, Adressen, Anschreiben und Dateien", ""},
	} {
		found = hr.Found{}
		if s.as("rita.sommer", "listApplicants", x.in, &found); len(found.Applicants) != 0 || !strings.Contains(found.Says.DE, x.says) || !strings.Contains(found.Reply, x.reply) || (x.reply == "") != (found.Reply == "") {
			t.Errorf("%v: %+v", x.in, found)
		}
	}
	// A word that is no name may stand in what they sent.
	if s.as("rita.sommer", "listApplicants", m{"find": "backe"}, &found); len(found.Applicants) == 0 || !strings.Contains(found.Says.DE, "Ada") || !strings.Contains(found.Says.DE, "und backe gern") || found.Reply != "" {
		t.Errorf("the words of a letter: %+v", found)
	}
	if code, _ := s.as("mia.novak", "listApplicants", m{"find": "ad"}, nil); code != 403 {
		t.Errorf("Mia looks for applicants: %d", code)
	}
	// A model that takes no pictures reads the rest, and the photo says so. With another one it is looked at again.
	blind.Store(true)
	if a = apply("Bo"); a.Files[0].Closed != picture || a.Files[0].Text != "" || a.Read[0].Quote != "" {
		t.Errorf("without eyes: %+v", a)
	}
	blind.Store(false)
	s.as("rita.sommer", "readApplicant", m{"id": a.ID}, &m{})
	until(a.ID, func(a hr.Applicant) bool { return a.Files[0].Closed == "" && a.Read[0].Quote != "" })
}
