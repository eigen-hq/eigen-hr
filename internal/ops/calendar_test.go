package ops

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// Tom's shifts on his phone, over the network, as his phone and as somebody
// who tries addresses.
func TestCalendarAddress(t *testing.T) {
	s := open(t)
	now := time.Now()
	s.h.Clock = func() time.Time { return now }
	get := func(path, tag string) (*http.Response, string) {
		t.Helper()
		r, _ := http.NewRequest("GET", path, nil)
		if tag != "" {
			r.Header.Set("If-None-Match", tag)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}
	var link struct{ URL string }
	var mine struct {
		On, Leads, Team bool
		Used            string
	}
	s.as("tom.brandt", "getMyCalendar", nil, &mine)
	if !mine.On || mine.Leads || mine.Used == "" {
		t.Errorf("Tom's in the example: %+v", mine)
	}
	_, body := s.as("tom.brandt", "newCalendarLink", m{"team": true}, &link)
	token := strings.TrimSuffix(link.URL[strings.LastIndex(link.URL, "/")+1:], ".ics")
	at := s.url + "/calendar/" + token
	if len(token) != 32 || strings.Contains(body, "webcal") {
		t.Fatalf("the address: %s", body)
	}
	res, ics := get(at+".ics", "")
	tag := res.Header.Get("ETag")
	if res.StatusCode != 200 || tag == "" || res.Header.Get("Cache-Control") != "private, no-cache" || res.Header.Get("Referrer-Policy") != "no-referrer" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/calendar") {
		t.Fatalf("the answer: %d %v", res.StatusCode, res.Header)
	}
	if n := strings.Count(ics, "SUMMARY:Schicht Backstube\r\n"); n < 5 || !strings.Contains(ics, "SUMMARY:Frei\r\n") && !strings.Contains(ics, "TRANSP:TRANSPARENT") {
		t.Errorf("%d shifts in\n%s", n, ics)
	}
	// Who else is there, who is off and why anybody is are nobody's to read here.
	for _, p := range bakery {
		if strings.Contains(ics, hr.First(p.Name)) {
			t.Errorf("it names %s", p.Name)
		}
	}
	for _, word := range []string{"rlaub", "rank", "Kind", token} {
		if strings.Contains(ics, word) {
			t.Errorf("it says %q", word)
		}
	}
	uids := map[string]bool{}
	for _, l := range strings.SplitAfter(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
		l = strings.TrimSuffix(l, "\r\n")
		if len(l) > 75 || !utf8.ValidString(l) || strings.ContainsAny(l, "\r\n") {
			t.Errorf("a bad line: %q", l)
		}
		if id, ok := strings.CutPrefix(l, "UID:"); ok {
			if uids[id] {
				t.Errorf("twice: %s", id)
			}
			uids[id] = true
		}
	}

	// Nothing new: one line. Something new: all of it, with a later stamp.
	if res, b := get(at, tag); res.StatusCode != 304 || b != "" || res.Header.Get("ETag") != tag {
		t.Errorf("nothing changed: %d %q", res.StatusCode, b)
	}
	if _, b := get(at, ""); b != ics {
		t.Error("the same entries are written otherwise the second time")
	}
	stamp := regexp.MustCompile(`LAST-MODIFIED:(\S+)`)
	now = now.Add(20 * time.Minute)
	var off struct{ ID string }
	day := now.AddDate(0, 0, 100) // behind the closing days of the example
	for day.Weekday() != time.Wednesday || civil.Holiday("BE", civil.On(day)) != "" {
		day = day.AddDate(0, 0, 1)
	}
	s.as("rita.sommer", "askLeave", m{"person": s.id("Tom Brandt"), "kind": "special", "first": day.Format(time.DateOnly)}, &off)
	res, later := get(at, tag)
	if res.StatusCode != 200 || !strings.Contains(later, "DTSTART;VALUE=DATE:"+day.Format("20060102")+"\r\nDTEND;VALUE=DATE:"+day.AddDate(0, 0, 1).Format("20060102")) || stamp.FindString(later) <= stamp.FindString(ics) {
		t.Errorf("a new day off: %d %s %s\n%s", res.StatusCode, stamp.FindString(ics), stamp.FindString(later), later)
	}

	// A wrong address and an old one look the same, and none stands in the log.
	s.as("tom.brandt", "newCalendarLink", m{}, &link)
	for _, p := range []string{at, at + ".ics", s.url + "/calendar/x", s.url + "/calendar/" + strings.Repeat("a", 32)} {
		if res, b := get(p, ""); res.StatusCode != 404 || strings.Contains(b, "BEGIN:") || !strings.Contains(b, "Diesen Kalender gibt es nicht mehr.") {
			t.Errorf("%s opens: %d", p, res.StatusCode)
		}
	}
	if _, log := s.as("rita.sommer", "listLog", m{"ref": "person/" + s.id("Tom Brandt")}, nil); strings.Contains(log, token) || !strings.Contains(log, "newCalendarLink") {
		t.Error("the log holds the address, or not that there is a new one")
	}
	if _, b := s.get("tom.brandt", "/api/archive/"+s.id("Tom Brandt")+".zip?lang=de"); !strings.Contains(unzip(t, b)["Zum Lesen.html"], "Kalender auf dem Telefon") || strings.Contains(unzip(t, b)["Für Programme.json"], `"token"`) {
		t.Error("his own copy lacks it, or holds its secret")
	}
	s.as("tom.brandt", "keepCalendar", m{"off": true}, &mine)
	if res, _ := get(s.url+link.URL[strings.LastIndex(link.URL, "/calendar/"):], ""); res.StatusCode != 404 || mine.On {
		t.Errorf("switched off: %d %+v", res.StatusCode, mine)
	}
	// Somebody without shifts has a calendar all the same, and it is a whole one.
	s.as("rita.sommer", "newCalendarLink", m{}, &link)
	if _, b := get(s.url+link.URL[strings.LastIndex(link.URL, "/calendar/"):], ""); !strings.HasPrefix(b, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n") || !strings.HasSuffix(b, "END:VCALENDAR\r\n") {
		t.Errorf("Rita's: %s", b)
	}
}
