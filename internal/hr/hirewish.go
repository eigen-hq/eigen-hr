package hr

import (
	"cmp"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// WantedHire is the kind of the card on which a lead's wish for a certain person
// waits for who looks after people. Its yes is hirePerson with all of it in.
const WantedHire = "wanted"

// WantHire makes ready what a lead wants somebody hired on, before it lies with
// who looks after people. They will lead them, in the team they lead.
func (d *Do) WantHire(h Hire) (Hire, TermsLook, error) {
	if d.By.HR {
		return h, TermsLook{}, fault(409, "own-yes", Text{"Dafür brauchst du niemanden.", "You need nobody for that."}, Text{"Du kümmerst dich um Personal und stellst selbst ein.", "You look after people and hire by yourself."}, Text{"Stell gleich ein.", "Hire them right away."}, "hirePerson")
	}
	me, err := d.person(d.By.ID)
	if err != nil {
		return h, TermsLook{}, err
	}
	if h.Name == "" || h.Start.IsZero() {
		return h, TermsLook{}, errWhoWhen
	}
	h.Lead = me.ID
	if h.Team == "" {
		team, _, err := one(d, text, `SELECT team FROM people WHERE lead = ? AND team <> '' GROUP BY team ORDER BY count(*) DESC LIMIT 1`, me.ID)
		if err != nil {
			return h, TermsLook{}, err
		}
		h.Team = cmp.Or(team, me.Team)
	}
	look, err := d.HireLook(h)
	return h, look, err
}

// HireLook is LookAtTerms for somebody who is to be hired, for the lead who
// wants them too.
func (d *Do) HireLook(h Hire) (TermsLook, error) {
	h.Since = h.Start
	return d.lookAtTerms(h.NewTerms, Person{Name: h.Name, Born: h.Born, OwnMail: h.OwnMail, Start: h.Start})
}

// Words is what there is to know before a yes to terms.
func (l TermsLook) Words() (out Text) {
	for _, a := range l.Advice {
		out = also(out, also(Text{a.Title.DE + ".", a.Title.EN + "."}, a.Why))
	}
	return also(out, l.Says)
}

// WantedLies says with whom a wish lies, and that nothing is promised yet.
func (d *Do) WantedLies(name string) Text {
	who, n := Text{"dem Personal", "who looks after people"}, first(name)
	if l := d.hrNames(); len(l) > 0 {
		who = names(l)
	}
	return Text{"Das liegt jetzt bei " + who.DE + ". Sobald es entschieden ist, bekommst du eine Mail. Sag " + n + " bis dahin nichts Festes zu.",
		"It lies with " + who.EN + " now. You get a mail as soon as it is decided. Promise " + n + " nothing until then."}
}

// oldWanted lets go of who was wanted, as soon as an application would go. All
// cards about one wish go together, the last answer counts.
func (d *Do) oldWanted(g *Gone) error {
	type wish struct{ ref, day, name, mail string }
	l, err := list(d, func(r scanner) (w wish, err error) { return w, r.Scan(&w.ref, &w.day, &w.name, &w.mail) }, `SELECT ref, max(substr(decided_at, 1, 10)), json_extract(input, '$.name'), coalesce(json_extract(input, '$.ownMail'), '')
		FROM proposal WHERE kind = ? GROUP BY ref HAVING min(state IN ('done', 'no', 'gone')) = 1`, WantedHire)
	if err != nil {
		return err
	}
	for _, w := range l {
		day, err := civil.Parse(w.day)
		if err != nil || !law.ApplicationTo(day).Before(d.today()) {
			continue
		}
		if err := d.goneCards(g, w.ref); err != nil {
			return err
		}
		g.Refs = append(g.Refs, w.ref)
		if n, _, err := one(d, count, `SELECT count(*) FROM applicants WHERE name = ? COLLATE NOCASE`, w.name); err != nil {
			return err
		} else if n > 0 {
			continue // their application says when the name goes
		}
		if err := d.goneWords(g, "", w.name, w.mail); err != nil {
			return err
		}
	}
	return nil
}
