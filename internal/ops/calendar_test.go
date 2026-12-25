package ops

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// Tom's shifts on his phone, over the network. The address and the file are the
// kit's; what stands in it, and what must not, is ours.
func TestOwnCalendar(t *testing.T) {
	s := open(t)
	now := time.Now()
	s.h.Clock = func() time.Time { return now }
	get := func(path string) (int, string) {
		t.Helper()
		res, err := http.Get(path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	var mine struct{ Plan, Leads, Team bool }
	s.as("tom.brandt", "getMyCalendar", nil, &mine)
	if !mine.Plan || mine.Leads || mine.Team {
		t.Errorf("Tom's: %+v", mine)
	}
	address := func(who string) string {
		t.Helper()
		var a struct{ Address string }
		s.as(who, "renewCalendarAddress", m{}, nil)
		_, b := s.as(who, "getCalendarAddress", m{"create": true}, &a)
		i := strings.Index(a.Address, "/calendar/")
		if i < 0 {
			t.Fatalf("no address: %s", b)
		}
		return s.url + a.Address[i:]
	}
	at := address("tom.brandt")
	code, ics := get(at)
	if n := strings.Count(ics, "SUMMARY:Schicht Backstube\r\n"); code != 200 || n < 5 {
		t.Errorf("%d, %d shifts in\n%s", code, n, ics)
	}
	// Who else is there, who is off and why anybody is are nobody's to read here.
	for _, p := range bakery {
		if p.Name != "Tom Brandt" && strings.Contains(ics, hr.First(p.Name)) {
			t.Errorf("it names %s", p.Name)
		}
	}
	for _, word := range []string{"rlaub", "rank", "Kind"} {
		if strings.Contains(ics, word) {
			t.Errorf("it says %q", word)
		}
	}
	now = now.Add(20 * time.Minute)
	day := now.AddDate(0, 0, 100) // behind the closing days of the example
	for day.Weekday() != time.Wednesday || civil.Holiday("BE", civil.On(day)) != "" {
		day = day.AddDate(0, 0, 1)
	}
	s.as("rita.sommer", "askLeave", m{"person": s.id("Tom Brandt"), "kind": "special", "first": day.Format(time.DateOnly)}, nil)
	if _, later := get(at); !strings.Contains(later, "DTSTART;VALUE=DATE:"+day.Format("20060102")+"\r\nDTEND;VALUE=DATE:"+day.AddDate(0, 0, 1).Format("20060102")) {
		t.Errorf("a new day off is not in it:\n%s", later)
	}
	if again := address("tom.brandt"); again == at {
		t.Error("the new address is the old one")
	} else if code, b := get(at); code != 404 || strings.Contains(b, "BEGIN:") {
		t.Errorf("the old address opens: %d", code)
	}
}
