package ops

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/op"
)

type waits struct {
	Tasks []struct {
		UID, Title, Description, Due string
		Priority                     int
		Links                        struct{ Open struct{ Href string } }
		Actions                      []struct {
			Title, Tool string
			Arguments   m
		} `json:"cell.internal:actions"`
	}
}

// What waits stands in one place beside that of the other apps: each matter says why and where to open it, and a
// button there does what it says, at once and with nothing leaving the house.
func TestWaitingInOnePlace(t *testing.T) {
	s := open(t)
	pressed := map[string]bool{}
	for _, me := range []string{"rita.sommer", "lena.vogt", "mia.novak", "ben.krueger", "tom.brandt", "paul.winter", "yusuf.arslan"} {
		tried, urgent := map[string]bool{}, true
		for range 40 {
			var l waits
			s.as(me, "listWaiting", m{}, &l)
			var next struct {
				uid, tool string
				in        m
			}
			for i, x := range l.Tasks {
				if x.Title == "" || x.Description == "" || !strings.HasPrefix(x.Links.Open.Href, "http") {
					t.Errorf("%s: %+v", me, x)
				}
				if _, err := time.Parse(time.DateOnly, x.Due[:min(10, len(x.Due))]); x.Due != "" && err != nil {
					t.Errorf("%s: %s is due %q", me, x.UID, x.Due)
				}
				if i > 0 && x.Priority == 1 && !urgent {
					t.Errorf("%s: %s is urgent and stands below", me, x.UID)
				}
				urgent = x.Priority == 1
				for _, a := range x.Actions {
					if o := s.k.R.Get(a.Tool); o == nil || a.Title == "" || o.Kind != op.Write && a.Tool != "acceptProposal" {
						t.Errorf("%s: %s offers %+v", me, x.UID, a)
					}
				}
				if len(x.Actions) > 0 && !tried[x.UID] && next.uid == "" {
					next.uid, next.tool, next.in = x.UID, x.Actions[0].Tool, x.Actions[0].Arguments
				}
			}
			if next.uid == "" {
				break
			}
			tried[next.uid], pressed[next.tool] = true, true
			if n, b := s.as(me, next.tool, next.in, nil); n != 200 {
				t.Errorf("%s: %s, %s %v: %d %s", me, next.uid, next.tool, next.in, n, b)
				continue
			}
			var after waits
			s.as(me, "listWaiting", m{}, &after)
			for _, x := range after.Tasks {
				if x.UID == next.uid {
					t.Errorf("%s: %s still waits after %s", me, x.UID, next.tool)
				}
			}
		}
	}
	if len(pressed) < 5 {
		t.Errorf("only %v had a button", pressed)
	}
}

// Some see only the title of a card, in their own assistant for example, and say yes to it: it names what goes
// where, or about whom it is.
func TestTheQuestionSaysItAll(t *testing.T) {
	t.Parallel()
	z := fullHouse(t)
	z.post(t)
	for _, who := range []string{"hanna", "ben", "ada", "lea"} {
		c := z.Assistant(who)
		for _, o := range z.Kit.R.All() {
			if o.Kind != op.Reach && o.Kind != op.Final || o.Closed != "" {
				continue
			}
			n, b := c.Call(o.Name, z.in[o.Name])
			if n != 200 || !strings.Contains(string(b), `"waits":true`) {
				continue
			}
			if strings.HasSuffix(o.Name, "CalendarAddress") {
				continue // the kit's
			}
			title := z.str(`SELECT title FROM proposal WHERE op = ? ORDER BY id DESC LIMIT 1`, o.Name)
			if title == "" || title == o.Title.En || title == o.Title.De {
				t.Errorf("%s asks %q and says nothing of what", o.Name, title)
			}
		}
	}
	// A talk is prepared and not sent before the yes.
	sent := func() bool { return strings.Contains(strings.Join(z.mails(""), "\n"), "die Urlaubsplanung") }
	n, b := z.Assistant("lea").Call("proposeOneOnOne", m{"person": z.id["ben"], "day": "2026-05-12", "at": 840, "about": "die Urlaubsplanung"})
	if n != 200 || !strings.Contains(string(b), `"waits":true`) || !strings.Contains(string(b), "14:00") || sent() {
		t.Errorf("a talk goes out unasked: %d %s", n, b)
	}
	z.lea.Must("acceptProposal", m{"id": z.count(`SELECT max(id) FROM proposal`)}, nil)
	if !sent() {
		t.Error("no mail after the yes")
	}
}
