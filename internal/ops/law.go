package ops

import (
	"context"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// law is what the statutes ask of a company beside the daily business: terms
// that hold, days on which it shuts, who answers while a lead is away.
func (h *HR) law() {
	type look struct {
		newTerms
		Name string     `json:"name,omitempty" jsonschema:"for somebody new: their name, to see whether they work here already"`
		Born civil.Date `json:"born,omitzero" jsonschema:"for somebody new under 18: their birthday"`
	}
	add(h, op.Op{Name: "lookAtTerms", Kind: op.Read, Rare: true, Title: t("Bedingungen prüfen", "Check terms of work"),
		About: "Answers what new terms of work would be before anyone agrees on them: what changes about pay, hours and leave and whether it takes their yes, the trial period and the leave that follow, the least the law lets them earn, and what does not hold like this (a fixed term that is too long, extended too often or after an earlier job here, a trial period too long for it, a Minijob over its limit, an apprentice who earns too little), each with the one change that mends it. Changes nothing. Use it before setTerms, and without a person before hirePerson."},
		func(d *hr.Do, in look) (hr.TermsLook, error) { return d.LookAtTerms(in.terms(), in.Name, in.Born) })
	add(h, op.Op{Name: "keepSevereDisability", Kind: op.Write, Rare: true, Title: t("Schwerbehinderung eingetragen", "Entered a severe disability"), Does: t("Schwerbehinderung eintragen", "Enter a severe disability"),
		About: "Notes since when somebody has a severe disability (a degree of 50 or more), and to when their card holds: the law then gives them a week more leave. Only they and who looks after people know it. Never ask anyone about it; only enter it when they brought it up. Answers their leave account."},
		func(d *hr.Do, in hr.Severe) (hr.LeaveYear, error) { return d.KeepSevere(in) })

	type standing struct {
		Person string     `json:"person,omitempty" jsonschema:"the lead; left out: the person asking"`
		First  civil.Date `json:"first,omitzero" jsonschema:"the first day they are away; left out: their next time away"`
		Last   civil.Date `json:"last,omitzero"`
	}
	add(h, op.Op{Name: "getStandIn", Kind: op.Read, Rare: true, Title: t("Vertretung ansehen", "See the stand-in"),
		About: "Who answers for a lead while they are away, on which days and why: the stand-in they named, else who leads them, else who looks after people. says is the answer. leads says how many people it is about; none: they need no stand-in."},
		func(d *hr.Do, in standing) (hr.StandIn, error) { return d.StandInOf(in.Person, in.First, in.Last) })
	type standin struct {
		Person  string `json:"person,omitempty" jsonschema:"the lead; left out: the person asking"`
		StandIn string `json:"standIn,omitempty" jsonschema:"the id of who answers for them; empty: nobody any more, so it goes to who leads them"`
	}
	add(h, op.Op{Name: "keepStandIn", Kind: op.Reach, Rare: true, Title: t("Vertretung festgelegt", "Named a stand-in"), Does: t("Vertretung festlegen", "Name a stand-in"),
		About: "Names who answers wishes for time off, and what else waits for a lead, while the lead is away for more than two days. The stand-in sees what the lead sees for that time, no pay, and nothing before or after. For the lead themselves and who looks after people. For a lead who leaves, who looks after people settles with it who leads the team from the day after."},
		func(d *hr.Do, in standin) (hr.StandIn, error) {
			h.about(d, in.Person)
			x, err := d.KeepStandIn(in.Person, in.StandIn)
			if err != nil {
				return x, err
			}
			mind(d, x.Says)
			team, err := d.Team(x.Person)
			if by := hr.First(d.Name(in.StandIn)); by != "" && len(team) > 0 {
				l := strings.Join(team, ", ")
				mind(d, hr.Text{DE: "\n" + by + " sieht in dieser Zeit Abwesenheiten, Zeiten, Pläne und Wünsche von: " + l + ". Gehälter und Gründe, warum jemand fehlt, sieht " + by + " nicht. Davor und danach ist davon nichts offen.",
					EN: "\n" + by + " sees time off, hours, plans and wishes of these people in that time: " + l + ". Pay and the reason why somebody is away stay hidden. Before and after, none of it is open."})
			}
			return x, err
		}, op.Card(func(ctx context.Context, in standin) (string, string) {
			x, err := Look(ctx, h, func(d *hr.Do) (x struct {
				id, lead, by string
				after        civil.Date
			}, err error) {
				s, err := d.StandInOf(in.Person, civil.Date{}, civil.Date{})
				if err != nil {
					return x, err
				}
				p, _, err := d.Lead(s.Person)
				if x.id, x.lead, x.by = p.ID, p.Name, d.Name(in.StandIn); d.By.HR && !p.End.IsZero() && s.Leads > 0 {
					x.after = p.End.Add(1)
				}
				return x, err
			})
			if err != nil {
				return "", ""
			}
			if in.StandIn == "" {
				return t("Niemand vertritt "+x.lead+" mehr", "Nobody stands in for "+x.lead+" any more").In(who.From(ctx).Lang), ref("person", x.id)
			}
			if !x.after.IsZero() {
				at := hr.OnDay(x.after)
				return t(x.by+" vertritt "+x.lead+" und leitet ab "+strings.TrimPrefix(at.DE, "am ")+", das Team", x.by+" stands in for "+x.lead+" and leads the team from "+strings.TrimPrefix(at.EN, "on ")+" on").In(who.From(ctx).Lang), ref("person", x.id)
			}
			return t(x.by+" vertritt "+x.lead+" und sieht dann, was die Leitung sieht", x.by+" stands in for "+x.lead+" and then sees what the lead sees").In(who.From(ctx).Lang), ref("person", x.id)
		}))

	type closings struct {
		Closings []hr.Closing `json:"closings"`
	}
	add(h, op.Op{Name: "listClosings", Kind: op.Read, Rare: true, Title: t("Betriebsferien ansehen", "See the closing days"),
		About: "The days on which the company, or some teams, will be closed."},
		func(d *hr.Do, _ none) (closings, error) {
			l, err := d.Closings()
			return closings{l}, err
		})
	add(h, op.Op{Name: "lookAtClosing", Kind: op.Read, Rare: true, Title: t("Betriebsferien prüfen", "Check closing days"),
		About: "Answers what it would mean to close the company from a day to a day, for everyone or some teams: how many days of leave it costs each person, who has too few and what is best for them (comp: overtime covers it; unpaid: they are asked and it takes their yes; paid: a gift), who is away anyway, whether it is short notice (soon) and whether it takes more of the year's leave than courts allow (much). Changes nothing. Always show it before keepClosing."},
		func(d *hr.Do, in hr.Closing) (hr.ClosingLook, error) { return d.LookAtClosing(in) })
	title := func(ctx context.Context, c hr.Closing, people int, de, en string) string {
		at, _ := Look(ctx, h, func(d *hr.Do) (hr.Text, error) { return d.Stretch(c.First, c.Last), nil })
		return t(fmt.Sprintf(de, at.DE, people), fmt.Sprintf(en, at.EN, people)).In(who.From(ctx).Lang)
	}
	add(h, op.Op{Name: "keepClosing", Kind: op.Reach, Rare: true, Counter: "cancelClosing", Title: t("Betriebsferien eingetragen", "Entered closing days"), Does: t("Betriebsferien eintragen", "Enter closing days"),
		About: "Closes the company, or some teams, from a day to a day: enters the leave for everyone it concerns, leaves out who is away anyway, holidays and free days, and mails each of them what it means for their account. Who starts later gets the days too. For who looks after people. Days for a single person off are askLeave, a day off as a gift is keepFreeDay."},
		func(d *hr.Do, in hr.Closing) (hr.Closed, error) {
			c, l, err := d.KeepClosing(in)
			if err != nil {
				return c, err
			}
			store.Note(d.Ctx, ref("closing", c.Closing.ID), d.Stretch(in.First, c.Closing.Last).DE)
			return c, h.letters(d, "closing-"+c.Closing.ID, l)
		}, op.Card(func(ctx context.Context, in hr.Closing) (string, string) {
			x, err := Look(ctx, h, func(d *hr.Do) (hr.ClosingLook, error) { return d.LookAtClosing(in) })
			if err != nil {
				return "", ""
			}
			return title(ctx, x.Closing, len(x.People), "Betriebsferien %s für %d Menschen eintragen und allen schreiben", "Enter closing days %s for %d people and write to all of them"), ""
		}))
	add(h, op.Op{Name: "cancelClosing", Kind: op.Reach, Rare: true, Lasting: t("Alle haben schon eine Mail bekommen.", "Everyone has the mail already.").Both(), Title: t("Betriebsferien zurückgenommen", "Took closing days back"), Does: t("Betriebsferien zurücknehmen", "Take closing days back"),
		About: "Opens the company again on days it was to be closed: everyone gets the days back that are still to come, and a mail. The id is in listClosings."},
		func(d *hr.Do, in byID) (hr.Closed, error) {
			c, l, err := d.CancelClosing(in.ID)
			if err != nil {
				return c, err
			}
			store.Note(d.Ctx, ref("closing", c.Closing.ID), d.Stretch(c.Closing.First, c.Closing.Last).DE)
			return c, h.letters(d, "open-"+c.Closing.ID, l)
		}, op.Card(func(ctx context.Context, in byID) (string, string) {
			l, _ := Look(ctx, h, func(d *hr.Do) ([]hr.Closing, error) { return d.Closings() })
			for _, c := range l {
				if c.ID == in.ID {
					return title(ctx, c, 0, "Betriebsferien %[1]s zurücknehmen und allen schreiben", "Take back the closing days %[1]s and write to everyone"), ref("closing", c.ID)
				}
			}
			return "", ""
		}))
	type answer struct {
		ID  string `json:"id" jsonschema:"the days without pay, from getToday"`
		Yes bool   `json:"yes" jsonschema:"true: they take the days without pay; false: the company pays them"`
	}
	add(h, op.Op{Name: "answerClosing", Kind: op.Reach, Rare: true, Title: t("Auf Betriebsferien geantwortet", "Answered about closing days"), Does: t("Auf Betriebsferien antworten", "Answer about closing days"),
		About: "The person's word on days of a closing their leave does not cover: whether they take them without pay. Without a yes the company pays. Only when they said which."},
		func(d *hr.Do, in answer) (hr.Absence, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Absence{}, err
			}
			a, err := d.AnswerClosing(in.ID, in.Yes)
			h.about(d, a.Person)
			return a, err
		}, op.Card(func(ctx context.Context, in answer) (string, string) {
			if in.Yes {
				return t("Die Tage der Betriebsferien ohne Lohn nehmen", "Take the closing days without pay").In(who.From(ctx).Lang), ref("leave", in.ID)
			}
			return t("Die Tage der Betriebsferien nicht ohne Lohn nehmen", "Not take the closing days without pay").In(who.From(ctx).Lang), ref("leave", in.ID)
		}))
}

// letters lines up what a step has to say to several people.
func (h *HR) letters(d *hr.Do, key string, l []hr.Letter) error {
	for i, x := range l {
		if err := h.letter(d, fmt.Sprintf("%s-%d", key, i), d.Lang(), x); err != nil {
			return err
		}
	}
	return nil
}
