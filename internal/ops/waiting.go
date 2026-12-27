package ops

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// waiting is what the start page says waits for somebody, for the one place
// where they see it from all their apps. A button is there only where the
// title and the reason are enough and nothing leaves the house by it; for the
// rest they open the matter here. What has time stays on the page of this app.
func (h *HR) waiting(ctx context.Context, _ *app.Kit) ([]app.Waiting, error) {
	waits, err := Look(ctx, h, func(d *hr.Do) ([]hr.Wait, error) { return d.Waits() })
	if err != nil {
		return nil, err
	}
	lang, away := who.From(ctx).Lang, who.As(ctx, who.Assistant)
	since := store.Time(civil.On(h.Clock()).Time())
	out := make([]app.Waiting, 0, len(waits))
	for _, w := range waits {
		if w.Later {
			continue
		}
		x := app.Waiting{Ref: "wait/" + w.ID, Title: w.Title.In(lang), Why: w.Why.In(lang), Urgent: w.Urgent, At: since}
		if !w.Due.IsZero() {
			x.Due = w.Due.Time().Format(time.DateOnly)
		}
		acts := w.Other
		if w.Do != nil {
			acts = append([]hr.Act{*w.Do}, acts...)
		}
		for i, a := range acts {
			in, err := json.Marshal(a.In)
			if err != nil {
				return nil, err
			}
			o := h.k.R.Get(a.Op)
			if o == nil || a.Asks != "" || opens(a.Op) || o.Waits(away, in) {
				if i == 0 && w.Do != nil {
					break // what is recommended opens here, so no button beside it looks like the way to go
				}
				continue
			}
			if a.In == nil {
				a.In = map[string]any{}
			}
			x.Actions = append(x.Actions, app.Action{Title: a.Label.In(lang), Tool: a.Op, Arguments: a.In})
		}
		out = append(out, x)
	}
	return out, nil
}

// short is how a card looks beside those of the other apps. What asks or
// reminds somebody says it all in its title; a letter one reads before it goes.
func short(_ context.Context, p desk.Proposal) app.Short {
	switch p.Op {
	case "askForCover":
		return app.Short{Yes: t("Fragen", "Ask them"), No: t("Nein", "No"), Urgent: true}
	case "remindAbout", "remindInterview":
		return app.Short{Yes: t("Erinnern", "Remind them"), No: t("Nein", "No")}
	}
	return app.Short{}
}

// answers is who gets it when somebody answers a mail the app wrote by itself:
// one of those who look after people, not an address nobody reads.
func (h *HR) answers(ctx context.Context, _ *app.Kit) mail.Who {
	w, err := Look(who.With(ctx, who.App(who.Rule, who.From(ctx).Lang)), h, func(d *hr.Do) (mail.Who, error) {
		s, err := d.Settings()
		if err != nil {
			return mail.Who{}, err
		}
		for _, id := range s.HR {
			if p, _, err := d.Lead(id); err == nil && p.Mail != "" && p.Stage(civil.On(h.Clock())) == "here" {
				return mail.Who{Name: p.Name, Address: p.Mail}, nil
			}
		}
		return mail.Who{}, nil
	})
	if err != nil {
		h.k.Log.Warn("who answers mail", "error", err)
	}
	return w
}

// opens says whether an operation is only the first half: what it wrote is
// read and sent on its own page.
func opens(name string) bool {
	return strings.HasPrefix(name, "draft") || name == "offerReturnTalk" || name == "setTerms"
}
