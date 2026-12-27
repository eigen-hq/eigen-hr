package ops

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// shifts plans the bakehouse and the two shops: this week and the next are
// out, the one after waits for a yes, and Hana is ill since this morning.
func (x *example) shifts(today civil.Date) {
	mon := today.Monday()
	before := today.Sub(mon) + 5 // the Wednesday before this week
	// Hana's shifts: one in the days she is ill, on whichever day this is.
	open := func(d civil.Date) bool {
		return d.Weekday() != 0 && civil.Holiday("BE", d) == ""
	}
	hers := today.Add(1)
	for !open(hers) && hers.Sub(today) < 6 {
		hers = hers.Add(1)
	}
	other := (int(hers.Weekday())+2)%6 + 1
	till, noon := [7]int{}, [7]int{0, 1, 1, 1, 1, 1, 0}
	till[hers.Weekday()], till[other] = 1, 1
	noon[hers.Weekday()], noon[other] = 0, 0
	did[hr.MyShifts](x)(x.as("klara", 25).KeepTimes("", []shiftplan.Block{{Weekday: 4, From: 16 * 60, To: 24 * 60}}))
	for _, t := range []struct {
		lead, team string
		needs      []hr.Need
	}{
		{"lena", "Backstube", []hr.Need{{From: 240, To: 750, Week: [7]int{0, 4, 4, 4, 4, 4, 2}}, {From: 360, To: 870, Skill: "Konditorin", Week: [7]int{0, 0, 1, 1, 1, 1, 0}}}},
		{"sofia", "Laden Kreuzberg", []hr.Need{{From: 390, To: 900, Week: [7]int{0, 1, 1, 1, 1, 1, 1}}, {From: 540, To: 810, Week: till}, {From: 600, To: 990, Week: noon}}},
		{"yusuf", "Laden Neukölln", []hr.Need{{From: 390, To: 900, Week: [7]int{0, 1, 1, 1, 1, 1, 1}}, {From: 720, To: 1110, Week: [7]int{0, 1, 1, 1, 1, 1, 0}}}},
	} {
		d := x.as(t.lead, before)
		did[hr.Needs](x)(d.KeepNeed(t.team, t.needs))
		for _, week := range []civil.Date{mon, mon.Add(7)} {
			p := did[hr.Plan](x)(d.Plan(t.team, week))
			for _, s := range p.Shifts {
				switch {
				case x.err != nil:
					return
				case s.From == 540 && !s.Extra:
					did[hr.Plan](x)(d.MoveShift(hr.ShiftMove{Shift: s.ID, Person: x.id["hana"], Anyway: true}))
				case s.Day == hers && t.lead == "sofia" && !s.Extra:
					did[hr.Plan](x)(d.MoveShift(hr.ShiftMove{Shift: s.ID, Person: x.id["sofia"], Anyway: true}))
				}
			}
			// What could not be filled was settled before it went out, and on
			// the day that Hana will be missing Paul is off and can step in.
			for i := 0; i < 9 && x.err == nil; i++ {
				p = did[hr.Plan](x)(d.Plan(t.team, week))
				k := slices.IndexFunc(p.Shifts, func(s hr.Shift) bool {
					return s.Person == "" || s.Extra && t.lead == "sofia" || s.Day == hers && s.Person == x.id["paul"]
				})
				if k < 0 {
					break
				}
				did[hr.Plan](x)(d.DropShift(p.Shifts[k].ID))
			}
			if x.err == nil {
				_, _, x.err = d.PublishPlan(t.team, week)
			}
		}
	}
	did[hr.SickState](x)(x.as("hana", 0).SaySick(hr.Sick{First: today, Last: civil.Max(today.Add(3), hers), DoctorTo: civil.Max(today.Add(3), hers)}))
}
