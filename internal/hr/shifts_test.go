package hr

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// The bakery begins at four, Monday to Friday, all four of them.
func (o *office) bakes(t *testing.T) {
	for _, who := range []string{"lena", "tom", "ali", "mia"} {
		for d := day("2027-01-04"); d.Before(day("2027-01-13")); d = d.Add(1) {
			if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				continue
			}
			must(o.as(who).TellDay(Tell{Day: d, Work: []law.Stretch{{From: 240, To: 480}, {From: 510, To: 750}}}))(t)
		}
	}
}

func of(p Plan, who, on string) *Shift {
	for i, s := range p.Shifts {
		if s.Person == who && s.Day == day(on) {
			return &p.Shifts[i]
		}
	}
	return nil
}

func minutesOf(s Sheet) (due []int, sum int) {
	for _, x := range s.Days {
		due = append(due, x.Due)
		sum += x.Due
	}
	return due, sum
}

func to(l []Letter) (names []string) {
	for _, x := range l {
		names = append(names, x.To.Name)
	}
	slices.Sort(names)
	return names
}

// A team's first plan is one yes, and nobody but who makes it sees it before
// it is out.
func TestPlanFromTheFirstYes(t *testing.T) {
	o := newOffice(t)
	o.bakes(t)
	lena, tom := o.as("lena"), o.as("tom")
	need := must(lena.Need(""))(t)
	if need.Guess != "days" || len(need.Needs) != 1 || need.Needs[0].Week != [7]int{0, 4, 4, 4, 4, 4, 0} || need.Needs[0].From != 240 || need.Needs[0].Break != 30 {
		t.Fatalf("read from the days: %+v", need)
	}
	if _, err := tom.KeepNeed("", need.Needs); code(err) != "not-your-plan" || !strings.Contains(saysDE(err), "Frag lena.") {
		t.Errorf("Tom plans the team, or hears not who does: %v", err)
	}
	must(lena.KeepNeed("", need.Needs))(t)
	p := must(lena.Plan("", civil.Date{}))(t)
	if p.Monday != day("2027-01-18") || p.State != "draft" || p.TellBy != day("2027-01-13") || len(p.Shifts) != 20 || p.People[0].Due != 40*60 || *p.People[0].Planned != 40*60 || p.Shifts[0].Why == nil {
		t.Errorf("next week, by itself: %s %s %d %+v", p.Monday, p.State, len(p.Shifts), p.People)
	}
	coming := "Der Plan für die Woche ab 18.1. wird noch gemacht. Er soll bis Mittwoch, 13.1. da sein. Kannst du an einem Tag nicht, sag es jetzt, dann geht der Plan darum herum. Alles andere besprichst du am besten jetzt mit lena."
	if s := must(tom.Shifts(""))(t); s.Next == nil || s.Next.DE != coming {
		t.Errorf("when it comes: %+v", s.Next)
	}
	if p := must(tom.Plan("", day("2027-01-18")))(t); len(p.Shifts) > 0 || p.Lead || p.Says == nil || p.Says.DE != coming {
		t.Errorf("Tom sees a plan in the making: %+v", p.Shifts)
	}
	w := must(lena.Waits())(t)
	if len(w) == 0 || w[0].Kind != "plan" || w[0].Do.Op != "publishPlan" {
		t.Errorf("the plan waits for a yes: %+v", w)
	}
	// Somebody gets leave: the plan follows by itself, and it says what is open.
	must(o.as("mia").AskLeave(Ask{Kind: "leave", First: day("2027-01-20")}))(t)
	p = must(lena.Plan("", day("2027-01-18")))(t)
	if of(p, o.id["mia"], "2027-01-20") != nil || of(p, "", "2027-01-20") == nil || !strings.Contains(of(p, "", "2027-01-20").Why.DE, "mia ist an dem Tag nicht da") {
		t.Errorf("Mia is off on Wednesday: %+v", p.Shifts)
	}
	if a := p.Ahead; len(a) != planWeeks || a[1].Open != 1 || a[1].State != "draft" || a[1].Gaps[0].DE != "Mittwoch, 20.1., 4:00 bis 12:30" || a[2].Open != 0 || must(tom.Plan("", day("2027-01-18")))(t).Ahead != nil {
		t.Errorf("the weeks to come in short, for who plans: %+v", a)
	}
	_, letters, err := lena.PublishPlan("", day("2027-01-18"))
	if err != nil || !slices.Equal(to(letters), []string{"ali", "mia", "tom"}) || !strings.Contains(letters[0].Body.DE, "Montag, 18.1., 4:00 bis 12:30") {
		t.Fatalf("everyone hears of it once: %v %v", to(letters), err)
	}
	must(0, lena.exec(`UPDATE people SET sub = '', mail = '', own_mail = '' WHERE id = ?`, o.id["ali"]))(t)
	if p := must(lena.Plan("", day("2027-01-18")))(t); p.Says == nil || !strings.HasPrefix(p.Says.DE, "ali hat weder ein Konto noch eine Mailadresse") {
		t.Errorf("nobody told Ali: %+v", p.Says)
	}
	p = must(tom.Plan("", day("2027-01-18")))(t)
	x := of(p, o.id["tom"], "2027-01-18")
	if x == nil || x.Why != nil || p.People[0].Due != 0 || p.People[0].Planned != nil {
		t.Errorf("Tom sees when, not why or whose hours: %+v %+v", x, p.People)
	}
	if s := must(tom.Shifts(""))(t); len(s.Shifts) != 5 || !slices.Equal(s.Shifts[0].With, []string{"ali", "lena", "mia"}) {
		t.Errorf("Tom's own page: %+v", s)
	}
	// A change goes only to whom it is about.
	must(lena.DropShift(x.ID))(t)
	if p = must(lena.Plan("", day("2027-01-18")))(t); !slices.Equal(p.Tell, []string{"tom"}) {
		t.Errorf("who does not know yet: %v", p.Tell)
	}
	if _, letters, _ = lena.PublishPlan("", day("2027-01-18")); len(letters) != 1 || !strings.Contains(letters[0].Body.DE, "Nicht mehr:\nMontag, 18.1.") {
		t.Errorf("only Tom, and what changed: %+v", letters)
	}
	// Somebody new comes on a day the lead is not on the plan: the lead hears it with the way out.
	nele := must(o.as("rita").Hire(Hire{NewTerms: NewTerms{Hours: 40, Days: 5}, Name: "Nele Neu", Team: "Backstube", Lead: o.id["lena"], Start: day("2027-01-20")}))(t).Person
	first := func() Wait {
		l := must(lena.Waits())(t)
		return l[slices.IndexFunc(l, func(w Wait) bool { return w.Person == nele.ID && w.Kind == "step" })]
	}
	if w := first(); strings.Contains(w.Why.DE, "Am ersten Tag") || w.Do.Op != "tickStep" {
		t.Errorf("Lena is there: %+v", w)
	}
	must(lena.DropShift(of(must(lena.Plan("", day("2027-01-18")))(t), o.id["lena"], "2027-01-20").ID))(t)
	if w := first(); !strings.Contains(w.Why.DE, "Am ersten Tag bist du nicht eingeteilt. Teil dich da ein") || w.Do.Page != "/plan?team=Backstube&week=2027-01-18" || len(w.Other) != 1 {
		t.Errorf("Lena is off on the first day: %+v", w)
	}
	// Who has left is not merely away.
	for _, who := range []string{"ali", "mia"} {
		must(o.as("rita").End(Leaving{Person: o.id[who], Last: day("2027-01-22")}))(t)
	}
	if x := of(must(lena.Plan("", day("2027-01-25")))(t), "", "2027-01-25"); x == nil || !strings.Contains(x.Why.DE, "mia arbeitet an dem Tag nicht mehr hier") {
		t.Errorf("Mia no longer works here: %+v", x)
	}
}

// What a person changes stays, the rest goes around it. What the law forbids
// stays refused, what is merely not good is asked about once.
func TestPlanByHand(t *testing.T) {
	o := newOffice(t)
	lena := o.as("lena")
	need := []Need{{From: 240, To: 750, Week: [7]int{0, 2, 2, 2, 2, 2, 0}}, {From: 900, To: 1380, Week: [7]int{0, 1, 0, 0, 0, 0, 0}}}
	must(lena.KeepNeed("", need))(t)
	p := must(lena.Plan("", civil.Date{}))(t)
	var late Shift
	for _, s := range p.Shifts {
		if s.From == 900 && !s.Extra {
			late = s
		}
	}
	tom, before := o.id["tom"], p.Shifts
	p, err := lena.MoveShift(ShiftMove{Shift: late.ID, Person: tom, Anyway: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range before {
		if x.Person != tom && x.ID != late.ID && of(p, x.Person, x.Day.String()) == nil {
			t.Errorf("one change upsets the others: %s %s", x.Day, x.Name)
		}
	}
	// It went to somebody else, which says nothing about who had it: they may
	// still step in that day.
	if late.Person == "" || slices.ContainsFunc(p.People, func(q PlanPerson) bool { return len(q.Cannot) > 0 }) {
		t.Errorf("%s gave a shift away and counts as off: %+v", late.Name, p.People)
	}
	s := of(p, tom, "2027-01-18")
	if s == nil || s.From != 900 || !s.Hand || of(p, tom, "2027-01-19") != nil {
		t.Fatalf("Tom late on Monday, and so not at four on Tuesday: %+v", s)
	}
	for _, x := range p.Shifts {
		if x.Day == day("2027-01-19") && x.Person != "" && x.Person != tom {
			if _, err := lena.MoveShift(ShiftMove{Shift: x.ID, Person: tom, Anyway: true}); code(err) != "not-allowed" || !strings.Contains(err.Error(), "5:00 h of rest") {
				t.Errorf("five hours of rest: %v", err)
			}
			break
		}
	}
	// Whoever has a shift that day swaps, in a plan that is not out as well.
	var a, b Shift
	for _, x := range p.Shifts {
		if x.Day == day("2027-01-22") && x.Person != "" && x.Person != tom {
			a, b = b, x
		}
	}
	q := must(lena.MoveShift(ShiftMove{Shift: a.ID, Person: b.Person, Anyway: true}))(t)
	if x, y := of(q, b.Person, "2027-01-22"), of(q, a.Person, "2027-01-22"); x == nil || y == nil || x.From != a.From || y.From != b.From || !x.Hand || !y.Hand {
		t.Errorf("no swap: %+v %+v", x, y)
	}
	must(lena.KeepTimes(o.id["ali"], []shiftplan.Block{{Weekday: time.Wednesday, From: 0, To: 1440}}))(t)
	if p = must(lena.Plan("", civil.Date{}))(t); of(p, o.id["ali"], "2027-01-20") != nil {
		t.Error("Ali cannot on Wednesdays")
	}
	i := slices.IndexFunc(p.Shifts, func(s Shift) bool { return s.Day == day("2027-01-20") })
	if _, err := lena.MoveShift(ShiftMove{Shift: p.Shifts[i].ID, Person: o.id["ali"]}); code(err) != "better-not" || !strings.Contains(err.Error(), "ali cannot work on Wednesdays") {
		t.Errorf("said so once: %v", err)
	}
	// Whoever is taken off a day is off that day: their hours lie on others, and
	// they come back by hand only once somebody heard so.
	thursday, ali := day("2027-01-21"), o.id["ali"]
	mine := of(p, ali, thursday.String())
	q = must(lena.MoveShift(ShiftMove{Shift: mine.ID, Open: true}))(t)
	if back := of(q, ali, thursday.String()); back != nil {
		t.Errorf("Ali is off on Thursday, and the plan puts him back: %+v", back)
	}
	if c := must(lena.FindCover(mine.ID))(t); slices.ContainsFunc(c.People, func(p CoverPerson) bool { return p.ID == ali && (p.Can || p.Says.DE != "ali hat an dem Tag frei.") }) {
		t.Errorf("nor is he looked at for it: %+v", c.People)
	}
	if _, err := lena.MoveShift(ShiftMove{Shift: mine.ID, Person: ali}); code(err) != "better-not" {
		t.Errorf("back again: %v", err)
	}
	q = must(lena.MoveShift(ShiftMove{Shift: mine.ID, Person: ali, Anyway: true}))(t)
	if i := slices.IndexFunc(q.People, func(p PlanPerson) bool { return p.ID == ali }); of(q, ali, thursday.String()) == nil || len(q.People[i].Cannot) != 1 {
		t.Errorf("he comes after all, and only Wednesdays stay: %+v", q.People[i])
	}
	// "I cannot on Friday" costs no leave, names what stands in the way and ends
	// by itself; what somebody said themselves only they take back.
	friday := day("2027-01-22")
	all := []shiftplan.Block{{To: 1440}}
	must(lena.MoveShift(ShiftMove{Shift: of(q, ali, friday.String()).ID, Person: ali, Anyway: true}))(t)
	if s := must(o.as("ali").KeepDay("", friday, all))(t); s.Says == nil || !strings.Contains(s.Says.DE, "Freitag, 22.1., 4:00 bis 12:30") {
		t.Errorf("he is down for it by hand: %+v", s.Says)
	}
	if s := must(lena.KeepTimes(ali, nil))(t); len(s.Cannot) != 1 || !s.Cannot[0].Firm || s.Cannot[0].Day != friday {
		t.Errorf("Lena takes back what she said, not what he did: %+v", s.Cannot)
	}
	if _, err := lena.MoveShift(ShiftMove{Shift: of(q, tom, friday.String()).ID, Person: ali, Anyway: true}); code(err) != "not-allowed" || !strings.Contains(saysDE(err), "am besten selbst") {
		t.Errorf("over his own word: %v", saysDE(err))
	}
	o.at = o.at.AddDate(0, 0, 10)
	must(0, (&round{Do: o.as("lena"), day: o.as("lena").today()}).shifts())(t)
	if n, _, _ := one(lena, count, `SELECT count(*) FROM cannot`); n != 0 {
		t.Errorf("the day is over, and %d are still kept", n)
	}
	o.at = o.at.AddDate(0, 0, -10)
	// On a holiday nobody is needed, unless somebody says so for that day.
	n := must(lena.Need(""))(t).Needs
	n[0].Days = map[string]int{"2027-03-08": 1}
	must(lena.KeepNeed("", n))(t)
	if p = must(lena.Plan("", day("2027-03-01")))(t); p.Days[0].Closed {
		t.Error("an ordinary Monday is closed")
	}
	if p = must(lena.RewritePlan("", day("2027-01-18")))(t); of(p, tom, "2027-01-18") != nil && of(p, tom, "2027-01-18").Hand {
		t.Error("written anew, Monday is still by hand")
	}
}

// Nobody gains or loses hours by the way the plan falls. The contract asks
// for eight hours from Monday to Friday; the plan lies on Tuesday, Wednesday,
// Friday and Saturday, ten hours each. Good Friday is in the second week.
func TestDueFollowsThePlan(t *testing.T) {
	sick := func(plus int) func(*office, civil.Date) error {
		return func(o *office, mon civil.Date) error {
			_, err := o.as("tom").SaySick(Sick{First: mon.Add(plus), Last: mon.Add(plus)})
			return err
		}
	}
	for _, c := range []struct {
		name          string
		mon           string
		before, after func(o *office, mon civil.Date) error // the plan goes out
		due           []int                                 // Monday to Sunday
	}{
		{"as planned", "2027-03-15", nil, nil, []int{0, 600, 600, 0, 600, 600, 0}},
		{"a public holiday in the week", "2027-03-22", nil, nil, []int{0, 480, 480, 0, 480, 480, 0}},
		{"ill on a day with a shift: its share is credited", "2027-03-15", nil, sick(1), []int{0, 0, 600, 0, 600, 600, 0}},
		{"ill on a day off: nothing changes", "2027-03-15", nil, sick(0), []int{0, 600, 600, 0, 600, 600, 0}},
		{"leave known before counts as the contract has it", "2027-03-15", func(o *office, mon civil.Date) error {
			a, err := o.as("tom").AskLeave(Ask{Kind: "leave", First: mon})
			if err == nil && a.State == "asked" {
				_, err = o.as("lena").DecideLeave(a.ID, true, "")
			}
			return err
		}, nil, []int{0, 480, 480, 0, 480, 480, 0}},
		{"half a Monday off for everyone", "2027-03-15", func(o *office, mon civil.Date) error {
			return o.as("rita").KeepFreeDay(FreeDay{Day: mon, Name: "Inventur", Share: .5})
		}, nil, []int{0, 540, 540, 0, 540, 540, 0}},
		{"a shift taken out: the hours stay due", "2027-03-15", nil, func(o *office, mon civil.Date) error {
			p, err := o.as("lena").Plan("", mon)
			if err == nil {
				_, err = o.as("lena").DropShift(of(p, o.id["tom"], mon.Add(5).String()).ID)
			}
			return err
		}, []int{0, 800, 800, 0, 800, 0, 0}},
	} {
		o := newOffice(t)
		o.at = time.Date(2027, 3, 3, 9, 0, 0, 0, time.UTC)
		mon := day(c.mon)
		if c.before != nil {
			if err := c.before(o, mon); err != nil {
				t.Fatal(c.name, err)
			}
		}
		for _, d := range []int{1, 2, 4, 5} {
			must(o.as("lena").AddShift(NewShift{Day: mon.Add(d), From: 480, To: 480 + 645, Person: o.id["tom"], Anyway: true}))(t)
		}
		if _, _, err := o.as("lena").PublishPlan("", mon); err != nil {
			t.Fatal(c.name, err)
		}
		if c.after != nil {
			o.at = time.Date(mon.Year(), mon.Month(), mon.Day(), 6, 0, 0, 0, time.UTC)
			if err := c.after(o, mon); err != nil {
				t.Fatal(c.name, err)
			}
		}
		due := []int{}
		for _, x := range must(o.as("tom").Days("", civil.Span{From: mon, To: mon.Add(6)}, nil))(t).Days {
			due = append(due, x.Due)
		}
		if !slices.Equal(due, c.due) {
			t.Errorf("%s: %v, want %v", c.name, due, c.due)
		}
		// The day is filled in as the shift was, and a day without one is free.
		o.at = time.Date(mon.Year(), mon.Month(), mon.Day()+7, 9, 0, 0, 0, time.UTC)
		l := must(o.as("tom").Days("", civil.Span{From: mon, To: mon.Add(6)}, nil))(t).Days
		if w := l[2].Proposed; w == nil || w.Work[0].From != 480 || w.Work[len(w.Work)-1].To != 1125 || l[3].State != "free" || l[3].Proposed != nil {
			t.Errorf("%s: Wednesday %+v, Thursday %s", c.name, w, l[3].State)
		}
	}
}

// Hana, here Mia, is ill at five in the morning: her shifts open, the first
// yes gets one, and nobody keeps who said no.
func TestCoverFindsItself(t *testing.T) {
	o := newOffice(t)
	lena := o.as("lena")
	must(lena.KeepNeed("", []Need{{From: 480, To: 990, Week: [7]int{0, 1, 1, 1, 1, 1, 0}}}))(t)
	for d := range 3 {
		must(lena.AddShift(NewShift{Day: day("2027-01-21").Add(d), From: 600, To: 960, Person: o.id["mia"], Anyway: true}))(t)
	}
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	o.at = time.Date(2027, 1, 22, 5, 0, 0, 0, time.UTC)
	must(o.as("mia").SaySick(Sick{}))(t)
	p := must(o.as("lena").Plan("", civil.Date{}))(t)
	open := []Shift{}
	for _, s := range p.Shifts {
		if s.Person == "" && len(s.Was) > 0 {
			open = append(open, s)
		}
	}
	if len(open) != 2 || open[0].Day != day("2027-01-22") || len(p.Tell) > 0 {
		t.Fatalf("today and tomorrow, as nobody knows how long, and no news to her: %+v %v", open, p.Tell)
	}
	// What becomes of a shift she is off for is no news to her either.
	for _, from := range []int{open[0].From + 60, open[0].From} {
		if p := must(o.as("lena").MoveShift(ShiftMove{Shift: open[0].ID, From: from, To: from + open[0].To - open[0].From}))(t); len(p.Tell) > 0 {
			t.Errorf("a mail to who is ill: %v", p.Tell)
		}
	}
	w := must(o.as("lena").Waits())(t)
	if w[0].Do == nil || w[0].Do.Op != "askForCover" || !strings.HasPrefix(w[0].Title.DE, "mia fehlt: 2 Schichten") {
		t.Fatalf("one card, one press: %+v", w[0])
	}
	sat := open[1].ID
	c := must(o.as("lena").FindCover(sat))(t)
	_, letters, err := o.as("lena").AskForCover([]string{open[0].ID, sat}, nil) // Friday has everybody at work
	if names := to(letters); err != nil || len(names) != len(c.Ask) || !slices.Contains(names, "ali") || !slices.Contains(names, "tom") {
		t.Fatalf("everybody who can: %v %+v %v", names, c, err)
	}
	ali, tom := o.as("ali"), o.as("tom")
	if w := must(tom.Waits())(t); w[0].Do.Op != "takeShift" {
		t.Errorf("Tom is asked: %+v", w[0])
	}
	must(tom.PassShift(sat))(t)
	if w := must(tom.Waits())(t); len(w) > 0 && w[0].Kind == "shift" {
		t.Errorf("asked again after a no: %+v", w[0])
	}
	_, letters, err = ali.TakeShift(sat)
	if err != nil || !slices.Equal(to(letters), []string{"lena"}) {
		t.Errorf("Lena hears of it, Tom said no already: %v %v", to(letters), err)
	}
	if _, _, err := tom.TakeShift(sat); code(err) != "settled" {
		t.Errorf("the second yes: %v", err)
	}
	if p = must(lena.Plan("", day("2027-01-18")))(t); of(p, o.id["ali"], "2027-01-23") == nil || len(p.Tell) > 0 {
		t.Errorf("Ali has it, and knows: %v", p.Tell)
	}
	// Mia is fine after all: what nobody took is hers again, what Ali has stays his.
	back := func(last string, first Text) (string, []Letter) {
		t.Helper()
		lena := o.as("lena")
		s := must(lena.Recovered(o.id["mia"], day(last)))(t)
		if s.Says[0] != first {
			t.Errorf("Mia is back: %q", s.Says[0].DE)
		}
		return inDE(s.Says), must(lena.Settled())(t)
	}
	s, l := back("2027-01-21", Text{"Die Krankmeldung ab dem 22.1. ist damit ganz aufgehoben, kein Tag zählt als krank. War mia doch krank, nenn mir den letzten Tag.", "With this the sick note from 22 Jan is gone, no day counts as sick. If mia was sick after all, name the last day."})
	if !strings.Contains(s, "Die Schicht am Freitag, 22.1., 10:00 bis 16:00, gehört wieder mia.") || !strings.Contains(s, "Samstag, 23.1., 10:00 bis 16:00, hat inzwischen ali übernommen") || strings.Contains(s, "Gehalt") || len(l) != 0 {
		t.Errorf("what is hers again, what is not, and nobody was asked: %s %v", s, to(l))
	}
	// Signed off longer, and Tom was asked for Friday: he need not come, and nobody may ask Mia to.
	must(o.as("mia").SaySick(Sick{First: day("2027-01-21"), DoctorTo: day("2027-01-25")}))(t)
	must(0, o.as("lena").exec(`INSERT INTO x_asks (shift, person, at) VALUES (?, ?, '')`, open[0].ID, o.id["tom"]))(t)
	s, l = back("2027-01-21", Text{"Die Schicht am Freitag, 22.1., 10:00 bis 16:00, gehört wieder mia.", "The shift on Friday, 22 Jan, 10:00 to 16:00, is mia's again."})
	if !strings.Contains(s, "tom muss dafür nicht mehr einspringen") || !strings.Contains(s, "geht noch bis zum 25. Januar 2027. mia darf trotzdem arbeiten") || !slices.Equal(to(l), []string{"tom"}) || strings.Contains(l[0].Body.DE+l[0].Subject.DE, "mia") {
		t.Errorf("%s %v", s, l)
	}
	// Without a last day a doctor's note is never dropped as a whole.
	must(o.as("lena").Recovered(o.id["mia"], day("2027-01-20")))(t)
	must(o.as("mia").SaySick(Sick{First: day("2027-01-22"), DoctorTo: day("2027-01-22")}))(t)
	back("", Text{"Der 22.1. bleibt als kranker Tag stehen, denn da beginnt die Krankschreibung. War die ganze Krankmeldung falsch, nimm sie zurück.", "22 Jan stays a sick day, as the doctor's note begins then. If the whole sick note was wrong, take it back."})
	must(o.as("lena").Recovered(o.id["mia"], day("2027-01-21")))(t)
	p = must(o.as("lena").Plan("", day("2027-01-18")))(t)
	if of(p, o.id["mia"], "2027-01-22") == nil || of(p, o.id["mia"], "2027-01-23") != nil {
		t.Errorf("Mia's shifts: %+v", p.Shifts)
	}
	must(o.as("mia").SaySick(Sick{}))(t)
	must(tom.PassShift(open[0].ID))(t)
	o.at = o.at.AddDate(0, 0, 1)
	must(0, o.as("lena").ForgetAsks())(t)
	if n, _, _ := one(o.as("lena"), count, `SELECT count(*) FROM x_asks`); n != 0 {
		t.Errorf("%d answers kept", n)
	}
}

// Nobody can just come, and yet there is a way: over two people, or at another
// time. What the plan says and what the search for cover says is the same.
func TestCoverHasAWay(t *testing.T) {
	o := newOffice(t)
	lena, mon := o.as("lena"), day("2027-01-18")
	must(lena.KeepNeed("", []Need{{From: 240, To: 750, Week: [7]int{0, 1, 0, 0, 0, 0, 0}}}))(t)
	must(o.as("mia").AskLeave(Ask{Kind: "leave", First: mon}))(t)
	must(lena.KeepTimes(o.id["tom"], []shiftplan.Block{{Weekday: time.Monday, To: 360}}))(t)
	add := func(who string, from int) Shift {
		return *of(must(lena.AddShift(NewShift{Day: mon, From: from, To: from + 510, Person: o.id[who], Anyway: true}))(t), o.id[who], mon.String())
	}
	add("lena", 240)
	late := add("ali", 720)
	p := must(lena.Plan("", mon))(t)
	if _, _, err := lena.PublishPlan("", mon); err != nil {
		t.Fatal(err)
	}
	open := of(p, "", mon.String())
	c := must(lena.FindCover(open.ID))(t)
	if first := c.People[0]; first.ID != o.id["tom"] || first.Can || first.From != 360 || first.To != 870 {
		t.Errorf("Tom could from six: %+v", c.People)
	}
	way := "ali könnte kommen, wenn tom dafür die Schicht von 12:00 bis 20:30 übernimmt."
	if c.Swap == nil || c.Swap.Says.DE != way || c.Shift.Why.DE != way {
		t.Fatalf("over two people: %+v, %v", c.Swap, c.Shift.Why)
	}
	if w := must(lena.Waits())(t); !strings.Contains(w[0].Why.DE, way) {
		t.Errorf("and the card says so: %+v", w[0])
	}
	if _, _, err := lena.AskForCover([]string{open.ID}, nil); code(err) != "nobody" || !strings.Contains(saysDE(err), way) || strings.Contains(saysDE(err), "schon gefragt") {
		t.Errorf("nobody was asked: %v", saysDE(err))
	}
	p = must(lena.MoveShift(ShiftMove{Shift: open.ID, Person: o.id["ali"], Fill: o.id["tom"]}))(t)
	if x, y := of(p, o.id["ali"], mon.String()), of(p, o.id["tom"], mon.String()); x.ID != open.ID || y.ID != late.ID || of(p, "", mon.String()) != nil || !slices.Equal(p.Tell, []string{"ali", "tom"}) {
		t.Errorf("done in one step: %+v", p.Shifts)
	}
}

// Where more are there than it takes, nobody is missing when one falls ill.
func TestEnoughAreThere(t *testing.T) {
	o := newOffice(t)
	must(o.as("lena").KeepNeed("", []Need{{From: 480, To: 1020, Week: [7]int{0, 1, 1, 1, 1, 1, 0}}}))(t)
	// What goes beyond the hours agreed says why, and when it evens out: only then.
	for week, says := range map[string]string{"2027-01-18": "Mehr als nötig, sonst wären es für mia nur 34:00 h. In dieser Woche sind es 42:30 h, vereinbart sind 40:00 h. Das gleicht sich bis zum 31.1. aus.", "2027-01-25": "Mehr als nötig, damit mia auf die vereinbarten Stunden kommt. In dieser Woche sind es 34:00 h, vereinbart sind 40:00 h."} {
		p := must(o.as("lena").Plan("", day(week)))(t)
		if i := slices.IndexFunc(p.Shifts, func(s Shift) bool { return s.Extra && s.Person == o.id["mia"] }); i < 0 || p.Shifts[i].Why.DE != says {
			t.Errorf("Mia in the week of %s: %d, %+v", week, i, p.Shifts[max(i, 0)].Why)
		}
	}
	must(0, func() error { _, _, err := o.as("lena").PublishPlan("", day("2027-01-18")); return err }())(t)
	o.at = time.Date(2027, 1, 22, 5, 0, 0, 0, time.UTC)
	for i, name := range []string{"mia", "ali", "tom"} {
		must(o.as(name).SaySick(Sick{}))(t)
		p := must(o.as("lena").Plan("", civil.Date{}))(t)
		need := slices.DeleteFunc(p.Shifts, func(s Shift) bool { return s.Day != day("2027-01-22") || s.Extra })
		if len(need) != 1 || need[0].Person == "" || len(p.Tell) > 0 {
			t.Fatalf("%d are ill, Lena is there: %+v %v", i+1, need, p.Tell)
		}
	}
}

// Somebody who is never to be alone stands only where another one is there too, and a plan that is out says where
// they are not.
func TestNeverAlone(t *testing.T) {
	o := newOffice(t)
	lena, mia := o.as("lena"), o.as("mia")
	week := [7]int{0, 1, 1, 1, 1, 1, 0}
	for _, who := range []string{"tom", "ali"} {
		all := []shiftplan.Block{}
		for d := range 7 {
			all = append(all, shiftplan.Block{Weekday: time.Weekday(d), To: 1440})
		}
		must(o.as(who).KeepTimes("", all))(t)
	}
	must(lena.KeepNeed("", []Need{{From: 480, To: 780, Week: week}, {From: 780, To: 1080, Week: week}}))(t)
	alone := func() (n int) {
		for _, mon := range []string{"2027-01-18", "2027-01-25", "2027-02-01"} {
			p := must(lena.Plan("", day(mon)))(t)
			for _, s := range p.Shifts {
				if s.Person == o.id["mia"] && !slices.ContainsFunc(p.Shifts, func(x Shift) bool {
					return x.Day == s.Day && x.Person != "" && x.Person != s.Person && x.From <= s.From && x.To >= s.To
				}) {
					n++
				}
			}
		}
		return n
	}
	if alone() == 0 {
		t.Fatal("nothing to tell apart")
	}
	if _, err := mia.KeepPaired("", true); code(err) != "not-yours" {
		t.Errorf("she cannot say so herself: %v", err)
	}
	if got := must(lena.KeepPaired(o.id["mia"], true))(t); !got.NotAlone || got.Says != nil || alone() != 0 {
		t.Errorf("%d times alone: %+v", alone(), got)
	}
	must(mia.KeepTimes("", []shiftplan.Block{{Weekday: 2, From: 840, To: 1440}}))(t)
	if got := must(mia.KeepTimes("", nil))(t); !got.NotAlone {
		t.Error("other times forget it")
	}
	// By hand it can be, after a word about it.
	p := must(lena.Plan("", day("2027-01-18")))(t)
	late := p.Shifts[slices.IndexFunc(p.Shifts, func(s Shift) bool { return s.Day == day("2027-01-19") && s.Person == "" })]
	if mine := of(p, o.id["mia"], "2027-01-19"); mine != nil {
		must(lena.DropShift(mine.ID))(t)
	}
	if _, err := lena.MoveShift(ShiftMove{Shift: late.ID, Person: o.id["mia"]}); code(err) != "better-not" || !strings.Contains(saysDE(err), "mia soll nie allein arbeiten") {
		t.Fatalf("alone in the morning: %v", saysDE(err))
	}
	p = must(lena.MoveShift(ShiftMove{Shift: late.ID, Person: o.id["mia"], Anyway: true}))(t)
	if x := of(p, o.id["mia"], late.Day.String()); x == nil || !strings.Contains(x.Why.DE, "zeitweise allein") {
		t.Errorf("the plan says so: %+v", x)
	}
	if got := must(lena.KeepPaired(o.id["mia"], true))(t); got.Says == nil || !strings.HasPrefix(got.Says.DE, "Im Plan steht mia aber noch allein: Dienstag, 19.1.") {
		t.Errorf("where she is alone still: %+v", got.Says)
	}
	if got := must(lena.KeepPaired(o.id["mia"], false))(t); got.NotAlone || alone() == 0 {
		t.Error("and no longer")
	}
}

// Days off for extra hours lie where no shift stays empty, by the plan that is
// out and by the one in the making, and no Saturday makes up for them.
func TestTimeInLieuLeavesNoHole(t *testing.T) {
	o := newOffice(t)
	lena, tom := o.as("lena"), o.as("tom")
	must(0, o.as("rita").KeepBalance(Balance{Person: o.id["tom"], Overtime: ptr(50.0)}))(t)
	off := civil.Span{From: day("2027-01-28"), To: day("2027-01-29")}
	need := func(n int) {
		l := must(lena.Need(""))(t).Needs
		if len(l) == 0 {
			l = []Need{{From: 240, To: 750}}
		}
		l[0].Week = [7]int{0, n, n, n, n, n, 0}
		must(lena.KeepNeed("", l))(t)
	}
	for _, c := range []struct {
		need int
		out  bool
		want string
	}{{4, false, "plan"}, {3, false, ""}, {3, true, ""}, {4, true, "plan"}} {
		if need(c.need); c.out {
			must(0, lena.exec(`DELETE FROM plans`))(t)
			must(0, lena.exec(`DELETE FROM shifts`))(t)
			_, _, err := lena.PublishPlan("", off.From)
			must(0, err)(t)
		}
		l := must(tom.LookAtLeave(Ask{Kind: "comp", First: off.From, Last: off.To}))(t)
		if got := snags(Absence{Waits: l.Snags}); strings.TrimSpace(got) != c.want {
			t.Errorf("%d needed, out %v: %+v", c.need, c.out, l.Snags)
		}
		if v := must(tom.HoursAccount(""))(t).Advice; v == nil || (v.Kind == "off" && *v.Days == off) != (c.want == "") {
			t.Errorf("%d needed, out %v: %+v", c.need, c.out, v)
		}
	}
	must(0, lena.exec(`DELETE FROM plans`))(t)
	must(0, lena.exec(`DELETE FROM shifts`))(t)
	need(3)
	must(tom.AskLeave(Ask{Kind: "comp", First: off.From, Last: off.To}))(t)
	p := must(lena.Plan("", off.From))(t)
	if x := p.People[slices.IndexFunc(p.People, func(p PlanPerson) bool { return p.ID == o.id["tom"] })]; x.Due != 24*60 || *x.Planned != 24*60 {
		t.Errorf("the two days are off, and made up for: %d of %d", *x.Planned, x.Due)
	}
}

// A shift given away stays one's own until somebody takes it.
func TestGiveAway(t *testing.T) {
	o := newOffice(t)
	lena := o.as("lena")
	s := must(lena.AddShift(NewShift{Day: day("2027-01-23"), From: 480, To: 780, Person: o.id["tom"], Anyway: true}))(t).Shifts[0]
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := o.as("ali").TakeShift(s.ID); code(err) != "settled" {
		t.Errorf("taken without being offered: %v", err)
	}
	_, letters, err := o.as("tom").OfferShift(s.ID, "", false)
	if err != nil || !slices.Equal(to(letters), []string{"ali", "lena", "mia"}) {
		t.Errorf("who can take it hears of it: %v %v", to(letters), err)
	}
	if l := must(o.as("tom").Shifts(""))(t).Shifts; len(l) != 1 || !l[0].Offered {
		t.Errorf("still Tom's: %+v", l)
	}
	// Where the lead decides, a yes is a wish.
	rules := must(o.as("rita").Settings())(t)
	rules.Swaps = "lead"
	must(o.as("rita").KeepSettings(rules))(t)
	if _, letters, err := o.as("ali").TakeShift(s.ID); err != nil || !slices.Equal(to(letters), []string{"lena"}) {
		t.Errorf("Lena decides: %v %v", to(letters), err)
	}
	if l := must(o.as("ali").Shifts(""))(t).Free; len(l) != 1 || l[0].Wish != o.id["ali"] {
		t.Errorf("Ali sees that it waits: %+v", l)
	}
	if _, _, err := o.as("mia").TakeShift(s.ID); code(err) != "settled" {
		t.Errorf("a second wish over the first: %v", err)
	}
	if w := must(lena.Waits())(t); w[0].Do.Op != "decideShift" || w[0].Title.DE != "ali möchte am Samstag, 23.1. für tom kommen" {
		t.Errorf("%+v", w[0])
	}
	p, letters, err := lena.DecideShift(s.ID, true)
	if err != nil || of(p, o.id["ali"], "2027-01-23") == nil || !slices.Equal(to(letters), []string{"ali", "tom"}) || len(p.Tell) > 0 {
		t.Errorf("%v %v %v", to(letters), p.Tell, err)
	}
}

// My shift for yours: one asks, the other says yes, and the rules hold for
// both. Nobody else sees that they talk about it.
func TestSwap(t *testing.T) {
	o := newOffice(t)
	lena, tom, ali, mia := o.as("lena"), o.as("tom"), o.as("ali"), o.as("mia")
	add := func(who, on string, from int) Shift {
		return *of(must(lena.AddShift(NewShift{Day: day(on), From: from, To: from + 300, Person: o.id[who], Anyway: true}))(t), o.id[who], on)
	}
	mine, his, early, hers := add("tom", "2027-01-21", 720), add("ali", "2027-01-22", 720), add("ali", "2027-01-20", 480), add("mia", "2027-01-23", 720)
	late := add("tom", "2027-01-19", 1080)
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	must(mia.KeepTimes("", []shiftplan.Block{{Weekday: time.Thursday, To: 1440}}))(t)
	ids := []string{}
	for _, s := range must(tom.Trades(mine.ID))(t).Trades {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{his.ID}) {
		t.Errorf("Mia cannot on Thursdays, and Wednesday morning is too soon after Tuesday night: %v", ids)
	}
	thursdays := must(mia.Shifts(""))(t).Cannot
	must(mia.KeepTimes("", []shiftplan.Block{{Weekday: 2, To: 1440}, {Weekday: 3, To: 1440}, {Weekday: 4, To: 1440}, {Weekday: 5, To: 1440}}))(t)
	if got := must(mia.Trades(hers.ID))(t); len(got.Trades) > 0 || got.Says == nil || got.Says.DE != "Zum Tauschen passt gerade keine Schicht der anderen. An manchen Tagen kannst du nicht. Du kannst deine allen anbieten." {
		t.Errorf("why nothing fits: %+v", got.Says)
	}
	must(mia.KeepTimes("", thursdays))(t)
	if _, _, err := tom.OfferShift(mine.ID, early.ID, false); code(err) != "not-allowed" || !strings.Contains(saysDE(err), "9:00 h Ruhe") {
		t.Errorf("nor by hand: %v", saysDE(err))
	}
	if _, _, err := ali.OfferShift(early.ID, late.ID, false); err != nil {
		t.Errorf("Ali on Tuesday evening, Tom on Wednesday: %v", saysDE(err))
	}
	if _, _, err := tom.OfferShift(mine.ID, hers.ID, false); err != nil {
		t.Errorf("he may ask her all the same, it is hers to say: %v", saysDE(err))
	}
	if l := must(mia.PassShift(mine.ID))(t); !slices.Equal(to(l), []string{"tom"}) {
		t.Errorf("Tom hears of the no: %v", to(l))
	}
	_, letters, err := tom.OfferShift(mine.ID, his.ID, false)
	if err != nil || !slices.Equal(to(letters), []string{"ali"}) || !strings.Contains(letters[0].Body.DE, "Du kommst: Donnerstag, 21.1., 12:00 bis 17:00\ntom kommt dafür: Freitag, 22.1.") {
		t.Fatalf("only Ali is asked: %v %v", letters, err)
	}
	if x := of(must(mia.Plan("", day("2027-01-18")))(t), o.id["tom"], "2027-01-21"); x.Swap != "" {
		t.Error("Mia sees that they want to swap")
	}
	if _, _, err := mia.TakeShift(mine.ID); code(err) != "settled" {
		t.Errorf("Mia takes what was meant for Ali: %v", err)
	}
	waits := func(d *Do) (l []string) {
		for _, a := range must(d.asked())(t) {
			l = append(l, a.Title.DE+", "+a.Who)
		}
		return l
	}
	if l := waits(tom); !slices.Equal(l, []string{"Ob ali deine Schicht am 21.1. mit dir tauscht, ali"}) {
		t.Errorf("Tom waits for Ali: %v", l)
	}
	w := must(ali.Waits())(t)
	if w[0].Title.DE != "tom möchte mit dir tauschen" || w[0].Do.Op != "takeShift" {
		t.Fatalf("Ali's card: %+v", w[0])
	}
	rules := must(o.as("rita").Settings())(t)
	rules.Swaps = "lead"
	must(o.as("rita").KeepSettings(rules))(t)
	if _, letters, err := ali.TakeShift(mine.ID); err != nil || !slices.Equal(to(letters), []string{"lena"}) {
		t.Errorf("Lena decides: %v %v", to(letters), err)
	}
	if w := must(lena.Waits())(t); w[0].Do.Op != "decideShift" || w[0].Title.DE != "tom und ali möchten tauschen" {
		t.Errorf("Lena's card: %+v", w[0])
	}
	if l := append(waits(tom), waits(ali)...); !slices.Contains(l, "Ein Ja dazu, dass du deine Schicht am 21.1. abgibst, lena") || !slices.Contains(l, "Ein Ja dazu, dass du die Schicht am 21.1. übernimmst, lena") {
		t.Errorf("both wait for Lena: %v", l)
	}
	p, letters, err := lena.DecideShift(mine.ID, true)
	if err != nil || of(p, o.id["ali"], "2027-01-21") == nil || of(p, o.id["tom"], "2027-01-22") == nil || of(p, o.id["tom"], "2027-01-21") != nil || !slices.Equal(to(letters), []string{"ali", "tom"}) || len(p.Tell) > 0 {
		t.Errorf("both have the other's, and both know: %v %v %v", to(letters), p.Tell, err)
	}
}

// saysDE is all a fault says in German.
func saysDE(err error) string {
	var f *kf.Fault
	if errors.As(err, &f) {
		return f.Says.De
	}
	return ""
}

// Before a birth other hours hold (sections 4 to 6 MuSchG). The plan keeps
// them by itself and tells who plans no more than she did.
func TestPlanBeforeABirth(t *testing.T) {
	o := newOffice(t)
	o.bakes(t)
	lena, mia, hr := o.as("lena"), o.as("mia"), o.as("rita")
	need := must(lena.Need(""))(t)
	need.Needs = append(need.Needs, Need{From: 480, To: 960, Break: 30, Week: [7]int{1, 1, 1, 1, 1, 1, 0}})
	must(lena.KeepNeed("", need.Needs))(t)
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	early := func(p Plan) (n int) {
		for _, s := range p.Shifts {
			if s.Person == o.id["mia"] && (s.From < 360 || s.Day.Weekday() == time.Sunday) {
				n++
			}
		}
		return n
	}
	week := func(d *Do, on string) Plan { return must(d.Plan("", day(on)))(t) }
	was := early(week(lena, "2027-01-18"))
	if was == 0 {
		t.Fatal("she bakes at four, like everyone")
	}
	must(mia.TellChild(TellChild{Role: "mother", Due: day("2027-03-22")}))(t)

	if n := early(week(lena, "2027-01-18")); n != 0 {
		t.Errorf("%d shifts at four in the plan that is out", n)
	}
	if _, due := minutesOf(must(mia.Days("me", civil.Span{From: day("2027-01-18"), To: day("2027-01-24")}, nil))(t)); due != 0 {
		t.Errorf("she still owes %d minutes for shifts she may not work", due)
	}
	var free Shift
	for _, x := range []string{"2027-01-25", "2027-02-08"} { // the protection begins on 8 February
		p := week(lena, x)
		if n := early(p); n != 0 {
			t.Errorf("%s: the plan puts her down for %d shifts she may not work", x, n)
		}
		for _, l := range p.People {
			if l.ID == o.id["mia"] && (l.Due != 2400 || len(l.Away) > 0) {
				t.Errorf("%s: Lena reads that something is up: %+v", x, l)
			}
		}
		free = *of(p, o.id["tom"], x)
	}
	_, err := lena.MoveShift(ShiftMove{Shift: free.ID, Person: o.id["mia"]})
	if text := saysDE(err); code(err) != "not-allowed" || !strings.Contains(text, "mia kann montags vor 6:00 nicht.") {
		t.Errorf("by hand: %v", text)
	}
	if _, err := hr.MoveShift(ShiftMove{Shift: free.ID, Person: o.id["mia"]}); !strings.Contains(saysDE(err), "nicht") {
		t.Errorf("by hand, for who knows: %v", err)
	}
	yes := true
	must(mia.TellChild(TellChild{LeadKnows: &yes}))(t)
	p := week(lena, "2027-02-08")
	for _, l := range p.People {
		if l.ID == o.id["mia"] && len(l.Away) == 0 {
			t.Error("now Lena may know that she is away")
		}
	}
	if _, err := lena.MoveShift(ShiftMove{Shift: of(week(lena, "2027-01-25"), o.id["tom"], "2027-01-25").ID, Person: o.id["mia"]}); !strings.Contains(saysDE(err), "erwartet ein Kind") {
		t.Errorf("and why: %v", saysDE(err))
	}
	// A Sunday is hers only if she says so herself, and then it stays hers.
	i := slices.IndexFunc(week(lena, "2027-01-18").Shifts, func(s Shift) bool { return s.Day.Weekday() == time.Sunday && s.From == 480 })
	sunday := week(lena, "2027-01-18").Shifts[i]
	if sunday.Person != "" {
		sunday = must(lena.MoveShift(ShiftMove{Shift: sunday.ID, Open: true}))(t).Shifts[i]
	}
	if _, err := lena.MoveShift(ShiftMove{Shift: sunday.ID, Person: o.id["mia"]}); !strings.Contains(saysDE(err), "wenn sie es selbst will") {
		t.Errorf("Lena decides for her: %v", err)
	}
	if _, _, err := mia.TakeShift(sunday.ID); err != nil {
		t.Errorf("she wants to: %v", saysDE(err))
	}
	must(mia.TellChild(TellChild{Due: day("2027-03-24")}))(t)
	if of(week(lena, "2027-01-18"), o.id["mia"], sunday.Day.String()) == nil {
		t.Error("the Sunday she took is gone")
	}
}

// Whatever a lead tries with somebody who told only who looks after people,
// they read what they read of a colleague who said that early mornings and
// Sundays do not work.
func TestALeadCannotTell(t *testing.T) {
	o := newOffice(t)
	lena := o.as("lena")
	must(lena.KeepNeed("", []Need{{From: 240, To: 750, Week: [7]int{0, 1, 1, 1, 1, 1, 1}}, {From: 480, To: 990, Week: [7]int{1, 0, 0, 0, 0, 0, 0}}}))(t)
	must(o.as("mia").TellChild(TellChild{Role: "mother", Due: day("2027-05-24")}))(t)
	own := []shiftplan.Block{{Weekday: 0, To: 1440}}
	for wd := time.Monday; wd <= time.Saturday; wd++ {
		own = append(own, shiftplan.Block{Weekday: wd, To: 360})
	}
	must(o.as("tom").KeepTimes("", own))(t)
	needed := func(on string) Shift {
		p := must(lena.Plan("", day(on)))(t)
		return p.Shifts[slices.IndexFunc(p.Shifts, func(s Shift) bool { return s.Day == day(on) && !s.Extra })]
	}
	draft, sunday, out := needed("2027-01-30"), needed("2027-01-31"), needed("2027-01-23")
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	must(lena.MoveShift(ShiftMove{Shift: out.ID, Open: true}))(t)
	reads := func(name string) string {
		id, l := o.id[name], []string{}
		say := func(v any, err error) { l = append(l, code(err)+" "+saysDE(err)+" "+asJSON(v)) }
		for _, s := range []Shift{draft, sunday, out} {
			for _, x := range must(lena.FindCover(s.ID))(t).People {
				if x.ID == id {
					say(x, nil)
				}
			}
			for _, anyway := range []bool{false, true} {
				_, err := lena.MoveShift(ShiftMove{Shift: s.ID, Person: id, Anyway: anyway})
				say(nil, err)
			}
		}
		_, _, err := lena.AskForCover([]string{out.ID}, []string{id})
		say(nil, err)
		for _, x := range must(lena.Plan("", day("2027-01-25")))(t).People {
			if x.ID == id {
				say(x, nil)
			}
		}
		say(must(lena.Shifts(id))(t), nil)
		say(must(lena.KeepTimes(id, nil))(t), nil) // Lena takes them back, and they stay
		return strings.NewReplacer(name, "X", id, "X").Replace(strings.Join(l, "\n"))
	}
	if m, x := reads("mia"), reads("tom"); m != x || !strings.Contains(m, "X kann samstags vor 6:00 nicht. Könnte von 6:00 bis 14:30.") {
		t.Errorf("Lena can tell them apart.\nMia:\n%s\n\nTom:\n%s", m, x)
	}
}
