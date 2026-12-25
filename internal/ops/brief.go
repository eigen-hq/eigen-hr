package ops

import (
	"context"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/who"
)

// What an AI reads of the long answers. It reads all of it again with every
// step, so what only a page draws, and what every line repeats, stays out. What
// is wrong or open is never left out.
//
// A field here with the name of one in the type it holds stands in its place:
// left empty, it is gone.

type briefDay struct {
	hr.Day
	Person  string      `json:"person,omitempty"`
	Break   int         `json:"break,omitempty"`
	Minutes int         `json:"minutes,omitempty"`
	Due     int         `json:"due,omitempty"`
	Moves   int         `json:"moves,omitempty"`
	Lines   []briefLine `json:"lines,omitempty"`
}

type briefLine struct {
	hr.Booking
	Person  string `json:"person,omitempty"`
	Day     string `json:"day,omitempty"`
	Changed string `json:"changed,omitempty"`
}

func inBrief(d hr.Day) briefDay {
	x := briefDay{Day: d, Break: d.Break, Minutes: d.Minutes, Due: d.Due, Moves: d.Moves}
	for _, l := range d.Lines {
		x.Lines = append(x.Lines, briefLine{Booking: l})
	}
	return x
}

type briefProject struct {
	hr.Project
	Source   string   `json:"source,omitempty"`
	External string   `json:"externalId,omitempty"`
	Managers []string `json:"managers,omitempty"`
	Open     bool     `json:"open,omitempty"`
	Billable bool     `json:"billable,omitempty"`
	URL      string   `json:"url,omitempty"`
}

// briefDays tells whose days they are once, and of a project what one books on it.
func briefDays(_ context.Context, s hr.Sheet) any {
	out := struct {
		hr.Sheet
		Days     []briefDay     `json:"days"`
		Projects []briefProject `json:"projects,omitempty"`
	}{Sheet: s, Days: []briefDay{}}
	for _, d := range s.Days {
		out.Days = append(out.Days, inBrief(d))
	}
	for _, p := range s.Projects {
		out.Projects = append(out.Projects, briefProject{Project: p})
	}
	return out
}

// briefToday is the start page without what a person would open. The cards that
// wait for a yes the page shows by itself, next to this answer; an AI hears of
// them in it.
func (h *HR) briefToday(ctx context.Context, t hr.Today) any {
	type card struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	out := struct {
		hr.Today
		Day   briefDay `json:"day"`
		Cards []card   `json:"proposals,omitempty"`
	}{Today: t, Day: inBrief(t.Day)}
	out.Waits = append([]hr.Wait{}, t.Waits...)
	for i, w := range out.Waits {
		if w.Do != nil && w.Do.Op != "" {
			out.Waits[i].Page = ""
		}
	}
	l, err := h.k.Desk.Open(ctx, who.From(ctx).Sub)
	if err != nil {
		h.k.Log.Warn("cards in short", "error", err)
	}
	for _, p := range l {
		out.Cards = append(out.Cards, card{p.ID, p.Title})
	}
	return out
}

type briefMark struct {
	hr.Mark
	Topic string `json:"topic,omitempty"`
	Sort  string `json:"sort,omitempty"`
	Title string `json:"title,omitempty"`
	Key   string `json:"key,omitempty"`
}

type briefTopic struct {
	hr.Topic
	Why    string      `json:"why,omitempty"`
	People []briefMark `json:"people,omitempty"`
	Fine   []string    `json:"fine,omitempty"`
}

type briefThing struct {
	hr.Thing
	Person string `json:"person,omitempty"`
	Said   string `json:"said,omitempty"`
	Asked  bool   `json:"unconfirmed,omitempty"`
}

type briefKept struct {
	hr.Kept
	Things []briefThing `json:"things"`
}

// briefProofs tells about those where something is to do. Who is all right
// stands there by name; the days are in getPersonProofs.
func briefProofs(_ context.Context, o hr.Overview) any {
	out := struct {
		hr.Overview
		Topics []briefTopic `json:"topics"`
		Things []briefKept  `json:"things"`
	}{Overview: o, Topics: []briefTopic{}, Things: []briefKept{}}
	for _, t := range o.Topics {
		x := briefTopic{Topic: t}
		for _, m := range t.People {
			if m.State == "ok" && m.Asks == "" {
				x.Fine = append(x.Fine, m.Name)
				continue
			}
			x.People = append(x.People, briefMark{Mark: m})
		}
		out.Topics = append(out.Topics, x)
	}
	for _, k := range o.Things {
		x := briefKept{Kept: k}
		for _, t := range k.Things {
			x.Things = append(x.Things, briefThing{Thing: t, Asked: t.Said == ""})
		}
		out.Things = append(out.Things, x)
	}
	return out
}

type briefShift struct {
	hr.Shift
	Team   string   `json:"team,omitempty"`
	Person string   `json:"person,omitempty"`
	Why    *hr.Text `json:"why,omitempty"`
}

type briefPerson struct {
	hr.PlanPerson
	Why *hr.Text `json:"why,omitempty"`
}

// briefPlan tells why somebody stands in the plan once, as it is mostly the
// same for all of their shifts; a shift with another reason keeps its own.
func briefPlan(_ context.Context, p hr.Plan) any {
	out := struct {
		hr.Plan
		People []briefPerson `json:"people"`
		Shifts []briefShift  `json:"shifts"`
	}{Plan: p, People: []briefPerson{}, Shifts: []briefShift{}}
	why := map[string]*hr.Text{}
	for _, s := range p.Shifts {
		x := briefShift{Shift: s, Why: s.Why}
		if s.Person != "" && s.Why != nil {
			if why[s.Person] == nil {
				why[s.Person] = s.Why
			}
			if *why[s.Person] == *s.Why {
				x.Why = nil
			}
		}
		out.Shifts = append(out.Shifts, x)
	}
	for _, m := range p.People {
		out.People = append(out.People, briefPerson{m, why[m.ID]})
	}
	return out
}
