package ops

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// A clock from hanging it up to closing it, over the network, as a tablet
// and as somebody who has only its link.
func TestClock(t *testing.T) {
	s := open(t)
	s.k.App.UI = fstest.MapFS{"clock.html": {Data: []byte("<html>the clock")}}
	lena, tom := s.id("Lena Vogt"), s.id("Tom Brandt")
	var c struct{ ID string }
	s.as("lena.vogt", "openClock", m{"name": "Prüfstand", "team": "Backstube"}, &c)
	var link struct{ URL string }
	s.as("lena.vogt", "newClockLink", m{"id": c.ID}, &link)
	token := link.URL[strings.LastIndex(link.URL, "/")+1:]
	if len(token) != 32 {
		t.Fatalf("the link: %+v", link)
	}
	call := func(method, path, token string, in any) (int, string) {
		t.Helper()
		raw, _ := json.Marshal(in)
		r, _ := http.NewRequest(method, s.url+path, bytes.NewReader(raw))
		r.Header.Set("X-Clock", token)
		r.Header.Set("X-Lang", "de")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if n, b := call("GET", "/clock/"+token, "", nil); n != 200 || !strings.Contains(b, "the clock") {
		t.Fatalf("the page: %d %s", n, b)
	}
	for _, p := range []string{"/clock/" + token[1:] + "x", "/clock/x"} {
		if n, b := call("GET", p, "", nil); n != 404 || strings.Contains(b, "the clock") {
			t.Errorf("%s opens: %d", p, n)
		}
	}
	// All the link gives is first names.
	n, body := call("POST", "/clock/now", token, nil)
	if n != 200 || !strings.Contains(body, `"Mia"`) || strings.Contains(body, "Novak") || strings.Contains(body, "Sofia") {
		t.Fatalf("the names: %d %s", n, body)
	}
	var page struct {
		Key    string
		People []struct{ ID, Name, How string }
	}
	_ = json.Unmarshal([]byte(body), &page)
	raw, _ := base64.StdEncoding.DecodeString(page.Key)
	pub, err := x509.ParsePKIXPublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	presses := 0
	seal := func(in m) m {
		presses++
		in["i"], in["t"] = fmt.Sprintf("press-%012d", presses), s.h.Clock().Unix()
		raw, _ := json.Marshal(in)
		b, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub.(*rsa.PublicKey), raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return m{"sealed": base64.StdEncoding.EncodeToString(b)}
	}
	press := func(in m) (int, string) { return call("POST", "/clock/press", token, seal(in)) }

	// Tom has a code and picks a PIN; what he then presses is his.
	var code struct{ Code string }
	s.as("lena.vogt", "newClockCode", m{"person": tom}, &code)
	if n, b := press(m{"p": tom, "d": "pick", "c": code.Code, "n": "2580"}); n != 200 || !strings.Contains(b, `"name":"Tom"`) {
		t.Fatalf("picks a PIN: %d %s", n, b)
	}
	if n, b := press(m{"p": tom, "d": "look", "n": "2581"}); n != 403 || !strings.Contains(b, "stimmt nicht") {
		t.Errorf("a wrong PIN: %d %s", n, b)
	}
	if n, b := press(m{"p": s.id("Paul Winter"), "d": "look", "n": "2580"}); n != 404 {
		t.Errorf("somebody who is not on this clock: %d %s", n, b)
	}
	start := seal(m{"p": tom, "d": "start", "n": "2580"})
	for range 2 { // the second is the same press again
		if n, b := call("POST", "/clock/press", token, start); n != 200 || !strings.Contains(b, `"state":"in"`) {
			t.Fatalf("starts: %d %s", n, b)
		}
	}
	var day struct {
		Days []struct {
			Running bool
			Work    []struct{ From int }
		}
	}
	s.as("tom.brandt", "getDays", m{}, &day)
	if x := day.Days[len(day.Days)-1]; !x.Running {
		t.Errorf("the clock runs nowhere: %+v", x)
	}
	// The log says who and where, and holds neither the link nor a PIN.
	_, log := s.as("rita.sommer", "listLog", m{}, nil)
	if !strings.Contains(log, "Tom Brandt (Uhr Prüfstand)") || strings.Contains(log, token) || strings.Contains(log, "2580") {
		t.Errorf("the log: %.600s", log)
	}
	// An AI gets no link and no code, and nobody else's lead hangs up a clock.
	for _, x := range []struct {
		user, op string
		in       m
	}{{"tom.brandt", "openClock", m{"team": "Backstube"}}, {"tom.brandt", "newClockCode", m{"person": lena}}, {"sofia.marino", "openClock", m{"team": "Backstube"}}, {"sofia.marino", "openClock", m{"name": "Alle"}}} {
		if n, b := s.as(x.user, x.op, x.in, nil); n != 403 {
			t.Errorf("%s %s: %d %s", x.user, x.op, n, b)
		}
	}
	s.as("lena.vogt", "closeClock", m{"id": c.ID}, &m{})
	if n, _ := call("POST", "/clock/now", token, nil); n != 404 {
		t.Errorf("closed, and still open: %d", n)
	}
}

// Who starts where there is no network started when they pressed, not when it arrives, and only once.
func TestStartedWithoutNetwork(t *testing.T) {
	s := open(t)
	s.h.Clock = func() time.Time { return time.Date(2026, 6, 10, 8, 0, 30, 0, time.UTC) } // ten in Berlin
	send := func(op string, ago time.Duration, key string) (day hr.Day) {
		t.Helper()
		r, _ := http.NewRequest("POST", s.url+"/api/"+op, strings.NewReader("{}"))
		r.AddCookie(&http.Cookie{Name: "as", Value: "tom.brandt"})
		for k, v := range map[string]string{"Content-Type": "application/json", "Idempotency-Key": key, "X-At": time.Now().Add(-ago).Format(time.RFC3339)} {
			r.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode/100 != 2 {
			t.Fatalf("%s: %d %s", op, res.StatusCode, b)
		}
		_ = json.Unmarshal(b, &day)
		return day
	}
	if d := send("startWork", 150*time.Minute, "press-0000000000000001"); len(d.Work) != 1 || d.Work[0].From != 7*60+30 {
		t.Errorf("he pressed at half past seven: %+v", d.Work)
	}
	send("startWork", 150*time.Minute, "press-0000000000000001") // the answer got lost, so it is sent again
	if d := send("stopWork", time.Hour, "press-0000000000000002"); len(d.Work) != 1 || d.Work[0].To != 9*60 {
		t.Errorf("he left at nine: %+v", d.Work)
	}
}
