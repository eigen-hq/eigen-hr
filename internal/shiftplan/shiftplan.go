// Package shiftplan writes a team's plan by rule: who works which shift, from
// what the team needs and from what each person may, can and owes. Nothing
// else goes in, no opinion of anybody and no model. The same people and the
// same needs always give the same plan.
package shiftplan

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Shift is one person's work on one day, or a place nobody fills yet.
type Shift struct {
	ID     string
	Day    civil.Date
	From   int // minutes from midnight
	To     int // past midnight it is more than 1440
	Break  int
	Skill  string // what someone has to be, such as Konditorin
	Person string // empty: open
	// Hand: a person decided this, so it stays as it is.
	Hand bool
	// Extra: more than the team needs, so that someone gets their hours.
	Extra bool
	// Holiday: the day is a public one.
	Holiday bool
	Why     string // why this person: a Why code
}

// Why someone stands where they stand.
const (
	Only  = "only"  // nobody else can
	Usual = "usual" // they usually work then
	Turn  = "turn"  // the others had more weekends lately
	Hours = "hours" // they still had the most hours to go
	Extra = "extra" // the need is met, their hours are not
)

// sunday says whether the day counts as one for the law: Sundays and public holidays.
func (s Shift) sunday() bool  { return s.Holiday || s.Day.Weekday() == time.Sunday }
func (s Shift) weekend() bool { return s.sunday() || s.Day.Weekday() == time.Saturday }

// Minutes is the working time in it: under 18 the break is longer.
func (s Shift) Minutes(minor bool) int {
	return s.To - s.From - max(s.Break, law.BreakFor(s.To-s.From, minor))
}

// Block is a time someone cannot work: every week, or on a single day.
type Block struct {
	Weekday time.Weekday `json:"weekday" jsonschema:"0 is Sunday, 6 is Saturday"`
	From    int          `json:"from" jsonschema:"minutes from midnight"`
	To      int          `json:"to" jsonschema:"minutes from midnight, the whole day is 0 to 1440"`
	Day     civil.Date   `json:"day,omitzero" jsonschema:"only on this day, not every week"`
	// Firm: who plans can neither change it nor plan over it.
	Firm bool `json:"firm,omitempty" jsonschema:"who leads the team cannot change it"`
}

// on says whether it is about a day.
func (b Block) on(day civil.Date) bool {
	return b.Day == day || b.Day.IsZero() && b.Weekday == day.Weekday()
}

// Hits says whether a shift reaches into it; after midnight a night shift is
// on the next day.
func (b Block) Hits(day civil.Date, from, to int) bool {
	return b.on(day) && from < b.To && to > b.From || b.on(day.Add(1)) && from-1440 < b.To && to-1440 > b.From
}

// Person is what the plan knows of someone.
type Person struct {
	ID     string
	Title  string
	Limits law.Limits
	// Away are days off, for whatever reason, and days outside the job.
	Away map[civil.Date]bool
	// Quiet are days off that who plans does not know of yet: no shift falls on
	// them, and nothing is said about why.
	Quiet  map[civil.Date]bool
	Cannot []Block
	// Due is what the contract asks of each week, by its Monday, without
	// holidays and days away.
	Due map[civil.Date]int
	// Week is how the agreed hours usually lie, Begin when the day usually
	// begins, below zero when nobody knows.
	Week  law.Pattern
	Begin int
	// Sundays worked in the 52 weeks before the plan.
	Sundays int
	// Carry is what earlier weeks gave too few minutes of, below zero too many.
	Carry int
	// Strict: not a minute more than agreed, as with a mini job, which ends
	// where its pay limit does (section 8 (1) no. 1 SGB IV).
	Strict bool
	// Paired: never alone in a shift, such as somebody new. Who may be alone
	// has to be there the whole time.
	Paired bool
	// Enough: in the weeks of these Mondays no shift beside the need for them.
	Enough map[civil.Date]bool
}

// Reason is why someone cannot take a shift, or better should not.
type Reason string

const (
	Away     Reason = "away"
	Taken    Reason = "taken"    // has a shift that day already
	Rest     Reason = "rest"     // too little time off before or after
	Long     Reason = "long"     // the shift is too long for them
	Time     Reason = "time"     // too early or too late for someone under 18
	Sunday   Reason = "sunday"   // no Sundays under 18
	Sundays  Reason = "sundays"  // fifteen Sundays a year stay free
	Days     Reason = "days"     // five days a week under 18
	Week     Reason = "week"     // the week gets too long
	Row      Reason = "row"      // more than six days in a row
	Cannot   Reason = "cannot"   // they said that they cannot then
	Skill    Reason = "skill"    // it takes something else
	Alone    Reason = "alone"    // nobody who may be alone would be there with them
	OverTime Reason = "overtime" // more than the contract agrees on
	Birth    Reason = "birth"    // before a birth other hours hold
	Quiet    Reason = "quiet"    // not then, and who plans learns no more than that
)

// Hit is one reason with its numbers.
type Hit struct {
	Reason Reason
	Is     int
	Must   int
	// Law: not even by hand.
	Law bool
	// Once: they cannot on this one day.
	Once bool
	// Firm: with these hours it matters that they stay as agreed.
	Firm bool
}

type member struct {
	Person
	team    *Team
	on      map[civil.Date]Shift
	planned map[civil.Date]int // minutes by Monday
	days    map[civil.Date]int // days with a shift by Monday
	carry   int
	after   map[civil.Date]int // the carry after each week written
	loose   bool               // do not hold it against them that earlier weeks were long
	ends    int                // weekend shifts of the last weeks
	early   int
	late    int
	sundays int
}

// Team is people with the shifts they have.
type Team struct {
	members []*member
	byID    map[string]*member
}

// New puts a team together. have are the shifts it has already: the weeks
// before, for rest and fairness, and what is fixed in the weeks to come.
func New(people []Person, have []Shift) *Team {
	t := &Team{byID: map[string]*member{}}
	for _, p := range people {
		m := &member{Person: p, team: t, on: map[civil.Date]Shift{}, planned: map[civil.Date]int{}, days: map[civil.Date]int{}, after: map[civil.Date]int{}, carry: p.Carry, sundays: p.Sundays}
		t.members, t.byID[p.ID] = append(t.members, m), m
	}
	slices.SortFunc(t.members, func(a, b *member) int { return cmp.Compare(a.ID, b.ID) })
	for _, s := range have {
		t.Put(s)
	}
	return t
}

// Put gives a shift to its person.
func (t *Team) Put(s Shift) { t.move(s, 1) }

// Take takes it away again.
func (t *Team) Take(s Shift) { t.move(s, -1) }

func (t *Team) move(s Shift, n int) {
	m := t.byID[s.Person]
	if m == nil || n < 0 && m.on[s.Day].ID != s.ID {
		return
	}
	if n > 0 {
		m.on[s.Day] = s
	} else {
		delete(m.on, s.Day)
	}
	mon := s.Day.Monday()
	m.planned[mon] += n * s.Minutes(m.Limits.Minor)
	m.days[mon] += n
	if s.weekend() {
		m.ends += n
	}
	if s.sunday() {
		m.sundays += n
	}
	if s.From < 7*60 {
		m.early += n
	}
	if s.To > 19*60 {
		m.late += n
	}
}

// alone says whether nobody else who may be alone is there for a part of the
// time.
func (m *member) alone(s Shift) bool {
	for at := s.From; at < s.To; {
		until := at
		for _, o := range m.team.members {
			for by := -1; by < 2 && o != m && !o.Paired; by++ {
				if x, ok := o.on[s.Day.Add(by)]; ok && x.From+1440*by <= at {
					until = max(until, x.To+1440*by)
				}
			}
		}
		if until == at {
			return true
		}
		at = until
	}
	return false
}

// left is how many who should not be are alone on a day.
func (t *Team) left(day civil.Date) (n int) {
	for _, m := range t.members {
		if s, ok := m.on[day]; ok && m.Paired && m.alone(s) {
			n++
		}
	}
	return n
}

// Alone says whether somebody who should not be is alone in the shift they have.
func (t *Team) Alone(person string, day civil.Date) bool {
	m := t.byID[person]
	if m == nil || !m.Paired {
		return false
	}
	s, ok := m.on[day]
	return ok && m.alone(s)
}

// Planned is what someone's shifts add up to in the week of this Monday.
func (t *Team) Planned(person string, mon civil.Date) int {
	if m := t.byID[person]; m != nil {
		return m.planned[mon]
	}
	return 0
}

// Even is the first week written from mon on after which somebody has had no
// more than agreed over all of them, or false when none of them gets there.
func (t *Team) Even(person string, mon civil.Date) (civil.Date, bool) {
	if m := t.byID[person]; m != nil {
		for ; ; mon = mon.Add(7) {
			if left, ok := m.after[mon]; !ok || left >= 0 {
				return mon, ok
			}
		}
	}
	return mon, false
}

// Check holds a shift against what the law, the contract and the person say.
// The person must not have the shift yet.
func (t *Team) Check(person string, s Shift) []Hit {
	m := t.byID[person]
	if m == nil {
		return []Hit{{Reason: Away, Law: true}}
	}
	return m.check(s, false)
}

// check stops at the first reason when only whether matters.
func (m *member) check(s Shift, quick bool) (out []Hit) {
	add := func(h Hit) bool {
		out = append(out, h)
		return quick
	}
	l := m.Limits
	no, cannot := m.cannot(s)
	// Before a birth the numbers would say what only she says. What the times
	// she cannot work say already is said once.
	before := Hit{Reason: Quiet, Law: true}
	if l.Told {
		before.Reason = Birth
	}
	said := cannot && no.Law && !l.Told
	if m.Quiet[s.Day] && add(Hit{Reason: Quiet, Law: true}) {
		return out
	}
	if (m.Away[s.Day] || s.To > 1440 && m.Away[s.Day.Add(1)]) && add(Hit{Reason: Away, Law: true}) {
		return out
	}
	if _, has := m.on[s.Day]; has && add(Hit{Reason: Taken, Law: true}) {
		return out
	}
	n := s.Minutes(l.Minor)
	if l.Expecting && (n > l.Day || s.From < l.Begin || s.To > l.End) {
		if !said && add(before) {
			return out
		}
	} else if n > l.Day && add(Hit{Reason: Long, Is: n, Must: l.Day, Law: true}) {
		return out
	}
	if !l.Expecting && (s.From < l.Begin || s.To > l.End) && add(Hit{Reason: Time, Is: l.Begin, Must: l.End, Law: true}) {
		return out
	}
	// Two days each way: a night shift ends on the day after its own.
	for _, k := range []int{-2, -1, 1, 2} {
		o, has := m.on[s.Day.Add(k)]
		if !has {
			continue
		}
		gap := s.From - (o.To + k*1440)
		if k > 0 {
			gap = o.From + k*1440 - s.To
		}
		if gap < l.Rest && add(Hit{Reason: Rest, Is: max(0, gap), Must: l.Rest, Law: true}) {
			return out
		}
	}
	if s.sunday() {
		if l.FreeSundays && add(Hit{Reason: Sunday, Law: true}) {
			return out
		}
		// Only if she wants to, says the law. Who plans asks her when they know
		// of it, and otherwise she says it by taking the shift.
		if h := (Hit{Reason: before.Reason, Law: !l.Told}); l.Expecting && !l.FreeSundays && !said && add(h) {
			return out
		}
		if m.sundays >= law.SundaysAYear && add(Hit{Reason: Sundays, Is: m.sundays, Must: law.SundaysAYear, Law: true}) {
			return out
		}
	}
	mon := s.Day.Monday()
	if l.Days > 0 && m.days[mon] >= l.Days && add(Hit{Reason: Days, Is: m.days[mon] + 1, Must: l.Days, Law: true}) {
		return out
	}
	if sum := m.planned[mon] + n; sum > l.Week {
		h := Hit{Reason: Week, Is: sum, Must: l.Week, Law: l.Minor}
		if l.Expecting {
			h = before
		}
		if add(h) {
			return out
		}
	}
	row := 1
	for k := -1; row <= law.DaysInARow; k-- {
		if _, has := m.on[s.Day.Add(k)]; !has {
			break
		}
		row++
	}
	for k := 1; row <= law.DaysInARow; k++ {
		if _, has := m.on[s.Day.Add(k)]; !has {
			break
		}
		row++
	}
	if row > law.DaysInARow && add(Hit{Reason: Row, Is: row, Must: law.DaysInARow}) {
		return out
	}
	if cannot && add(no) {
		return out
	}
	if !Can(m.Title, s.Skill) && add(Hit{Reason: Skill}) {
		return out
	}
	if m.Paired && m.alone(s) && add(Hit{Reason: Alone}) {
		return out
	}
	// Half a shift over is as near to the contract as half a shift short.
	due := m.Due[mon] + m.carry
	if m.loose {
		due = max(due, m.Due[mon])
	}
	if m.Strict {
		due = m.Due[mon] - n/2
	}
	if m.planned[mon]+n/2 > due {
		h := Hit{Reason: OverTime, Is: m.planned[mon] + n, Must: m.Due[mon], Firm: m.Strict}
		if l.Expecting && m.month(s.Day)+n > 0 {
			h = before // no more than agreed on the average of the month (section 4 (1) MuSchG)
		}
		out = append(out, h)
	}
	// What can be said comes before what cannot.
	slices.SortStableFunc(out, func(a, b Hit) int {
		if a.Reason == b.Reason || a.Reason != Quiet && b.Reason != Quiet {
			return 0
		} else if b.Reason == Quiet {
			return -1
		}
		return 1
	})
	return out
}

// cannot is what they said about the time of a shift, the firmest first.
func (m *member) cannot(s Shift) (h Hit, ok bool) {
	for _, b := range m.Cannot {
		if b.Hits(s.Day, s.From, s.To) && (!ok || b.Firm && !h.Law) {
			h, ok = Hit{Reason: Cannot, Is: b.From, Must: b.To, Law: b.Firm, Once: !b.Day.IsZero()}, true
		}
	}
	return h, ok
}

// month is how far the weeks of a month are over what is due, below zero under it.
func (m *member) month(day civil.Date) (n int) {
	for mon := day.MonthStart().Monday(); !mon.After(day.MonthEnd()); mon = mon.Add(7) {
		n += m.planned[mon] - m.Due[mon]
	}
	return n
}

// Can says whether a job title covers what a shift asks for: Konditor covers
// Konditorin, and Bäckermeisterin covers Bäcker.
func Can(title, skill string) bool {
	return skill == "" || strings.Contains(Trade(title), Trade(skill))
}

// Trade is a job title without who holds it: small, without umlauts and
// without the ending for women.
func Trade(title string) string {
	s, _, _ := strings.Cut(strings.ToLower(title), "(")
	s = strings.TrimSpace(strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "/-in", "", "/in", "", ":in", "", "*in", "", "_in", "").Replace(s))
	words := strings.Fields(s)
	for i, w := range words {
		w = strings.TrimRight(w, ",.;")
		for _, end := range []string{"frau", "mann", "in"} {
			if c, ok := strings.CutSuffix(w, end); ok && len(c) > 3 {
				w = c
				break
			}
		}
		words[i] = w
	}
	return strings.Join(words, " ")
}

// cost says how well someone fits a shift: the lowest gets it. The numbers
// are minutes of preference, so they compare.
func (m *member) cost(s Shift) int {
	mon := s.Day.Monday()
	c := 600 * m.planned[mon] / max(60, m.Due[mon]+m.carry)
	if m.Week[s.Day.Weekday()] == 0 {
		c += 200
	}
	if m.Begin >= 0 {
		c += min(240, max(s.From-m.Begin, m.Begin-s.From)) / 2
	}
	if s.weekend() {
		c += 150 * m.ends
	}
	if s.From < 7*60 {
		c += 15 * m.early
	}
	if s.To > 19*60 {
		c += 30 * m.late
	}
	return c
}

// Fill writes the week of this Monday: every shift nobody decided on gets who
// fits best, or stays open. extra adds shifts for who would get too few hours.
func (t *Team) Fill(mon civil.Date, shifts []Shift, extra bool) []Shift {
	for _, s := range shifts {
		if s.Person != "" && s.Hand {
			t.Put(s)
		}
	}
	// What somebody has already stays theirs while the rules allow it.
	stays := func(s Shift) bool {
		m := t.byID[s.Person]
		ok := m != nil && Candidate{Hits: m.check(s, false)}.Free()
		if ok {
			t.Put(s)
		}
		return ok
	}
	out, beside := []Shift{}, []Shift{}
	for _, s := range shifts {
		if s.Extra && !s.Hand {
			beside = append(beside, s)
			continue
		}
		out = append(out, s)
	}
	for _, paired := range []bool{false, true} { // who may not be alone comes after whom they are with
		for i, s := range out {
			if m := t.byID[s.Person]; s.Person != "" && !s.Hand && (m != nil && m.Paired) == paired && !stays(s) {
				out[i].Person = ""
			}
		}
	}
	can := make([][]bool, len(out))
	left := []int{}
	for i, s := range out {
		can[i] = make([]bool, len(t.members))
		if s.Person == "" && !s.Hand {
			left = append(left, i)
			for k, m := range t.members {
				can[i][k] = len(m.check(s, true)) == 0
			}
		}
	}
	number := func(i int) (n int) {
		for _, ok := range can[i] {
			if ok {
				n++
			}
		}
		return n
	}
	gaps := []int{}
	for len(left) > 0 {
		// Weekends first, as they are to be shared; then what few can do.
		at := 0
		for k := 1; k < len(left); k++ {
			a, b := out[left[k]], out[left[at]]
			if a.weekend() != b.weekend() {
				if a.weekend() {
					at = k
				}
			} else if na, nb := number(left[k]), number(left[at]); na < nb {
				at = k
			}
		}
		i := left[at]
		left = slices.Delete(left, at, at+1)
		best, others := -1, 0
		for k, m := range t.members {
			if !can[i][k] {
				continue
			}
			others++
			if best < 0 || m.cost(out[i]) < t.members[best].cost(out[i]) {
				best = k
			}
		}
		if best < 0 {
			gaps = append(gaps, i)
			continue
		}
		out[i].Why = t.why(out[i], best, others, can[i])
		t.give(&out[i], best)
		for _, k := range left {
			for p, m := range t.members {
				if p == best || m.Paired {
					can[k][p] = len(m.check(out[k], true)) == 0
				}
			}
		}
	}
	// A gap is worse than a long week after a long week.
	for _, loose := range []bool{false, true} {
		for _, m := range t.members {
			m.loose = loose
		}
		gaps = slices.DeleteFunc(gaps, func(i int) bool { return t.shuffle(out, i, map[int]bool{}, 4) })
	}
	for _, m := range t.members {
		m.loose = false // more than is needed never comes on top of a long week
	}
	// Beside the need comes last: whoever is needed elsewhere goes there.
	for _, s := range beside {
		if stays(s) {
			out = append(out, s)
		}
	}
	if extra {
		out = t.extras(mon, out)
	}
	for _, m := range t.members {
		// What this week gave too little or too much of, the next evens out.
		m.carry = max(-480, min(480, m.carry+m.Due[mon]-m.planned[mon]))
		m.after[mon] = m.carry
	}
	return out
}

func (t *Team) give(s *Shift, k int) {
	s.Person = t.members[k].ID
	t.Put(*s)
}

func (t *Team) why(s Shift, best, others int, can []bool) string {
	m := t.members[best]
	if others == 1 {
		return Only
	}
	if s.weekend() {
		for k, o := range t.members {
			if can[k] && o.ends > m.ends {
				return Turn
			}
		}
	}
	if m.Week[s.Day.Weekday()] > 0 && m.Begin >= 0 && max(s.From-m.Begin, m.Begin-s.From) <= 60 {
		return Usual
	}
	return Hours
}

// shuffle fills a gap by moving people over: one leaves a shift for it that
// somebody else can take, who may leave one in turn. seen holds the shifts
// tried already, so it ends.
func (t *Team) shuffle(out []Shift, gap int, seen map[int]bool, deep int) bool {
	seen[gap] = true
	best := -1
	for k, m := range t.members {
		if len(m.check(out[gap], true)) == 0 && (best < 0 || m.cost(out[gap]) < t.members[best].cost(out[gap])) {
			best = k
		}
	}
	if best >= 0 {
		out[gap].Why = Hours
		t.give(&out[gap], best)
		return true
	}
	if deep == 0 {
		return false
	}
	for k, m := range t.members {
		for i := range out {
			was := out[i]
			if was.Person != m.ID || was.Hand || seen[i] {
				continue
			}
			lone := t.left(was.Day)
			t.Take(was)
			if t.left(was.Day) == lone && len(m.check(out[gap], true)) == 0 {
				t.give(&out[gap], k)
				out[i].Person = ""
				if t.shuffle(out, i, seen, deep-1) {
					out[gap].Why = Hours
					return true
				}
				t.Take(out[gap])
				out[gap].Person = ""
			}
			out[i] = was
			t.Put(was)
		}
	}
	return false
}

// extras gives who is short of hours a shift beside the others, where the
// team is thinnest: the hours are agreed, so they are owed either way.
func (t *Team) extras(mon civil.Date, out []Shift) []Shift {
	at := map[civil.Date]int{}
	for _, s := range out {
		if s.Person != "" {
			at[s.Day]++
		}
	}
	for _, m := range t.members {
		for !m.Enough[mon] {
			best, low := -1, 0
			for i, s := range out {
				if s.Extra || s.Hand || len(m.check(s, true)) > 0 {
					continue // only what the team needs is a pattern for more
				}
				if n := s.Minutes(m.Limits.Minor); 2*m.planned[mon]+n >= 2*(m.Due[mon]+m.carry) {
					continue // as far over as it was short before is no nearer
				}
				if c := m.cost(s) + 100*at[s.Day]; best < 0 || c < low {
					best, low = i, c
				}
			}
			if best < 0 {
				break
			}
			s := out[best]
			s.ID, s.Person, s.Hand, s.Extra, s.Why = s.ID+"+"+m.ID, m.ID, false, true, Extra
			t.Put(s)
			at[s.Day]++
			out = append(out, s)
		}
	}
	return out
}

// Candidate is someone who can take a shift, or why they cannot.
type Candidate struct {
	Person string
	Hits   []Hit
	// Over is how far it takes them beyond the hours agreed for the week.
	Over int
	cost int
}

// Near is the time closest to a shift at which nothing speaks against somebody,
// no longer than they may work and at most half of it off, in quarters of an
// hour.
func (t *Team) Near(person string, s Shift) (Shift, bool) {
	m := t.byID[person]
	if m == nil {
		return s, false
	}
	x := s
	if most := m.Limits.Day; s.Minutes(m.Limits.Minor) > most {
		x.Break = max(s.Break, law.BreakFor(most+law.BreakFor(most, m.Limits.Minor), m.Limits.Minor))
		x.To = s.From + most + x.Break
	}
	for step := 0; step <= (s.To-s.From)/2; step += 15 {
		for _, by := range []int{step, -step} {
			o := x
			o.From, o.To = x.From+by, x.To+by
			if o.From >= 0 && o.From < 1440 && (o.From != s.From || o.To != s.To) && len(m.check(o, true)) == 0 {
				return o, true
			}
		}
	}
	return s, false
}

// Step finds a way to fill a shift over somebody who works that day already:
// they come over, and their own shift was beside the need, or fill takes it.
func (t *Team) Step(s Shift) (mover string, from Shift, fill string, ok bool) {
	best := 0
	for _, m := range t.members {
		o, has := m.on[s.Day]
		if !has || o.ID == s.ID || !o.Extra && o.From == s.From && o.To == s.To && o.Skill == s.Skill {
			continue
		}
		lone := t.left(o.Day)
		t.Take(o)
		if t.left(o.Day) == lone && len(m.check(s, true)) == 0 {
			c, by := m.cost(s), ""
			if !o.Extra {
				c += 10000 // a second person has to come
				mine := s
				mine.Person = m.ID
				t.Put(mine)
				for _, k := range t.Cover(o) {
					if k.Person != m.ID && len(k.Hits) == 0 {
						by = k.Person
						break
					}
				}
				t.Take(mine)
			}
			if (o.Extra || by != "") && (!ok || c < best) {
				mover, from, fill, ok, best = m.ID, o, by, true, c
			}
		}
		t.Put(o)
	}
	return mover, from, fill, ok
}

// Free says whether nothing speaks against it but more hours than agreed.
func (c Candidate) Free() bool {
	return !slices.ContainsFunc(c.Hits, func(h Hit) bool { return h.Reason != OverTime || h.Firm })
}

// Cover looks who can take an open shift: first who has hours to go, and who
// fits best. Who cannot comes last, with the reasons.
func (t *Team) Cover(s Shift) []Candidate {
	out := []Candidate{}
	mon := s.Day.Monday()
	for _, m := range t.members {
		out = append(out, Candidate{Person: m.ID, Hits: m.check(s, false), Over: max(0, m.planned[mon]+s.Minutes(m.Limits.Minor)-m.Due[mon]), cost: m.cost(s)})
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if a.Free() != b.Free() {
			if a.Free() {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(len(a.Hits), len(b.Hits)), cmp.Compare(a.cost, b.cost))
	})
	return out
}
