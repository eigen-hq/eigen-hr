package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/roster"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
)

// wanted is how a lead gets a certain person hired: all of it lies ready with
// who looks after people, whose yes hires them.
func (h *HR) wanted() {
	type ask struct {
		Name    string       `json:"name"`
		Start   civil.Date   `json:"start" jsonschema:"the first day of work"`
		Title   string       `json:"title,omitempty" jsonschema:"what they will do, such as Baker"`
		Kind    string       `json:"kind,omitempty" jsonschema:"open (no end), fixed, mini (Minijob), student, trainee or intern"`
		Until   civil.Date   `json:"until,omitzero" jsonschema:"the last day of a fixed term"`
		Hours   float64      `json:"hours,omitempty" jsonschema:"hours a week"`
		Days    int          `json:"days,omitempty" jsonschema:"days of work a week"`
		Week    *law.Pattern `json:"week,omitempty" jsonschema:"where the weekdays are known: minutes per weekday from Sunday to Saturday, instead of hours and days"`
		Pay     *op.Cents    `json:"pay,omitempty" jsonschema:"gross pay with its currency, 14,60 €, or in whole cents"`
		PayPer  string       `json:"payPer,omitempty" jsonschema:"month or hour"`
		OwnMail string       `json:"ownMail,omitempty" jsonschema:"their private address"`
		Phone   string       `json:"phone,omitempty"`
		Team    string       `json:"team,omitempty" jsonschema:"left out: the team the asker leads"`
		Born    civil.Date   `json:"born,omitzero" jsonschema:"only for somebody under 18"`
		Why     string       `json:"why,omitempty" jsonschema:"why them and why now, in the lead's words, for who decides"`
	}
	type asked struct {
		Name string  `json:"name"`
		Says hr.Text `json:"says" jsonschema:"with whom it lies now, and what does not hold like this: tell them both"`
	}
	add(h, op.Op{Name: "askToHire", Kind: op.Write, Rare: true, Title: t("Um eine Einstellung gebeten", "Asked to hire somebody"), Does: t("Um eine Einstellung bitten", "Ask to hire somebody"),
		About: "For a lead who wants a certain person hired: lays it ready with who looks after people, who hire them with one yes, and tells the lead by mail what became of it. A name and the first day are enough; ask for hours and pay if they are not said. Asked again for the same name it takes the place of what waits. Who looks after people uses hirePerson; for a job nobody is found for yet use keepJob."},
		func(d *hr.Do, in ask) (asked, error) {
			x, look, err := d.WantHire(hr.Hire{NewTerms: hr.NewTerms{Kind: in.Kind, Until: in.Until, Hours: in.Hours, Days: in.Days, Week: in.Week, Pay: (*int64)(in.Pay), PayPer: in.PayPer},
				Name: strings.TrimSpace(in.Name), Start: in.Start, Title: in.Title, OwnMail: in.OwnMail, Phone: in.Phone, Team: in.Team, Born: in.Born})
			out := asked{Name: x.Name}
			if err != nil {
				return out, err
			}
			raw, err := json.Marshal(x)
			if err != nil {
				return out, err
			}
			h.about(d, x.Lead)
			by := d.Name(x.Lead)
			why := t(by+" möchte "+x.Name+" im Team haben.", by+" wants "+x.Name+" in the team.")
			if w := strings.TrimSpace(cut(in.Why, 600)); w != "" {
				w = "\n\n> " + strings.ReplaceAll(asIs.Replace(w), "\n", "\n> ")
				why = t(why.De+w, why.En+w)
			}
			id := wantedRef(x)
			if err := h.k.Desk.Drop(d.Ctx, id, hr.WantedHire); err != nil {
				return out, err
			}
			if _, err := h.k.Desk.Propose(d.Ctx, desk.Proposal{Op: "hirePerson", Kind: hr.WantedHire, Input: raw, Ref: id, Rank: 60, Title: t(x.Name+" einstellen", "Hire "+x.Name).Both(), Why: why.Both(),
				Without: t(by+" wartet auf eine Antwort.", by+" waits for an answer.").Both()}); err != nil {
				return out, err
			}
			out.Says = d.WantedLies(x.Name)
			if w := look.Words(); w.DE != "" {
				out.Says = hr.Text{DE: w.DE + "\n\n" + out.Says.DE, EN: w.EN + "\n\n" + out.Says.EN}
			}
			return out, h.tellAskedHR(d, fmt.Sprintf("%s-%d", id, d.Now.Unix()), Text{DE: by + " möchte jemanden einstellen", EN: by + " wants to hire somebody"}, Text{
				DE: "es geht um " + x.Name + ". Alles dazu liegt fertig auf deiner Startseite, mit deinem Ja ist es erledigt.",
				EN: "it is about " + x.Name + ". All of it lies ready on your start page, and your yes does it."}, "/")
		})
}

// wantedRef is one wish of one lead about one person. The name does not stand in it: it stays when they are forgotten.
func wantedRef(x hr.Hire) string {
	f := fnv.New32a()
	f.Write([]byte(roster.Fold(x.Name)))
	return fmt.Sprintf("wanted/%s.%x", x.Lead, f.Sum32())
}

// wantedDecided tells the lead what became of somebody they want hired.
func (h *HR) wantedDecided(ctx context.Context, p desk.Proposal) error {
	if p.State != "done" && p.State != "no" {
		return nil
	}
	var in hr.Hire
	if err := json.Unmarshal(p.Input, &in); err != nil {
		return err
	}
	_, err := Work(ctx, h, func(d *hr.Do) (none, error) {
		to, ok, err := d.Who(p.By)
		if err != nil || !ok || to.ID == d.By.ID {
			return none{}, err
		}
		by, day := d.Name(d.By.ID), hr.OnDay(in.Start)
		l := hr.Letter{To: to, Page: "/people", Button: Text{DE: "Ansehen", EN: "Have a look"}, Subject: Text{DE: in.Name + " kommt ins Team", EN: in.Name + " joins the team"},
			Body: Text{DE: by + " hat " + in.Name + " eingestellt. Der erste Tag ist " + day.DE + ". Was bis dahin bei dir liegt, steht auf deiner Startseite.", EN: by + " has hired " + in.Name + ". The first day is " + day.EN + ". What is yours to do until then stands on your start page."}}
		if p.State == "no" {
			l.Page, l.Subject = "", Text{DE: "Gerade nicht: " + in.Name, EN: "Not just now: " + in.Name}
			l.Body = Text{DE: by + " stellt " + in.Name + " im Moment nicht ein.", EN: by + " does not hire " + in.Name + " at the moment."}
			if a := strings.TrimSpace(p.Answer); a != "" {
				l.Body = Text{DE: l.Body.DE + " Dazu:\n\n„" + a + "“", EN: l.Body.EN + " The reason:\n\n“" + a + "”"}
			} else {
				l.Body = Text{DE: l.Body.DE + " Sprecht kurz darüber, wie es weitergeht.", EN: l.Body.EN + " Have a short talk about how it goes on."}
			}
		}
		n := hr.First(to.Name)
		l.Body = Text{DE: "Hallo " + n + ",\n\n" + l.Body.DE, EN: "Hello " + n + ",\n\n" + l.Body.EN}
		return none{}, h.letter(d, fmt.Sprintf("wanted-%d", p.ID), d.Lang(), l)
	})
	return err
}
