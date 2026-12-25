package ops

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
)

var meetLink = regexp.MustCompile(`https?://\S+(/meet/\S+)`)

// TestInterview walks the whole way: the times go out, the applicant picks
// one over the link, moves it, finds none that fits and calls it off, and what
// one took nobody else can have.
func TestInterview(t *testing.T) {
	s := open(t)
	s.k.AI.URL = ""
	_, out := postOffice(s)
	job, _ := s.applicants("Bäcker")
	var kim, uma hr.Applicant
	s.as("rita.sommer", "addApplicant", m{"job": job, "name": "Kim Klein", "mail": "kim@post.test", "words": "Hallo, ich backe seit 2015 und möchte gern zu euch."}, &kim)
	s.as("rita.sommer", "addApplicant", m{"job": job, "name": "Uma Ude", "mail": "uma@post.test", "words": "Hello, I would love to join the team and I can start soon."}, &uma)
	mails := func(n int) map[string]mail.Mail {
		t.Helper()
		l := map[string]mail.Mail{}
		for range n {
			m := out.next(t)
			l[strings.SplitN(m.To[0].Address, "@", 2)[0]] = m
		}
		return l
	}
	guest := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	page := func(path string, form url.Values) (int, string) {
		t.Helper()
		r, _ := http.NewRequest("GET", s.url+path, nil)
		if form != nil {
			r, _ = http.NewRequest("POST", s.url+path, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		r.Header.Set("Accept-Language", "de")
		res, err := guest.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	read := func(id string) (a hr.Applicant) {
		t.Helper()
		s.as("lena.vogt", "getApplicant", m{"id": id}, &a)
		return a
	}

	// One press: the recommended times go out.
	var look hr.MeetLook
	s.as("lena.vogt", "findInterviewTimes", m{"id": kim.ID}, &look)
	if len(look.Times) != 4 || look.Place == "" || look.Zone != "Europe/Berlin" || !strings.HasPrefix(look.Words, "Hallo Kim,") {
		t.Fatalf("the proposal: %+v", look)
	}
	s.as("rita.sommer", "offerInterview", m{"id": kim.ID}, &kim)
	first := out.next(t)
	// The answer shows what went out and which times are free, and the mail says whom Kim meets.
	if len(kim.Meet.Still) != 4 || !strings.Contains(kim.Said[len(kim.Said)-1].Words, "Diese Zeiten haben wir") || !strings.Contains(first.Text, "Mit: Lena Vogt\n") {
		t.Fatalf("the answer: %+v %+v\n%s", kim.Meet, kim.Said, first.Text)
	}
	link := meetLink.FindStringSubmatch(first.Text)
	if link == nil || strings.Count(first.Text, "\n- ") != 4 || first.To[0].Address != "kim@post.test" || len(first.Invites) != 0 {
		t.Fatalf("the offer: %+v", first)
	}
	if a := read(kim.ID); a.Stage != "talk" || a.Meet.State != "open" || strings.Contains(a.Said[len(a.Said)-1].Words, link[1]) {
		t.Fatalf("after the offer, or the file holds the link: %+v", a)
	}
	s.as("lena.vogt", "offerInterview", m{"id": uma.ID, "times": look.Times[:2]}, &uma)
	other := meetLink.FindStringSubmatch(out.next(t).Text)

	// Looking changes nothing, and a wrong link opens nothing.
	if code, b := page(link[1], nil); code != 200 || strings.Count(b, `name="at"`) != 4 || !strings.Contains(b, "noindex") {
		t.Fatalf("the page: %d %s", code, b)
	}
	if a := read(kim.ID); a.Meet.State != "open" {
		t.Fatalf("looking picked a time: %+v", a.Meet)
	}
	for _, l := range []string{link[1] + "x", "/meet/" + kim.ID, "/meet/" + kim.ID + "." + strings.SplitN(other[1], ".", 2)[1], "/meet/x"} {
		if code, b := page(l, url.Values{"at": {look.Times[0]}}); code != 404 || strings.Contains(b, "Kim") {
			t.Fatalf("%s: %d %s", l, code, b)
		}
	}

	// Kim picks, both hear of it with an entry for the calendar.
	if code, b := page(link[1], url.Values{"at": {look.Times[0]}}); code != 303 {
		t.Fatalf("picking: %d %s", code, b)
	}
	got := mails(2)
	if k, l := got["kim"], got["lena"]; len(k.Invites) != 1 || k.Invites[0].Method != "REQUEST" || k.Invites[0].Start.UTC().Format(time.RFC3339) != look.Times[0] || !strings.Contains(k.Text, link[1]) ||
		len(l.Invites) != 1 || !strings.Contains(l.Subject, "Kim Klein") || strings.Contains(l.Text, link[1]) {
		t.Fatalf("both hear of it: %+v\n%+v", k, l)
	}
	if a := read(kim.ID); a.Meet.State != "set" || a.Meet.At != look.Times[0] || a.TalkAt != look.Times[0] {
		t.Fatalf("the date: %+v", a.Meet)
	}
	if code, b := page(link[1]+"?ics=1", nil); code != 200 || !strings.Contains(b, "BEGIN:VEVENT") || strings.Contains(b, "ATTENDEE") {
		t.Fatalf("the entry on the page: %d %s", code, b)
	}
	// A second press is no second mail, and the time is gone for Uma.
	page(link[1], url.Values{"at": {look.Times[0]}})
	if code, b := page(other[1], url.Values{"at": {look.Times[0]}}); code != 409 || !strings.Contains(b, "gerade weg") || strings.Count(b, `name="at"`) != 1 {
		t.Fatalf("one time for two: %d %s", code, b)
	}
	if code, _ := s.as("lena.vogt", "offerInterview", m{"id": uma.ID, "times": look.Times[:1]}, nil); code != 409 {
		t.Fatalf("a taken time is offered: %d", code)
	}
	if code, b := s.as("lena.vogt", "moveApplicant", m{"id": kim.ID, "stage": "no"}, nil); code != 409 || !strings.Contains(b, "mailApplicant") {
		t.Fatalf("a no while Kim is on the way: %d %s", code, b)
	}

	// The evening before, once, and only while the date holds.
	soonAs := func(at string) {
		t.Helper()
		if err := s.h.meetSoon(who.With(s.Context(), who.App(who.Rule, "de")), soon{kim.ID, at}); err != nil {
			t.Fatal(err)
		}
	}
	soonAs(look.Times[1])
	soonAs(look.Times[0])
	if m := out.next(t); m.Subject != "Bis morgen" || m.To[0].Address != "kim@post.test" {
		t.Fatalf("the evening before: %+v", m)
	}

	// Kim moves it: the same entry, one count higher.
	page(link[1], url.Values{"at": {look.Times[1]}})
	got = mails(2)
	if raw := got["kim"].Header["raw"][0]; len(got["kim"].Invites) != 1 || got["kim"].Invites[0].Start.UTC().Format(time.RFC3339) != look.Times[1] || !strings.Contains(got["lena"].Subject, "verschoben") {
		t.Fatalf("moved: %+v %s", got, raw)
	}
	// None fits after all: what would comes back with new times.
	page(link[1], url.Values{"none": {"1"}, "part": {"afternoon"}, "words": {"Morgens backe ich noch woanders."}})
	got = mails(2)
	if k, l := got["kim"], got["lena"]; len(k.Invites) != 1 || k.Invites[0].Method != "CANCEL" || len(l.Invites) != 1 || l.Invites[0].Method != "CANCEL" || !strings.Contains(l.Text, "Morgens backe ich") {
		t.Fatalf("the date is off: %+v\n%+v", k, l)
	}
	var today struct {
		Waits []struct {
			Kind, Name, Why string
			Do              struct{ Page string }
		}
	}
	s.as("lena.vogt", "getToday", m{}, &today)
	found := false
	for _, w := range today.Waits {
		found = found || w.Name == "Kim Klein" && w.Kind == "meet" && w.Do.Page == "/applicants/"+kim.ID+"?meet=1" && strings.Contains(w.Why, "nachmittags")
	}
	s.as("lena.vogt", "findInterviewTimes", m{"id": kim.ID}, &look)
	for _, x := range look.Times {
		at, _ := time.Parse(time.RFC3339, x)
		found = found && at.In(berlin).Hour() >= 12
	}
	if !found {
		t.Fatalf("new times for the afternoon: %+v %v", today.Waits, look.Times)
	}

	// Lena agrees on a time by phone, then has to call it off.
	s.as("lena.vogt", "offerInterview", m{"id": kim.ID, "times": look.Times[:1], "agreed": true}, &kim)
	if got = mails(2); len(got["kim"].Invites) != 1 || kim.Meet.State != "set" {
		t.Fatalf("agreed by phone: %+v %+v", got, kim.Meet)
	}
	s.as("lena.vogt", "cancelInterview", m{"id": kim.ID}, &struct{}{})
	if got = mails(2); got["kim"].Invites[0].Method != "CANCEL" || got["lena"].Invites[0].Method != "CANCEL" || read(kim.ID).Meet != nil {
		t.Fatalf("called off: %+v", got)
	}
	if code, b := page(link[1], nil); code != 200 || !strings.Contains(b, "keine Zeit zum Aussuchen") {
		t.Fatalf("the page without times: %d %s", code, b)
	}
	// Without a mail address a person passes the link on.
	var leo hr.Applicant
	var to struct{ URL string }
	s.as("rita.sommer", "addApplicant", m{"job": job, "name": "Leo Lang", "phone": "0151 2345678"}, &leo)
	if code, _ := s.as("lena.vogt", "offerInterview", m{"id": leo.ID, "kind": "phone"}, nil); code != 409 {
		t.Fatalf("a mail to nowhere: %d", code)
	}
	s.as("lena.vogt", "offerInterview", m{"id": leo.ID, "kind": "phone", "told": true}, &leo)
	s.as("lena.vogt", "getInterviewLink", m{"id": leo.ID}, &to)
	if code, b := page(meetLink.FindStringSubmatch(to.URL)[1], url.Values{"at": {leo.Meet.Times[0]}, "phone": {"0151 2345678"}}); code != 303 {
		t.Fatalf("Leo picks: %d %s", code, b)
	}
	if got = mails(1); !strings.Contains(got["lena"].Text, "0151 2345678") || read(leo.ID).Meet.State != "set" {
		t.Fatalf("Leo's date: %+v", got)
	}
	// A no is one step: the mail, the date out of both calendars, and the application closed.
	s.as("lena.vogt", "offerInterview", m{"id": kim.ID, "times": look.Times[1:2], "agreed": true}, nil)
	mails(2)
	var no struct{ Says string }
	if s.as("lena.vogt", "mailApplicant", m{"id": kim.ID, "subject": "Deine Bewerbung", "words": "Danke, Kim.", "no": true}, &no); !strings.Contains(no.Says, "Der Termin fällt weg") {
		t.Fatalf("a no: %+v", no)
	}
	if got = mails(2); got["kim"].Subject != "Deine Bewerbung" || got["kim"].Invites[0].Method != "CANCEL" || got["lena"].Invites[0].Method != "CANCEL" {
		t.Fatalf("a no in one mail: %+v", got)
	}
	if a := read(kim.ID); a.Stage != "no" || a.Meet != nil || a.GoneOn.IsZero() {
		t.Fatalf("closed with it: %+v", a)
	}
	// Once it is decided the link is dead.
	if code, b := page(link[1], nil); code != 404 || strings.Contains(b, "Kim") {
		t.Fatalf("the page after the decision: %d %s", code, b)
	}
}

var berlin, _ = time.LoadLocation("Europe/Berlin")
