package ops

import (
	"context"
	"maps"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
	"github.com/eigen-hq/eigen-kit/who"
)

// What an AI reads of the long answers. It reads all of it again with every
// step, so what only a page draws, and what every line repeats, stays out. What
// is wrong or open is never left out.
//
// A field here with the name of one in the type it holds stands in its place:
// left empty, it is gone.

// oclock is how a time of day may be said.
const oclock = "a time of day such as 8:30, or the minutes from midnight (510); an end before the beginning is on the next day"

// stint is a stretch of a day as people say it, with a clock.
type stint struct {
	From civil.Clock `json:"from"`
	To   civil.Clock `json:"to"`
}

func (s stint) stretch() law.Stretch { return law.Stretch{From: s.From.Min, To: s.To.Since(s.From)} }

// hours is one as an AI reads it, so that it never has to work out a clock from
// minutes. It may send it back like that.
type hours struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func asSaid(l ...law.Stretch) (out []hours) {
	for _, s := range l {
		out = append(out, hours{civil.AsClock(s.From), civil.AsClock(s.To)})
	}
	return out
}

// clocks is asSaid of one, where the end of a day is 24:00 and not its beginning.
func clocks(from, to int) hours {
	x := hours{civil.AsClock(from), civil.AsClock(to)}
	if to == 1440 {
		x.To = "24:00"
	}
	return x
}

type briefPlanned struct {
	dayplan.Plan
	Work []hours `json:"work"`
}

type briefDay struct {
	hr.Day
	Work     []hours       `json:"work,omitempty"`
	Proposed *briefPlanned `json:"proposed,omitempty"`
	Shift    *hours        `json:"shift,omitempty"`
	Was      *briefWas     `json:"was,omitempty"`
	Person   string        `json:"person,omitempty"`
	Break    int           `json:"break,omitempty"`
	Minutes  int           `json:"minutes,omitempty"`
	Due      int           `json:"due,omitempty"`
	Moves    int           `json:"moves,omitempty"`
	Lines    []briefLine   `json:"lines,omitempty"`
}

type briefWas struct {
	hr.Was
	Work []hours `json:"work"`
}

type briefLine struct {
	hr.Booking
	Person  string `json:"person,omitempty"`
	Day     string `json:"day,omitempty"`
	Changed string `json:"changed,omitempty"`
}

func inBrief(d hr.Day) briefDay {
	x := briefDay{Day: d, Work: asSaid(d.Work...), Break: d.Break, Minutes: d.Minutes, Due: d.Due, Moves: d.Moves}
	if d.Proposed != nil {
		x.Proposed = &briefPlanned{*d.Proposed, asSaid(d.Proposed.Work...)}
	}
	if d.Shift != nil {
		x.Shift = &asSaid(*d.Shift)[0]
	}
	if d.Was != nil {
		x.Was = &briefWas{*d.Was, asSaid(d.Was.Work...)}
	}
	for _, l := range d.Lines {
		x.Lines = append(x.Lines, briefLine{Booking: l})
	}
	return x
}

func briefTold(_ context.Context, d hr.Day) any { return inBrief(d) }

// briefLeave has no numbers that only look like an answer: while nobody has said what was taken before the app, what is
// left is not known, and says stands for it.
type briefLeave struct {
	hr.LeaveYear
	Carried *float64 `json:"carried,omitempty"`
	Taken   *float64 `json:"taken,omitempty"`
	Left    *float64 `json:"left,omitempty"`
	Free    *float64 `json:"free,omitempty"`
}

func leaveInBrief(y hr.LeaveYear) briefLeave {
	x := briefLeave{LeaveYear: y}
	if !y.Unsure {
		x.Carried, x.Taken, x.Left, x.Free = &y.Carried, &y.Taken, &y.Left, &y.Free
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
		Day   briefDay    `json:"day"`
		Leave briefLeave  `json:"leave"`
		Shift *briefShift `json:"shift,omitempty"`
		Cards []card      `json:"proposals,omitempty"`
	}{Today: t, Day: inBrief(t.Day), Leave: leaveInBrief(t.Leave)}
	if t.Shift != nil {
		x := ownShift(*t.Shift)
		out.Shift = &x
	}
	out.Waits = append([]hr.Wait{}, t.Waits...)
	for i, w := range out.Waits {
		if w.Do != nil && w.Do.Op != "" {
			out.Waits[i].Page = ""
		}
		if w.Do != nil {
			if l, ok := w.Do.In["work"].([]law.Stretch); ok {
				do := *w.Do
				do.In = maps.Clone(do.In)
				do.In["work"], out.Waits[i].Do = asSaid(l...), &do
			}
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
	From   string   `json:"from"`
	To     string   `json:"to"`
	Team   string   `json:"team,omitempty"`
	Person string   `json:"person,omitempty"`
	Why    *hr.Text `json:"why,omitempty"`
	With   []string `json:"with,omitempty"`
}

func inClock(s hr.Shift) briefShift {
	at := clocks(s.From, s.To)
	return briefShift{Shift: s, From: at.From, To: at.To, Team: s.Team, Person: s.Person, Why: s.Why}
}

func ownShift(s hr.MyShift) briefShift {
	x := inClock(s.Shift)
	x.With = s.With
	return x
}

func inClocks(l []hr.Shift) []briefShift {
	out := []briefShift{}
	for _, s := range l {
		out = append(out, inClock(s))
	}
	return out
}

func briefOne(_ context.Context, s hr.Shift) any { return inClock(s) }

type briefBlock struct {
	shiftplan.Block
	From string `json:"from"`
	To   string `json:"to"`
}

func inBlocks(l []shiftplan.Block) []briefBlock {
	out := []briefBlock{}
	for _, b := range l {
		at := clocks(b.From, b.To)
		out = append(out, briefBlock{b, at.From, at.To})
	}
	return out
}

// briefMine are somebody's own shifts and the times they cannot.
func briefMine(_ context.Context, m hr.MyShifts) any {
	out := struct {
		hr.MyShifts
		Shifts []briefShift `json:"shifts"`
		Free   []briefShift `json:"free"`
		Cannot []briefBlock `json:"cannot"`
		Trades []briefShift `json:"trades,omitempty"`
	}{MyShifts: m, Shifts: []briefShift{}, Free: inClocks(m.Free), Cannot: inBlocks(m.Cannot), Trades: inClocks(m.Trades)}
	for _, s := range m.Shifts {
		out.Shifts = append(out.Shifts, ownShift(s))
	}
	return out
}

type briefCan struct {
	hr.CoverPerson
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

func briefCover(_ context.Context, c hr.Cover) any {
	out := struct {
		hr.Cover
		Shift  briefShift `json:"shift"`
		People []briefCan `json:"people"`
	}{Cover: c, Shift: inClock(c.Shift), People: []briefCan{}}
	for _, p := range c.People {
		x := briefCan{CoverPerson: p}
		if p.To != 0 {
			at := clocks(p.From, p.To)
			x.From, x.To = at.From, at.To
		}
		out.People = append(out.People, x)
	}
	return out
}

type briefNeeds struct {
	hr.Need
	From string `json:"from"`
	To   string `json:"to"`
}

func briefNeed(_ context.Context, n hr.Needs) any {
	type all hr.Needs
	out := struct {
		all
		Needs []briefNeeds `json:"needs"`
	}{all(n), []briefNeeds{}}
	for _, x := range n.Needs {
		at := clocks(x.From, x.To)
		out.Needs = append(out.Needs, briefNeeds{x, at.From, at.To})
	}
	return out
}

type briefPerson struct {
	hr.PlanPerson
	Cannot []briefBlock `json:"cannot,omitempty"`
	Why    *hr.Text     `json:"why,omitempty"`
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
		x := inClock(s)
		x.Team, x.Person = "", ""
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
		out.People = append(out.People, briefPerson{m, inBlocks(m.Cannot), why[m.ID]})
	}
	return out
}
