package ops

import (
	"bytes"
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
)

// invitation is a talk as a calendar takes it (RFC 5545, RFC 5546).
func invitation(at string, minutes int, title, place string, from, guest mail.Who, id string) ([]byte, error) {
	start, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return nil, fault.New(400, "when", "Wann ist das Gespräch? | Tag oder Uhrzeit fehlen. | Wähle beides aus.", "When is the talk? | The day or time is missing. | Pick both.").With(err)
	}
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
	for _, l := range []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//HR//EN", "METHOD:REQUEST", "BEGIN:VEVENT",
		"UID:" + id + "@" + from.Address[strings.LastIndex(from.Address, "@")+1:],
		"DTSTAMP:" + time.Now().UTC().Format(form), "DTSTART:" + start.UTC().Format(form),
		"DTEND:" + start.Add(time.Duration(cmp.Or(minutes, 60))*time.Minute).UTC().Format(form),
		"SUMMARY:" + esc(title), "LOCATION:" + esc(place),
		fmt.Sprintf("ORGANIZER;%s:mailto:%s", named(from), from.Address),
		fmt.Sprintf("ATTENDEE;%s;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:%s", named(guest), guest.Address),
		"STATUS:CONFIRMED", "END:VEVENT", "END:VCALENDAR",
	} {
		if !strings.HasSuffix(l, ":") {
			line(l)
		}
	}
	return b.Bytes(), nil
}
