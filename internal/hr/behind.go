package hr

import (
	"fmt"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// behind says what somebody leaves behind with a time off: shifts nobody works
// then, who answers for a lead, and plans that would have to go out meanwhile.
func (d *Do) behind(p Person, a Absence) ([]Text, error) {
	l, _, err := d.leaves(p, a)
	return l, err
}

// leaves is behind, and whether shifts open by it.
func (d *Do) leaves(p Person, a Absence) (out []Text, opens bool, err error) {
	today := d.today()
	span := civil.Span{From: civil.Max(a.First, today), To: a.Last}
	if a.Last.Before(today) {
		return nil, false, nil
	}
	plan, opens, err := d.inPlan(p, a, span)
	if err != nil {
		return nil, false, err
	}
	if plan.DE != "" {
		out = append(out, plan)
	}
	if n, _, err := one(d, count, `SELECT count(*) FROM people WHERE lead = ? AND start <> '' AND (end = '' OR end >= ?)`, p.ID, today); err != nil || n == 0 {
		return out, opens, err
	}
	mine, name := p.ID == d.By.ID, first(p.Name)
	if !a.Half && span.Days() > 2 { // a day or two can wait, see absent
		who, _, err := d.instead(p, "", span.From)
		if err != nil {
			return nil, opens, err
		}
		for_ := Text{"für " + name, "for " + name}
		if mine {
			for_ = Text{"für dich", "for you"}
		}
		if who != "" {
			who = d.Name(who)
			out = append(out, Text{"In der Zeit antwortet " + who + " " + for_.DE + ".", who + " answers " + for_.EN + " meanwhile."})
		} else {
			out = append(out, Text{"In der Zeit antwortet " + for_.DE + ", wer sich um Personal kümmert.", "Who looks after people answers " + for_.EN + " meanwhile."})
		}
	}
	due, err := d.duePlans(p, span)
	if due.DE != "" {
		out = append(out, due)
	}
	return out, opens, err
}

// inPlan is what a time off does to the shifts. Who plans the team reads it of
// the drafts too, everyone else only of the weeks that are out.
func (d *Do) inPlan(p Person, a Absence, span civil.Span) (Text, bool, error) {
	if p.Team == "" {
		return Text{}, false, nil
	}
	plans, _, err := one(d, count, `SELECT EXISTS (SELECT 1 FROM needs WHERE team = ?1)`, p.Team)
	if err != nil || plans == 0 {
		return Text{}, false, err
	}
	reach := d.today().Monday().Add(7*planWeeks - 1)
	if span.From.After(reach) {
		return Text{}, false, nil
	}
	teams, err := d.teams()
	if err != nil {
		return Text{}, false, err
	}
	i := slices.IndexFunc(teams, func(t PlanTeam) bool { return t.Name == p.Team })
	if i < 0 {
		return Text{}, false, nil
	}
	own := func(s Shift) bool { return s.Person == p.ID && span.Has(s.Day) && !a.Half }
	// The plan as it is, the same for every time off somebody decides on. It shows only what the asker may know.
	now, err := once(d, fmt.Sprintf("crew/%s/%v/%s", d.By.ID, d.By.HR, p.Team), func() (*crew, error) { return d.crew(p.Team) })
	if err != nil {
		return Text{}, false, err
	}
	if !teams[i].Lead {
		n := 0
		for _, s := range now.rows {
			if _, out := now.out[s.Day.Monday()]; out && own(s) {
				n++
			}
		}
		if n == 0 || p.ID != d.By.ID {
			return Text{}, false, nil
		}
		if n == 1 {
			return Text{"Du stehst in der Zeit einmal im Plan, die Schicht ist dann offen.", "You are in the plan once then, that shift opens."}, true, nil
		}
		return Text{fmt.Sprintf("Du stehst in der Zeit an %d Tagen im Plan, die Schichten sind dann offen.", n), fmt.Sprintf("You are in the plan on %d days then, those shifts open.", n)}, true, nil
	}
	d.asIf = &a
	then, err := d.crew(p.Team)
	d.asIf = nil
	if err != nil {
		return Text{}, false, err
	}
	open := func(r *crew, gone bool) (n int) {
		for mon := span.From.Monday(); !mon.After(span.To) && !mon.After(reach); mon = mon.Add(7) {
			_, out := r.out[mon]
			if !out && !mon.After(d.today()) {
				continue // a week that runs without a plan
			}
			for _, s := range r.week(mon) {
				if span.Has(s.Day) && (s.Person == "" && !s.vacant() && !s.gone || gone && out && own(s) && !s.Extra) {
					n++
				}
			}
		}
		return n
	}
	was, is := open(now, false), open(then, true)
	shifts := func(n int) Text {
		if n == 1 {
			return Text{"eine Schicht", "one shift"}
		}
		return Text{fmt.Sprintf("%d Schichten", n), fmt.Sprintf("%d shifts", n)}
	}
	verb := map[bool]Text{true: {"ist", "is"}, false: {"sind", "are"}}
	switch {
	case is > was && was > 0:
		return Text{fmt.Sprintf("Im Plan %s dann %s offen, bisher %s es %d.", verb[is == 1].DE, shifts(is).DE, verb[was == 1].DE, was), fmt.Sprintf("In the plan %s %s open then, so far it is %d.", shifts(is).EN, verb[is == 1].EN, was)}, true, nil
	case is > was:
		return Text{fmt.Sprintf("Im Plan %s dann %s offen.", verb[is == 1].DE, shifts(is).DE), fmt.Sprintf("In the plan %s %s open then.", shifts(is).EN, verb[is == 1].EN)}, true, nil
	case is > 0:
		return Text{fmt.Sprintf("Im Plan %s in der Zeit %s offen, auch ohne diese freien Tage.", verb[is == 1].DE, shifts(is).DE), fmt.Sprintf("In the plan %s %s open then, also without this time off.", shifts(is).EN, verb[is == 1].EN)}, false, nil
	}
	return Text{"Im Plan bleibt alles besetzt.", "In the plan every shift stays filled."}, false, nil
}

// duePlans names the weeks somebody would have to send to their team while
// they are away.
func (d *Do) duePlans(p Person, span civil.Span) (Text, error) {
	l, err := d.teams()
	if err != nil {
		return Text{}, err
	}
	weeks := []civil.Date{}
	for _, t := range l {
		if !t.Plans || t.boss != p.ID {
			continue
		}
		for mon := d.today().Monday().Add(7); mon.Sub(d.today()) < 7*planWeeks; mon = mon.Add(7) {
			_, out, err := one(d, text, `SELECT at FROM plans WHERE team = ? AND monday = ?`, t.Name, mon)
			if err != nil {
				return Text{}, err
			}
			if !out && span.Has(shiftplan.NoticeBy(mon, law.NoticeDays)) && !slices.Contains(weeks, mon) {
				weeks = append(weeks, mon)
			}
		}
	}
	if len(weeks) == 0 {
		return Text{}, nil
	}
	de, en := []string{}, []string{}
	for _, m := range weeks {
		de, en = append(de, short(m).DE), append(en, short(m).EN)
	}
	if len(weeks) == 1 {
		return Text{"Der Plan für die Woche ab " + de[0] + " müsste in der Zeit raus. Am besten geht er vorher ans Team.", "The plan for the week from " + en[0] + " would have to go out meanwhile. Best send it to the team before."}, nil
	}
	return Text{"Die Pläne für die Wochen ab " + and(de, "und") + " müssten in der Zeit raus. Am besten gehen sie vorher ans Team.", "The plans for the weeks from " + and(en, "and") + " would have to go out meanwhile. Best send them to the team before."}, nil
}
