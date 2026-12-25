package hr

import (
	"cmp"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// A swap: my shift for yours. Whoever has one asks a colleague for one of
// theirs. It takes the yes of both, and the rules hold for both; where the
// lead decides on swaps, theirs comes last.

// other is the shift a shift is offered for, while somebody still has it.
func (r *crew) other(s Shift) (Shift, bool) {
	if s.Swap == "" || s.Person == "" {
		return Shift{}, false
	}
	i := slices.IndexFunc(r.rows, func(o Shift) bool { return o.ID == s.Swap })
	if i < 0 || r.rows[i].Person == "" || r.rows[i].Person == s.Person || r.begins(r.rows[i]) < 0 {
		return Shift{}, false
	}
	return r.rows[i], true
}

// barred says what keeps somebody from taking a shift that they want, for one
// they give. They are looked at with their own eyes: what only they know stays
// so.
func (d *Do) barred(team, person string, takes, gives Shift) (shiftplan.Hit, bool, error) {
	as := *d
	as.By = Actor{ID: person}
	r, err := as.crew(team)
	if err != nil {
		return shiftplan.Hit{}, false, err
	}
	if gives.Person == person {
		r.put.Take(r.plan(gives))
	}
	h, no := r.bars(person, takes)
	return h, no, nil
}

// trades are the shifts of colleagues that fit for one of somebody's own, for
// both by the rules and by what each said, the closest day first.
func (r *crew) trades(me Person, s Shift) []Shift {
	out := []Shift{}
	r.others(me, s, func(o Shift, mine, theirs shiftplan.Reason) {
		if mine == "" && theirs == "" {
			out = append(out, r.seen(o, false))
		}
	})
	away := func(o Shift) int { n := o.Day.Sub(s.Day); return max(n, -n) }
	slices.SortStableFunc(out, func(a, b Shift) int { return cmp.Compare(away(a), away(b)) })
	return out[:min(len(out), 12)]
}

// others goes through the shifts of colleagues one could swap for, with what
// speaks against it on either side.
func (r *crew) others(me Person, s Shift, each func(o Shift, mine, theirs shiftplan.Reason)) {
	had := r.plan(s)
	r.put.Take(had)
	defer r.put.Put(had)
	against := func(p string, s Shift) shiftplan.Reason {
		for _, h := range r.put.Check(p, r.plan(s)) {
			if h.Reason != shiftplan.OverTime {
				return h.Reason
			}
		}
		return ""
	}
	for _, o := range r.rows {
		p, ok := r.who(o.Person)
		if _, told := r.out[o.Day.Monday()]; !ok || !told || p.ID == me.ID || p.Sub == "" || r.begins(o) < 0 || o.Day == s.Day && o.From == s.From && o.To == s.To {
			continue
		}
		theirs := r.plan(o)
		r.put.Take(theirs)
		each(o, against(me.ID, o), against(p.ID, s))
		r.put.Put(theirs)
	}
}

// noTrade says why nothing fits for a swap. Of the others it says no more than
// that they cannot: why is theirs.
func (r *crew) noTrade(me Person, s Shift) (out Text) {
	some, said := false, map[string]bool{}
	say := func(x Text) {
		if !said[x.DE] {
			said[x.DE], out = true, also(out, x)
		}
	}
	r.others(me, s, func(o Shift, mine, theirs shiftplan.Reason) {
		some = true
		switch mine {
		case "":
			if theirs == shiftplan.Skill {
				say(Text{"Für deine Schicht braucht es " + s.Skill + ".", "Your shift takes " + s.Skill + "."})
			} else {
				say(Text{"Wer eine passende Schicht hat, kann deine nicht nehmen.", "Whoever has a fitting shift cannot take yours."})
			}
		case shiftplan.Skill:
			say(Text{"Für manche braucht es " + o.Skill + ".", "Some take " + o.Skill + "."})
		case shiftplan.Taken:
			say(Text{"An manchen Tagen arbeitest du selbst schon.", "On some days you work yourself already."})
		case shiftplan.Rest:
			say(Text{"Bei manchen hättest du davor oder danach zu wenig Ruhe.", "With some you would have too little rest before or after."})
		case shiftplan.Away, shiftplan.Cannot, shiftplan.Quiet:
			say(Text{"An manchen Tagen kannst du nicht.", "On some days you cannot."})
		default:
			say(Text{"Bei manchen wären es zu viele Stunden oder Tage am Stück.", "With some it would be too many hours, or days in a row."})
		}
	})
	if !some {
		return Text{"Im Plan, der draußen ist, steht von den anderen keine mehr, die noch kommt.", "The plan that is out has none of theirs still to come."}
	}
	return out
}

// askSwap asks a colleague for one of their shifts.
func (d *Do) askSwap(r *crew, s Shift, id string, me Person) (Shift, []Letter, error) {
	i := slices.IndexFunc(r.rows, func(o Shift) bool { return o.ID == id })
	if i < 0 {
		return s, nil, errNoShift
	}
	s.Swap, s.Offered, s.Wish = id, false, ""
	o, ok := r.other(s)
	p, _ := r.who(o.Person)
	if _, told := r.out[r.rows[i].Day.Monday()]; !ok || !told || p.Sub == "" {
		return s, nil, fault(409, "no-swap", Text{"Diese Schicht lässt sich nicht tauschen.", "This shift cannot be swapped."}, Text{"Tauschen geht mit einer kommenden Schicht von jemandem aus dem Team, der hier selbst antworten kann.", "A swap works with a coming shift of somebody in the team who can answer here themselves."}, Text{"Nimm eine andere, oder biete deine allen an.", "Take another one, or offer yours to everybody."}, "getShifts")
	}
	if h, no, err := d.barred(r.team, me.ID, o, s); err != nil || no {
		return s, nil, cmp.Or(err, fault(409, "not-allowed", Text{"Diesen Tausch lassen die Regeln nicht zu.", "The rules do not allow this swap."}, hitText(h, "", o), Text{"Nimm eine andere Schicht, oder biete deine allen an.", "Take another shift, or offer yours to everybody."}, "getShifts"))
	}
	if _, no, err := d.barred(r.team, p.ID, s, o); err != nil || no {
		return s, nil, cmp.Or(err, errUnfair(p))
	}
	return r.seen(s, false), []Letter{{To: p, Page: "/", Button: Text{"Antworten", "Answer"}, Subject: Text{first(me.Name) + " möchte mit dir tauschen", first(me.Name) + " would like to swap with you"},
		Body: Text{"Hallo " + first(p.Name) + ",\n\n" + first(me.Name) + " möchte mit dir tauschen.\n\nDu kommst: " + s.When().DE + "\n" + first(me.Name) + " kommt dafür: " + o.When().DE + "\n\nNach den Regeln passt es. Geht es nicht, genügt ein Nein, einen Grund brauchst du nicht.",
			"Hello " + first(p.Name) + ",\n\n" + first(me.Name) + " would like to swap with you.\n\nYou come: " + s.When().EN + "\n" + first(me.Name) + " comes instead: " + o.When().EN + "\n\nBy the rules it works. If it does not work for you, a no is enough, you need no reason."}}}, d.saveShift(s)
}

// errUnfair says no more than that it does not fit: what stands in the way of
// a colleague is theirs.
func errUnfair(p Person) error {
	n := first(p.Name)
	return fault(409, "not-allowed", Text{"Dieser Tausch passt bei " + n + " nicht.", "This swap does not work for " + n + "."}, Text{"Ruhezeit, Stunden oder etwas anderes im Plan spricht dagegen.", "Rest, hours or something else in the plan speaks against it."}, Text{"Nimm eine andere Schicht, oder biete deine allen an.", "Take another shift, or offer yours to everybody."}, "getShifts")
}

// agreeSwap is the colleague's yes.
func (d *Do) agreeSwap(r *crew, s, o Shift, me Person) (Shift, []Letter, error) {
	giver, _ := r.who(s.Person)
	if h, no, err := d.barred(r.team, me.ID, s, o); err != nil || no {
		return s, nil, cmp.Or(err, fault(409, "not-allowed", Text{"Dieser Tausch geht bei dir leider nicht mehr.", "This swap does not work for you any more, sadly."}, hitText(h, "", s), Text{"Sag Nein, dann sucht " + first(giver.Name) + " jemand anderen.", "Say no, and " + first(giver.Name) + " looks for somebody else."}, "passShift"))
	}
	if _, no, err := d.barred(r.team, giver.ID, o, s); err != nil || no {
		return s, nil, cmp.Or(err, errUnfair(giver))
	}
	if _, _, no := d.planShift(s.ID); r.set.Swaps == "lead" && no != nil {
		s.Wish = me.ID
		letters := []Letter{}
		if lead, err := d.person(me.Lead); err == nil && me.Lead != "" {
			letters = append(letters, Letter{To: lead, Page: "/", Button: Text{"Antworten", "Answer"}, Subject: Text{first(giver.Name) + " und " + first(me.Name) + " möchten tauschen", first(giver.Name) + " and " + first(me.Name) + " would like to swap"},
				Body: Text{"Hallo " + first(lead.Name) + ",\n\n" + swapText(me, giver, s, o).DE + " Nach den Regeln passt es bei beiden. Sagst du Ja?", "Hello " + first(lead.Name) + ",\n\n" + swapText(me, giver, s, o).EN + " By the rules it works for both. Do you say yes?"}})
		}
		return r.seen(s, false), letters, d.saveShift(s)
	}
	letters, err := r.exchange(s, o)
	s.settle()
	s.Person = me.ID
	return r.seen(s, false), letters, err
}

// swapText says who comes when: a takes s, and b takes o for it.
func swapText(a, b Person, s, o Shift) Text {
	return Text{first(a.Name) + " kommt " + OnDay(s.Day).DE + " " + s.hours().DE + ", " + first(b.Name) + " dafür " + OnDay(o.Day).DE + " " + o.hours().DE + ".",
		first(a.Name) + " comes " + OnDay(s.Day).EN + " " + s.hours().EN + ", and " + first(b.Name) + " " + OnDay(o.Day).EN + " " + o.hours().EN + " instead."}
}

// exchange gives each the other's shift, and tells who has to know. The last
// letter is for who said yes to it.
func (r *crew) exchange(s, o Shift) ([]Letter, error) {
	giver, _ := r.who(s.Person)
	taker, _ := r.who(o.Person)
	for _, x := range []struct {
		who string
		s   Shift
		has bool
	}{{giver.ID, s, false}, {taker.ID, o, false}, {giver.ID, o, true}, {taker.ID, s, true}} {
		if err := r.learn(x.who, x.s, x.has); err != nil {
			return nil, err
		}
	}
	at := swapText(taker, giver, s, o)
	s.settle()
	o.settle()
	s.Person, o.Person = taker.ID, giver.ID
	for _, x := range []Shift{s, o} {
		if err := r.saveShift(x); err != nil {
			return nil, err
		}
		if err := r.exec(`DELETE FROM x_asks WHERE shift = ?`, x.ID); err != nil {
			return nil, err
		}
		if err := r.exec(`UPDATE shifts SET swap = '', wish = '' WHERE swap = ?`, x.ID); err != nil {
			return nil, err // whoever else asked for one of them asked who has it no more
		}
	}
	letters := []Letter{}
	lead, err := r.person(taker.Lead)
	if err != nil || taker.Lead == "" {
		lead = Person{}
	}
	for _, p := range []Person{lead, giver, taker} {
		if p.ID == "" || p.ID == r.By.ID || slices.ContainsFunc(letters, func(l Letter) bool { return l.To.ID == p.ID }) {
			continue
		}
		letters = append(letters, Letter{To: p, Page: "/plan?week=" + s.Day.Monday().String(), Button: Text{"Zum Plan", "To the plan"}, Subject: Text{"Getauscht: " + first(giver.Name) + " und " + first(taker.Name), "Swapped: " + first(giver.Name) + " and " + first(taker.Name)},
			Body: Text{"Hallo " + first(p.Name) + ",\n\nder Tausch steht. " + at.DE + " Der Plan ist schon angepasst.", "Hello " + first(p.Name) + ",\n\nthe swap is settled. " + at.EN + " The plan has it already."}})
	}
	return letters, nil
}

// waitSwap is a colleague's question for a swap.
func (r *crew) waitSwap(s, o Shift) Wait {
	giver, _ := r.who(s.Person)
	n := first(giver.Name)
	return Wait{ID: "swap-" + s.ID, Kind: "shift", Person: giver.ID, Name: giver.Name, Due: s.Day, Urgent: min(s.Day.Sub(r.today()), o.Day.Sub(r.today())) < 2, Page: "/plan?week=" + s.Day.Monday().String(),
		Title: Text{n + " möchte mit dir tauschen", n + " would like to swap with you"},
		Why: Text{"Du kommst " + OnDay(s.Day).DE + " " + s.hours().DE + ", " + n + " dafür " + OnDay(o.Day).DE + " " + o.hours().DE + ". Ruhezeit und Stunden passen bei euch beiden.",
			"You come " + OnDay(s.Day).EN + " " + s.hours().EN + ", and " + n + " " + OnDay(o.Day).EN + " " + o.hours().EN + " instead. Rest and hours fit for both of you."},
		Do: &Act{Op: "takeShift", Label: Text{"Ja, tauschen", "Yes, swap"}, In: map[string]any{"shift": s.ID}}, Other: []Act{{Op: "passShift", Label: Text{"Geht nicht", "I cannot"}, In: map[string]any{"shift": s.ID}}}}
}
