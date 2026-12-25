package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// onlyAsked are the notes that only asked their reader for something. What it was
// waits on their start page itself, so it is not told a second time as done.
const onlyAsked = `('leave-waits', 'wish-waits', 'days', 'hold', 'proof', 'step', 'read', 'meet-day')`

// Notes are what was done for the asker without them, newest first.
func (d *Do) Notes(since civil.Date, most int) ([]Note, error) {
	return list(d, scanNote, `SELECT key, person, about, kind, at, words FROM notes WHERE at >= ? AND kind NOT IN `+onlyAsked+` AND (person = ? AND person <> '' OR person = '' AND ?) ORDER BY at DESC LIMIT ?`, since, d.By.ID, d.By.HR, most)
}

// did is what the app took off the asker's hands in the last days: their own
// notes, and for who leads or looks after people the work with the others that
// would have been theirs.
func (d *Do) did() ([]Note, error) {
	since := d.today().Add(-7)
	out, err := d.Notes(since, 20)
	if err != nil {
		return nil, err
	}
	const theirs = ` JOIN people p ON p.id = x.person WHERE x.person <> ?1 AND (?2 OR p.lead = ?1) AND `
	// Time off that is in nobody's way needs nobody.
	free, err := list(d, func(r scanner) (n Note, err error) {
		var a Absence
		var name string
		if err = r.Scan(&a.ID, &name, &a.First, &a.Last, &n.At); err != nil {
			return n, err
		}
		at := d.Stretch(a.First, a.Last)
		n.Words = Text{first(name) + " hat " + at.DE + " frei, es kommt niemandem in die Quere", first(name) + " is off " + at.EN + ", it is in nobody's way"}
		return n, nil
	}, `SELECT x.id, p.name, x.first, x.last, x.decided FROM absences x`+theirs+`x.state = 'yes' AND x.decided_by = 'rule' AND x.closing = '' AND x.kind IN ('leave', 'special', 'comp') AND x.decided >= ?3 ORDER BY x.decided DESC`, d.By.ID, d.By.HR, since)
	if err != nil {
		return nil, err
	}
	if n := len(free); n > 3 {
		free = []Note{{At: free[0].At, Words: Text{fmt.Sprintf("%d Wünsche nach freien Tagen zugesagt, sie kommen niemandem in die Quere", n), fmt.Sprintf("Said yes to %d wishes for time off, they are in nobody's way", n)}}}
	}
	out = append(out, free...)
	for _, k := range []struct {
		kind, de, en string
		hr, of       bool // only HR may know it; the names stand in the accusative
	}{
		{"read", "%s etwas zum Lesen geschickt", "Sent %s something to read", false, false},
		{"days", "%s an offene Stunden erinnert", "Reminded %s of open hours", false, true},
		{"leave-word", "%s gesagt, wie viel Urlaub noch da ist", "Told %s how much leave is left", false, false},
		{"proof", "%s um einen Nachweis gebeten", "Asked %s for a proof", true, true},
	} {
		if k.hr && !d.By.HR {
			continue
		}
		var at string
		who, err := list(d, func(r scanner) (name string, err error) {
			var t string
			err = r.Scan(&name, &t)
			at = max(at, t)
			return first(name), err
		}, `SELECT p.name, max(x.at) FROM notes x`+theirs+`x.kind = ?3 AND x.at >= ?4 GROUP BY p.id ORDER BY p.name`, d.By.ID, d.By.HR, k.kind, since)
		if err != nil {
			return nil, err
		}
		if len(who) > 0 {
			n := names(who)
			if k.of { // "3 weitere", not "3 weiteren"
				n.DE = strings.Replace(n.DE, " weiteren", " weitere", 1)
			}
			out = append(out, Note{Kind: k.kind, At: at, Words: Text{fmt.Sprintf(k.de, n.DE), fmt.Sprintf(k.en, n.EN)}})
		}
	}
	if d.By.HR {
		n, at, err := d.cameByMail(since)
		if err != nil {
			return nil, err
		}
		switch {
		case n == 1:
			out = append(out, Note{Kind: "applicants", At: at, Words: Text{"Eine Bewerbung aus dem Postfach aufgenommen", "Took in one application from the mailbox"}})
		case n > 1:
			out = append(out, Note{Kind: "applicants", At: at, Words: Text{fmt.Sprintf("%d Bewerbungen aus dem Postfach aufgenommen", n), fmt.Sprintf("Took in %d applications from the mailbox", n)}})
		}
	}
	slices.SortStableFunc(out, func(a, b Note) int { return cmp.Compare(b.At[:10], a.At[:10]) })
	return out, nil
}

// cameByMail counts the applications that were read out of the mailbox.
func (d *Do) cameByMail(since civil.Date) (n int, at string, err error) {
	l, err := list(d, text, `SELECT came FROM applicants WHERE source = 'mail' AND gone_on = '' AND came >= ? ORDER BY came`, since)
	if err != nil || len(l) == 0 {
		return 0, "", err
	}
	return len(l), l[len(l)-1], nil
}
