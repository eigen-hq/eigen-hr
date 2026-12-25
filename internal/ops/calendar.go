package ops

import (
	"context"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// calendar is somebody's own shifts and days off in the calendar of their
// phone. The address and the file are the kit's, what stands in it is ours.
func (h *HR) calendar() {
	add(h, op.Op{Name: "getMyCalendar", Kind: op.Read, Title: t("Eigenen Kalender ansehen", "See one's own calendar"),
		About: "What the asker's own calendar gets from here once they subscribed (getCalendarAddress says whether they did and where): shifts where their team works by a plan, their days off without a reason, and for a lead who of the team is off, if they want that. Sickness is never in it."},
		func(d *hr.Do, _ none) (hr.MyCalendar, error) { return d.MyCalendar() })
	type keep struct {
		Team bool `json:"team" jsonschema:"also who of their team has a day off, first names only"`
	}
	add(h, op.Op{Name: "keepCalendar", Kind: op.Write, Rare: true, Title: t("Eigenen Kalender geändert", "Changed one's own calendar"), Does: t("Eigenen Kalender ändern", "Change one's own calendar"), Lasting: t("Das stellst du selbst wieder um.", "You switch it back yourself.").Both(),
		About: "Says for a lead whether the days off of their team stand in their own calendar."},
		func(d *hr.Do, in keep) (hr.MyCalendar, error) {
			h.about(d, "")
			return d.KeepCalendar(in.Team)
		})
}

// days is what the person's calendar gets.
func (h *HR) days(ctx context.Context, _ *app.Kit) ([]app.Entry, error) {
	l, err := Look(ctx, h, func(d *hr.Do) ([]hr.Event, error) { return d.MyDays() })
	lang, out := who.From(ctx).Lang, make([]app.Entry, len(l))
	for i, e := range l {
		out[i] = app.Entry{UID: e.ID, Title: e.Title.In(lang), Note: e.More.In(lang), Ref: e.Ref, Start: e.First.String(), End: e.Last.String()}
		if !e.From.IsZero() {
			out[i].Start, out[i].End, out[i].Busy = e.From.UTC().Format(time.RFC3339), e.To.UTC().Format(time.RFC3339), true
		}
	}
	return out, err
}
