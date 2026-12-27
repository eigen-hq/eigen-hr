package ops

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// The example is told from today, and whoever tries the app out does so on any day: on a Monday after Christmas, in
// the first hour of a year, on the last Sunday of a month and in the night the clocks change, what there is to do
// is there too.
func TestTheExampleHoldsOnAnyDay(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"2026-12-28 09:00", "2026-12-31 23:20", "2027-01-01 00:20", "2027-01-31 12:00", "2027-03-28 03:20"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			now, err := time.ParseInLocation("2006-01-02 15:04", at, berlin)
			if err != nil {
				t.Fatal(err)
			}
			h := &HR{Clock: func() time.Time { return now }}
			a := h.app(fstest.MapFS{"index.html": {Data: []byte("<html>")}}, "test")
			starting.RLock()
			k, err := app.New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
			starting.RUnlock()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = k.DB.Close() })
			if err := a.Demo(who.With(t.Context(), who.App(who.Rule, "de")), k); err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct{ who, op, says string }{
				{"sofia.marino", "getToday", "Paul fragen"},   // Hana is ill, and he is free on the day she is missing
				{"mia.novak", "getToday", "confirmDays"},      // days that wait for her yes
				{"rita.sommer", "getMonth", "Bankverbindung"}, // what the payroll still needs
			} {
				p := bakery[slices.IndexFunc(bakery, func(p who.Person) bool { return p.Username == c.who })]
				p.Lang = "de"
				out, err := op.Call[any](who.With(t.Context(), p), k.R, c.op, m{})
				if b, _ := json.Marshal(out); err != nil || !strings.Contains(string(b), c.says) {
					t.Errorf("%s does not find %q in %s: %v\n%.900s", c.who, c.says, c.op, err, b)
				}
			}
		})
	}
}
