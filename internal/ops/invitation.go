package ops

import (
	"bytes"
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/mail"
)

// calEntry is an interview as a calendar takes it (RFC 5545, RFC 5546).
type calEntry struct {
	id           string // the same for every word on one date
	seq          int    // counts up with each change
	start        time.Time
	minutes      int
	title, place string
	words        string
	from, guest  mail.Who
	off          bool // it does not take place
}

// ics writes the entry. Without a guest it is one to take home from a page.
func (e calEntry) ics() []byte {
	const form = "20060102T150405Z"
	var b bytes.Buffer
	line := func(s string) { // at most 75 bytes, never inside a letter
		for len(s) > 75 {
			n := 74
			for !utf8.RuneStart(s[n]) {
				n--
			}
			b.WriteString(s[:n] + "\r\n ")
			s = s[n:]
		}
		b.WriteString(s + "\r\n")
	}
	esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", " ").Replace
	named := func(w mail.Who) string {
		return `CN="` + strings.NewReplacer(`"`, "'", "\r", " ", "\n", " ").Replace(cmp.Or(w.Name, w.Address)) + `"`
	}
	method, status, people := "REQUEST", "CONFIRMED", []string{}
	if e.off {
		method, status = "CANCEL", "CANCELLED"
	}
	if e.guest.Address == "" {
		method = "PUBLISH"
	} else { // they said yes already, so no calendar asks them again
		people = []string{fmt.Sprintf("ORGANIZER;%s:mailto:%s", named(e.from), e.from.Address),
			fmt.Sprintf("ATTENDEE;%s;ROLE=REQ-PARTICIPANT;PARTSTAT=ACCEPTED;RSVP=FALSE:mailto:%s", named(e.guest), e.guest.Address)}
	}
	for _, l := range append(append([]string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//HR//EN", "METHOD:" + method, "BEGIN:VEVENT",
		"UID:" + e.id + "@" + cmp.Or(e.from.Address[strings.LastIndex(e.from.Address, "@")+1:], "hr"),
		fmt.Sprintf("SEQUENCE:%d", e.seq),
		"DTSTAMP:" + time.Now().UTC().Format(form), "DTSTART:" + e.start.UTC().Format(form),
		"DTEND:" + e.start.Add(time.Duration(cmp.Or(e.minutes, 60))*time.Minute).UTC().Format(form),
		"SUMMARY:" + esc(e.title), "LOCATION:" + esc(e.place), "DESCRIPTION:" + esc(e.words)}, people...),
		"STATUS:"+status, "END:VEVENT", "END:VCALENDAR") {
		if !strings.HasSuffix(l, ":") {
			line(l)
		}
	}
	return b.Bytes()
}

// enclose puts a calendar entry into a mail. The invitation is part of the
// mail; what calls it off has to come as a file, since that part always asks.
func (m *mailOut) enclose(ics []byte) {
	if bytes.Contains(ics, []byte("METHOD:CANCEL")) {
		m.Files = append(m.Files, mail.Attachment{Name: "absage.ics", Mime: "text/calendar", Data: ics})
		return
	}
	m.Calendar = ics
}
