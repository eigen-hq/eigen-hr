package ops

import (
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// clocks are the clocks for people without a desk: who hangs one up, its link
// and the codes people pick their PIN with.
func (h *HR) clocks() {
	type all struct {
		Clocks []hr.Clock `json:"clocks"`
		Teams  []string   `json:"teams" jsonschema:"the teams the person may put one up for; empty: everyone together"`
	}
	add(h, op.Op{Name: "listClocks", Kind: op.Read, Rare: true, Title: t("Uhren ansehen", "See the clocks"),
		About: "The clocks for people without a desk: tablets that stay open without a sign-in, on which people start and end their work with a PIN. Each with who uses it and who has a PIN. For who looks after people, and for leads of a whole team."},
		func(d *hr.Do, _ none) (out all, err error) {
			if out.Clocks, err = d.Clocks(); err != nil {
				return out, err
			}
			out.Teams, err = d.ClockTeams()
			return out, err
		})
	type open struct {
		Name string `json:"name,omitempty" jsonschema:"the place it hangs, such as Backstube; left out: the team's name"`
		Team string `json:"team,omitempty" jsonschema:"who uses it, a team from listClocks; left out: everyone"`
	}
	add(h, op.Op{Name: "openClock", Kind: op.Write, Rare: true, Title: t("Uhr aufgehängt", "Put up a clock"), Does: t("Uhr aufhängen", "Put up a clock"), Counter: "closeClock",
		About: "Prepares a clock for people without a desk, for a team or everyone. It opens nothing yet: the person gets its link and QR code themself, in the settings under clock (/settings?clock=<id>)."},
		func(d *hr.Do, in open) (hr.Clock, error) {
			c, err := d.OpenClock(in.Name, in.Team)
			store.Note(d.Ctx, "", c.Name)
			return c, err
		})
	type one struct {
		ID string `json:"id" jsonschema:"the clock's id, from listClocks"`
	}
	add(h, op.Op{Name: "closeClock", Kind: op.Write, Rare: true, Title: t("Uhr geschlossen", "Closed a clock"), Does: t("Uhr schließen", "Close a clock"), Lasting: t("Der Link ist gelöscht, die Uhr bekommt einen neuen.", "The link is deleted, the clock gets a new one.").Both(),
		About: "Closes a clock for good: its link opens nothing from then on. Also right when a tablet is lost. What was pressed stays."},
		func(d *hr.Do, in one) (none, error) {
			c, err := d.CloseClock(in.ID)
			store.Note(d.Ctx, "", c.Name)
			return none{}, err
		})
	type link struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	const secret = "Der Link öffnet die Uhr ohne Anmeldung. The link opens the clock without a sign-in."
	add(h, op.Op{Name: "newClockLink", Kind: op.Write, Rare: true, Title: t("Link für eine Uhr geholt", "Got a clock's link"), Does: t("Link für eine Uhr holen", "Get a clock's link"), Closed: secret, Lasting: t("Der Link öffnet die Uhr ohne Anmeldung.", "The link opens the clock without a sign-in.").Both(),
		About: "Makes the link that opens a clock, shown this once. The one before stops."},
		func(d *hr.Do, in one) (out link, err error) {
			c, token, err := d.ClockLink(in.ID)
			if err != nil {
				return out, err
			}
			store.Note(d.Ctx, "", c.Name)
			return link{c.Name, h.url("/clock/" + token)}, nil
		})
	type whose struct {
		Person string `json:"person"`
	}
	type code struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	add(h, op.Op{Name: "newClockCode", Kind: op.Write, Rare: true, Title: t("Neue PIN erlaubt", "Allowed a new PIN"), Does: t("Neue PIN erlauben", "Allow a new PIN"), Closed: "Den Code sagt ein Mensch weiter. A person passes the code on.", Lasting: t("Die alte PIN ist gelöscht.", "The old PIN is deleted.").Both(),
		About: "Lets someone pick a new PIN for the clock: a code, shown this once and good for three days, that they type there. Their PIN before stops."},
		func(d *hr.Do, in whose) (out code, err error) {
			h.about(d, in.Person)
			out.Code, err = d.NewClockCode(in.Person, h.k.Config.Secret)
			out.Name = hr.First(d.Name(in.Person))
			return out, err
		})
}

// clockPages are the addresses of a clock. The link stands only in the
// address of the page itself; what the page sends carries it in a header, and
// no log of ours holds either.
func (h *HR) clockPages(k *app.Kit, mux *http.ServeMux) {
	page := func(f func(w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
		return k.Limit(240, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Robots-Tag", "noindex")
			if err := f(w, r); err != nil {
				r = r.Clone(r.Context())
				r.URL.Path = "/clock" // never the link
				k.Fail(w, r, err)
			}
		})
	}
	answer := func(w http.ResponseWriter, kind string, v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(raw)
		return nil
	}
	at := func(ctx context.Context, token string) (hr.ClockPage, error) {
		return Look(ctx, h, func(d *hr.Do) (hr.ClockPage, error) { return d.AtClock(token) })
	}
	mux.HandleFunc("GET /clock/{token}", page(func(w http.ResponseWriter, r *http.Request) error {
		if _, err := at(r.Context(), r.PathValue("token")); err != nil {
			v := h.view(r)
			v.Hidden = true
			h.sorry(w, v, err)
			return nil
		}
		raw, err := fs.ReadFile(k.App.UI, "clock.html")
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(raw)
		return nil
	}))
	mux.HandleFunc("GET /clock/{token}/app.webmanifest", page(func(w http.ResponseWriter, r *http.Request) error {
		p, err := at(r.Context(), r.PathValue("token"))
		if err != nil {
			return err
		}
		home := "/clock/" + r.PathValue("token")
		type icon struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Type    string `json:"type"`
			Purpose string `json:"purpose,omitempty"`
		}
		return answer(w, "application/manifest+json", map[string]any{"name": p.Name, "short_name": p.Name, "id": home, "start_url": home, "scope": home, "display": "fullscreen", "display_override": []string{"fullscreen", "standalone"},
			"background_color": "#000000", "theme_color": "#000000", "icons": []icon{{"/clock-192.png", "192x192", "image/png", ""}, {"/clock-512.png", "512x512", "image/png", ""}, {"/clock-512.png", "512x512", "image/png", "maskable"}}})
	}))
	// The worker lies under /clock/, so it can never touch the rest of the app.
	mux.HandleFunc("GET /clock/worker.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, public, "public/clock-worker.js")
	})
	mux.HandleFunc("POST /clock/now", page(func(w http.ResponseWriter, r *http.Request) error {
		p, err := at(r.Context(), r.Header.Get("X-Clock"))
		if err != nil {
			return err
		}
		return answer(w, "application/json", p)
	}))
	mux.HandleFunc("POST /clock/press", page(func(w http.ResponseWriter, r *http.Request) error {
		p, err := at(r.Context(), r.Header.Get("X-Clock"))
		if err != nil {
			return err
		}
		var in struct {
			Sealed string `json:"sealed"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			return fault.Bad("Das ist kein Druck von dieser Uhr. | | Lade die Seite neu.", "This is no press from this clock. | | Load the page again.").With(err)
		}
		day, err := h.press(r.Context(), p, in.Sealed, words.Pick(r.Header.Get("X-Lang")))
		if err != nil {
			return err
		}
		return answer(w, "application/json", day)
	}))
}

// pressed names a press for the log.
var pressed = map[string]struct {
	op    string
	title words.T
}{
	"start": {"startWork", t("Angefangen", "Started work")}, "break": {"stopWork", t("Pause gemacht", "Took a break")}, "stop": {"stopWork", t("Feierabend gemacht", "Finished for the day")},
	"pick": {"newClockCode", t("PIN für die Uhr gewählt", "Picked a PIN for the clock")}, "rest": {"tellDay", t("Pause nachgetragen", "Added the break")}, "end": {"tellDay", t("Gesagt, wann Schluss war", "Said when the day ended")},
}

// press looks at one press: the try is counted first and by itself, then the
// PIN is worked out, which takes its time, then the press does its work.
func (h *HR) press(ctx context.Context, p hr.ClockPage, sealed, lang string) (out hr.ClockDay, err error) {
	x, err := p.Unseal(sealed)
	if err != nil {
		return out, err
	}
	var want string
	if err := Quiet(ctx, h, func(d *hr.Do) (err error) { want, err = d.Try(p, x); return err }); err != nil {
		return out, err
	}
	if !x.Proves(want, h.k.Config.Secret) {
		return out, Quiet(ctx, h, func(d *hr.Do) error { return d.Wrong(x) })
	}
	if err := Quiet(ctx, h, func(d *hr.Do) error { return d.Right(p, x) }); err != nil {
		return out, err
	}
	// From here on it is this person's own doing, in the log too.
	me, err := Look(ctx, h, func(d *hr.Do) (who.Person, error) { return d.AsPerson(x.Person) })
	if err != nil {
		return out, err
	}
	me.Via, me.Lang = who.Page, lang
	a := &store.Act{Op: pressed[x.Do].op, Title: pressed[x.Do].title}
	if a.Op == "" { // a look changes nothing worth a line
		a = nil
	}
	_, err = Work(store.Begin(who.With(ctx, me), a), h, func(d *hr.Do) (none, error) {
		d.By = hr.Actor{ID: x.Person, Username: me.Username, Name: me.Name} // no more than themself, whoever they are elsewhere
		day, kept, err := d.Press(p, x, h.k.Config.Secret)
		if err != nil {
			return none{}, err
		}
		out = day
		note := t("Uhr "+p.Name, "clock "+p.Name)
		if kept {
			at := time.Unix(x.At, 0).In(cmp.Or(d.In, time.UTC)).Format("15:04")
			note = t(note.De+", ohne Netz um "+at+" gedrückt", note.En+", pressed at "+at+" without a network")
		}
		store.Note(d.Ctx, ref("person", x.Person), me.Name+" ("+note.In(h.k.Lang())+")")
		return none{}, nil
	})
	return out, err
}
