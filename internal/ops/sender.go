package ops

import (
	"strings"

	"github.com/emersion/go-msgauth/authres"

	"github.com/eigen-hq/eigen-kit/mail"
)

// What our own mail server found out about who sent a mail.
type sender int

const (
	senderUnknown sender = iota // it says nothing
	senderSure                  // it is from that address
	senderOpen                  // it looked, and nothing vouches for the address
	senderFalse                 // the address's own domain says it is not
)

// sentBy reads the findings the mail server wrote on a mail when it took it in
// (RFC 8601). Each server puts its own on top, so the first one is ours; what
// a sender wrote there themselves lies below.
func sentBy(m mail.Mail) sender {
	all := m.Header["authentication-results"]
	if len(all) == 0 {
		return senderUnknown
	}
	_, found, err := authres.Parse(all[0])
	if err != nil && len(found) == 0 {
		return senderUnknown
	}
	from := domain(m.From.Address)
	looked, later := false, false
	note := func(v authres.ResultValue) { looked, later = true, later || v == authres.ResultTempError }
	for _, r := range found {
		switch r := r.(type) {
		case *authres.DMARCResult:
			switch r.Value {
			case authres.ResultPass:
				return senderSure
			case authres.ResultFail:
				return senderFalse
			}
			note(r.Value)
		case *authres.DKIMResult:
			if r.Value == authres.ResultPass && (sameHouse(r.Domain, from) || sameHouse(domain(r.Identifier), from)) {
				return senderSure
			}
			note(r.Value)
		case *authres.SPFResult:
			if r.Value == authres.ResultPass && sameHouse(domain(r.From), from) {
				return senderSure
			}
			note(r.Value)
		}
	}
	if !looked || later {
		return senderUnknown
	}
	return senderOpen
}

func domain(address string) string {
	return strings.ToLower(strings.Trim(address[strings.LastIndex(address, "@")+1:], "<> ."))
}

// sameHouse tells whether two domains belong together: one is the other, or
// lies below it.
func sameHouse(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a != "" && b != "" && (a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a) && strings.Contains(a, "."))
}
