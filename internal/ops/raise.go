package ops

import (
	"context"
	"fmt"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// raises is the pay round: look at it, write it, hand out the letters.
func (h *HR) raises() {
	add(h, op.Op{Name: "getPayRound", Kind: op.Read, Rare: true, Title: t("Gehaltsrunde ansehen", "See the pay round"),
		About: "What everyone earns and since when, and what it would be with a raise: percent or euros for all, single people set on their own, and what the gross pay of all adds up to in a month. Writes nothing, so try numbers here first and name the sum. Without a number it shows today, or the round that is under way. Only for who looks after people. It says nothing about how anyone works; never compare people by that."},
		func(d *hr.Do, in hr.RaiseFor) (hr.PayRound, error) { return d.PayRound(in) })
	type raise struct {
		hr.RaiseFor
		Note string `json:"note,omitempty" jsonschema:"a sentence of the one who decides that goes into every letter, such as thanks for the year"`
	}
	add(h, op.Op{Name: "raisePay", Kind: op.Write, Rare: true, Title: t("Gehälter angehoben", "Raised the pay"), Does: t("Gehälter anheben", "Raise the pay"),
		About: "Writes a pay round: the new pay in everyone's terms from the day on, and a letter for each as a draft. Nobody hears of it before handOutRaises. Done again with other numbers it replaces what was not handed out yet. Look at getPayRound first and only do it when they agreed to the sum. For one person alone use setTerms."},
		func(d *hr.Do, in raise) (hr.PayRound, error) {
			if err := h.byPerson(d); err != nil {
				return hr.PayRound{}, err
			}
			x, err := d.RaisePay(in.RaiseFor, in.Note)
			for _, r := range x.People {
				if r.Paper != "" && r.Why != "told" {
					h.about(d, r.Person)
				}
			}
			return x, err
		})
	type out struct {
		People int      `json:"people"`
		Print  []string `json:"print,omitempty" jsonschema:"who has no account: print their letter"`
	}
	add(h, op.Op{Name: "handOutRaises", Kind: op.Reach, Rare: true, Title: t("Briefe zum Gehalt ausgeteilt", "Handed out the letters on pay"), Does: t("Briefe zum Gehalt austeilen", "Hand out the letters on pay"), Lasting: t("Alle haben ihren Brief schon bekommen.", "Everyone has their letter already.").Both(), Counter: "withdrawPaper",
		About: "Gives everyone the letter about their new pay that raisePay drafted: they get a mail without the amount and read it here. It has to be there on the day the new pay begins at the latest. Who has no account gets it printed."},
		func(d *hr.Do, _ none) (o out, err error) {
			l, err := d.HandOutRaises()
			if err != nil {
				return o, err
			}
			o.People = len(l)
			for _, p := range l {
				w, _, err := d.Lead(p.Person)
				if err != nil {
					return o, err
				}
				h.about(d, p.Person)
				if w.Sub == "" {
					o.Print = append(o.Print, w.Name)
				} else if err := h.tellPaper(d, p); err != nil {
					return o, err
				}
			}
			return o, nil
		}, op.Card(func(ctx context.Context, _ none) (string, string) {
			x, err := Look(ctx, h, func(d *hr.Do) (hr.PayRound, error) { return d.PayRound(hr.RaiseFor{}) })
			if err != nil {
				return "", ""
			}
			return words1(who.From(ctx).Lang, fmt.Sprintf("Die Briefe zum neuen Gehalt austeilen (%d)", x.Drafts), fmt.Sprintf("Hand out the letters about the new pay (%d)", x.Drafts)), ref("month", x.Since.String()[:7])
		}))
}
