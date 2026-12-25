package hr

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Asked is something the asker waits for from somebody else. There is nothing
// for them to do about it, but they should never have to wonder whether it
// arrived, with whom it lies and until when an answer is due.
type Asked struct {
	Kind  string     `json:"kind" jsonschema:"leave, back (days of a leave somebody gives back), wish (other hours, parental leave, care), question, confirmation, talk, shift (one to give away, to swap or to take), job, hire (somebody they want hired) or paper (a contract or a change that lies with somebody for their yes)"`
	ID    string     `json:"id"`
	Title Text       `json:"title"`
	Who   string     `json:"who,omitempty" jsonschema:"who answers, by name, several with a comma between"`
	All   bool       `json:"all,omitempty" jsonschema:"any colleague may answer, such as who takes a shift"`
	Since civil.Date `json:"since,omitzero" jsonschema:"the day it was asked"`
	By    civil.Date `json:"by,omitzero" jsonschema:"the last day for an answer, where there is one"`
	// Silence: without an answer by then it is a yes, by law.
	Silence bool   `json:"silence,omitempty" jsonschema:"without an answer by then it counts as a yes"`
	Page    string `json:"page,omitempty"`
}

// asked is all of it in one query, what was asked first on top.
func (d *Do) asked() ([]Asked, error) {
	out := []Asked{}
	if d.By.ID == "" {
		return out, nil
	}
	type row struct {
		what, id, other, kind, words, since string
		first, last, by                     civil.Date
		silence                             bool
	}
	l, err := list(d, func(r scanner) (x row, err error) {
		return x, r.Scan(&x.what, &x.id, &x.other, &x.kind, &x.words, &x.since, &x.first, &x.last, &x.by, &x.silence)
	}, `SELECT 'leave', a.id, '', a.kind, '', a.asked AS since, a.first, a.last, coalesce(c.answer_by, ''), coalesce(c.silence, 0)
		FROM absences a LEFT JOIN courses c ON c.absence = a.id WHERE a.person = ?1 AND a.state = 'asked' AND a.closing = '' AND a.last >= ?2
	UNION ALL
	SELECT 'back', id, person, kind, '', '', json_extract(wanted, '$.first'), json_extract(wanted, '$.last'), '', 0
		FROM absences WHERE wanted <> '' AND state = 'yes' AND last >= ?2 AND json_extract(wanted, '$.by') = ?1 AND json_extract(wanted, '$.last') >= ?2
	UNION ALL
	SELECT 'wish', id, '', '', '', asked, '', '', answer_by, silence FROM wishes WHERE person = ?1 AND state = 'asked'
	UNION ALL
	SELECT 'question', id, '', '', words, asked, '', '', '', 0 FROM questions WHERE person = ?1 AND answered = ''
	UNION ALL
	SELECT 'confirmation', id, '', use, '', asked, '', '', '', 0 FROM confirmations WHERE person = ?1 AND closed = ''
	UNION ALL
	SELECT 'talk', id, CASE person WHEN ?1 THEN lead ELSE person END, state, '', at, day, '', '', 0 FROM x_talks WHERE state IN ('asked', 'said') AND by = ?1
	UNION ALL
	SELECT CASE WHEN s.person <> ?1 THEN 'take' WHEN s.wish <> '' THEN 'give' WHEN s.swap <> '' THEN 'swap' ELSE 'offer' END, s.id, coalesce(o.person, ''), '', '', '', s.day, '', s.day, 0
		FROM shifts s LEFT JOIN shifts o ON o.id = s.swap WHERE s.day >= ?2 AND s.gone = 0 AND (s.person = ?1 AND (s.offered = 1 OR s.wish <> '' OR s.swap <> '') OR s.wish = ?1 AND s.person <> ?1)
	UNION ALL
	SELECT 'job', id, '', '', title, changed, '', '', '', 0 FROM jobs WHERE asked = ?1 AND state = 'draft'
	UNION ALL
	SELECT 'hire', id, '', '', json_extract(input, '$.name'), at, json_extract(input, '$.start'), '', '', 0 FROM proposal
		WHERE kind = 'wanted' AND state NOT IN ('done', 'no', 'gone') AND by_sub = (SELECT sub FROM people WHERE id = ?1)
	UNION ALL
	SELECT 'paper', id, person, '', title, sent, '', '', '', 0 FROM papers x WHERE ?3 AND person <> ?1 AND state = 'sent' AND kind IN ('contract', 'change') AND on_paper = 0
		AND NOT (kind = 'contract' AND EXISTS (SELECT 1 FROM steps s JOIN people p ON p.id = s.person WHERE p.id = x.person AND s.plan = 'in' AND s.key = 'contract' AND s.done = '' AND (x.sent <= ?4 OR p.start <= ?5)))
	ORDER BY since`, d.By.ID, d.today(), d.By.HR, d.Now.Add(-3*24*time.Hour).UTC().Format(time.RFC3339), d.today().Add(2)) // after that it is a step again, see waitSteps
	if err != nil || len(l) == 0 {
		return out, err
	}
	me, err := d.person(d.By.ID)
	if err != nil {
		return out, err
	}
	lead, err := d.answersName(me)
	if err != nil {
		return out, err
	}
	hr := strings.Join(slices.DeleteFunc(d.hrNames(), func(n string) bool { return n == me.Name }), ", ")
	for _, x := range l {
		a := Asked{Kind: x.what, ID: x.id, By: x.by, Silence: x.silence}
		if slices.Contains([]string{"take", "give", "swap", "offer"}, x.what) {
			a.Kind, a.Page = "shift", "/plan?week="+x.first.Monday().String()
		}
		if len(x.since) >= 10 {
			a.Since, _ = civil.Parse(x.since[:10])
		}
		switch at := stretch(x.first, x.last); x.what {
		case "leave":
			a.Who, a.Page = lead, "/leave"
			a.Title = Text{upper(kindText[x.kind].DE) + " " + at.DE, upper(kindText[x.kind].EN) + " " + at.EN}
		case "back":
			n := d.Name(x.other)
			a.Who, a.Page = n, "/people/"+x.other
			a.Title = Text{"Ob " + first(n) + " " + at.DE + " doch arbeiten kann", "Whether " + first(n) + " can work " + at.EN + " after all"}
		case "wish":
			w, _, err := one(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE id = ?`, x.id)
			if err != nil {
				return out, err
			}
			a.Page, a.Title = "/leave", Text{upper(w.Says.DE), upper(w.Says.EN)}
			if w.Kind == "hours" && !strings.HasPrefix(w.Rule, "beeg") { // the rest is between them and who looks after people
				a.Who = lead
			}
		case "question":
			if a.Page = "/me#house"; d.By.HR {
				a.Page = "/settings#house"
			}
			q := clip(x.words, 140)
			if i := strings.Index(q, "? "); i > 0 { // the reason behind it, they know themselves
				q = q[:i+1]
			}
			a.Title = Text{"Deine Frage: " + q, "Your question: " + q}
		case "confirmation":
			a.Page, a.Title = "/me", confirmationTitle(Confirmation{For: x.kind})
		case "talk":
			a.Who, a.Page = d.Name(x.other), "/oneonone/"+x.id
			if a.Title = (Text{"Ein Tag für euer Gespräch", "A day for your talk"}); x.kind == "said" {
				a.Title = Text{"Ein Ja zu dem, was ihr vereinbart habt", "A yes to what you two agreed on"}
			}
		case "take":
			a.Who, a.Title = lead, Text{"Ein Ja dazu, dass du die Schicht " + at.DE + " übernimmst", "A yes to you taking the shift " + at.EN}
		case "give":
			a.Who, a.Title = lead, Text{"Ein Ja dazu, dass du deine Schicht " + at.DE + " abgibst", "A yes to you giving your shift " + at.EN + " away"}
		case "swap":
			a.Who = d.Name(x.other)
			a.Title = Text{"Ob " + first(a.Who) + " deine Schicht " + at.DE + " mit dir tauscht", "Whether " + first(a.Who) + " swaps your shift " + at.EN + " with you"}
		case "offer":
			a.All, a.Title = true, Text{"Wer deine Schicht " + at.DE + " übernimmt", "Who takes your shift " + at.EN}
		case "paper":
			a.Who, a.Page = d.Name(x.other), "/papers/"+x.id
			a.Title = Text{"Ein Ja zu „" + x.words + "“", "A yes to “" + x.words + "”"}
		case "hire":
			a.Page, a.Title = "/people", Text{x.words + " einstellen, ab dem " + long(x.first).DE, "Hire " + x.words + ", from " + long(x.first).EN}
		case "job":
			a.Page, a.Title = "/jobs/"+x.id, Text{fmt.Sprintf("Die Anzeige für „%s“", x.words), fmt.Sprintf("The ad for “%s”", x.words)}
		}
		if a.Who == "" && !a.All {
			a.Who = hr
		}
		out = append(out, a)
	}
	return out, nil
}
