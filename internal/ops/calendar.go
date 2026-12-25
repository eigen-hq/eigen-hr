package ops

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
)

// calendar is somebody's own shifts and days off in the calendar of their
// phone.
func (h *HR) calendar() {
	add(h, op.Op{Name: "getMyCalendar", Kind: op.Read, Title: t("Eigenen Kalender ansehen", "See one's own calendar"),
		About: "Whether the asker has their shifts and days off in the calendar of their phone, by a private address it comes to by itself, and when it last did. They switch it on at page, in the browser: the address is a secret, so you never see it and cannot pass it on. Without it, send them there with a link."},
		func(d *hr.Do, _ none) (hr.MyCalendar, error) {
			c, err := d.MyCalendar()
			c.Page = h.url(c.Page)
			return c, err
		})
	const secret = "Wer die Adresse hat, sieht die Schichten. Whoever has the address sees the shifts."
	type with struct {
		Team bool `json:"team,omitempty" jsonschema:"for a lead: also who of their team has a day off, first names only"`
	}
	type link struct {
		URL string `json:"url"`
	}
	add(h, op.Op{Name: "newCalendarLink", Kind: op.Write, Title: t("Adresse für den eigenen Kalender geholt", "Got the address of one's own calendar"), Closed: secret, Lasting: secret,
		About: "Makes the private address a phone fetches the asker's shifts and days off from, shown this once. The one before stops."},
		func(d *hr.Do, in with) (link, error) {
			h.about(d, "")
			token, err := d.CalendarLink(in.Team)
			return link{h.url("/calendar/" + token + ".ics")}, err
		})
	type keep struct {
		Off  bool  `json:"off,omitempty" jsonschema:"true switches it off: the address opens nothing from then on"`
		Team *bool `json:"team,omitempty" jsonschema:"for a lead: also who of their team has a day off, first names only"`
	}
	add(h, op.Op{Name: "keepCalendar", Kind: op.Write, Title: t("Eigenen Kalender geändert", "Changed one's own calendar"), Lasting: "Eine Adresse, die aus ist, bleibt aus. An address that is off stays off.",
		About: "Switches the asker's calendar on the phone off, also right when the address got into wrong hands, or says for a lead whether days off in the team are in it."},
		func(d *hr.Do, in keep) (hr.MyCalendar, error) {
			h.about(d, "")
			return d.KeepCalendar(in.Off, in.Team)
		})
}

// calendarPage is where a phone comes for somebody's entries. It cannot sign
// in, so the address is the key: it stands in no log of ours, no other page is
// told of it, and what is wrong with it looks the same whatever it is.
func (h *HR) calendarPage(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /calendar/{token}", k.Limit(60, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Robots-Tag", "noindex")
		f, err := Look(r.Context(), h, func(d *hr.Do) (hr.Feed, error) {
			return d.Feed(strings.TrimSuffix(r.PathValue("token"), ".ics"))
		})
		if err != nil {
			h.sorry(w, h.view(r), err)
			return
		}
		// The entries say since when they are as they are, so a phone takes over
		// what changed and is told in one line when nothing did.
		sum := sha256.Sum256(h.ics(f, time.Time{}))
		tag := base64.RawURLEncoding.EncodeToString(sum[:12])
		since, _ := time.Parse(time.RFC3339, f.Changed)
		used, _ := time.Parse(time.RFC3339, f.Used)
		if tag != f.Tag || h.Clock().Sub(used) > 10*time.Minute {
			if tag != f.Tag {
				since = h.Clock()
			}
			if err := Quiet(r.Context(), h, func(d *hr.Do) error { return d.Fetched(f.Person, tag, since) }); err != nil {
				h.sorry(w, h.view(r), err)
				return
			}
		}
		w.Header().Set("ETag", `"`+tag+`"`)
		w.Header().Set("Cache-Control", "private, no-cache")
		if strings.Contains(r.Header.Get("If-None-Match"), `"`+tag+`"`) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="calendar.ics"`)
		_, _ = w.Write(h.ics(f, since))
	}))
}

// ics writes the entries as a calendar takes them (RFC 5545, RFC 7986). Times
// are in UTC, so no zone has to come along; whole days have none.
func (h *HR) ics(f hr.Feed, since time.Time) []byte {
	const at = "20060102T150405Z"
	day := func(d civil.Date) string { return d.Time().Format("20060102") }
	esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", " ").Replace
	var b bytes.Buffer
	line := func(key, v string) {
		if v == "" {
			return
		}
		s := key + ":" + v
		for len(s) > 75 { // bytes, and never inside a letter
			n := 74
			for !utf8.RuneStart(s[n]) {
				n--
			}
			b.WriteString(s[:n] + "\r\n ")
			s = s[n:]
		}
		b.WriteString(s + "\r\n")
	}
	name := hr.Text{DE: "Arbeit", EN: "Work"}
	if f.Company != "" {
		name = hr.Text{DE: "Arbeit bei " + f.Company, EN: "Work at " + f.Company}
	}
	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//HR//EN")
	line("CALSCALE", "GREGORIAN")
	line("NAME", esc(name.In(f.Lang)))
	line("X-WR-CALNAME", esc(name.In(f.Lang)))
	line("REFRESH-INTERVAL;VALUE=DURATION", "PT1H")
	line("X-PUBLISHED-TTL", "PT1H")
	if len(f.Events) == 0 { // a calendar holds something, and before the first plan it is this
		b.WriteString("BEGIN:VTIMEZONE\r\nTZID:Etc/UTC\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0000\r\nTZOFFSETTO:+0000\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n")
	}
	for _, e := range f.Events {
		line("BEGIN", "VEVENT")
		line("UID", e.ID+"@hr")
		line("DTSTAMP", since.UTC().Format(at))
		line("LAST-MODIFIED", since.UTC().Format(at))
		if e.From.IsZero() {
			line("DTSTART;VALUE=DATE", day(e.First))
			line("DTEND;VALUE=DATE", day(e.Last.Add(1))) // the first day that is no longer in it
			line("TRANSP", "TRANSPARENT")
		} else {
			line("DTSTART", e.From.UTC().Format(at))
			line("DTEND", e.To.UTC().Format(at))
		}
		line("SUMMARY", esc(e.Title.In(f.Lang)))
		line("DESCRIPTION", esc(e.More.In(f.Lang)))
		line("URL", h.url(e.Page))
		line("END", "VEVENT")
	}
	line("END", "VCALENDAR")
	return b.Bytes()
}
