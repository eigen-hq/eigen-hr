package ops

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

type byWeek struct {
	Team string     `json:"team,omitempty" jsonschema:"left out: the asker's"`
	Week civil.Date `json:"week,omitzero" jsonschema:"any day of the week; left out: the one that runs, or the next one if nobody works any more in this one"`
}

type byShift struct {
	Shift string `json:"shift" jsonschema:"the shift's id, from getPlan or getShifts"`
}

// planLetters lines up mails about a plan; one that changes twice says so twice.
func (h *HR) planLetters(d *hr.Do, about string, l []hr.Letter) error {
	s, err := d.Settings()
	for _, x := range l {
		if err == nil {
			err = h.letter(d, about+"-"+x.To.ID+"-"+d.Now.UTC().Format("20060102150405"), s.Lang, x)
		}
	}
	return err
}

// shifts are the plan's operations. How it writes itself is in the package
// shiftplan, who may do what in hr.
func (h *HR) shifts() {
	add(h, op.Op{Name: "getPlan", Kind: op.Read, Brief: op.Short(briefPlan), Title: t("Schichtplan ansehen", "Look at the shift plan"),
		About: "A team's shifts in a week: who works when, what is open (a shift without a name), and for who plans the team also why somebody stands there, hours planned against hours due, who does not know yet what changed (tell), whom it cannot reach (says), and where it gets tight in the weeks to come (ahead), so one call is enough for that. A week that is not out (state draft) wrote itself from what the team needs, hours, time off, rest and fairness; only its lead sees it, and the team reads in says when it comes; what they cannot do then is keepTimes with day. State none: nobody has said yet what the team needs, see getNeed."},
		func(d *hr.Do, in byWeek) (hr.Plan, error) { return d.Plan(in.Team, in.Week) })
	type ownShifts struct {
		Person string `json:"person,omitempty" jsonschema:"left out: the person asking"`
		Swap   string `json:"swap,omitempty" jsonschema:"one of the asker's own shifts: trades are then the colleagues' shifts that fit in return, for offerShift with for"`
	}
	add(h, op.Op{Name: "getShifts", Kind: op.Read, Brief: op.Short(briefMine), Title: t("Eigene Schichten ansehen", "Look at one's shifts"),
		About: "Somebody's own shifts from today on with who else is there, open shifts they could take (free), and the times of the week and single days they said they cannot work (cannot), and when the next plan comes (next). With swap also what they could swap a shift for."},
		func(d *hr.Do, in ownShifts) (hr.MyShifts, error) {
			if in.Swap != "" {
				return d.Trades(in.Swap)
			}
			return d.Shifts(in.Person)
		})
	add(h, op.Op{Name: "getNeed", Kind: op.Read, Brief: op.Short(briefNeed), Rare: true, Title: t("Ansehen, wie viele es braucht", "See how many it takes"),
		About: "What a team needs: its kinds of shifts and how many people on each weekday. With guess set nobody has said it yet: it was read from the days the team worked lately (days) or from the contracts (contracts). Show it and ask whether it is right, then call keepNeed with it."},
		func(d *hr.Do, in struct {
			Team string `json:"team,omitempty"`
		}) (hr.Needs, error) {
			return d.Need(in.Team)
		})
	type need struct {
		hr.Need
		From civil.Clock `json:"from"`
		To   civil.Clock `json:"to"`
	}
	type keepNeed struct {
		Team  string `json:"team,omitempty" jsonschema:"left out: the asker's"`
		Needs []need `json:"needs" jsonschema:"all kinds of shifts of the team; replaces the list, so read it with getNeed first"`
	}
	add(h, op.Op{Name: "keepNeed", Kind: op.Write, Brief: op.Short(briefNeed), Rare: true, Title: t("Gesagt, wie viele es braucht", "Said how many it takes"), Does: t("Sagen, wie viele es braucht", "Say how many it takes"),
		About: "Says what a team needs from now on: kinds of shifts from when to when and how many people each, so two until closing are two in the late shift; also other numbers for single days such as Christmas Eve. That somebody is never alone is keepTimes with notAlone. Every week that is not out writes itself anew from it. For who leads the team."},
		func(d *hr.Do, in keepNeed) (hr.Needs, error) {
			l := []hr.Need{}
			for _, n := range in.Needs {
				n.Need.From, n.Need.To = n.From.Min, n.To.Since(n.From)
				l = append(l, n.Need)
			}
			out, err := d.KeepNeed(in.Team, l)
			h.plan(d, out.Team, civil.Date{})
			return out, err
		})
	type move struct {
		hr.ShiftMove
		From civil.Clock `json:"from,omitzero"`
		To   civil.Clock `json:"to,omitzero"`
	}
	add(h, op.Op{Name: "moveShift", Kind: op.Write, Brief: op.Short(briefPlan), Title: t("Schicht geändert", "Changed a shift"), Does: t("Schicht ändern", "Change a shift"),
		About: "Gives a shift to somebody else, leaves it open, or changes its day or times. What the law or the person's own word rules out is refused with the reason; what is merely not good is refused once and done with anyway, after the person heard why. In a week that is out nobody hears of it before publishPlan. If somebody cannot on a day, keepTimes with day has the plan find who can."},
		func(d *hr.Do, in move) (hr.Plan, error) {
			in.ShiftMove.From, in.ShiftMove.To = in.From.Min, in.To.Since(in.From)
			out, err := d.MoveShift(in.ShiftMove)
			h.plan(d, out.Team, out.Monday)
			return out, err
		})
	type extra struct {
		hr.NewShift
		From civil.Clock `json:"from"`
		To   civil.Clock `json:"to"`
	}
	add(h, op.Op{Name: "addShift", Kind: op.Write, Brief: op.Short(briefPlan), Title: t("Schicht dazugelegt", "Added a shift"), Does: t("Schicht dazulegen", "Add a shift"),
		About: "Puts one more shift into a week, beside what the team needs (added: its id). For the same change every week use keepNeed."},
		func(d *hr.Do, in extra) (hr.Plan, error) {
			in.NewShift.From, in.NewShift.To = in.From.Min, in.To.Since(in.From)
			out, err := d.AddShift(in.NewShift)
			h.plan(d, out.Team, out.Monday)
			return out, err
		})
	add(h, op.Op{Name: "dropShift", Kind: op.Write, Brief: op.Short(briefPlan), Title: t("Schicht gestrichen", "Took a shift out"), Does: t("Schicht streichen", "Take a shift out"),
		About: "Takes a shift out: that day it takes one person less. To have somebody else work it, use moveShift."},
		func(d *hr.Do, in byShift) (hr.Plan, error) {
			out, err := d.DropShift(in.Shift)
			h.plan(d, out.Team, out.Monday)
			return out, err
		})
	add(h, op.Op{Name: "rewritePlan", Kind: op.Write, Brief: op.Short(briefPlan), Title: t("Plan neu geschrieben", "Wrote the plan anew"), Does: t("Plan neu schreiben", "Write the plan anew"),
		About: "Forgets what was changed by hand in a week that is not out, so it writes itself again."},
		func(d *hr.Do, in byWeek) (hr.Plan, error) {
			out, err := d.RewritePlan(in.Team, in.Week)
			h.plan(d, out.Team, out.Monday)
			return out, err
		})
	add(h, op.Op{Name: "publishPlan", Kind: op.Reach, Brief: op.Short(briefPlan), Title: t("Plan ans Team geschickt", "Sent the plan to the team"), Does: t("Plan ans Team schicken", "Send the plan to the team"), Lasting: t("Das Team hat seine Schichten schon bekommen.", "The team has its shifts already.").Both(),
		About: "Tells the team a week of the plan: everyone gets a mail with their shifts, and once it is out only who has something new, with what changed. Should go out four days before the week at the latest, see tellBy."},
		func(d *hr.Do, in byWeek) (hr.Plan, error) {
			out, l, err := d.PublishPlan(in.Team, in.Week)
			if err != nil {
				return out, err
			}
			h.plan(d, out.Team, out.Monday)
			return out, h.planLetters(d, "plan-"+out.Monday.String(), l)
		}, op.Card(func(ctx context.Context, in byWeek) (string, string) {
			title := t("Den nächsten Plan ans Team schicken", "Send the next plan to the team")
			week := ""
			if p, err := Look(ctx, h, func(d *hr.Do) (hr.Plan, error) { return d.Plan(in.Team, in.Week) }); err == nil {
				week = ref("plan", p.Monday.String())
			}
			if !in.Week.IsZero() {
				at := hr.Stretch(in.Week.Monday(), in.Week.Monday().Add(6))
				title = t("Plan "+at.DE+" ans Team schicken", "Send the plan "+at.EN+" to the team")
			}
			if in.Team != "" {
				title = t(title.De+": "+in.Team, title.En+": "+in.Team)
			}
			return title.In(who.From(ctx).Lang), week
		}), op.Again(func(_ context.Context, waits, now byWeek) bool {
			return waits.Team == now.Team || waits.Team == "" || now.Team == ""
		}))
	add(h, op.Op{Name: "findCover", Kind: op.Read, Brief: op.Short(briefCover), Title: t("Vertretung suchen", "Look for cover"),
		About: "Who can take a shift by the rules (rest, hours, what it takes, not away), who fits best first, then who could at other times (from, to: moveShift with them), and what speaks against the others. swap: the way over two people, moveShift with its person and fill. For who leads the team."},
		func(d *hr.Do, in byShift) (hr.Cover, error) { return d.FindCover(in.Shift) })
	type askCover struct {
		Shifts []string `json:"shifts" jsonschema:"ids of open shifts"`
		People []string `json:"people,omitempty" jsonschema:"whom to ask; left out: the best three for each, or everybody who can when it is less than a day away"`
	}
	add(h, op.Op{Name: "askForCover", Kind: op.Reach, Brief: op.Short(briefPlan), Title: t("Gefragt, wer einspringen kann", "Asked who can step in"), Does: t("Fragen, wer einspringen kann", "Ask who can step in"), Lasting: t("Die Fragen sind schon raus.", "The questions are out already.").Both(),
		About: "Asks people of the team by mail and on their page whether they can take open shifts. The first yes gets a shift, the others hear that it is settled. Who was named and cannot be asked is left out (left): say why."},
		func(d *hr.Do, in askCover) (hr.Plan, error) {
			out, l, err := d.AskForCover(in.Shifts, in.People)
			if err != nil {
				return out, err
			}
			if out.Left != nil {
				mind(d, *out.Left)
			}
			h.plan(d, out.Team, out.Monday)
			return out, h.planLetters(d, "cover", l)
		}, op.Card(func(ctx context.Context, in askCover) (string, string) {
			title, week := t("Das Team fragen, wer einspringen kann", "Ask the team who can step in"), ""
			if len(in.Shifts) > 0 {
				if c, err := Look(ctx, h, func(d *hr.Do) (hr.Cover, error) { return d.FindCover(in.Shifts[0]) }); err == nil {
					week = ref("plan", c.Shift.Day.Monday().String())
					at, whom := c.Shift.When(), []string{}
					for _, p := range c.People {
						if p.Can && slices.Contains(in.People, p.ID) || len(in.People) == 0 && slices.Contains(c.Ask, p.ID) {
							whom = append(whom, p.Name)
						}
					}
					title = t("Per Mail fragen, wer einspringen kann: "+strings.Join(whom, ", ")+". "+at.DE, "Ask by mail who can step in: "+strings.Join(whom, ", ")+". "+at.EN)
				}
			}
			if n := len(in.Shifts); n > 1 {
				title = t(fmt.Sprintf("Das Team fragen, wer in %d Schichten einspringen kann", n), fmt.Sprintf("Ask the team who can step in for %d shifts", n))
			}
			return title.In(who.From(ctx).Lang), week
		}), op.Again(func(_ context.Context, waits, now askCover) bool {
			return slices.ContainsFunc(now.Shifts, func(id string) bool { return slices.Contains(waits.Shifts, id) })
		}))
	add(h, op.Op{Name: "takeShift", Kind: op.Write, Brief: op.Short(briefOne), Title: t("Schicht übernommen", "Took a shift"), Does: t("Schicht übernehmen", "Take a shift"), Lasting: t("Die anderen wissen es schon.", "The others know already.").Both(), Counter: "offerShift",
		About: "The asker takes an open shift, or one a colleague offers. A shift offered for one of the asker's own (swap) is swapped: that one goes to the colleague. The rules are checked again; the first one gets it. Where the lead decides on swaps the answer has a wish: the lead is asked, and nothing has changed yet. Only when they said they can."},
		func(d *hr.Do, in byShift) (hr.Shift, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Shift{}, err
			}
			s, l, err := d.TakeShift(in.Shift)
			if err != nil {
				return s, err
			}
			h.about(d, "me")
			return s, h.planLetters(d, "take-"+s.ID, l)
		})
	add(h, op.Op{Name: "passShift", Kind: op.Write, Title: t("Gesagt, dass es nicht geht", "Said that it does not work"), Does: t("Sagen, dass es nicht geht", "Say that it does not work"),
		About: "The asker cannot step in, does not want to swap, or takes back a wish to take a shift. Never ask for a reason: none is needed, and the no is forgotten the next day."},
		func(d *hr.Do, in byShift) (none, error) {
			if err := h.byPerson(d); err != nil {
				return none{}, err
			}
			l, err := d.PassShift(in.Shift)
			if err != nil {
				return none{}, err
			}
			return none{}, h.planLetters(d, "pass-"+in.Shift, l)
		})
	type offer struct {
		Shift string `json:"shift" jsonschema:"the shift's id, from getShifts"`
		For   string `json:"for,omitempty" jsonschema:"the id of a colleague's shift they would take for it: asks only that colleague for a swap"`
		Back  bool   `json:"back,omitempty" jsonschema:"take the offer back"`
	}
	add(h, op.Op{Name: "offerShift", Kind: op.Write, Brief: op.Short(briefOne), Title: t("Schicht angeboten", "Offered a shift"), Does: t("Schicht anbieten", "Offer a shift"),
		About: "Offers the asker's own shift to colleagues who can take it, or to one of them in return for one of theirs (for, see getShifts with swap). Until somebody says yes, it stays theirs, so say that. Somebody who is ill does not offer shifts: call saySick, and their shifts open by themselves."},
		func(d *hr.Do, in offer) (hr.Shift, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Shift{}, err
			}
			s, l, err := d.OfferShift(in.Shift, in.For, in.Back)
			if err != nil {
				return s, err
			}
			h.about(d, "me")
			return s, h.planLetters(d, "offer-"+s.ID, l)
		})
	type decide struct {
		Shift string `json:"shift"`
		Yes   bool   `json:"yes"`
	}
	add(h, op.Op{Name: "decideShift", Kind: op.Write, Brief: op.Short(briefPlan), Decides: true, Title: t("Über einen Tausch entschieden", "Decided on a swap"), Does: t("Über einen Tausch entscheiden", "Decide on a swap"),
		About: "Says yes or no to somebody who would like to take a shift, where the lead decides on that (rule swaps: lead). Only when they said which."},
		func(d *hr.Do, in decide) (hr.Plan, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Plan{}, err
			}
			out, l, err := d.DecideShift(in.Shift, in.Yes)
			if err != nil {
				return out, err
			}
			h.plan(d, out.Team, out.Monday)
			if i := slices.IndexFunc(out.Shifts, func(s hr.Shift) bool { return s.ID == in.Shift }); i >= 0 && len(l) > 0 {
				name, at := l[len(l)-1].To.Name, out.Shifts[i].When() // the last letter goes to who would like to take it
				if err := agreed(d, in.Yes, t(name+" übernimmt die Schicht "+at.DE+": zusagen", "Say yes: "+name+" takes the shift "+at.EN), t(name+" möchte die Schicht "+at.DE+" übernehmen: absagen", "Say no: "+name+" would like to take the shift "+at.EN), ""); err != nil {
					return out, err
				}
			}
			return out, h.planLetters(d, "swap-"+in.Shift, l)
		})
	type stretch struct {
		Weekday time.Weekday `json:"weekday,omitempty" jsonschema:"0 is Sunday, 6 is Saturday; left out with day"`
		From    civil.Clock  `json:"from"`
		To      civil.Clock  `json:"to" jsonschema:"until when; 24:00 is the end of the day"`
	}
	type times struct {
		Person   string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
		Day      civil.Date `json:"day,omitzero" jsonschema:"only this one day: \"cannot on Wednesday\". What holds every week stays"`
		Works    bool       `json:"works,omitempty" jsonschema:"with day: that day works after all"`
		Times    []stretch  `json:"times,omitempty" jsonschema:"with day: the hours that do not work, left out: the whole day. Without: all times of the week they cannot work; replaces the list. \"Tuesdays not after 2 pm\" is weekday 2 from 14:00 to 24:00"`
		NotAlone *bool      `json:"notAlone,omitempty" jsonschema:"true: the plan gives them only shifts in which somebody who may be alone is there the whole time, such as for new people, apprentices and minors; false: no longer. Only who leads them says so"`
	}
	add(h, op.Op{Name: "keepTimes", Kind: op.Write, Brief: op.Short(briefMine), Title: t("Gesagt, wann es nicht geht", "Said when it does not work"), Does: t("Sagen, wann es nicht geht", "Say when it does not work"),
		About: "Keeps when somebody cannot work, every week or on a single day (day), or that they are never alone in a shift (notAlone); a plan that is not out goes around it at once. It costs no leave: the hours stay due and lie on other days. Never ask why. says names shifts they still have then. What somebody said themselves (firm) their lead cannot change."},
		func(d *hr.Do, in times) (hr.MyShifts, error) {
			h.about(d, in.Person)
			var alone *hr.Text
			if in.NotAlone != nil {
				out, err := d.KeepPaired(in.Person, *in.NotAlone)
				if err != nil || in.Day.IsZero() && in.Times == nil {
					return out, err
				}
				alone = out.Says
			}
			says := func(out hr.MyShifts, err error) (hr.MyShifts, error) {
				if alone != nil && out.Says != nil {
					alone = &hr.Text{DE: out.Says.DE + " " + alone.DE, EN: out.Says.EN + " " + alone.EN}
				}
				out.Says = cmp.Or(alone, out.Says)
				return out, err
			}
			l := []shiftplan.Block{}
			for _, x := range in.Times {
				l = append(l, shiftplan.Block{Weekday: x.Weekday, From: x.From.Min, To: x.To.Min})
			}
			switch {
			case in.Day.IsZero() && in.Times == nil:
				return hr.MyShifts{}, fault.New(400, "times", "Wann geht es nicht? | Ich habe weder einen Tag noch Zeiten bekommen. | Nenn den Tag, oder die Zeiten in der Woche.", "When does it not work? | I got neither a day nor times. | Name the day, or the times of the week.")
			case in.Day.IsZero():
				return says(d.KeepTimes(in.Person, l))
			case in.Works:
				l = nil
			case len(l) == 0:
				l = []shiftplan.Block{{To: 1440}}
			}
			return says(d.KeepDay(in.Person, in.Day, l))
		})
}

// plan names the week an act was about, for the log.
func (h *HR) plan(d *hr.Do, name string, mon civil.Date) {
	if name == "" {
		return
	}
	team := ref("team", name)
	if !mon.IsZero() {
		name += ", " + hr.Stretch(mon, mon.Add(6)).In(h.k.Lang())
	}
	store.Note(d.Ctx, team, name)
}
