package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/pdf"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// The PDF reader is this program called with its own word.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		if read := map[string]func(io.Reader, io.Writer) error{scan.Command: scan.Main, pdf.Command: pdf.Main}[os.Args[1]]; read != nil {
			if read(os.Stdin, os.Stdout) != nil {
				os.Exit(1)
			}
			return
		}
	}
	code := m.Run()
	if bakedIn != "" {
		os.RemoveAll(bakedIn)
	}
	os.Exit(code)
}

type shop struct {
	*testing.T
	h   *HR
	k   *app.Kit
	url string
}

// starting keeps apart who reads the environment as it starts, and the stage of the attacks, which sets it for its own.
var starting sync.RWMutex

// bakedIn is where the example lies, to be cleared away at the end.
var bakedIn string

// baked is the example bakery as it is when nobody has touched it. Building it
// takes longer than most tests, so it is built once and each test gets a copy.
var baked = sync.OnceValues(func() (dir string, err error) {
	if dir, err = os.MkdirTemp("", "bakery"); err != nil {
		return dir, err
	}
	bakedIn = dir
	h, ctx := &HR{}, context.Background()
	a := h.app(fstest.MapFS{"index.html": {Data: []byte("<html>")}}, "test")
	starting.RLock()
	k, err := app.New(ctx, a, slog.New(slog.DiscardHandler), true, dir)
	starting.RUnlock()
	if err != nil {
		return dir, err
	}
	return dir, errors.Join(a.Demo(who.With(ctx, who.App(who.Rule, "de")), k), k.DB.Close())
})

func open(t *testing.T) *shop {
	t.Parallel() // each has a house of its own
	example, err := baked()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(example)); err != nil {
		t.Fatal(err)
	}
	h := &HR{}
	a := h.app(fstest.MapFS{"index.html": {Data: []byte("<html>")}}, "test")
	ctx, cancel := context.WithCancel(context.Background())
	starting.RLock()
	k, err := app.New(ctx, a, slog.New(slog.DiscardHandler), true, dir)
	starting.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	over := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(over) }()
	s := httptest.NewServer(k.Handler())
	t.Cleanup(func() { s.Close(); cancel(); <-over; _ = k.DB.Close() })
	// The clock's first look is over before the test changes anything.
	if err := k.Jobs.Idle(ctx); err != nil {
		t.Fatal(err)
	}
	return &shop{t, h, k, s.URL}
}

// as calls an operation the way the page does, for one of the bakery.
func (s *shop) as(user, op string, in any, out any) (status int, body string) {
	s.Helper()
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(s.url)
	jar.SetCookies(u, []*http.Cookie{{Name: "as", Value: user, Path: "/"}})
	raw, _ := json.Marshal(in)
	r, _ := http.NewRequest("POST", s.url+"/api/"+op, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Lang", "de")
	res, err := (&http.Client{Jar: jar}).Do(r)
	if err != nil {
		s.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil {
		if res.StatusCode != 200 {
			s.Fatalf("%s %s: %d %s", user, op, res.StatusCode, b)
		}
		if err := json.Unmarshal(b, out); err != nil {
			s.Fatalf("%s: %v in %s", op, err, b)
		}
	}
	return res.StatusCode, string(b)
}

type m = map[string]any

// today is the day at the bakery, which begins an hour or two before the machine's own (UTC).
func (s *shop) today() civil.Date { return civil.On(s.h.Clock().In(s.k.Config.Zone)) }

func (s *shop) id(name string) string {
	var l struct{ People []struct{ ID, Name string } }
	s.as("rita.sommer", "listStaff", m{}, &l)
	for _, p := range l.People {
		if p.Name == name {
			return p.ID
		}
	}
	s.Fatalf("nobody is called %s", name)
	return ""
}

func TestWhoSeesWhat(t *testing.T) {
	s := open(t)
	tom, mia := s.id("Tom Brandt"), s.id("Mia Novak")
	var burn hr.Accident
	s.as("mia.novak", "noteAccident", m{"what": "Am Blech verbrannt", "injury": "Unterarm"}, &burn)
	_, baker := s.applicants("Bäcker")
	for _, c := range []struct {
		user, op string
		in       m
		want     int
	}{
		{"tom.brandt", "getPerson", m{"person": mia}, 403},
		{"tom.brandt", "getPerson", m{}, 200},
		{"tom.brandt", "getDays", m{"person": mia}, 403},
		{"tom.brandt", "getMonth", m{}, 403},
		{"tom.brandt", "keepRules", m{"leave": 40}, 403},
		{"tom.brandt", "setTerms", m{"person": tom, "pay": 900000}, 403},
		{"tom.brandt", "openAccount", m{"person": mia}, 403},
		{"lena.vogt", "keepAside", m{"person": mia, "aside": true}, 403},
		{"lena.vogt", "getPerson", m{"person": mia}, 200},
		{"lena.vogt", "getPerson", m{"person": s.id("Paul Winter")}, 403},
		{"lena.vogt", "handOverMonth", m{"month": "2026-11"}, 403},
		{"lena.vogt", "tellPayroll", m{"person": mia}, 403},
		{"tom.brandt", "getMonthFiles", m{"month": "2026-11"}, 403},
		{"tom.brandt", "getHoursAccount", m{"person": mia}, 403},
		{"lena.vogt", "getHoursAccount", m{"person": mia}, 200},
		{"lena.vogt", "getHoursAccount", m{"person": s.id("Paul Winter")}, 403},
		{"lena.vogt", "correctHours", m{"person": mia, "minutes": 60, "why": "x"}, 403},
		{"lena.vogt", "exportHours", m{"person": mia}, 403},
		{"lena.vogt", "exportHours", m{"kind": "mini"}, 403},
		{"mia.novak", "exportHours", m{}, 200},
		{"rita.sommer", "getPerson", m{"person": mia}, 200},
		// A child, parental leave and care are between the person and who looks after people.
		{"tom.brandt", "getFamily", m{"person": mia}, 403},
		{"lena.vogt", "tellChild", m{"person": mia, "due": "2027-05-01", "role": "mother"}, 403},
		{"lena.vogt", "childLost", m{"person": mia}, 403},
		{"lena.vogt", "takeParentalLeave", m{"person": mia, "sections": []m{}}, 403},
		{"lena.vogt", "draftFamilyLetter", m{"person": mia, "which": "authority"}, 403},
		{"lena.vogt", "tellPayrollOfChild", m{"person": mia}, 403},
		{"lena.vogt", "careForRelative", m{"person": mia}, 403},
		{"lena.vogt", "lookAtLeaving", m{"person": mia, "by": "company"}, 403}, // a no would tell why
		{"rita.sommer", "lookAtLeaving", m{"person": mia, "by": "company"}, 409},
		{"tom.brandt", "keepNeed", m{"needs": []m{}}, 403},
		{"tom.brandt", "publishPlan", m{"week": "2099-01-05"}, 403},
		{"tom.brandt", "getShifts", m{"person": mia}, 403},
		{"tom.brandt", "keepTimes", m{"person": mia, "times": []m{}}, 403},
		{"tom.brandt", "getHomeDays", m{"person": mia}, 403},
		{"tom.brandt", "workFromHome", m{"person": mia, "weekdays": []int{1}}, 403},
		{"lena.vogt", "getHomeDays", m{"person": mia}, 200},
		{"lena.vogt", "getPlan", m{"team": "Laden Kreuzberg"}, 403},
		{"lena.vogt", "listPayslips", m{"person": mia}, 403},
		{"lena.vogt", "getPayslips", m{"month": "2026-11"}, 403},
		{"lena.vogt", "takePayslips", m{"files": []int{1}}, 403},
		{"tom.brandt", "handOutPayslips", m{"month": "2026-11"}, 403},
		{"tom.brandt", "listPayslips", m{}, 200},
		{"lena.vogt", "lookAtConfirmation", m{"person": tom, "for": "home"}, 403},
		{"lena.vogt", "listConfirmations", m{"person": tom}, 403},
		{"tom.brandt", "answerQuestion", m{"id": "q", "answer": "Ja"}, 403},
		{"tom.brandt", "keepHouseRule", m{"question": "Darf ich?", "answer": "Ja"}, 403},
		{"tom.brandt", "listHouseRules", m{}, 200},
		{"lena.vogt", "recommendPay", m{"title": "Bäcker"}, 403},
		{"lena.vogt", "getPayRound", m{"percent": 3}, 403},
		{"lena.vogt", "raisePay", m{"percent": 3}, 403},
		{"tom.brandt", "handOutRaises", m{}, 403},
		{"lena.vogt", "exportPerson", m{"person": mia}, 403},
		{"lena.vogt", "exportPerson", m{"company": true}, 403},
		{"tom.brandt", "exportPerson", m{"person": tom}, 200},
		{"tom.brandt", "getProofs", m{}, 403},
		{"tom.brandt", "getPersonProofs", m{"person": mia}, 403},
		{"tom.brandt", "holdBriefing", m{"id": "x", "people": []string{mia}}, 403},
		{"lena.vogt", "keepTrade", m{"trades": []string{"office"}}, 403},
		{"lena.vogt", "keepProof", m{"person": mia, "kind": "right", "state": "none"}, 403},
		{"sofia.marino", "remindAbout", m{"topic": "right", "person": s.id("Hana Sato")}, 403},
		// An accident is between the person and who looks after people; the lead learns that it happened.
		{"tom.brandt", "getAccident", m{"id": burn.ID}, 403},
		{"tom.brandt", "listAccidents", m{"person": mia}, 403},
		{"tom.brandt", "noteAccident", m{"person": mia, "what": "x"}, 403},
		{"lena.vogt", "listAccidents", m{"all": true}, 403},
		{"lena.vogt", "linkAccident", m{"id": burn.ID, "yes": true}, 403},
		{"lena.vogt", "accidentReported", m{"id": burn.ID}, 403},
		{"sofia.marino", "learnFromAccident", m{"id": burn.ID}, 403},
		{"lena.vogt", "findInterviewTimes", m{"id": baker[0].ID}, 200},
		{"sofia.marino", "findInterviewTimes", m{"id": baker[0].ID}, 403}, // it would tell when Lena is away
		{"tom.brandt", "cancelInterview", m{"id": baker[0].ID}, 403},
		// A talk is between who leads somebody and them.
		{"tom.brandt", "getOneOnOnes", m{"person": mia}, 403},
		{"sofia.marino", "getOneOnOnes", m{"person": mia}, 403},
		{"rita.sommer", "getOneOnOnes", m{"person": mia}, 200},
		{"rita.sommer", "proposeOneOnOne", m{"person": mia}, 403},
		{"rita.sommer", "getOneOnOne", m{"id": s.talk("tom.brandt")}, 404},
		{"jonas.reuter", "getOneOnOne", m{"id": s.talk("tom.brandt")}, 404},
		{"lena.vogt", "getOneOnOne", m{"id": s.talk("tom.brandt")}, 200},
	} {
		if got, body := s.as(c.user, c.op, c.in, nil); got != c.want {
			t.Errorf("%s %s: %d instead of %d: %.300s", c.user, c.op, got, c.want, body)
		}
	}
	// Who is never alone in a shift, and how the next weeks stand, is for who plans.
	s.as("lena.vogt", "keepTimes", m{"person": mia, "notAlone": true}, nil)
	for user, want := range map[string]bool{"lena.vogt": true, "tom.brandt": false} {
		if _, body := s.as(user, "getPlan", m{}, nil); strings.Contains(body, `"notAlone":true`) != want || strings.Contains(body, `"ahead":`) != want {
			t.Errorf("%s reads in the plan who is kept from being alone, or the weeks ahead: %t expected", user, want)
		}
	}
	// Who leads someone sees no pay.
	_, body := s.as("lena.vogt", "getPerson", m{"person": mia}, nil)
	if strings.Contains(body, "268000") || strings.Contains(body, "DE02") {
		t.Error("the lead sees pay")
	}
	// What is hidden is left out and said once: a zero would read as an answer. Of a child the same is said for everyone.
	for _, c := range []struct {
		op   string
		none []string
		says string
	}{
		{"getPerson", []string{`"pay":`, `"payPer":`, `"byLaw":`, `"missing":`, `"payFacts":`}, "Gehalt, vereinbarte Urlaubstage"},
		{"getPersonProofs", []string{`"proofs":`}, "Welche Nachweise da sind und welche fehlen"},
		{"getFamily", nil, "Das ist bei allen so."},
		{"getLeave", []string{`"byLaw":`}, ""},
		{"getRules", []string{`"adviser":`, `"datev":`}, "Wohin die Löhne gehen"},
	} {
		in := m{"person": mia}
		if c.op == "getRules" {
			in = m{}
		}
		code, body := s.as("lena.vogt", c.op, in, nil)
		for _, x := range c.none {
			if strings.Contains(body, x) {
				t.Errorf("%s answers a lead %s: %.600s", c.op, x, body)
			}
		}
		if code != 200 || !strings.Contains(body, c.says) {
			t.Errorf("%s does not say what is hidden: %d %.600s", c.op, code, body)
		}
		if _, body = s.as("rita.sommer", c.op, in, nil); strings.Contains(body, `"hidden"`) {
			t.Errorf("%s hides something from who looks after people: %.600s", c.op, body)
		}
	}
	if _, body = s.as("rita.sommer", "getPerson", m{"person": mia}, nil); !strings.Contains(body, "268000") {
		t.Error("who looks after people does not see the pay")
	}
	for user, sees := range map[string]bool{"mia.novak": true, "rita.sommer": true, "lena.vogt": false} {
		if n, body := s.as(user, "getAccident", m{"id": burn.ID}, nil); n != 200 || strings.Contains(body, "Unterarm") != sees || strings.Contains(body, "verbrannt") != sees {
			t.Errorf("%s reads what was hurt: %v: %.300s", user, !sees, body)
		}
	}
	// A disability, what a special leave is for and who lacks days for closing
	// days are nobody's business but theirs and of who looks after people.
	s.as("mia.novak", "keepSevereDisability", m{"since": "2020-01-01"}, &m{})
	s.as("mia.novak", "askLeave", m{"kind": "special", "occasion": "death", "first": "2031-03-03"}, &m{})
	s.as("mia.novak", "askLeave", m{"kind": "cure", "approved": true, "first": "2031-04-07", "last": "2031-04-25"}, &m{})
	for user, sees := range map[string]bool{"mia.novak": true, "rita.sommer": true, "lena.vogt": false} {
		_, body := s.as(user, "getPerson", m{"person": mia}, nil)
		for _, word := range []string{`"severe"`, `"extra"`, `"death"`, `"cure"`} {
			if strings.Contains(body, word) != sees {
				t.Errorf("%s reads %s: %v", user, word, !sees)
			}
		}
	}
	for _, c := range []struct {
		op string
		in m
	}{{"keepSevereDisability", m{"person": mia, "since": "2020-01-01"}}, {"lookAtClosing", m{"first": "2031-12-24", "last": "2031-12-31"}}, {"keepClosing", m{"first": "2031-12-24", "last": "2031-12-31"}}, {"keepStandIn", m{"person": mia}}, {"lookAtTerms", m{"person": mia}}} {
		if got, body := s.as("lena.vogt", c.op, c.in, nil); got != 403 {
			t.Errorf("a lead may %s: %d %s", c.op, got, body)
		}
	}
	// A permission to work is between the person and who looks after people.
	hana := m{"person": s.id("Hana Sato")}
	for _, op := range []string{"getProofs", "getPersonProofs", "getToday", "getPerson", "listLog"} {
		if _, body = s.as("sofia.marino", op, hana, nil); strings.Contains(body, `"right"`) && op != "getProofs" || strings.Contains(body, "rlaubnis") {
			t.Errorf("the lead sees in %s that someone needs a permit: %.2000s", op, body)
		}
	}
	if _, body = s.as("hana.sato", "getToday", m{}, nil); !strings.Contains(body, "Deine Erlaubnis zu arbeiten") {
		t.Error("the person is not asked about her permit")
	}
	// Working from home is seen in the calendar by everyone, on the start page
	// by who has to do with it, and never as away.
	carla := s.id("Carla Weiß")
	if _, body = s.as("tom.brandt", "getToday", m{}, nil); strings.Contains(body, `"home"`) {
		t.Error("the bakehouse reads about working from home")
	}
	if _, body = s.as("jonas.reuter", "getToday", m{}, nil); !strings.Contains(body, `"home"`) {
		t.Error("the office does not see it")
	}
	if _, body = s.as("tom.brandt", "listAway", m{"from": "2026-01-01", "to": "2099-01-01"}, nil); body == "" {
		t.Error("no calendar")
	} else if _, home, _ := strings.Cut(body, `"home"`); !strings.Contains(home, carla) {
		t.Error("the calendar does not say who works from home")
	}
	// Someone sick is only away to colleagues.
	if _, body = s.as("tom.brandt", "listAway", m{"from": "2026-01-01", "to": "2099-01-01"}, nil); strings.Contains(body, `"sick"`) {
		t.Error("colleagues read who is sick")
	}
	// Mia is expecting: who leads her learns it from her, not from the app. Nor
	// does anyone read that Ali's time away is for his child.
	var kept struct{ Child struct{ Due string } }
	s.as("rita.sommer", "getFamily", m{"person": mia}, &kept)
	ali, due, home := s.id("Ali Demir"), kept.Child.Due, ""
	var away struct {
		Away []struct{ Person, Kind, First string }
	}
	s.as("rita.sommer", "listAway", m{"from": "2026-01-01", "to": "2099-01-01"}, &away)
	for _, a := range away.Away {
		if a.Person == ali && a.Kind == "parental" {
			home = a.First
		}
	}
	if home == "" {
		t.Fatal("Ali is not away for his child")
	}
	private := regexp.MustCompile(`"(kind|plan|key)":"(maternity|parental|child|care|cure|rest|family|authority)"`)
	for _, c := range []struct {
		user, op string
		in       m
	}{
		{"lena.vogt", "getFamily", m{"person": mia}}, {"lena.vogt", "getPerson", m{"person": mia}}, {"lena.vogt", "getPerson", m{"person": ali}}, {"lena.vogt", "getFamily", m{"person": ali}},
		{"lena.vogt", "getDays", m{"person": ali, "from": home, "to": home}},
		{"lena.vogt", "getToday", m{}}, {"lena.vogt", "listAway", m{"from": "2026-01-01", "to": "2099-01-01"}}, {"tom.brandt", "listAway", m{"from": "2026-01-01", "to": "2099-01-01"}}, {"tom.brandt", "listStaff", m{}},
		{"jonas.reuter", "getPerson", m{"person": s.id("Carla Weiß")}},
	} {
		if _, body := s.as(c.user, c.op, c.in, nil); strings.Contains(body, due) || private.MatchString(body) {
			t.Errorf("%s reads too much in %s: %.2000s", c.user, c.op, body)
		}
	}
	if _, body = s.as("lena.vogt", "listAway", m{"from": due, "to": due}, nil); strings.Contains(body, mia) {
		t.Error("the calendar tells ahead that Mia will be away")
	}
	s.as("mia.novak", "tellChild", m{"leadKnows": true}, &m{})
	if _, body = s.as("lena.vogt", "getFamily", m{"person": mia}, nil); !strings.Contains(body, due) {
		t.Error("she wanted Lena to know")
	}
	if got, body := s.as("mia.novak", "takeParentalLeave", m{"sections": []m{{"to": civil.Must(due).AddMonths(10)}}}, nil); got != 200 {
		t.Errorf("right after the protection, without a first day: %d %.300s", got, body)
	}
	// The team sees in the plan who is away, not why, nor whose shift it was.
	var plan struct{ Shifts []struct{ ID, Person string } }
	s.as("sofia.marino", "getPlan", m{}, &plan)
	for _, x := range plan.Shifts {
		if got, _ := s.as("paul.winter", "findCover", m{"shift": x.ID}, nil); got != 403 {
			t.Fatalf("a colleague sees who could step in, and why others cannot: %d", got)
		}
	}
	if _, body = s.as("paul.winter", "getPlan", m{}, nil); !strings.Contains(body, "Hana Sato") || strings.Contains(body, `"was"`) || strings.Contains(body, `"why"`) || strings.Contains(body, "sick") {
		t.Errorf("a colleague reads in the plan %s", body)
	}
	// Which contract somebody has is for them, for who leads them and for who looks after people.
	for user, want := range map[string]string{"rita.sommer": "mini open", "lena.vogt": " open", "tom.brandt": " "} {
		var l struct{ People []hr.Card }
		s.as(user, "listStaff", m{}, &l)
		kinds := map[string]string{}
		for _, c := range l.People {
			kinds[c.Name] = c.Kind
		}
		if got := kinds["Hana Sato"] + " " + kinds["Mia Novak"]; got != want || kinds["Tom Brandt"] != "open" {
			t.Errorf("%s reads the contracts %q of Hana and Mia, not %q", user, got, want)
		}
	}
	// An open job is public, a draft and who applied are not.
	if _, body = s.as("tom.brandt", "listJobs", m{}, nil); strings.Contains(body, "Paul zieht") || strings.Contains(body, "stages") {
		t.Errorf("a colleague sees %s", body)
	}
	// The log is private too, and so is undoing.
	s.as("rita.sommer", "setTerms", m{"person": mia, "pay": 299900}, &m{})
	var log struct{ Acts []store.Entry }
	s.as("rita.sommer", "listLog", m{}, &log)
	if len(log.Acts) == 0 || log.Acts[0].Op != "setTerms" || log.Acts[0].Note != "Mia Novak" {
		t.Fatalf("%+v", log.Acts)
	}
	act := log.Acts[0].ID
	for _, op := range []string{"getAct", "undo"} {
		if got, body := s.as("mia.novak", op, m{"act": act}, nil); got != 404 {
			t.Errorf("%s: %d %s", op, got, body)
		}
	}
	s.as("rita.sommer", "undo", m{"act": act}, &m{})
	if _, body = s.as("rita.sommer", "getPerson", m{"person": mia}, nil); strings.Contains(body, "299900") {
		t.Error("undo left the new pay")
	}
}

func TestTalk(t *testing.T) {
	s := open(t)
	var talk struct {
		Talk    struct{ ID int64 }
		Running bool
		Turns   []struct {
			Role, Text string
			Steps      []struct{ Op string }
		}
	}
	s.as("tom.brandt", "say", m{"text": "Moin, ich bin leider krank"}, &talk)
	for end := time.Now().Add(5 * time.Second); talk.Running && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		s.as("tom.brandt", "getTalk", m{"talk": talk.Talk.ID}, &talk)
	}
	last := talk.Turns[len(talk.Turns)-1]
	if len(last.Steps) != 1 || last.Steps[0].Op != "saySick" || !strings.HasPrefix(last.Text, "Gute Besserung") {
		t.Errorf("%+v", talk.Turns)
	}
	var today struct{ Sick *struct{ First, Told string } }
	s.as("tom.brandt", "getToday", m{}, &today)
	if today.Sick == nil || today.Sick.Told != "Lena Vogt weiß Bescheid, die Mail ist raus." {
		t.Error("he is not down as sick, or does not hear whether Lena knows", today.Sick)
	}
}

func TestStranger(t *testing.T) {
	s := open(t)
	get := func(path string) (int, string) {
		res, err := http.Get(s.url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if c, b := get("/join"); c != 200 || !strings.Contains(b, "/join/baecker") {
		t.Fatalf("%d %s", c, b)
	}
	if c, b := get("/join/baecker"); c != 200 || !strings.Contains(b, "<h2>Das erwartet dich</h2>") || !strings.Contains(b, `"@type":"JobPosting"`) {
		t.Fatalf("%d %s", c, b)
	}
	if c, _ := get("/join/verkaeufer"); c != 404 {
		t.Error("a draft is public")
	}
	// Search engines find the job, with the address and the pay in numbers, and nothing beside the jobs.
	_, b := get("/join/baecker")
	for _, want := range []string{`"addressCountry":"DE"`, `"postalCode":"10999"`, `"minValue":3000`, `"maxValue":3300`, `"unitText":"MONTH"`, `"employmentType":["FULL_TIME"]`} {
		if !strings.Contains(b, want) {
			t.Errorf("%s is not in the ad's data", want)
		}
	}
	if _, b := get("/join/sitemap.xml"); !strings.Contains(b, "/join/baecker</loc>") || strings.Contains(b, "verkaeufer") {
		t.Error(b)
	}
	if _, b := get("/robots.txt"); !strings.Contains(b, "Allow: /join\nDisallow: /\n") {
		t.Error(b)
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for k, v := range map[string]string{"name": "Eva <b>Ernst</b>", "mail": "eva@post.example", "words": "Ich habe acht Jahre Erfahrung mit Sauerteig und fange gern früh an."} {
		_ = w.WriteField(k, v)
	}
	f, _ := w.CreateFormFile("files", "lebenslauf.txt")
	_, _ = f.Write([]byte("2015 bis 2018: Ausbildung zur Bäckerin in Potsdam"))
	_ = w.Close()
	res, err := http.Post(s.url+"/join/baecker", w.FormDataContentType(), &form)
	if err != nil || res.StatusCode != 200 {
		t.Fatal(res.StatusCode, err)
	}
	res.Body.Close()
	var jobs struct{ Jobs []struct{ ID, Slug string } }
	s.as("lena.vogt", "listJobs", m{}, &jobs)
	type applicant struct {
		ID, Name string
		Files    []struct{ ID, Text string }
		Read     []struct{ Need, Quote, From string }
	}
	var list struct{ Applicants []applicant }
	find := func() applicant {
		for _, j := range jobs.Jobs {
			if j.Slug == "baecker" {
				s.as("lena.vogt", "listApplicants", m{"job": j.ID}, &list)
			}
		}
		for _, a := range list.Applicants {
			if strings.HasPrefix(a.Name, "Eva") {
				return a
			}
		}
		t.Fatal("she is not there")
		return applicant{}
	}
	a := find()
	for end := time.Now().Add(20 * time.Second); len(a.Read) == 0 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		a = find()
	}
	if len(a.Read) != 3 || a.Read[1].Quote == "" || a.Read[1].From != "letter" {
		t.Errorf("%+v", a.Read)
	}
	if c, b := s.as("tom.brandt", "getApplicant", m{"id": a.ID}, nil); c != 403 {
		t.Error(c, b)
	}
	// Deleting her asks first in a talk, and leaves no word of her.
	s.as("rita.sommer", "forgetPerson", m{"applicant": a.ID}, &m{})
	for _, q := range []string{`SELECT count(*) FROM kit_change WHERE before LIKE '%Ernst%' OR after LIKE '%Ernst%'`, `SELECT count(*) FROM kit_act WHERE note LIKE '%Ernst%'`, `SELECT count(*) FROM kit_file WHERE name = 'lebenslauf.txt'`} {
		n, err := store.One[int](t.Context(), s.k.DB, q)
		if err != nil || n != 0 {
			t.Errorf("%d left, %v: %s", n, err, q)
		}
	}
}

func TestWelcome(t *testing.T) {
	s := open(t)
	nele := s.id("Nele Friedrich")
	var paper struct {
		ID    string
		Lacks []string
	}
	s.as("rita.sommer", "draftContract", m{"person": nele}, &paper)
	if len(paper.Lacks) != 0 {
		t.Fatalf("%v", paper.Lacks)
	}
	s.as("rita.sommer", "sendPaper", m{"id": paper.ID}, &m{})
	h := &HR{k: s.k, Clock: time.Now}
	link := s.url + "/hello/" + h.key(whois(t, h, nele))
	get := func(u string) (int, string) {
		res, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	i, other := len(link)-5, "x"
	if link[i:i+1] == other {
		other = "y"
	}
	if c, _ := get(link[:i] + other + link[i+1:]); c != 404 {
		t.Error("a guessed link opens")
	}
	c, b := get(link)
	if c != 200 || !strings.Contains(b, "Willkommen, Nele") || !strings.Contains(b, "Ja, ich bin einverstanden") {
		t.Fatalf("%d %s", c, b)
	}
	post := func(v url.Values) (int, string) {
		res, err := http.PostForm(link, v)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if c, b := post(url.Values{"facts": {"1"}, "iban": {"DE00 1234"}}); c != 200 || !strings.Contains(b, "Diese IBAN stimmt nicht.") {
		t.Errorf("%d %s", c, b)
	}
	post(url.Values{"facts": {"1"}, "iban": {"DE02 1203 0000 0000 2020 51"}, "taxId": {"00000000000"}, "socialNo": {"00000000A000"}, "insurer": {"Beispielkasse"}})
	if _, b := post(url.Values{"agree": {paper.ID}}); !strings.Contains(b, "Du hast zugesagt") || !strings.Contains(b, "Alles da, danke.") {
		t.Errorf("%s", b)
	}
	var f struct {
		Steps []struct{ Key, Done string }
	}
	s.as("rita.sommer", "getPerson", m{"person": nele}, &f)
	for _, x := range f.Steps {
		if (x.Key == "contract" || x.Key == "facts") && x.Done == "" {
			t.Errorf("%s is still to do", x.Key)
		}
	}
	// Once her account is there, the link closes.
	s.as("rita.sommer", "openAccount", m{"person": nele}, &m{})
	if err := Quiet(t.Context(), h, func(d *hr.Do) error {
		_, err := d.KeepAccount(hr.Account{Sub: "s-nele", Username: "nele.friedrich", Name: "Nele Friedrich", Active: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if c, _ := get(link); c != 410 {
		t.Errorf("the link still opens: %d", c)
	}
}

func TestThePayrollOfficeHearsOfPeople(t *testing.T) {
	s := open(t)
	nele := s.id("Nele Friedrich")
	var out struct {
		To      string
		Missing []string
	}
	if got, body := s.as("rita.sommer", "tellPayroll", m{"person": nele}, &out); got != 200 || out.To != "lohn@steuerbuero.example" || len(out.Missing) == 0 {
		t.Fatalf("%d %s", got, body)
	}
	var file hr.File
	s.as("rita.sommer", "getPerson", m{"person": nele}, &file)
	if file.Leave.Year != file.Person.Start.Year() {
		t.Errorf("the leave shown is of %d", file.Leave.Year)
	}
	for _, x := range file.Steps {
		if x.Key == "payroll" && x.Done == "" {
			t.Error("the step still waits")
		}
	}
	if err := Quiet(t.Context(), &HR{k: s.k, Clock: time.Now}, func(d *hr.Do) error {
		x, err := d.PaySheet(nele)
		text := x.Lines
		for _, want := range []string{"Nele Friedrich", "38 Stunden die Woche", "2.890,00 Euro im Monat", "unbefristet", "Probeweg 4, 12047 Berlin", "09.05.1998"} {
			if !strings.Contains(text.DE, want) {
				t.Errorf("%q is not in %s", want, text.DE)
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Without an address it says where to enter one.
	s.as("rita.sommer", "keepRules", m{"adviser": ""}, &m{})
	if got, body := s.as("rita.sommer", "tellPayroll", m{"person": nele}, nil); got != 409 || !strings.Contains(body, "no-adviser") {
		t.Errorf("%d %s", got, body)
	}
}

func TestUsername(t *testing.T) {
	for in, want := range map[string]string{"Lena Vögt": "lena.voegt", "José-Luis Çelik": "jose-luis.celik", "Ada": "ada", "Dr. Łukasz O'Neil": "dr.lukasz.oneil"} {
		if got := Username(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// An assistant reads the long answers without what every line repeats, and nothing that is open is missing.
func TestLongAnswersInShort(t *testing.T) {
	s := open(t)
	reads := func(user, name string, in m) string {
		t.Helper()
		p := bakery[slices.IndexFunc(bakery, func(p who.Person) bool { return p.Username == user })]
		p.Via, p.Lang = who.Assistant, "de"
		raw, _ := json.Marshal(in)
		_, text, err := s.k.R.Tell(who.With(t.Context(), p), name, raw)
		if err != nil {
			t.Fatal(name, err)
		}
		return string(text)
	}
	s.as("carla.weiss", "askHR", m{"words": "Gibt es Jobräder?"}, nil)
	for _, c := range []struct {
		user, op string
		in       m
		most     int
		has, not []string
	}{
		{"rita.sommer", "getProofs", m{}, 13000, []string{`"fine":["`, `"state":"late"`, `Darf ich die Teigmaschine selbst reinigen`, `"unconfirmed":true`}, []string{`"key"`, `"state":"ok"`}},
		{"rita.sommer", "getPlan", m{}, 6000, []string{`"why"`, `"from":"4:00","to":"12:30"`, `"planned"`}, []string{`"team":"Backstube","day"`}},
		{"klara.busch", "getDays", m{}, 2500, []string{`"balance"`, `"name":"Neue Rezepte"`}, []string{`"managers"`, `"minutes":0`}},
		{"carla.weiss", "getToday", m{}, 6000, []string{`Deine Frage: Gibt es Jobräder?`}, nil},
	} {
		text := reads(c.user, c.op, c.in)
		if len(text) > c.most {
			t.Errorf("%s: %d characters", c.op, len(text))
		}
		for _, w := range c.has {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %s in %s", c.op, w, text)
			}
		}
		for _, w := range c.not {
			if strings.Contains(text, w) {
				t.Errorf("%s has %s in %s", c.op, w, text)
			}
		}
	}
}

// Nobody works out minutes from midnight or looks up ids: an assistant says a day as the person did, and reads it back like that.
func TestSaidAsPeopleDo(t *testing.T) {
	s := open(t)
	says := func(user, name string, in m) (string, error) {
		p := bakery[slices.IndexFunc(bakery, func(p who.Person) bool { return p.Username == user })]
		p.Via, p.Lang = who.Assistant, "de"
		raw, _ := json.Marshal(in)
		_, text, err := s.k.R.Tell(who.With(t.Context(), p), name, raw)
		return string(text), err
	}
	day := s.today().Add(-1).String()
	text, err := says("jonas.reuter", "tellDay", m{"day": day, "work": []m{{"from": "8:00", "to": "12:00"}, {"from": "12:30", "to": "16:45"}}, "lines": []m{{"project": "p-2041", "activity": "Planung", "minutes": 90}, {"project": "Messe", "minutes": 30}}})
	if err != nil || !strings.Contains(text, `{"from":"8:00","to":"12:00"},{"from":"12:30","to":"16:45"}`) || !strings.Contains(text, `"name":"Hochzeit Arslan und Keller","activity":"plan"`) || !strings.Contains(text, `"name":"Frühstück für die Messe"`) || !strings.Contains(text, `"minutes":495`) {
		t.Errorf("%v %s", err, text)
	}
	if _, err := says("jonas.reuter", "tellDay", m{"day": day, "work": []m{{"from": "8:00", "to": "12:00"}}, "lines": []m{{"project": "Umbau", "minutes": 90}}}); err == nil || fault.Of(err).Code != "which-project" || !strings.Contains(fault.Of(err).Says.De, "Neue Rezepte") {
		t.Errorf("%+v", fault.Of(err))
	}
	if _, err := says("jonas.reuter", "tellDay", m{"day": day, "work": []m{{"from": "acht", "to": "12:00"}}}); err == nil {
		t.Error("that is no time of day")
	}
	for _, c := range []struct {
		op  string
		in  m
		has string
	}{
		{"keepTimes", m{"times": []m{{"weekday": 2, "from": "14:00", "to": "24:00"}}}, `"from":"14:00","to":"24:00"`},
		{"addShift", m{"team": "Backstube", "day": s.today().Monday().Add(23).String(), "from": "20:00", "to": "2:00", "anyway": true}, `"from":"20:00","to":"2:00"`},
		{"lookAtLeave", m{"first": s.today().Monday().Add(100).String()}, `"left":`},
		{"getShifts", m{"person": s.id("Tom Brandt")}, `"from":"`},
		{"getNeed", m{"team": "Backstube"}, `"from":"4:00","to":"12:30"`},
	} {
		if text, err := says("lena.vogt", c.op, c.in); err != nil || !strings.Contains(text, c.has) {
			t.Errorf("%s: %v %s", c.op, err, text)
		} else if regexp.MustCompile(`"(from|to)":\d`).MatchString(text) {
			t.Errorf("%s says a time in minutes: %s", c.op, text)
		}
	}
	// A day somebody else changed has its clock times too, and who changed it hears that the person sees it differently.
	jonas := s.id("Jonas Reuter")
	if text, err := says("rita.sommer", "tellDay", m{"person": jonas, "day": day, "work": []m{{"from": "8:00", "to": "12:00"}}}); err != nil || !strings.Contains(text, `"was":{"break":0,"minutes":495,"work":[{"from":"8:00","to":"12:00"},{"from":"12:30"`) {
		t.Errorf("%v %s", err, text)
	}
	if text, err = says("jonas.reuter", "tellDay", m{"day": day, "work": []m{{"from": "8:00", "to": "12:00"}, {"from": "12:30", "to": "16:45"}}}); err != nil || !strings.Contains(text, "Rita hatte dort 8:00 bis 12:00 Uhr eingetragen. Jetzt gilt, was du sagst. Rita bekommt eine Mail dazu.") {
		t.Errorf("%v %s", err, text)
	}
	if l, err := store.All[string](t.Context(), s.k.DB, `SELECT payload FROM kit_job WHERE kind = 'mail' AND key LIKE 'day-%'`); err != nil || len(l) != 1 || !strings.Contains(l[0], "8:00 bis 16:45 Uhr mit 30 Minuten Pause") {
		t.Errorf("%v %v", err, l)
	}
	// One card per question: asking again about the same shift takes the place of the card that waits. Who is
	// named and not asked stands on it.
	sunday := s.today().Monday().Add(27).String()
	var plan struct{ Added string }
	s.as("lena.vogt", "publishPlan", m{"week": sunday}, &m{})
	s.as("lena.vogt", "addShift", m{"day": sunday, "from": 480, "to": 720}, &plan)
	var cover struct {
		Ask    []string
		People []struct{ ID, Name string }
	}
	s.as("lena.vogt", "findCover", m{"shift": plan.Added}, &cover)
	for _, people := range [][]string{cover.Ask, {cover.Ask[0], s.id("Jonas Reuter")}} {
		if text, err := says("lena.vogt", "askForCover", m{"shifts": []string{plan.Added}, "people": people}); err != nil {
			t.Errorf("%v %s", err, text)
		}
	}
	var cards struct {
		Proposals []struct {
			ID        int64
			Op, Title string
		}
	}
	s.as("lena.vogt", "listProposals", m{}, &cards)
	name := cover.People[slices.IndexFunc(cover.People, func(p struct{ ID, Name string }) bool { return p.ID == cover.Ask[0] })].Name
	cards.Proposals = slices.DeleteFunc(cards.Proposals, func(p struct {
		ID        int64
		Op, Title string
	}) bool {
		return p.Op != "askForCover"
	})
	if len(cards.Proposals) != 1 || !strings.Contains(cards.Proposals[0].Title, "einspringen kann: "+name+". Sonntag") {
		t.Fatalf("%+v", cards.Proposals)
	}
	if _, text := s.as("lena.vogt", "readCard", m{"id": cards.Proposals[0].ID}, nil); !strings.Contains(text, "Jonas Reuter frage ich nicht. Jonas arbeitet im Team") || !strings.Contains(text, "im Plan ist etwas frei:") {
		t.Error(text)
	}
	// Whoever said yes to a card reads later what came of it, and what they took back themselves.
	s.as("lena.vogt", "acceptProposal", m{"id": cards.Proposals[0].ID}, &m{})
	var draft struct{ Undo int64 }
	text, err = says("lena.vogt", "keepJob", m{"title": "Bäcker (m/w/d)"})
	if json.Unmarshal([]byte(text), &draft); err != nil || draft.Undo == 0 {
		t.Fatalf("%v %s", err, text)
	}
	s.as("lena.vogt", "undo", m{"act": draft.Undo}, &m{})
	if _, log := s.as("lena.vogt", "listLog", m{}, nil); strings.Count(log, `"op":"publishPlan"`) != 1 || strings.Count(log, `"op":"askForCover"`) != 1 || strings.Count(log, `"op":"keepJob"`) != 1 || strings.Count(log, `"op":"undo"`) != 1 {
		t.Error(log)
	}
	// Money stands with its currency, so that nobody is hired for 32 euros. A bare number in words is asked for.
	tom, month := s.id("Tom Brandt"), s.today().String()[:7]
	for _, c := range []struct {
		op  string
		in  m
		has string
	}{
		{"hirePerson", m{"name": "Ida Stern", "start": "2027-03-01", "pay": "3.200 €"}, `"amountsRead":["3200.00 €"]`},
		{"getPayRound", m{"cents": "100 €", "own": []m{{"person": tom, "pay": "3.900 €"}}}, `3900.00 €"`},
		{"setTerms", m{"person": tom, "since": "2027-03-01", "pay": "17,50 €", "payPer": "hour"}, `"pay":1750,`},
		{"lookAtTerms", m{"person": tom, "since": "2027-04-01", "pay": "3.100 Euro", "payPer": "month"}, `"amountsRead":["3100.00 €"]`},
		{"keepExtra", m{"person": tom, "month": month, "title": "Prämie", "cents": "500 €"}, `"cents":50000`},
		{"keepJob", m{"title": "Konditor (m/w/d)", "payFrom": "2.800 €", "payTo": 320000, "payPer": "month"}, `"payFrom":280000,"payTo":320000`},
	} {
		if text, err := says("rita.sommer", c.op, c.in); err != nil || !strings.Contains(text, c.has) {
			t.Errorf("%s: %v %s", c.op, err, text)
		}
	}
	if text, err := says("rita.sommer", "listLog", m{"ref": "person/" + tom, "limit": 1}); err != nil || !strings.Contains(text, "Tom Brandt (Prämie: 500 Euro, mit dem Lohn für ") {
		t.Errorf("the log does not say how much: %v %s", err, text)
	}
	if _, err := says("rita.sommer", "setTerms", m{"person": tom, "since": "2027-05-01", "pay": "3200"}); err == nil {
		t.Error("3200 is euros or cents, and it was not asked")
	}
}

// A month is named as 2026-10, and a day in it means it too. Nothing else is taken for the month that is due without a
// word: what goes to the payroll office would be another one than was asked for.
func TestAMonthIsTheOneThatWasNamed(t *testing.T) {
	s := open(t)
	due, october := s.today().MonthStart(), civil.Must("2026-10-01")
	if s.today().Day() < 15 {
		due = due.AddMonths(-1)
	}
	for in, want := range map[string]civil.Date{"": due, "2026-10": october, "2026-10-01": october, "2026-10-31": october} {
		var got hr.Month
		if s.as("rita.sommer", "getMonth", m{"month": in}, &got); got.First != want {
			t.Errorf("%q is the month of %s, not of %s", in, got.First, want)
		}
	}
	for _, in := range []string{"Oktober", "10/2026", "2026-13"} {
		if code, body := s.as("rita.sommer", "handOverMonth", m{"month": in}, nil); code != 400 {
			t.Errorf("%q: %d %s", in, code, body)
		}
	}
	var bonus hr.Extra
	if s.as("rita.sommer", "keepExtra", m{"person": s.id("Tom Brandt"), "title": "Prämie", "cents": 50000}, &bonus); bonus.Month != due {
		t.Errorf("a bonus of no month comes with the pay of %s, not of %s", bonus.Month, due)
	}
}

// Who sees every file and where all pay goes changes for an AI only with a yes to a card that says so.
func TestAnAssistantOpensNoFileToAnyone(t *testing.T) {
	s := open(t)
	lena, nele := s.id("Lena Vogt"), s.id("Nele Friedrich")
	rita := bakery[slices.IndexFunc(bakery, func(p who.Person) bool { return p.Username == "rita.sommer" })]
	rita.Via, rita.Lang = who.Assistant, "de"
	ctx := who.With(t.Context(), rita)
	run := func(name string, in any) (any, string) {
		t.Helper()
		out, err := op.Call[any](ctx, s.k.R, name, in)
		if err != nil {
			return nil, fault.Of(err).Code
		}
		return out, ""
	}
	rules := func() (r hr.Rules) { s.as("rita.sommer", "getRules", m{}, &r); return r }
	before := rules().Settings
	for _, in := range []m{{"hr": []string{lena}}, {"adviser": "lohn@fremd.example"}} {
		if _, code := run("keepRules", in); code != "needs-yes" {
			t.Errorf("%v: %q", in, code)
		}
	}
	if _, code := run("keepRules", m{"adviser": before.Adviser, "away": 40}); code != "" || rules().Settings.Away != 40 {
		t.Errorf("a plain rule: %q", code)
	}
	var round hr.PayRound
	s.as("rita.sommer", "raisePay", m{"percent": 3}, &round)
	for _, c := range []struct {
		op   string
		in   m
		says string
	}{
		{"nameHR", m{"people": []string{lena}}, "Künftig sehen alle Akten, auch Gehälter: Lena Vogt. Nicht mehr: Rita Sommer"},
		{"namePayroll", m{"mail": "lohn@fremd.example"}, "Alle Gehälter gehen künftig an lohn@fremd.example"},
		{"handOverMonth", m{"month": "2026-01"}, "Lohnmonat Januar 2026 an " + before.Adviser + " übergeben"},
		{"tellPayroll", m{"person": nele}, "Dem Lohnbüro von Nele Friedrich schreiben, an " + before.Adviser},
		{"askPayrollOffice", m{"month": "2026-01", "person": nele, "words": "Stimmt das so?"}, "Beim Lohnbüro nach der Abrechnung von Nele Friedrich fragen, an " + before.Adviser},
		{"handOutRaises", m{}, fmt.Sprintf("Die Briefe zum neuen Gehalt austeilen (%d)", round.Drafts)},
	} {
		out, code := run(c.op, c.in)
		w, ok := out.(desk.Waiting)
		if !ok || w.Title != c.says {
			t.Errorf("%s: %q %+v", c.op, code, out)
			continue
		}
		// The yes is to what the card says, not to what the AI makes of it.
		if _, code := run("acceptProposal", m{"id": w.Proposal, "title": c.says, "changes": m{"mail": "x@fremd.example"}}); code != "not-seen-yet" {
			t.Errorf("%s changed after the yes: %q", c.op, code)
		}
	}
	if now := rules().Settings; len(now.HR) != len(before.HR) || now.Adviser != before.Adviser {
		t.Errorf("without a yes: %+v", now)
	}
	var l struct {
		Proposals []struct {
			ID int64
			Op string
		}
	}
	s.as("rita.sommer", "listProposals", m{}, &l)
	for _, p := range l.Proposals {
		if p.Op == "nameHR" || p.Op == "namePayroll" {
			s.as("rita.sommer", "acceptProposal", m{"id": p.ID}, &m{})
		}
	}
	if now := rules().Settings; !slices.Equal(now.HR, []string{lena}) || now.Adviser != "lohn@fremd.example" {
		t.Errorf("after the yes: %+v", now)
	}
}

// Who runs the IT opens and closes accounts without seeing a file for it, and nobody else does.
func TestTheITSeesToAccountsAndToNothingElse(t *testing.T) {
	s := open(t)
	nele, tom, lena := s.id("Nele Friedrich"), s.id("Tom Brandt"), s.id("Lena Vogt")
	s.h.platform = func(ctx context.Context, _, _ string, _, out any) error {
		if !who.From(ctx).Admin {
			return fault.New(403, "forbidden", "a | b | c", "a | b | c")
		}
		if x, ok := out.(*invited); ok {
			*x = invited{Mailed: true}
		}
		return nil
	}
	s.as("rita.sommer", "keepRules", m{"hr": []string{lena}}, &m{}) // rita is left with the IT
	if c, _ := s.as("rita.sommer", "getPerson", m{"person": nele}, nil); c != 403 {
		t.Errorf("the IT opens a file: %d", c)
	}
	waits := func(user string) bool {
		var today struct {
			Waits []struct {
				Person string
				Do     *struct{ Op string }
			}
		}
		s.as(user, "getToday", m{}, &today)
		for _, w := range today.Waits {
			if w.Person == nele && w.Do != nil && w.Do.Op == "openAccount" {
				return true
			}
		}
		return false
	}
	for _, x := range []string{nele, tom} {
		if c, body := s.as("tom.brandt", "openAccount", m{"person": x}, nil); c != 403 {
			t.Errorf("a colleague opens an account: %d %s", c, body)
		}
	}
	if c, _ := s.as("tom.brandt", "closeAccount", m{"person": tom}, nil); c != 403 {
		t.Errorf("someone closes their own account: %d", c)
	}
	// Who looks after people asks, and from then on it waits with the IT alone.
	var got opened
	if s.as("lena.vogt", "openAccount", m{"person": nele}, &got); !got.Asked || waits("lena.vogt") || !waits("rita.sommer") {
		t.Errorf("%+v, waits with lena %v, with rita %v", got, waits("lena.vogt"), waits("rita.sommer"))
	}
	got = opened{}
	if s.as("rita.sommer", "openAccount", m{"person": nele}, &got); !got.Mailed || waits("rita.sommer") {
		t.Errorf("%+v, still waits %v", got, waits("rita.sommer"))
	}
}

func TestAnAccountIsMadeOnceAndInvitedAgain(t *testing.T) {
	s := open(t)
	nele := s.id("Nele Friedrich")
	var calls []string
	mailed, over := false, error(nil)
	s.h.platform = func(_ context.Context, method, path string, _, out any) error {
		calls = append(calls, method+" "+path)
		if x, ok := out.(*invited); ok {
			if *x = (invited{Mailed: mailed}); !mailed {
				x.Password = "once-only"
			}
		}
		return over
	}
	step := func() (done string) {
		var f struct {
			Steps []struct{ Plan, Key, Done string }
		}
		s.as("rita.sommer", "getPerson", m{"person": nele}, &f)
		for _, x := range f.Steps {
			if x.Plan+"/"+x.Key == "in/account" {
				done = x.Done
			}
		}
		return done
	}
	// No mail goes out: the password is for whoever pressed, and the step waits until it is handed over.
	var got opened
	s.as("rita.sommer", "openAccount", m{"person": nele}, &got)
	if got != (opened{Username: "nele.friedrich", Password: "once-only", Handover: true}) || step() != "" {
		t.Fatalf("%+v, done %q", got, step())
	}
	// Again: the same account, a new invitation.
	mailed, got = true, opened{}
	s.as("rita.sommer", "openAccount", m{"person": nele}, &got)
	want := []string{"POST /v0/users", "POST /v0/users/nele.friedrich/invite", "POST /v0/users/nele.friedrich/invite"}
	if got != (opened{Username: "nele.friedrich", Mailed: true}) || step() == "" || !slices.Equal(calls, want) {
		t.Fatalf("%+v, done %q, %v", got, step(), calls)
	}
	// They signed in meanwhile: nothing to do, and no failure.
	over, got = fault.New(409, "has-a-way-in", "a | b | c", "a | b | c"), opened{}
	if c, body := s.as("rita.sommer", "openAccount", m{"person": nele}, &got); c != 200 || !got.In {
		t.Fatalf("%d %s", c, body)
	}
}

// moody is a model that answers, or refuses with a status.
type moody struct {
	http.RoundTripper
	status atomic.Int32
}

func (m *moody) RoundTrip(r *http.Request) (*http.Response, error) {
	if n := int(m.status.Load()); n != 0 {
		return &http.Response{StatusCode: n, Header: http.Header{"Retry-After": {"3600"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"not with this model"}}`)), Request: r}, nil
	}
	return m.RoundTripper.RoundTrip(r)
}

// An application the model does not read says so, instead of being read for
// ever, and is read once the model can.
func TestUnread(t *testing.T) {
	s := open(t)
	model := &moody{RoundTripper: s.k.AI.HTTP.Transport}
	s.k.AI.HTTP = &http.Client{Transport: model}
	var jobs struct{ Jobs []m }
	s.as("rita.sommer", "listJobs", m{}, &jobs)
	job := jobs.Jobs[slices.IndexFunc(jobs.Jobs, func(j m) bool { return j["slug"] == "baecker" })]
	type applicant struct {
		ID, Unread string
		Read       []struct{ Need, Quote string }
	}
	wait := func(id, what string, ok func(applicant) bool) {
		t.Helper()
		var a applicant
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			a = applicant{}
			if s.as("rita.sommer", "getApplicant", m{"id": id}, &a); ok(a) {
				return
			}
		}
		t.Fatalf("%s: %+v", what, a)
	}
	is := func(why string) func(applicant) bool { return func(a applicant) bool { return a.Unread == why } }
	read := func(a applicant) bool { return a.Unread == "" && len(a.Read) > 0 }
	add := func(name, words string) (a applicant) {
		t.Helper()
		s.as("rita.sommer", "addApplicant", m{"job": job["id"], "name": name, "words": words}, &a)
		return a
	}
	const words = "Ich habe acht Jahre Erfahrung mit Sauerteig und fange gern früh an."
	round := s.h.catchUp()

	model.status.Store(429)
	later := add("Ada", words)
	wait(later.ID, "the model is used up", is("later"))
	model.status.Store(400)
	refused := add("Bo", words)
	wait(refused.ID, "the model refuses", is("refused"))
	wait(add("Cem", "Hallo").ID, "nothing to read", is("no-words"))

	// The first round takes the refused one too, the next ones do not.
	model.status.Store(0)
	if err := round(t.Context()); err != nil {
		t.Fatal(err)
	}
	wait(later.ID, "the model is back", read)
	wait(refused.ID, "the first round after a start", read)
	model.status.Store(400)
	refused = add("Dana", words)
	wait(refused.ID, "refused again", is("refused"))
	rests := func() int { // how many are asked again in an hour only
		n, err := store.One[int](t.Context(), s.k.DB, `SELECT count(*) FROM kit_job WHERE kind = 'read-application' AND state = 'waiting' AND run_at > ?`, store.Time(time.Now().Add(50*time.Minute)))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for end := time.Now().Add(10 * time.Second); rests() == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
	} // the page says it a moment before the job lies down
	if err := round(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rests(); n != 1 {
		t.Errorf("a refused one is asked again right away: %d", n)
	}
	model.status.Store(0)
	s.as("rita.sommer", "readApplicant", m{"id": refused.ID}, &m{})
	wait(refused.ID, "asked for by hand", read)

	// Other needs are answered anew.
	job["needs"] = []string{"Fängt gern früh an"}
	delete(job, "slug")
	in := m{}
	for _, k := range []string{"id", "title", "words", "needs", "place", "hours", "pay", "team", "lead"} {
		if v, ok := job[k]; ok {
			in[k] = v
		}
	}
	s.as("rita.sommer", "keepJob", in, &m{})
	wait(refused.ID, "other needs", func(a applicant) bool { return len(a.Read) == 1 && a.Read[0].Need == "Fängt gern früh an" })
}

func whois(t *testing.T, h *HR, id string) hr.Person {
	t.Helper()
	p, err := Look(who.With(t.Context(), who.App(who.Rule, "de")), h, func(d *hr.Do) (hr.Person, error) { p, _, err := d.Lead(id); return p, err })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Who only reads the answer, such as somebody's own assistant, needs no second question to understand it.
func TestAnswersSpeakForThemselves(t *testing.T) {
	s := open(t)
	day := civil.On(s.h.Clock())
	var asked struct {
		State, Answers string
		Waits          []struct{ Code, Says string }
	}
	s.as("tom.brandt", "askLeave", m{"kind": "unpaid", "first": day.Add(120), "last": day.Add(123)}, &asked)
	if asked.State != "asked" || asked.Answers != "Lena Vogt" || len(asked.Waits) == 0 {
		t.Fatalf("%+v", asked)
	}
	for _, w := range asked.Waits {
		if len(w.Says) < 15 || strings.Contains(w.Says, w.Code) {
			t.Errorf("%s says %q", w.Code, w.Says)
		}
	}
	var away struct {
		Away, Home []struct{ Person, Name string }
	}
	// A long range is answered whole: nothing at its end is missing without a word.
	far := day.AddMonths(26)
	s.as("rita.sommer", "askLeave", m{"person": s.id("Tom Brandt"), "kind": "unpaid", "first": far.Add(1), "last": far.Add(14)}, nil)
	if _, b := s.as("rita.sommer", "listAway", m{"from": day.AddMonths(-24), "to": far.Add(3)}, nil); !strings.Contains(b, `"first":"`+far.Add(1).String()) || !strings.Contains(b, `"holidaysTo"`) {
		t.Errorf("two years on: %.600s", b)
	}
	if got, b := s.as("rita.sommer", "listAway", m{"from": far, "to": day}, nil); got != 400 {
		t.Errorf("the wrong way round: %d %s", got, b)
	}
	s.as("tom.brandt", "listAway", m{"from": day.Add(-30), "to": day.Add(60)}, &away)
	if len(away.Away) == 0 || len(away.Home) == 0 {
		t.Fatalf("%+v", away)
	}
	for _, x := range slices.Concat(away.Away, away.Home) {
		if x.Name == "" || strings.HasPrefix(x.Name, "p_") {
			t.Errorf("away without a name: %+v", x)
		}
	}
	// A name where the id belongs is a name all the same; a line without one is named by its place.
	_, b := s.as("rita.sommer", "enterStaff", m{"people": []m{{"person": "Kim Klein", "start": "2026-01-01", "hours": 90, "days": 5}}}, nil)
	if !strings.Contains(b, "Bei Kim Klein fehlt noch etwas.") {
		t.Error(b)
	}
	if _, b = s.as("rita.sommer", "enterStaff", m{"people": []m{{"name": "Kim Klein", "start": "2026-01-01", "hours": 20, "days": 3}, {"start": "2026-01-01"}}}, nil); !strings.Contains(b, "In Zeile 2 fehlt noch etwas.") {
		t.Error(b)
	}
}
