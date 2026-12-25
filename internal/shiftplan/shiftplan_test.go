package shiftplan

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

var mon = civil.Must("2027-01-11")

const h = 60

// at is a shift on the day so many days after the Monday, from and to in hours.
func at(day int, from, to float64, who ...string) Shift {
	s := Shift{Day: mon.Add(day), From: int(from * h), To: int(to * h)}
	s.ID = fmt.Sprintf("%s/%d-%d", s.Day, s.From, s.To)
	if len(who) > 0 {
		s.Person, s.Hand = who[0], true
	}
	return s
}

func worker(id string, hours, days int) Person {
	p := Person{ID: id, Title: "Verkäuferin", Limits: law.LimitsOf(false), Week: law.Even(hours*h, days), Due: map[civil.Date]int{}, Away: map[civil.Date]bool{}, Begin: -1}
	for w := -2; w < 5; w++ {
		p.Due[mon.Add(7*w)] = hours * h
	}
	return p
}

// The law, one line each: what a shift would break, for whom, beside what.
func TestCheck(t *testing.T) {
	young := func(p *Person) { p.Limits = law.LimitsOf(true) }
	week := func(from, to float64, days ...int) (out []Shift) {
		for _, d := range days {
			out = append(out, at(d, from, to, "p"))
		}
		return out
	}
	before := func(told bool, l ...Block) func(*Person) {
		return func(p *Person) { p.Limits, p.Cannot = p.Limits.BeforeBirth(told), l }
	}
	all := []Shift{} // the hours of every week of the month
	for w := -2; w < 3; w++ {
		all = append(all, week(8, 16.5, 7*w, 7*w+1, 7*w+2, 7*w+3, 7*w+4)...)
	}
	for _, c := range []struct {
		name string
		set  func(*Person)
		have []Shift
		s    Shift
		want []Reason
	}{
		{"a plain day", nil, nil, at(0, 8, 16.5), nil},
		{"eleven hours of rest", nil, []Shift{at(0, 12, 21, "p")}, at(1, 8, 12), nil},
		{"ten and a half do not do", nil, []Shift{at(0, 12, 21.5, "p")}, at(1, 8, 12), []Reason{Rest}},
		{"nor before the shift after", nil, []Shift{at(1, 6, 12, "p")}, at(0, 14, 20), []Reason{Rest}},
		{"a night ends on the next day", nil, []Shift{at(0, 22, 30, "p")}, at(1, 16, 20), []Reason{Rest}},
		{"ten hours with the break taken off", nil, nil, at(0, 8, 18.75), nil},
		{"and not a minute more", nil, nil, at(0, 8, 19), []Reason{Long}},
		{"one shift a day", nil, []Shift{at(0, 6, 9, "p")}, at(0, 12, 15), []Reason{Taken}},
		{"six days in a row", nil, week(8, 14, -1, 0, 1, 2, 3), at(4, 8, 12), nil},
		{"not seven", nil, week(8, 14, -1, 0, 1, 2, 3, 4), at(5, 8, 12), []Reason{Row}},
		{"48 hours a week", nil, week(8, 18.75, 0, 1, 2, 3), at(4, 8, 17), []Reason{Week, OverTime}},
		{"37 Sundays a year and no more", func(p *Person) { p.Sundays = 37 }, nil, at(6, 8, 12), []Reason{Sundays}},
		{"away", func(p *Person) { p.Away[mon] = true }, nil, at(0, 8, 12), []Reason{Away}},
		{"a night into a day away", func(p *Person) { p.Away[mon.Add(1)] = true }, nil, at(0, 22, 30), []Reason{Away}},
		{"not after two on Mondays", func(p *Person) { p.Cannot = []Block{{Weekday: time.Monday, From: 14 * h, To: 24 * h}} }, nil, at(0, 9, 14.5), []Reason{Cannot}},
		{"until two is fine", func(p *Person) { p.Cannot = []Block{{Weekday: time.Monday, From: 14 * h, To: 24 * h}} }, nil, at(0, 9, 14), nil},
		{"Tuesday morning blocks the night before", func(p *Person) { p.Cannot = []Block{{Weekday: time.Tuesday, From: 0, To: 8 * h}} }, nil, at(0, 22, 30), []Reason{Cannot}},
		{"more than agreed", nil, week(8, 16.5, 0, 1, 2, 3, 4), at(5, 8, 13), []Reason{OverTime}},
		{"under 18: eight hours", young, nil, at(0, 8, 17.25), []Reason{Long}},
		{"under 18: twelve hours of rest", young, []Shift{at(0, 12, 20, "p")}, at(1, 7, 12), []Reason{Rest}},
		{"under 18: not before six", young, nil, at(0, 5, 11), []Reason{Time}},
		{"under 18: not after eight", young, nil, at(0, 15, 20.5), []Reason{Time}},
		{"under 18: no Sundays", young, nil, at(6, 8, 12), []Reason{Sunday}},
		{"under 18: five days", young, week(8, 12, 0, 1, 2, 3, 4), at(5, 8, 12), []Reason{Days}},
		{"not on this one day", func(p *Person) { p.Cannot = []Block{{Day: mon.Add(2), To: 24 * h}} }, nil, at(2, 8, 12), []Reason{Cannot}},
		{"but in the week after", func(p *Person) { p.Cannot = []Block{{Day: mon.Add(2), To: 24 * h}} }, nil, at(9, 8, 12), nil},
		{"the night before that day", func(p *Person) { p.Cannot = []Block{{Day: mon.Add(2), To: 8 * h}} }, nil, at(1, 22, 30), []Reason{Cannot}},
		{"before a birth, and it is known", before(true), nil, at(0, 4, 12), []Reason{Birth}},
		{"not known: no more than that", before(false), nil, at(0, 4, 12), []Reason{Quiet}},
		{"not known: one reason, the one everybody can have", before(false, Block{Weekday: time.Monday, To: 6 * h, Firm: true}), nil, at(0, 4, 12), []Reason{Cannot}},
		{"before a birth: no more hours than agreed in the month", before(true), all, at(5, 8, 13), []Reason{Birth}},
		{"but more in a week that others make up for", before(true), week(8, 16.5, 0, 1, 2, 3, 4), at(5, 8, 13), []Reason{OverTime}},
	} {
		p := worker("p", 40, 5)
		if c.set != nil {
			c.set(&p)
		}
		got := []Reason{}
		for _, x := range New([]Person{p}, c.have).Check("p", c.s) {
			got = append(got, x.Reason)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		title, skill string
		can          bool
	}{{"Konditor", "Konditorin", true}, {"Bäckermeisterin", "Bäcker", true}, {"Koch", "Köchin", true}, {"Kaufmann im Einzelhandel", "Kauffrau im Einzelhandel", true}, {"Verkäufer (m/w/d)", "Verkäuferin", true}, {"Bäcker", "Konditorin", false}, {"", "", true}} {
		if Can(c.title, c.skill) != c.can {
			t.Errorf("%s as %s: %v", c.title, c.skill, !c.can)
		}
	}
}

// shop is a week of Monday to Saturday with an early and a late shift.
func shop(week int, early, late int) (out []Shift) {
	for d := range 6 {
		for i := range early + late {
			s := at(7*week+d, 6.5, 13)
			if i >= early {
				s = at(7*week+d, 12.5, 19.5)
			}
			s.ID += fmt.Sprint("#", i)
			out = append(out, s)
		}
	}
	return out
}

func who(l []Shift, p string) (n, saturdays, late int) {
	for _, s := range l {
		if s.Person == p {
			n += s.Minutes(false)
			if s.Day.Weekday() == time.Saturday {
				saturdays++
			}
			if s.From > 12*h {
				late++
			}
		}
	}
	return n, saturdays, late
}

// Four weeks of a shop that takes 114 hours a week from people with 108:
// everything filled, the six hours more spread, everyone near their hours,
// Saturdays and late shifts shared.
func TestFillIsFair(t *testing.T) {
	team := New([]Person{worker("a", 30, 5), worker("b", 30, 5), worker("c", 30, 5), worker("d", 18, 3)}, nil)
	all := []Shift{}
	for w := range 4 {
		all = append(all, team.Fill(mon.Add(7*w), shop(w, 1, 2), false)...)
	}
	for _, s := range all {
		if s.Person == "" || s.Why == "" {
			t.Errorf("%s is open, or nobody knows why: %+v", s.ID, s)
		}
	}
	for _, p := range []string{"a", "b", "c", "d"} {
		n, sat, late := who(all, p)
		due := 4 * team.byID[p].Due[mon]
		if n < due-8*h || n > due+8*h {
			t.Errorf("%s: %d hours for %d", p, n/h, due/h)
		}
		if sat < 2 || sat > 4 {
			t.Errorf("%s: %d of 12 Saturday shifts", p, sat)
		}
		if late == 0 {
			t.Errorf("%s: never late", p)
		}
	}
}

func TestFillKeepsAndFinds(t *testing.T) {
	// b is the only one who can Monday late. The first look gives b the early
	// shift that a could take as well only if nothing is moved.
	a, b := worker("a", 20, 5), worker("b", 20, 5)
	a.Cannot = []Block{{Weekday: time.Monday, From: 13 * h, To: 24 * h}}
	hand := at(1, 6.5, 13, "a")
	open := at(2, 6.5, 13)
	open.Hand = true // left open on purpose
	got := New([]Person{a, b}, nil).Fill(mon, []Shift{at(0, 6.5, 13), at(0, 12.5, 19.5), hand, open}, false)
	if got[0].Person != "a" || got[1].Person != "b" || got[1].Why != Only || got[2].Person != "a" || got[3].Person != "" {
		t.Errorf("%+v", got)
	}
	// Whoever has hours left gets them, beside the others.
	got = New([]Person{worker("a", 20, 5), worker("b", 20, 5)}, nil).Fill(mon, []Shift{at(0, 8, 14), at(1, 8, 14), at(2, 8, 14)}, true)
	na, _, _ := who(got, "a")
	nb, _, _ := who(got, "b")
	if len(got) != 6 || na != 18*h || nb != 18*h {
		t.Errorf("%d shifts, a %d, b %d minutes", len(got), na, nb)
	}
	// But only what brings them nearer to it over the weeks, never a long week on
	// top of a long one, and as far over as short is no nearer.
	for hours, want := range map[int][]int{21: {24, 16, 24}, 20: {16, 24, 16}} {
		team := New([]Person{worker("a", hours, 5), worker("b", hours, 5)}, nil)
		for w, n := range want {
			week := []Shift{at(7*w, 8, 16.5), at(7*w+1, 8, 16.5), at(7*w+2, 8, 16.5)}
			for i := range week {
				week[i].Break = 30
			}
			team.Fill(mon.Add(7*w), week, true)
			if a, b := team.Planned("a", mon.Add(7*w)), team.Planned("b", mon.Add(7*w)); a != n*h || b != n*h {
				t.Errorf("%d hours agreed, week %d: a %d, b %d minutes", hours, w, a, b)
			}
		}
		if even, ok := team.Even("a", mon); hours == 21 && even != mon.Add(7) || !ok {
			t.Errorf("%d hours agreed: even by %s, %v", hours, even, ok)
		}
	}
	if _, ok := New([]Person{worker("a", 20, 5)}, []Shift{at(0, 8, 16)}).Even("a", mon); ok {
		t.Error("a week nobody wrote evens out nothing")
	}
	// A gap is filled by moving somebody: c alone knows cakes and stood in the shop.
	c := worker("c", 8, 1)
	c.Title = "Konditorin"
	cake := at(0, 8, 14)
	cake.Skill = "Konditor"
	team := New([]Person{worker("b", 8, 1), c}, nil)
	plain := at(0, 8, 14)
	plain.ID = "plain"
	out := []Shift{plain, cake}
	team.give(&out[0], 1)
	team.shuffle(out, 1, map[int]bool{}, 4)
	if out[0].Person != "b" || out[1].Person != "c" {
		t.Errorf("%+v", out)
	}
}

// Whoever is new is never alone in a shift: with two of them, two of them are
// no company either, and nobody leaves them alone to fill a gap.
func TestFillLeavesNobodyAlone(t *testing.T) {
	people := []Person{worker("a", 30, 5), worker("b", 30, 5), worker("n", 30, 5), worker("o", 30, 5)}
	people[2].Paired, people[3].Paired = true, true
	team := New(people, nil)
	all := []Shift{}
	for w := range 4 {
		all = append(all, team.Fill(mon.Add(7*w), shop(w, 1, 2), true)...)
	}
	with := 0
	for _, s := range all {
		if s.Person != "n" && s.Person != "o" {
			continue
		}
		with++
		for at := s.From; at < s.To; at += 30 {
			if !slices.ContainsFunc(all, func(x Shift) bool {
				return x.Day == s.Day && (x.Person == "a" || x.Person == "b") && x.From <= at && x.To > at
			}) {
				t.Fatalf("%s is alone at %d on %s", s.Person, at/60, s.Day)
			}
		}
	}
	if with < 20 {
		t.Errorf("only %d shifts for the new ones", with)
	}
	early := at(28, 6, 14)
	if hits := team.Check("n", early); len(hits) != 1 || hits[0].Reason != Alone {
		t.Errorf("alone from six to two: %+v", hits)
	}
	team.Put(at(28, 5, 10, "a"))
	if hits := team.Check("n", early); len(hits) != 1 {
		t.Errorf("alone from ten to two: %+v", hits)
	}
	team.Put(at(28, 9.5, 18, "b"))
	if hits := team.Check("n", early); len(hits) != 0 {
		t.Errorf("one after the other is there: %+v", hits)
	}
}

func TestCover(t *testing.T) {
	a, b, c := worker("a", 30, 5), worker("b", 30, 5), worker("c", 30, 5)
	c.Away[mon] = true
	team := New([]Person{a, b, c}, []Shift{at(1, 8, 14, "a"), at(2, 8, 14, "a"), at(3, 8, 14, "a"), at(4, 8, 14, "a"), at(5, 8, 14, "a"), at(1, 8, 14, "b")})
	got := team.Cover(at(0, 8, 14))
	if got[0].Person != "b" || !got[0].Free() || got[0].Over != 0 || got[1].Person != "a" || !got[1].Free() || got[1].Over != 6*h || got[2].Free() || got[2].Hits[0].Reason != Away {
		t.Errorf("%+v", got)
	}

	// Nobody can at four: the time closest to it at which somebody could.
	a.Cannot, a.Due[mon] = []Block{{Weekday: time.Monday, To: 6 * h}}, 60*h
	early := at(0, 4, 12.5)
	if s, ok := New([]Person{a, b}, nil).Near("a", early); !ok || s.From != 6*h || s.To != 870 {
		t.Errorf("%+v, %v", s, ok)
	}
	if s, ok := New([]Person{c}, nil).Near("c", early); ok {
		t.Errorf("away, and yet %+v", s)
	}
	mum := worker("m", 40, 5)
	mum.Limits = mum.Limits.BeforeBirth(false)
	if s, ok := New([]Person{mum}, nil).Near("m", at(0, 7, 17)); !ok || s.From != 7*h || s.To != 16*h {
		t.Errorf("a day that is too long: %+v, %v", s, ok)
	}

	// Or somebody comes over from another shift: one beside the need first,
	// else one that a third can take.
	b.Title = "Konditorin"
	open, cake, plain := at(0, 4, 12.5), at(0, 6, 14.5, "b"), at(0, 8, 14, "a")
	open.Skill, plain.Extra = "Konditor", true
	d := worker("d", 30, 5)
	team = New([]Person{a, b, c, d}, []Shift{cake, plain})
	if who, from, fill, ok := team.Step(open); !ok || who != "b" || from.ID != cake.ID || fill != "d" {
		t.Errorf("%s from %+v, %q instead, %v", who, from, fill, ok)
	}
	open.Skill, a.Cannot = "", nil
	team = New([]Person{a, b, c}, []Shift{cake, plain})
	if who, from, fill, ok := team.Step(open); !ok || who != "a" || from.ID != plain.ID || fill != "" || team.Planned("a", mon) != 6*h || team.Planned("b", mon) != 8*h {
		t.Errorf("%s from %+v, %q instead, %v", who, from, fill, ok)
	}
}

// Thirty people, four weeks, two shifts a day: the same plan each time, and
// before anybody notices.
func TestFillIsQuickAndTheSame(t *testing.T) {
	run := func() []Shift {
		people := []Person{}
		for i := range 30 {
			people = append(people, worker(fmt.Sprintf("p%02d", i), 20+i%3*10, 5))
		}
		team, all := New(people, nil), []Shift{}
		for w := range 4 {
			all = append(all, team.Fill(mon.Add(7*w), shop(w, 10, 12), true)...)
		}
		return all
	}
	from := time.Now()
	first := run()
	if took := time.Since(from); took > 700*time.Millisecond {
		t.Errorf("took %v", took)
	} else {
		t.Log(took, len(first), "shifts")
	}
	if !reflect.DeepEqual(first, run()) {
		t.Error("a second run gave another plan")
	}
}

func TestSpread(t *testing.T) {
	for _, c := range []struct {
		due     int
		minutes []int
		want    []int
	}{
		{40 * h, []int{8 * h, 8 * h, 8 * h, 8 * h, 8 * h}, []int{8 * h, 8 * h, 8 * h, 8 * h, 8 * h}},
		{30 * h, []int{360, 360, 390, 390, 390}, []int{342, 343, 372, 371, 372}}, // the sum stays to the minute
		{24 * h, []int{480, 480, 480, 480}, []int{360, 360, 360, 360}},           // a holiday in the week, four shifts all the same
		{0, []int{300}, []int{0}},
		{500, nil, []int{}},
	} {
		got := Spread(c.due, c.minutes)
		sum := 0
		for _, n := range got {
			sum += n
		}
		if !slices.Equal(got, c.want) || len(got) > 0 && sum != c.due {
			t.Errorf("%d over %v: %v, want %v", c.due, c.minutes, got, c.want)
		}
	}
	if by := NoticeBy(mon, law.NoticeDays); by != civil.Must("2027-01-06") {
		t.Errorf("for a Monday told by %s, not Wednesday", by)
	}
}

func TestLearn(t *testing.T) {
	told := []Told{}
	for w := range 5 {
		for d := range 5 {
			day := mon.Add(7*w + d)
			told = append(told, Told{"lena", "", day, 4*h + 10*(w%3), 12*h + 30, 30}, Told{"tom", "Bäcker", day, 4 * h, 12*h + 35, 30}, Told{"mia", "Konditorin", day, 5*h + 5, 13*h + 25, 30})
			if d < 3 && w > 0 { // away in one week: still the usual number
				told = append(told, Told{"ali", "Bäcker", day, 4*h + 5, 12*h + 40, 35})
			}
		}
	}
	got := Learn(told)
	want := []Need{{From: 4 * h, To: 12*h + 30, Break: 30, Week: [7]int{0, 3, 3, 3, 2, 2, 0}}, {From: 5 * h, To: 13*h + 30, Break: 30, Skill: "Konditorin", Week: [7]int{0, 1, 1, 1, 1, 1, 0}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}
