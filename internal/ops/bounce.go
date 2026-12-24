package ops

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"regexp"
	"strings"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/textproto"
)

var failed = regexp.MustCompile(`(?im)^action:\s*failed\b`)

// cameBack reads a report that a mail could not be delivered (RFC 3464) and
// answers the ids of the mail it speaks of. A delay is no failure: the mail
// server goes on trying.
func cameBack(raw []byte) (ids []string) {
	e, err := message.Read(bytes.NewReader(raw))
	if e == nil || err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return nil
	}
	if kind, p, _ := mime.ParseMediaType(e.Header.Get("Content-Type")); kind != "multipart/report" || !strings.EqualFold(p["report-type"], "delivery-status") {
		return nil
	}
	parts := e.MultipartReader()
	for given := false; ; {
		p, err := parts.NextPart()
		if p == nil || err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
			if !given {
				return nil
			}
			return ids
		}
		kind, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		body, _ := io.ReadAll(io.LimitReader(p.Body, 1<<20))
		switch kind {
		case "message/delivery-status":
			given = failed.Match(body)
		case "message/rfc822", "text/rfc822-headers":
			// What comes back may be cut anywhere, so its head is read as far as it goes.
			h, _ := textproto.ReadHeader(bufio.NewReader(io.MultiReader(bytes.NewReader(body), strings.NewReader("\r\n\r\n"))))
			if id := strings.Trim(strings.TrimSpace(h.Get("Message-Id")), "<>"); id != "" {
				ids = append(ids, id)
			}
		}
	}
}
