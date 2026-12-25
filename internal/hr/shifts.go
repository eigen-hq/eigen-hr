package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/shiftplan"
)

// Need is a kind of shift of a team and how many people it takes.
type Need struct {
	ID    string `json:"id,omitempty" jsonschema:"left out for a new one"`
	From  int    `json:"from" jsonschema:"minutes from midnight: 6:30 is 390"`
	To    int    `json:"to" jsonschema:"minutes from midnight; past midnight more than 1440"`
	Break int    `json:"break,omitempty" jsonschema:"minutes of break in it, at least what the law asks for; left out: that"`
	Skill string `json:"skill,omitempty" jsonschema:"the job title it takes, such as Konditorin, only where not everybody can do it"`
	Week  [7]int `json:"week" jsonschema:"how many people on each weekday, seven numbers beginning with Sunday"`
	// Days are other numbers on single days, such as Christmas Eve. On a
	// public holiday nobody is needed unless a number stands here.
	Days map[string]int `json:"days,omitempty" jsonschema:"other numbers on single days, by date. On public holidays nobody is needed unless one stands here"`
}

// Shift is one shift of the plan as the asker may see it.
type Shift struct {
	ID      string     `json:"id"`
	Team    string     `json:"team"`
	Day     civil.Date `json:"day"`
	From    int        `json:"from"`
	To      int        `json:"to"`
	Break   int        `json:"break"`
	Skill   string     `json:"skill,omitempty"`
	Person  string     `json:"person,omitempty"` // empty: open
	Name    string     `json:"name,omitempty"`
	Hand    bool       `json:"hand,omitempty"`    // a person decided this
	Extra   bool       `json:"extra,omitempty"`   // beside the need, for someone's hours
	Offered bool       `json:"offered,omitempty"` // who has it would like to give it away
	Swap    string     `json:"swap,omitempty" jsonschema:"the colleague's shift they would take for this one, who has not said yes yet"`
	// For who plans, and nobody else; one's own wish one sees as well.
	Why    *Text    `json:"why,omitempty"`    // why this person, or why nobody
	Was    []string `json:"was,omitempty"`    // whose it was, who is away now
	Wish   string   `json:"wish,omitempty"`   // who would take it and waits for a yes
	Asked  int      `json:"asked,omitempty"`  // how many were asked to step in
	Cannot int      `json:"cannot,omitempty"` // how many of them cannot

	why  string
	gone bool
	// askedAt is when people were asked last.
	askedAt string
}

// vacant holds for a shift that was only there for the hours of somebody who
// is away now: nobody is missing.
func (s Shift) vacant() bool { return s.Extra && s.Person == "" }

const shiftCols = `id, team, day, begins, ends, brk, skill, person, was, hand, extra, gone, why, offered, wish, asked, swap`

func scanShift(r scanner) (s Shift, err error) {
	return s, r.Scan(&s.ID, &s.Team, &s.Day, &s.From, &s.To, &s.Break, &s.Skill, &s.Person, js[[]string]{&s.Was}, &s.Hand, &s.Extra, &s.gone, &s.why, &s.Offered, &s.Wish, &s.askedAt, &s.Swap)
}

func (d *Do) saveShift(s Shift) error {
	was := "[]"
	if len(s.Was) > 0 {
		was = asJSON(s.Was)
	}
	return d.exec(`INSERT INTO shifts (`+shiftCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET day = excluded.day, begins = excluded.begins, ends = excluded.ends, brk = excluded.brk, skill = excluded.skill, person = excluded.person, was = excluded.was, hand = excluded.hand,
		extra = excluded.extra, gone = excluded.gone, why = excluded.why, offered = excluded.offered, wish = excluded.wish, asked = excluded.asked, swap = excluded.swap`,
		s.ID, s.Team, s.Day, s.From, s.To, s.Break, s.Skill, s.Person, was, s.Hand, s.Extra, s.gone, s.why, s.Offered, s.Wish, s.askedAt, s.Swap)
}

// outWeek is a week that is out.
type outWeek struct {
	Monday, Since civil.Date
	At            string
}

// toldWeek is what someone was told of a week, and the hours due for it.
type toldWeek struct {
	Person        string
	Monday, Since civil.Date
	Due           int
	Said          []string
}

const toldCols = `person, monday, since, due, said`

func scanTold(r scanner) (p toldWeek, err error) {
	return p, r.Scan(&p.Person, &p.Monday, &p.Since, &p.Due, js[[]string]{&p.Said})
}

func (s Shift) said() string { return fmt.Sprintf("%s %d-%d", s.Day, s.From, s.To) }

// planWeeks is how far ahead a plan is written.
const planWeeks = 8

// crew is a team with all its plan is made of: read once, worked out in one go.
type crew struct {
	*Do
	team   string
	set    Settings
	free   map[civil.Date]float64
	people []Person
	jobs   map[string]law.Job
	kind   map[string]string // of contract
	away   map[string][]Absence
	hushed map[string]bool  // the ones who plans does not know of yet, by absence
	births map[string]Child // who expects a child
	cannot map[string][]shiftplan.Block
	paired map[string]bool // who is never alone in a shift
	begin  map[string]int  // when their day usually begins
	sunday map[string]int  // Sundays worked in the last 52 weeks
	needs  []Need
	rows   []Shift
	asked  map[string][]ask // by shift
	out    map[civil.Date]outWeek
	told   map[string]toldWeek // by person and Monday
	put    *shiftplan.Team     // everybody with their shifts, up to the weeks worked out so far
	drafts map[civil.Date][]Shift
}

// each reads rows and hands them on one by one.
func each[T any](d *Do, scan func(scanner) (T, error), f func(T), q string, args ...any) error {
	l, err := list(d, scan, q, args...)
	for _, v := range l {
		f(v)
	}
	return err
}

type pair[T any] struct {
	id string
	v  T
}

func scanPair[T any](r scanner) (p pair[T], err error) { return p, r.Scan(&p.id, &p.v) }

func scanTimes(r scanner) (p pair[[]shiftplan.Block], err error) {
	return p, r.Scan(&p.id, js[[]shiftplan.Block]{&p.v})
}

func (d *Do) crew(team string) (r *crew, err error) {
	r = &crew{Do: d, team: team, jobs: map[string]law.Job{}, kind: map[string]string{}, away: map[string][]Absence{}, cannot: map[string][]shiftplan.Block{}, paired: map[string]bool{}, begin: map[string]int{}, sunday: map[string]int{},
		out: map[civil.Date]outWeek{}, told: map[string]toldWeek{}, drafts: map[civil.Date][]Shift{}, asked: map[string][]ask{}, hushed: map[string]bool{}, births: map[string]Child{}}
	today := d.today()
	from := today.Monday().Add(-28)
	if r.set, err = d.Settings(); err != nil {
		return r, err
	}
	if r.free, _, err = d.freeDays(); err != nil {
		return r, err
	}
	const in = ` IN (SELECT id FROM people WHERE team = ?)`
	if r.people, err = list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE team = ? AND start <> '' AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, team, from); err != nil {
		return r, err
	}
	for _, p := range r.people {
		r.jobs[p.ID] = law.Job{Start: p.Start, End: p.End, Birth: p.Born}
	}
	if err := each(d, scanTerms, func(t Terms) {
		if j, ok := r.jobs[t.Person]; ok {
			j.Terms = append(j.Terms, law.Terms{From: t.Since, Pattern: t.Week, LeaveDays: t.Leave})
			if r.jobs[t.Person] = j; !t.Since.After(today) || r.kind[t.Person] == "" {
				r.kind[t.Person] = t.Kind
			}
		}
	}, `SELECT `+termsCols+` FROM terms WHERE person`+in+` ORDER BY person, since`, team); err != nil {
		return r, err
	}
	if err := each(d, scanAbsence, func(a Absence) { r.away[a.Person] = append(r.away[a.Person], a) },
		`SELECT `+absenceCols+` FROM absences WHERE state = 'yes' AND (last = '' OR last >= ?) AND person`+in, from, team); err != nil {
		return r, err
	}
	if d.asIf != nil {
		r.away[d.asIf.Person] = append(r.away[d.asIf.Person], *d.asIf)
	}
	if err := each(d, text, func(id string) { r.hushed[id] = true }, `SELECT id FROM absences WHERE `+hushed+` AND person`+in, today, team); err != nil {
		return r, err
	}
	if err := each(d, scanChild, func(c Child) { r.births[c.Person] = c }, `SELECT `+childCols+` FROM children WHERE role = 'mother' AND born = '' AND lost = '' AND person`+in, team); err != nil {
		return r, err
	}
	if err := each(d, scanTimes, func(p pair[[]shiftplan.Block]) { r.cannot[p.id] = ahead(p.v, today) },
		`SELECT person, times FROM cannot WHERE person`+in, team); err != nil {
		return r, err
	}
	if err := each(d, text, func(id string) { r.paired[id] = true }, `SELECT person FROM cannot WHERE paired = 1 AND person`+in, team); err != nil {
		return r, err
	}
	begins := map[string][]int{}
	if err := each(d, scanPair[int], func(p pair[int]) { begins[p.id] = append(begins[p.id], p.v) },
		`SELECT person, json_extract(work, '$[0].from') FROM days WHERE confirmed <> '' AND work <> '[]' AND day >= ? AND person`+in, today.Add(-56), team); err != nil {
		return r, err
	}
	for id, l := range begins {
		slices.Sort(l)
		r.begin[id] = l[len(l)/2]
	}
	if err := each(d, scanPair[int], func(p pair[int]) { r.sunday[p.id] = p.v },
		`SELECT person, count(*) FROM days WHERE work <> '[]' AND strftime('%w', day) = '0' AND day >= ? AND person`+in+` GROUP BY person`, today.Add(-364), team); err != nil {
		return r, err
	}
	if r.needs, err = d.needs(team); err != nil {
		return r, err
	}
	if r.rows, err = list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE team = ? AND day >= ? ORDER BY day, begins, ends, id`, team, from); err != nil {
		return r, err
	}
	if err := each(d, func(r scanner) (w outWeek, err error) { return w, r.Scan(&w.Monday, &w.Since, &w.At) }, func(w outWeek) { r.out[w.Monday] = w },
		`SELECT monday, since, at FROM plans WHERE team = ? AND monday >= ?`, team, from); err != nil {
		return r, err
	}
	if err := each(d, scanTold, func(p toldWeek) { r.told[p.Person+p.Monday.String()] = p }, `SELECT `+toldCols+` FROM planned WHERE monday >= ? AND person`+in, from, team); err != nil {
		return r, err
	}
	if err := each(d, scanAsk, func(a ask) { r.asked[a.shift] = append(r.asked[a.shift], a) }, `SELECT shift, person, at, no FROM x_asks WHERE shift IN (SELECT id FROM shifts WHERE team = ? AND day >= ?)`, team, today); err != nil {
		return r, err
	}
	for id := range r.births {
		if !r.knows(id) {
			r.cannot[id] = append(slices.Clone(r.cannot[id]), r.early()...)
		}
	}
	r.write(today.Monday().Add(7 * (planWeeks - 1)))
	return r, nil
}

// knows says whether the asker knows that somebody expects a child.
func (r *crew) knows(id string) bool {
	return r.births[id].LeadKnows || r.By.HR || r.By.ID == id
}

// early are the times of the team's shifts nobody may work before a birth, as
// times somebody cannot work. Who plans and does not know why reads the same
// of her as of everybody who said that mornings do not work.
func (r *crew) early() (out []shiftplan.Block) {
	l := law.Limits{Day: 1440, End: 2 * 1440}.BeforeBirth(false)
	for _, wd := range []time.Weekday{1, 2, 3, 4, 5, 6, 0} {
		block := func(from, to int, needed func(Need) bool) {
			if slices.ContainsFunc(r.needs, func(n Need) bool { return n.Week[wd] > 0 && needed(n) }) ||
				slices.ContainsFunc(r.rows, func(s Shift) bool { return s.Day.Weekday() == wd && needed(Need{From: s.From, To: s.To}) }) {
				out = append(out, shiftplan.Block{Weekday: wd, From: from, To: to, Firm: true})
			}
		}
		if wd == time.Sunday { // only if she wants to, and that she says herself
			block(0, 1440, func(Need) bool { return true })
			continue
		}
		block(0, l.Begin, func(n Need) bool { return n.From < l.Begin })
		block(l.End, 1440, func(n Need) bool { return n.To > l.End })
	}
	return out
}

// ahead leaves out the single days that are over.
func ahead(l []shiftplan.Block, today civil.Date) []shiftplan.Block {
	return slices.DeleteFunc(slices.Clone(l), func(b shiftplan.Block) bool { return !b.Day.IsZero() && b.Day.Before(today) })
}

func (d *Do) needs(team string) ([]Need, error) {
	return list(d, func(r scanner) (n Need, err error) {
		return n, r.Scan(&n.ID, &n.From, &n.To, &n.Break, &n.Skill, js[[7]int]{&n.Week}, js[map[string]int]{&n.Days})
	}, `SELECT id, begins, ends, brk, skill, week, days FROM needs WHERE team = ? ORDER BY begins, ends, id`, team)
}

func (r *crew) who(id string) (Person, bool) {
	i := slices.IndexFunc(r.people, func(p Person) bool { return p.ID == id })
	if i < 0 {
		return Person{}, false
	}
	return r.people[i], true
}

// off says whether someone is not there on a day: away, or outside the job.
// Half a day off counts, as a shift needs a whole one. How long an open
// sickness lasts nobody knows; it counts for today and tomorrow.
func (r *crew) off(p Person, day civil.Date, half bool) bool {
	if day.Before(p.Start) || !p.End.IsZero() && day.After(p.End) {
		return true
	}
	return slices.ContainsFunc(r.away[p.ID], func(a Absence) bool {
		s := a.span(r.today())
		if a.Last.IsZero() {
			s.To = s.To.Add(1)
		}
		return s.Has(day) && (half || !a.Half)
	})
}

// quiet says that someone is off on a day and who plans does not know of it
// yet: nothing they see may tell them.
func (r *crew) quiet(p Person, day civil.Date) bool {
	hidden := false
	for _, a := range r.away[p.ID] {
		if a.span(r.today()).Has(day) {
			if !r.hushed[a.ID] {
				return false
			}
			hidden = true
		}
	}
	return hidden
}

// owed is what the contract asks of a day when no plan is out: the same as
// Days counts, over all of the team at once.
func (r *crew) owed(p Person, day civil.Date) int {
	n := r.jobs[p.ID].Due(p.state(r.set), day)
	n -= int(float64(n) * r.free[day])
	full := n
	for _, a := range r.away[p.ID] {
		switch {
		case !a.span(r.today()).Has(day) || a.Kind == "comp":
		case a.Half:
			n -= full / 2
		default:
			n = 0
		}
	}
	return max(0, n)
}

// holiday is the public holiday where the team works.
func (r *crew) holiday(day civil.Date) string {
	if len(r.people) == 0 {
		return ""
	}
	return civil.Holiday(r.people[0].state(r.set), day)
}

// since is the first day a plan for this week may still say something about.
func (r *crew) since(mon civil.Date) civil.Date {
	if w, ok := r.out[mon]; ok {
		return w.Since
	}
	return civil.Max(mon, r.today().Add(1))
}

// write puts the people and what is out before the planner and has it write
// the weeks that are not, one after the other up to one.
func (r *crew) write(to civil.Date) {
	today := r.today()
	this := today.Monday()
	last := this.Add(7 * planWeeks)
	have, done, enough := []shiftplan.Shift{}, map[string]int{}, map[string]map[civil.Date]bool{}
	for _, s := range r.rows {
		mon := s.Day.Monday()
		if s.gone {
			if enough[s.Person] == nil {
				enough[s.Person] = map[civil.Date]bool{}
			}
			enough[s.Person][mon] = true
		}
		if _, ok := r.out[mon]; !ok {
			continue
		}
		have = append(have, r.plan(s))
		// Who was away has their hours for it.
		for _, id := range append([]string{s.Person}, s.Was...) {
			if s.Day.Before(this) && (id == s.Person || !r.inLieu(id, s.Day)) {
				done[id] += s.minutes(r.jobs[id].MinorOn(s.Day))
			}
		}
	}
	people := []shiftplan.Person{}
	for _, p := range r.people {
		j := r.jobs[p.ID]
		x := shiftplan.Person{ID: p.ID, Title: p.Title, Limits: law.LimitsOf(j.MinorOn(today)), Away: map[civil.Date]bool{}, Quiet: map[civil.Date]bool{}, Cannot: r.cannot[p.ID], Due: map[civil.Date]int{}, Begin: -1, Sundays: r.sunday[p.ID], Strict: r.kind[p.ID] == "mini", Enough: enough[p.ID], Paired: r.paired[p.ID]}
		if t, ok := j.At(civil.Max(today, p.Start)); ok {
			x.Week = t.Pattern
		}
		if r.kind[p.ID] == "student" {
			x.Limits.Week = law.StudentWeek
		}
		if _, ok := r.births[p.ID]; ok {
			// Not beyond the hours agreed either (section 4 (1) MuSchG).
			x.Limits, x.Strict = x.Limits.BeforeBirth(r.knows(p.ID)), true
		}
		if b, ok := r.begin[p.ID]; ok {
			x.Begin = b
		}
		for day := today; day.Before(last); day = day.Add(1) {
			x.Quiet[day] = r.quiet(p, day)
			x.Away[day] = !x.Quiet[day] && r.off(p, day, true)
		}
		for mon := this.Add(-28); mon.Before(last); mon = mon.Add(7) {
			x.Due[mon] = r.wants(p, mon)
			if _, ok := r.told[p.ID+mon.String()]; ok && mon.Before(this) {
				x.Carry += x.Due[mon]
			}
		}
		x.Carry = max(-480, min(480, x.Carry-done[p.ID]))
		people = append(people, x)
	}
	r.put = shiftplan.New(people, have)
	for mon := this; !mon.After(to); mon = mon.Add(7) {
		if _, ok := r.out[mon]; !ok {
			r.draft(mon)
		}
	}
}

// due is what a week asks of someone: as it was when the plan went out, or as
// the contract has it now.
func (r *crew) due(p Person, mon civil.Date) (n int) {
	if t, ok := r.told[p.ID+mon.String()]; ok {
		return t.Due
	}
	for day := r.since(mon); day.Monday() == mon; day = day.Add(1) {
		n += r.owed(p, day)
	}
	return n
}

// wants is what a week may plan for someone: what is due, less the days they
// take off for their extra hours. The account counts those as due and goes
// down; a plan that made up for them on other days would undo that.
func (r *crew) wants(p Person, mon civil.Date) int {
	n, day := r.due(p, mon), r.since(mon)
	if t, ok := r.told[p.ID+mon.String()]; ok {
		day = t.Since
	}
	for ; day.Monday() == mon; day = day.Add(1) {
		if r.inLieu(p.ID, day) {
			n -= r.owed(p, day)
		}
	}
	return max(0, n)
}

// inLieu says whether someone is off all day for their extra hours.
func (r *crew) inLieu(id string, day civil.Date) bool {
	return slices.ContainsFunc(r.away[id], func(a Absence) bool { return a.Kind == "comp" && !a.Half && a.span(r.today()).Has(day) })
}

func (r *crew) plan(s Shift) shiftplan.Shift {
	return shiftplan.Shift{ID: s.ID, Day: s.Day, From: s.From, To: s.To, Break: s.Break, Skill: s.Skill, Person: s.Person, Hand: s.Hand, Extra: s.Extra, Why: s.why, Holiday: r.holiday(s.Day) != ""}
}

// place names a place the need asks for; what a person changed about it is
// kept under the same name.
func place(need string, day civil.Date) string { return need + "-" + day.String() + "-" }

// must is how many people a need takes on a day.
func (r *crew) must(n Need, day civil.Date) int {
	if own, ok := n.Days[day.String()]; ok {
		return own
	}
	if r.holiday(day) != "" || r.free[day] >= 1 {
		return 0
	}
	return n.Week[day.Weekday()]
}

// draft writes a week that is not out: what the team needs, with what a
// person already decided about it, filled by the planner.
func (r *crew) draft(mon civil.Date) {
	all, hand := []shiftplan.Shift{}, map[string]Shift{}
	for _, s := range r.rows {
		if s.Day.Monday() != mon || s.gone || s.Day.Before(r.since(mon)) {
			continue
		}
		if p, ok := r.who(s.Person); s.Person != "" && (!ok || r.off(p, s.Day, true)) {
			if s.Extra {
				continue
			}
			s.Person, s.Hand = "", false // they cannot after all, so somebody else is found
		}
		hand[s.ID] = s
		all = append(all, r.plan(s))
	}
	for day := r.since(mon); day.Monday() == mon; day = day.Add(1) {
		for _, n := range r.needs {
			at, left := place(n.ID, day), r.must(n, day)
			for id, s := range hand {
				if strings.HasPrefix(id, at) && !s.Extra {
					left--
				}
			}
			for i := 0; left > 0; i++ {
				if _, ok := hand[at+itoa(i)]; !ok {
					all = append(all, r.plan(Shift{ID: at + itoa(i), Day: day, From: n.From, To: n.To, Break: n.Break, Skill: n.Skill}))
					left--
				}
			}
		}
	}
	order := func(a, b shiftplan.Shift) int {
		return cmp.Or(a.Day.Sub(b.Day), a.From-b.From, a.To-b.To, cmp.Compare(a.ID, b.ID))
	}
	slices.SortFunc(all, order)
	all = r.put.Fill(mon, all, true)
	slices.SortFunc(all, order)
	for _, s := range all {
		x := hand[s.ID]
		x.ID, x.Team, x.Day, x.From, x.To, x.Break, x.Skill, x.Person, x.Hand, x.Extra, x.why = s.ID, r.team, s.Day, s.From, s.To, s.Break, s.Skill, s.Person, s.Hand, s.Extra, s.Why
		r.drafts[mon] = append(r.drafts[mon], x)
	}
}

// week is all shifts of a week, out or not.
func (r *crew) week(mon civil.Date) []Shift {
	if _, ok := r.out[mon]; !ok {
		return r.drafts[mon]
	}
	out := []Shift{}
	for _, s := range r.rows {
		if s.Day.Monday() == mon {
			out = append(out, s)
		}
	}
	return out
}
