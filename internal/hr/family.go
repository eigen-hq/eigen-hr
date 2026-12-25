package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// The big moments: a child, one that did not stay, time with it, a day at
// home when it is sick, a relative who needs care. Health and family are the
// most private there is: the person and who looks after people know, everyone
// else sees that somebody is away.

// Child is a child on its way or just here, as the person told it.
type Child struct {
	ID        string     `json:"id"`
	Person    string     `json:"person"`
	Role      string     `json:"role"` // mother, parent
	Due       civil.Date `json:"due,omitzero"`
	Born      civil.Date `json:"born,omitzero"`
	Longer    bool       `json:"longer,omitempty"` // twelve weeks after the birth
	WorksTo   civil.Date `json:"worksTo,omitzero"`
	LeadKnows bool       `json:"leadKnows"`
	Lost      civil.Date `json:"-"`
	SafeTo    civil.Date `json:"-"`
	Told      string     `json:"told"`
}

const childCols = `id, person, role, due, born, longer, works_to, lead_knows, lost, safe_to, told`

func scanChild(r scanner) (c Child, err error) {
	return c, r.Scan(&c.ID, &c.Person, &c.Role, &c.Due, &c.Born, &c.Longer, &c.WorksTo, &c.LeadKnows, &c.Lost, &c.SafeTo, &c.Told)
}

func (d *Do) saveChild(c Child) error {
	return d.exec(`INSERT INTO children (`+childCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET role = excluded.role, due = excluded.due, born = excluded.born, longer = excluded.longer, works_to = excluded.works_to, lead_knows = excluded.lead_knows, lost = excluded.lost, safe_to = excluded.safe_to`,
		c.ID, c.Person, c.Role, c.Due, c.Born, c.Longer, c.WorksTo, c.LeadKnows, c.Lost, c.SafeTo, c.Told)
}

// child is the youngest one, also one still to come.
func (d *Do) child(person string) (Child, bool, error) {
	return one(d, scanChild, `SELECT `+childCols+` FROM children WHERE person = ? AND lost = '' ORDER BY max(due, born) DESC LIMIT 1`, person)
}

// day is the birthday, or the one expected.
func (c Child) day() civil.Date {
	if c.Born.IsZero() {
		return c.Due
	}
	return c.Born
}

// rests is when a mother does not work around the birth. She may work on into
// the six weeks before it when she says so herself, and take that back.
func (c Child) rests() civil.Span {
	s := law.Protection(c.Due, c.Born, c.Longer)
	if !c.WorksTo.IsZero() {
		s.From = civil.Min(civil.Max(s.From, c.WorksTo.Add(1)), c.day())
	}
	return s
}

// absence is where a mother's protection stands in the calendar.
func (c Child) absence() string { return "a" + strings.TrimPrefix(c.ID, "c") }

// family are the kinds of absence whose reason nobody but the person and who
// looks after people reads, and the operation that enters each.
var family = map[string]string{"maternity": "tellChild", "parental": "takeParentalLeave", "child": "sickChild", "care": "careForRelative", "rest": "", "cure": ""}

// hushed are absences nobody else may see ahead: the time around a birth
// before who leads her was told. It takes today.
const hushed = `(kind = 'maternity' AND first > ? AND id IN (SELECT 'a' || substr(id, 2) FROM children WHERE lead_knows = 0))`

// veil takes from someone's absences what the asker may not know.
func (d *Do) veil(p Person, l []Absence) ([]Absence, error) {
	if d.By.HR || p.ID == d.By.ID {
		return l, nil
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return nil, err
	}
	knows := ok && c.LeadKnows
	// Until she says so, or is gone, the leave her protection cut short looks
	// as it did: nobody should wonder why it became shorter.
	secret := ""
	if ok && !knows && c.Role == "mother" && c.rests().From.After(d.today()) {
		secret = c.absence()
	}
	l = slices.DeleteFunc(slices.Clone(l), func(a Absence) bool {
		return secret != "" && (a.ID == secret || a.CutBy == secret && a.State != "off")
	})
	for i, a := range l {
		if secret != "" && a.CutBy == secret {
			l[i].State = "yes"
			if a.Decided == "" {
				l[i].State = "asked"
			}
		}
		if _, private := family[a.Kind]; private && !(a.Kind == "maternity" && knows) {
			l[i].Kind, l[i].Note, l[i].Answer = "away", "", ""
		}
	}
	return l, nil
}

// theirs is someone the asker may speak for in what is this private: only
// themself, or everyone for who looks after people.
func (d *Do) theirs(id string) (Person, error) {
	p, err := d.may(id)
	if err == nil && p.ID != d.By.ID && !d.By.HR {
		err = errNotYours
	}
	return p, err
}

// Family is what someone's file says about all this.
type Family struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	Lead   string `json:"lead,omitempty"` // what who leads them is called
	Child  *Kid   `json:"child,omitempty"`
	// Parental are the sections of parental leave agreed on.
	Parental []civil.Span `json:"parental"`
	Back     civil.Date   `json:"back,omitzero"` // the first day of work after all that
	Wishes   []Wish       `json:"wishes"`
	Sick     *ChildDays   `json:"sick,omitempty"`
	Hidden   Text         `json:"hidden,omitzero" jsonschema:"what this answer leaves out because it is not the asker's to see: say so, and never take it for zero or missing"`
}

// Kid is a child with what follows from it.
type Kid struct {
	Child
	Rests      *civil.Span `json:"rests,omitempty"`     // when she does not work around the birth
	ParentalBy civil.Date  `json:"parentalBy,omitzero"` // the last day to ask for parental leave from the first possible day on
	ParentalAt civil.Date  `json:"parentalAt,omitzero"` // that first day
	// ParentalBest are the best days to ask for it; none for a mother, whom the
	// birth protects from a notice until then anyway.
	ParentalBest civil.Span `json:"parentalBest,omitzero"`
	SafeTo       civil.Date `json:"safeTo,omitzero"` // no notice until then
}

func kid(c Child) *Kid {
	k := &Kid{Child: c, ParentalAt: c.day()}
	if c.Role == "mother" {
		s := c.rests()
		k.Rests, k.ParentalAt, k.SafeTo = &s, s.To.Add(1), law.SafeAfterBirth(c.day(), s)
	}
	k.ParentalBy = law.ParentalBy(c.day(), k.ParentalAt)
	k.ParentalBest, _ = k.best(k.ParentalAt)
	return k
}

// best are the days to ask for parental leave from a day on, if asking sooner
// leaves somebody without the protection from a notice.
func (k *Kid) best(from civil.Date) (civil.Span, bool) {
	s := law.ParentalBest(k.day(), from)
	if k.Role == "mother" && !s.From.After(k.SafeTo.Add(1)) {
		return civil.Span{}, false
	}
	return s, true
}

// Family opens it. Who leads someone reads of a child when they were told,
// and of wishes about working hours.
func (d *Do) Family(id string) (Family, error) {
	p, err := d.may(id)
	if err != nil {
		return Family{}, err
	}
	full := d.By.HR || p.ID == d.By.ID
	out := Family{Person: p.ID, Name: p.Name, Parental: []civil.Span{}, Wishes: []Wish{}}
	if p.Lead != "" && p.Lead != d.By.ID {
		out.Lead = first(d.Name(p.Lead))
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return out, err
	}
	if ok && (full || c.LeadKnows) {
		out.Child = kid(c)
	}
	if !full {
		// the same for everyone, so it tells nothing
		out.Hidden = Text{"Zu Familie und Pflege steht hier nur, was " + first(p.Name) + " dir sagen lässt. Das ist bei allen so.", "On family and care this shows only what " + first(p.Name) + " lets you know. It is so for everyone."}
	}
	if out.Wishes, err = d.wishesOf(p, full); err != nil || !full {
		return out, err
	}
	if out.Parental, err = d.parentalOf(p.ID); err != nil {
		return out, err
	}
	if s, ok, err := d.stretch(p.ID); err != nil {
		return out, err
	} else if ok {
		if out.Back, err = d.workday(p, s.To.Add(1)); err != nil {
			return out, err
		}
	}
	s, err := d.childDays(p, d.today().Year())
	out.Sick = &s
	return out, err
}

func scanSpan(r scanner) (s civil.Span, err error) { return s, r.Scan(&s.From, &s.To) }

func (d *Do) parentalOf(person string) ([]civil.Span, error) {
	return list(d, scanSpan, `SELECT first, last FROM absences WHERE person = ? AND kind = 'parental' AND state = 'yes' ORDER BY first`, person)
}

// stretch is the time away around a birth that is on now or comes next, with
// the sections that follow on each other as one.
func (d *Do) stretch(person string) (out civil.Span, ok bool, err error) {
	l, err := list(d, scanSpan, `SELECT first, last FROM absences WHERE person = ? AND kind IN ('maternity', 'parental') AND state = 'yes' AND last >= ? ORDER BY first`, person, d.today())
	for _, s := range l {
		if ok && s.From.Sub(out.To) > 4 {
			break
		}
		if !ok {
			out, ok = s, true
		}
		out.To = civil.Max(out.To, s.To)
	}
	return out, ok, err
}

// workday is the first day someone works from a day on.
func (d *Do) workday(p Person, from civil.Date) (civil.Date, error) {
	c, err := d.calendar(p)
	if err != nil {
		return from, err
	}
	for day := range (civil.Span{From: from, To: from.Add(14)}).Each {
		if c.job.Due(c.state, day) > 0 && c.free[day] < 1 {
			return day, nil
		}
	}
	return from, nil
}

// makeRoom takes other time off out of a span that a right needs: leave comes
// back to the account (section 24 MuSchG), a parental leave rests. What is cut
// remembers by whom, so roomBack can put it together again.
func (d *Do) makeRoom(person string, out civil.Span, by string, kinds ...string) error {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND first <= ? AND last >= ?`, person, out.To, out.From)
	if err != nil {
		return err
	}
	for _, a := range l {
		if a.ID == by || !slices.Contains(kinds, a.Kind) {
			continue
		}
		for _, part := range []civil.Span{{From: a.First, To: out.From.Add(-1)}, {From: out.To.Add(1), To: a.Last}} {
			if !part.To.Before(part.From) {
				rest := a
				rest.ID, rest.First, rest.Last, rest.CutBy = newID("a"), part.From, part.To, by
				if err := d.saveAbsence(rest); err != nil {
					return err
				}
			}
		}
		a.State, a.CutBy = "off", by
		if err := d.saveAbsence(a); err != nil {
			return err
		}
	}
	return nil
}

// roomBack undoes makeRoom, because the days it was for moved or are gone.
func (d *Do) roomBack(by string) error {
	if err := d.exec(`DELETE FROM absences WHERE cut_by = ? AND state <> 'off'`, by); err != nil {
		return err
	}
	return d.exec(`UPDATE absences SET state = CASE WHEN decided = '' THEN 'asked' ELSE 'yes' END, cut_by = '' WHERE cut_by = ? AND state = 'off'`, by)
}

var timeOff = []string{"leave", "comp", "special", "unpaid", "training", "education"}

// ruled enters an absence that is a right: nobody decides on it.
func (d *Do) ruled(id, person, kind string, s civil.Span) (Absence, error) {
	a := Absence{ID: id, Person: person, Kind: kind, First: s.From, Last: s.To, State: "yes", Asked: d.stamp(), Decided: d.stamp(), DecidedBy: "rule"}
	return a, d.saveAbsence(a)
}

// TellChild is the word that somebody expects a child, or what changed about it.
type TellChild struct {
	Person    string      `json:"person,omitempty" jsonschema:"left out: the person asking"`
	Role      string      `json:"role,omitempty" jsonschema:"mother: she is expecting herself; parent: the father or the other parent"`
	Due       civil.Date  `json:"due,omitzero" jsonschema:"the expected birthday"`
	LeadKnows *bool       `json:"leadKnows,omitempty" jsonschema:"true: tell who leads them too; left out: only who looks after people learns of it"`
	WorksTo   *civil.Date `json:"worksTo,omitempty" jsonschema:"only if she says by herself that she wants to work on into the six weeks before the birth: her last day of work; empty: taken back"`
}

// Told is the child with what follows, and who has to hear of it now.
type Told struct {
	Kid
	News   bool       `json:"news"` // it was not known before
	Before civil.Date `json:"before,omitzero" jsonschema:"the expected day until now, when this moved it: name both, so that a slip shows"`
	Says   Text       `json:"says,omitzero" jsonschema:"what moved, from when to when: tell them"`
	ToLead bool       `json:"-"`
}

// expected refuses a day no pregnancy ends on.
func (d *Do) expected(due civil.Date) error {
	if days := due.Sub(d.today()); days < -21 || days > 290 {
		return bad("due-far", Text{"Der Tag passt nicht.", "The day does not fit."}, Text{"Eine Schwangerschaft dauert etwa vierzig Wochen, der Termin liegt also in den nächsten neun Monaten.", "A pregnancy takes about forty weeks, so the day lies within the next nine months."}, Text{"Schau noch einmal auf das Jahr.", "Have another look at the year."})
	}
	return nil
}

func carries(role string) error {
	if role == "mother" || role == "parent" {
		return nil
	}
	return bad("role", Text{"Bekommst du das Kind selbst?", "Are you having the child yourself?"}, Text{"Danach richtet sich, was für dich gilt.", "What holds for you depends on it."}, Text{"Sag mir, ob du schwanger bist oder deine Partnerin.", "Tell me whether you are pregnant or your partner is."})
}

// TellChild takes the news in and works out what follows: when a mother is
// protected, and what the company has to do now.
func (d *Do) TellChild(t TellChild) (out Told, err error) {
	p, err := d.theirs(t.Person)
	if err != nil {
		return out, err
	}
	if p.Start.IsZero() {
		return out, noTerms(p, Text{"Ohne ihn weiß ich nicht, was für dich gilt.", "Without it I do not know what holds for you."})
	}
	if err := d.leftBy(p, d.today(), Text{}, ""); err != nil {
		return out, err
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return out, err
	}
	today, news, knew, was := d.today(), !ok || !c.Born.IsZero(), c.LeadKnows, c
	if news {
		if t.Due.IsZero() {
			return out, bad("due", Text{"Wie schön. Wann ist es ungefähr so weit?", "How lovely. When will it be, roughly?"}, Text{"Aus dem Termin rechne ich alles Weitere aus.", "I work out everything else from that day."}, Text{"Nenn mir den errechneten Termin. Er darf sich später noch ändern.", "Name the expected day. It may still change later."})
		}
		if err := carries(t.Role); err != nil {
			return out, err
		}
		c = Child{ID: newID("c"), Person: p.ID, Told: d.stamp()}
		if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'family'`, p.ID); err != nil {
			return out, err
		}
	}
	if !t.Due.IsZero() {
		if err := d.expected(t.Due); err != nil {
			return out, err
		}
		c.Due = t.Due
	}
	if t.Role == "mother" || t.Role == "parent" {
		if !news && t.Role != c.Role { // misheard: nothing of what followed from it holds
			if err := d.takeBack(p.ID, c, today); err != nil {
				return out, err
			}
		}
		c.Role = t.Role
	}
	if t.LeadKnows != nil {
		c.LeadKnows = *t.LeadKnows
	}
	if t.WorksTo != nil {
		c.WorksTo = *t.WorksTo
	}
	if err := d.saveChild(c); err != nil {
		return out, err
	}
	if !knew && c.LeadKnows {
		if err := d.exec(`UPDATE steps SET done = ?, done_by = ? WHERE person = ? AND plan = 'family' AND key = 'lead' AND done = ''`, d.stamp(), d.By.ID, p.ID); err != nil {
			return out, err
		}
	}
	out = Told{Kid: *kid(c), News: news, ToLead: !knew && c.LeadKnows}
	if !news && c.Role == was.Role {
		if out.Says, err = d.shifted(p, *kid(was), out.Kid); err != nil {
			return out, err
		}
		if c.Due != was.Due {
			out.Before = was.Due
		}
	}
	if err := d.follow(p, c); err != nil {
		return out, err
	}
	// The shifts she may not work any more are open, and she keeps their hours.
	return out, d.sweep(p.ID, c.Role == "mother" && (news || t.Role != ""))
}

// shifted takes along what hangs on the expected day and says what moved: the parental leave, the drafts of the letters
// and what the payroll office was told.
func (d *Do) shifted(p Person, was, now Kid) (says Text, err error) {
	dates := []string{german(was.Due), german(now.Due)}
	if now.Due != was.Due {
		says = Text{"Erwartet ist das Kind jetzt am " + long(now.Due).DE + ", bisher stand hier der " + long(was.Due).DE + ".", "The child is now expected on " + long(now.Due).EN + ", until now it said " + long(was.Due).EN + "."}
		if err := d.moveParental(was, now); err != nil {
			return says, err
		}
	}
	if now.Rests != nil && *now.Rests != *was.Rests {
		a, b := *was.Rests, *now.Rests
		dates = append(dates, german(a.From), german(b.From), german(a.To), german(b.To))
		says = also(says, Text{"Der Mutterschutz geht vom " + long(b.From).DE + " bis zum " + long(b.To).DE + ", bisher war es vom " + long(a.From).DE + " bis zum " + long(a.To).DE + ".",
			"The protection goes from " + long(b.From).EN + " to " + long(b.To).EN + ", until now it was from " + long(a.From).EN + " to " + long(a.To).EN + "."})
	}
	if says.DE == "" {
		return says, nil
	}
	if l, err := d.parentalOf(p.ID); err != nil {
		return says, err
	} else if i := slices.IndexFunc(l, func(s civil.Span) bool { return s.From == now.ParentalAt }); i >= 0 && now.ParentalAt != was.ParentalAt {
		says = also(says, Text{"Die Elternzeit rückt mit, auf den " + long(l[i].From).DE + ".", "The parental leave moves along, to " + long(l[i].From).EN + "."})
	}
	// What somebody added to a draft stays, only the days change.
	drafts, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND terms IN ('family/authority', 'family/talk') AND state = 'draft'`, p.ID)
	if err != nil {
		return says, err
	}
	for _, x := range drafts {
		x.Words = strings.NewReplacer(dates...).Replace(x.Words)
		if err := d.savePaper(x); err != nil {
			return says, err
		}
	}
	told, _, err := one(d, count, `SELECT count(*) FROM steps WHERE person = ? AND plan = 'family' AND key = 'payroll' AND done <> ''`, p.ID)
	if err != nil {
		return says, err
	}
	if told > 0 {
		if err := d.exec(`UPDATE steps SET done = '', done_by = '' WHERE person = ? AND plan = 'family' AND key = 'payroll'`, p.ID); err != nil {
			return says, err
		}
	}
	if !d.By.HR { // the letters are the company's business
		return says, nil
	}
	if len(drafts) > 0 {
		says = also(says, Text{"In den Briefen, die noch nicht raus sind, stehen die neuen Tage.", "The letters that are not out yet have the new days."})
	}
	if told > 0 {
		says = also(says, Text{"Das Lohnbüro kennt noch die alten. Die Mail mit den neuen liegt für dich bereit.", "The payroll office still has the old ones. The mail with the new ones is ready for you."})
	}
	return says, nil
}

// follow puts everything where the child's dates want it: the protection in
// the calendar, the steps on their days.
func (d *Do) follow(p Person, c Child) error {
	today := d.today()
	soon := func(day civil.Date) civil.Date { return civil.Max(today, day) }
	steps := []planned{}
	if c.Role == "parent" {
		if c.Born.IsZero() {
			steps = append(steps, planned{"parental", "person", soon(kid(c).ParentalBest.From)})
		}
		return d.plan(p.ID, "family", steps)
	}
	s := c.rests()
	if _, err := d.ruled(c.absence(), p.ID, "maternity", s); err != nil {
		return err
	}
	if err := d.roomBack(c.absence()); err != nil {
		return err
	}
	// An earlier parental leave ends for the new protection (section 16 (3) BEEG).
	if err := d.makeRoom(p.ID, s, c.absence(), append([]string{"parental"}, timeOff...)...); err != nil {
		return err
	}
	if c.Born.IsZero() {
		told, _ := civil.Parse(c.Told[:10])
		steps = append(steps, planned{"authority", "people", told}, planned{"place", "people", told}, planned{"payroll", "people", soon(s.From.Add(-21))}, planned{"birthday", "people", c.Due.Add(21)})
		if c.LeadKnows || p.Lead == "" {
			steps = append(steps, planned{"cover", "lead", soon(s.From.Add(-70))})
		} else {
			steps = append(steps, planned{"lead", "person", soon(s.From.Add(-70))})
		}
	} else {
		steps = append(steps, planned{"born", "people", today})
		if l, err := d.parentalOf(p.ID); err != nil {
			return err
		} else if len(l) == 0 || l[len(l)-1].To.Before(c.Born) {
			steps = append(steps, planned{"parental", "person", today})
		}
	}
	if err := d.plan(p.ID, "family", steps); err != nil {
		return err
	}
	if c.Born.IsZero() {
		return nil
	}
	return d.planReturn(p)
}

// planReturn sees to it that nobody comes back to a surprise: a talk about
// the hours six weeks before, the first day a week before. Only after a long
// time, and anew when its end moves.
func (d *Do) planReturn(p Person) error {
	if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'family' AND key IN ('return', 'back', 'first') AND done = ''`, p.ID); err != nil {
		return err
	}
	s, ok, err := d.stretch(p.ID)
	if err != nil || !ok || s.Days() < 90 || !p.End.IsZero() && !p.End.After(s.To) {
		return err
	}
	if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'family' AND key IN ('return', 'back', 'first')`, p.ID); err != nil {
		return err
	}
	soon := func(days int) civil.Date { return civil.Max(d.today(), s.To.Add(-days)) }
	return d.plan(p.ID, "family", []planned{{"return", "lead", soon(42)}, {"back", "person", soon(42)}, {"first", "lead", soon(7)}})
}

// Birth is the word that a child is here.
type Birth struct {
	Person string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
	Born   civil.Date `json:"born,omitzero" jsonschema:"the birthday; left out: today"`
	Longer *bool      `json:"longer,omitempty" jsonschema:"true: twelve weeks after the birth instead of eight, for twins, a child that came early or has a disability. Never ask which"`
}

// ChildBorn moves the dates to the day the child really came.
func (d *Do) ChildBorn(b Birth) (Told, error) {
	p, err := d.theirs(b.Person)
	if err != nil {
		return Told{}, err
	}
	c, ok, err := d.child(p.ID)
	if err != nil {
		return Told{}, err
	}
	if !ok {
		return Told{}, fault(409, "no-child", Text{"Herzlichen Glückwunsch. Von dem Kind wusste ich noch nichts.", "Congratulations. I did not know of the child yet."}, Text{"Mit dem errechneten Termin rechne ich aus, was euch zusteht.", "With the day it was expected I work out what is yours."}, Text{"Sag mir zuerst, wann es kommen sollte.", "Tell me first when it was due."}, "tellChild")
	}
	if b.Born.IsZero() {
		if b.Born = d.today(); !c.Born.IsZero() {
			b.Born = c.Born
		}
	}
	if b.Born.After(d.today()) || c.Due.Sub(b.Born) > 140 || b.Born.Sub(c.Due) > 42 {
		return Told{}, bad("born", Text{"Der Tag passt nicht.", "The day does not fit."}, Text{"Erwartet war das Kind um den " + long(c.Due).DE + ".", "The child was expected around " + long(c.Due).EN + "."}, Text{"Prüf den Geburtstag, oder ändere zuerst den Termin.", "Check the birthday, or change the expected day first."})
	}
	was, news := *kid(c), c.Born.IsZero()
	c.Born = b.Born
	if b.Longer != nil {
		c.Longer = *b.Longer
	}
	if err := d.saveChild(c); err != nil {
		return Told{}, err
	}
	if err := d.moveParental(was, *kid(c)); err != nil {
		return Told{}, err
	}
	// What was meant for the time before is over.
	if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'family' AND key IN ('authority', 'place', 'payroll', 'birthday', 'lead') AND done = ''`, p.ID); err != nil {
		return Told{}, err
	}
	if news && c.Role == "parent" {
		if err := d.birthday(p, c.Born); err != nil {
			return Told{}, err
		}
	}
	return Told{Kid: *kid(c), News: news}, d.follow(p, c)
}

// birthday gives the other parent the day of the birth off with pay (section
// 616 BGB), if it was a day of work and the contracts do not say otherwise.
func (d *Do) birthday(p Person, day civil.Date) error {
	s, err := d.Settings()
	if err != nil || s.CarePaid == 0 {
		return err
	}
	c, err := d.calendar(p)
	if err != nil || c.job.Due(c.state, day) == 0 {
		return err
	}
	n, _, err := one(d, count, `SELECT (SELECT count(*) FROM absences WHERE person = ?1 AND state IN ('yes', 'asked') AND first <= ?2 AND (last = '' OR last >= ?2)) + (SELECT count(*) FROM days WHERE person = ?1 AND day = ?2 AND confirmed <> '')`, p.ID, day)
	if err != nil || n > 0 {
		return err
	}
	_, err = d.ruled(newID("a"), p.ID, "special", civil.Span{From: day, To: day})
	return err
}

// moveParental takes parental leave asked for before the birth along: what
// began with it or right after the protection still does, and what ended with
// a month of the child's life still does.
func (d *Do) moveParental(was, now Kid) error {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'parental' AND state = 'yes' AND first >= ?`, now.Person, was.Due.Add(-42))
	if err != nil {
		return err
	}
	for _, a := range l {
		if a.First == was.ParentalAt {
			a.First = now.ParentalAt
		}
		for m := 1; m <= 36; m++ {
			if a.Last == was.day().AddMonths(m).Add(-1) {
				a.Last = now.day().AddMonths(m).Add(-1)
				break
			}
		}
		if a.Last.Before(a.First) {
			a.Last = a.First.AddMonths(1).Add(-1)
		}
		if err := d.saveAbsence(a); err != nil {
			return err
		}
	}
	if err := d.exec(`UPDATE wishes SET since = ?1, state = CASE WHEN until < ?1 THEN 'off' ELSE state END WHERE person = ?2 AND kind = 'parental' AND state = 'asked' AND since = ?3`, now.ParentalAt, now.Person, was.ParentalAt); err != nil {
		return err
	}
	if len(l) == 0 {
		return nil
	}
	p, err := d.person(now.Person)
	if err != nil {
		return err
	}
	return d.certify(p)
}

// Loss is the word that a child did not stay.
type Loss struct {
	Person string `json:"person,omitempty" jsonschema:"left out: the person asking"`
	// Nothing here is asked. What was not said has an answer without it.
	On       civil.Date `json:"on,omitzero" jsonschema:"the day, only if they said it; left out: today"`
	Due      civil.Date `json:"due,omitzero" jsonschema:"when it was expected, only if the app did not know and they said so"`
	Works    bool       `json:"works,omitempty" jsonschema:"true: she says by herself that she wants to work and not to take the time"`
	TellLead bool       `json:"tellLead,omitempty" jsonschema:"true: they want who leads them to know, so that nobody asks"`
}

// Quiet is what is left after a loss: a time to rest, and nothing to do.
type Quiet struct {
	Person    string     `json:"person"`
	Rest      civil.Date `json:"rest,omitzero"`      // home until then, with pay and without a doctor's note
	LeadKnew  bool       `json:"leadKnew,omitempty"` // who leads them knew of the child
	Cancelled bool       `json:"-"`                  // something had been prepared
}

// ChildLost takes back all that was prepared, asks nothing, and gives a woman
// the rest the law has for her (section 3 (5) MuSchG). Called again it only
// changes what is said.
func (d *Do) ChildLost(l Loss) (Quiet, error) {
	p, err := d.theirs(l.Person)
	if err != nil {
		return Quiet{}, err
	}
	out := Quiet{Person: p.ID}
	c, ok, err := one(d, scanChild, `SELECT `+childCols+` FROM children WHERE person = ? ORDER BY told DESC, rid DESC LIMIT 1`, p.ID)
	if err != nil {
		return out, err
	}
	if ok && !c.Born.IsZero() && c.Lost.IsZero() && d.today().Sub(c.Born) > 120 {
		ok = false // an older child is not the one they mean
	}
	if !ok {
		c = Child{ID: newID("c"), Person: p.ID, Role: "mother", Told: d.stamp(), Due: l.Due}
	}
	out.Cancelled, out.LeadKnew = ok, c.LeadKnows
	if c.Lost.IsZero() {
		on := l.On
		if on.IsZero() || on.After(d.today()) {
			on = d.today()
		}
		if err := d.takeBack(p.ID, c, on); err != nil {
			return out, err
		}
		if c.Role == "mother" && !c.Due.IsZero() {
			rest, safe := law.AfterLoss(c.Due, on)
			if !c.Born.IsZero() { // it had lived: the time after the birth stays hers
				rest = c.rests().To
				safe = law.SafeAfterBirth(c.Born, c.rests())
			}
			c.SafeTo = safe
			if !rest.Before(on) {
				if err := d.makeRoom(p.ID, civil.Span{From: on, To: rest}, c.absence(), timeOff...); err != nil {
					return out, err
				}
				if _, err := d.ruled(c.absence(), p.ID, "rest", civil.Span{From: on, To: rest}); err != nil {
					return out, err
				}
				if err := d.plan(p.ID, "family", []planned{{"rest", "people", d.today()}}); err != nil {
					return out, err
				}
			}
		}
		// Only that something ended stays, and only for as long as it protects.
		c.Lost, c.Due, c.Born, c.WorksTo, c.Longer = on, civil.Date{}, civil.Date{}, civil.Date{}, false
		if err := d.saveChild(c); err != nil {
			return out, err
		}
	}
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE id = ? AND kind = 'rest' AND state = 'yes'`, c.absence())
	if err != nil || !ok {
		return out, err
	}
	if l.Works { // her own wish, and only hers
		if a.Last = d.today().Add(-1); a.Last.Before(a.First) {
			a.State = "off"
		}
		return out, d.saveAbsence(a)
	}
	out.Rest = a.Last
	return out, nil
}

// takeBack removes every trace of a child that was being prepared for, so
// that nothing comes up again: days, steps, drafts, reminders. Letters that
// went out stay with who looks after people and leave the person's own file.
func (d *Do) takeBack(person string, c Child, on civil.Date) error {
	for _, q := range []string{
		`DELETE FROM notes WHERE kind = 'step' AND EXISTS (SELECT 1 FROM steps s WHERE s.person = ?1 AND s.plan = 'family' AND notes.key LIKE 'step-' || s.id || '-%')`,
		`DELETE FROM notes WHERE kind = 'family' AND about = ?1`,
		`DELETE FROM steps WHERE person = ?1 AND plan = 'family'`,
		`DELETE FROM papers WHERE person = ?1 AND terms LIKE 'family/%' AND state = 'draft'`,
		`UPDATE papers SET seen = 0 WHERE person = ?1 AND terms LIKE 'family/%'`,
		`UPDATE wishes SET state = 'off' WHERE person = ?1 AND kind IN ('parental', 'return') AND state = 'asked'`,
	} {
		if err := d.exec(q, person); err != nil {
			return err
		}
	}
	if err := d.roomBack(c.absence()); err != nil {
		return err
	}
	// Days that lie behind stay days at home. A parental leave that is on ends
	// within three weeks (section 16 (4) BEEG).
	if err := d.exec(`UPDATE absences SET id = ?, kind = 'rest', last = ? WHERE id = ? AND first < ?`, newID("a"), on.Add(-1), c.absence(), on); err != nil {
		return err
	}
	if err := d.exec(`DELETE FROM absences WHERE person = ? AND (id = ? OR kind = 'parental' AND first >= ?)`, person, c.absence(), on); err != nil {
		return err
	}
	if c.Born.IsZero() {
		return nil
	}
	return d.exec(`UPDATE absences SET last = ?2 WHERE person = ?1 AND kind = 'parental' AND state = 'yes' AND last > ?2`, person, on.Add(21))
}

// Safe is a time in which the company may not give notice.
type Safe struct {
	To  civil.Date
	Why Text
}

// protected says whether a notice that arrives on a day is void: around a
// birth (section 17 MuSchG), with parental leave (section 18 BEEG) and care
// leave (section 5 PflegeZG).
func (d *Do) protected(p Person, on civil.Date) (*Safe, error) {
	var out *Safe
	add := func(from, to civil.Date, why Text) {
		if (civil.Span{From: from, To: to}).Has(on) && (out == nil || to.After(out.To)) {
			out = &Safe{to, why}
		}
	}
	kids, err := list(d, scanChild, `SELECT `+childCols+` FROM children WHERE person = ?`, p.ID)
	if err != nil {
		return nil, err
	}
	born := civil.Date{}
	for _, c := range kids {
		if !c.Lost.IsZero() {
			add(civil.Date{}, c.SafeTo, Text{"", ""})
			continue
		}
		born = civil.Max(born, c.day())
		if c.Role == "mother" {
			add(civil.Date{}, kid(c).SafeTo, Text{"wegen des Kindes", "because of the child"})
		}
	}
	type time struct {
		kind, asked string
		civil.Span
	}
	l, err := list(d, func(r scanner) (t time, err error) { return t, r.Scan(&t.kind, &t.asked, &t.From, &t.To) },
		`SELECT kind, asked, first, last FROM absences WHERE person = ?1 AND kind IN ('parental', 'care') AND state = 'yes' AND last >= ?2
		UNION ALL SELECT CASE kind WHEN 'care' THEN 'care' ELSE 'parental' END, asked, since, until FROM wishes WHERE person = ?1 AND state = 'yes' AND until >= ?2 AND (kind = 'care' OR rule LIKE 'beeg%')`, p.ID, on)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		asked, _ := civil.Parse(x.asked[:10])
		if x.kind == "care" {
			add(law.CareSafeFrom(asked, x.From), x.To, Text{"wegen der Pflege", "because of the care"})
		} else {
			add(law.ParentalSafeFrom(asked, born, x.From), x.To, Text{"wegen der Elternzeit", "because of the parental leave"})
		}
	}
	return out, nil
}

// mayEnd stops the company from giving a notice that would be void. Only who
// looks after people learns why.
func (d *Do) mayEnd(p Person, l Leaving) error {
	if l.By != law.Company || l.Allowed {
		return nil
	}
	if !d.By.HR && p.ID != d.By.ID {
		// Who leads someone does not give notice, and may not guess a reason here: the same for everyone.
		return fault(403, "not-yours", Text{"Eine Kündigung klärt hier, wer sich um Personal kümmert.", "Who looks after people sees to a notice here."},
			Text{"Ob eine geht und bis wann, hängt an der ganzen Akte, und die ist nicht für dich offen.", "Whether one is possible and by when depends on the whole file, which is not open to you."}, d.askThem(), "")
	}
	s, err := d.protected(p, l.Arrives)
	if err != nil || s == nil {
		return err
	}
	why := Text{fmt.Sprintf("%s ist %s bis zum %s geschützt. Eine Kündigung bis dahin wäre ungültig, auch in der Probezeit.", first(p.Name), s.Why.DE, long(s.To).DE),
		fmt.Sprintf("%s is protected %s until %s. A notice before then would be void, also in the trial period.", first(p.Name), s.Why.EN, long(s.To).EN)}
	return fault(409, "protected", Text{"Gerade darf die Firma " + first(p.Name) + " nicht kündigen.", "The company may not give " + first(p.Name) + " notice right now."},
		Text{strings.ReplaceAll(why.DE, "  ", " "), strings.ReplaceAll(why.EN, "  ", " ")},
		Text{"Sprecht miteinander, eine Einigung geht immer. Nur die Behörde für Arbeitsschutz deines Landes kann eine Kündigung ausnahmsweise erlauben, vorher und schriftlich.", "Talk to each other, you can always agree. Only the authority for occupational safety of your state can allow a notice as an exception, beforehand and in writing."}, "")
}

// ParentalAsk is what somebody wants to take of their parental leave.
type ParentalAsk struct {
	Person   string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
	Sections []Section  `json:"sections" jsonschema:"three at most over the years"`
	Born     civil.Date `json:"born,omitzero" jsonschema:"the birthday of a child the app does not know yet; to look at it only, also the expected day"`
	Role     string     `json:"role,omitempty" jsonschema:"with an expected day: mother if the asker is expecting the child herself, else parent"`
}

// Section is a part of the time as it is asked for.
type Section struct {
	From civil.Date `json:"from,omitzero" jsonschema:"left out: right after the protection for a mother, from the birth for the other parent"`
	To   civil.Date `json:"to" jsonschema:"the last day"`
}

// ParentalLook is what becomes of it.
type ParentalLook struct {
	Sections []Leg `json:"sections"`
	// Binds is the day to which this answer holds: the first two years are
	// said at once, the third later (section 16 (1) BEEG).
	Binds  civil.Date `json:"binds,omitzero"`
	Back   civil.Date `json:"back,omitzero"` // the first day of work after the last section
	Wishes []Wish     `json:"wishes"`        // what needs a yes, once it is asked for
	Says   []Text     `json:"says" jsonschema:"what else they have to know, such as the best days to ask for it: say it"`
}

// Leg is a section of parental leave.
type Leg struct {
	civil.Span
	// Holds is the first day nobody can say no to; later than From when it was
	// asked for too late.
	Holds civil.Date `json:"holds"`
	Asks  bool       `json:"asks,omitempty"` // the fourth section: only with a yes
	// Best are the days to ask for it. Sooner leaves them without the
	// protection from a notice until the first of them, later is too late.
	Best civil.Span `json:"best,omitzero"`
}

// LookAtParental answers what a wish for parental leave comes to.
func (d *Do) LookAtParental(k ParentalAsk) (ParentalLook, error) {
	p, err := d.theirs(k.Person)
	if err != nil {
		return ParentalLook{}, err
	}
	if k.Born.After(d.today()) { // nobody has to be told of a child to look at its dates
		if err := cmp.Or(d.expected(k.Born), carries(k.Role)); err != nil {
			return ParentalLook{}, err
		}
		return d.lookAtParental(p, Child{Role: k.Role, Due: k.Born}, k)
	}
	c, _, err := d.parentOf(p, k.Born)
	if err != nil {
		return ParentalLook{}, err
	}
	return d.lookAtParental(p, c, k)
}

// parentOf finds the child a parental leave is for, or names a new one with
// its birthday.
func (d *Do) parentOf(p Person, born civil.Date) (Child, bool, error) {
	if !born.IsZero() {
		c, ok, err := one(d, scanChild, `SELECT `+childCols+` FROM children WHERE person = ? AND born = ? AND lost = ''`, p.ID, born)
		if err != nil || ok {
			return c, false, err
		}
		if born.After(d.today()) {
			return c, false, fault(409, "not-told", Text{"Das Kind ist noch unterwegs.", "The child is still on its way."}, Text{"Damit alles mitrückt, wenn es früher oder später kommt, muss es hier zuerst stehen.", "It has to be in here first, so that everything moves along if it comes sooner or later."}, Text{"Erzähl mir von dem Kind, dann nimmst du die Elternzeit.", "Tell me of the child, then take the leave."}, "tellChild")
		}
		if !born.AddMonths(96).After(d.today()) {
			return c, false, bad("born", Text{"Der Geburtstag passt nicht.", "The birthday does not fit."}, Text{"Elternzeit gibt es bis zum achten Geburtstag eines Kindes.", "Parental leave is there until a child's eighth birthday."}, Text{"Prüf das Jahr.", "Check the year."})
		}
		return Child{ID: newID("c"), Person: p.ID, Role: "parent", Due: born, Born: born, Told: d.stamp()}, true, nil
	}
	c, ok, err := d.child(p.ID)
	if err == nil && !ok {
		err = fault(409, "no-child", Text{"Für welches Kind ist die Elternzeit?", "Which child is the parental leave for?"}, Text{"Vom Geburtstag hängt ab, wie lange und bis wann sie geht.", "How long it goes and until when depends on the birthday."}, Text{"Nenn mir den Geburtstag, oder den Termin, wenn es noch unterwegs ist.", "Name the birthday, or the expected day if it is still on its way."}, "")
	}
	return c, false, err
}

func (d *Do) lookAtParental(p Person, c Child, k ParentalAsk) (out ParentalLook, err error) {
	out.Sections, out.Wishes = []Leg{}, []Wish{}
	x := kid(c)
	had, err := d.parentalOf(p.ID)
	if err != nil {
		return out, err
	}
	had = slices.DeleteFunc(had, func(s civil.Span) bool { return s.To.Before(c.day()) }) // for an older child
	all := had
	for _, part := range k.Sections {
		s := civil.Span(part)
		if s.From.IsZero() {
			s.From = civil.Max(x.ParentalAt, d.today())
		}
		if s.To.Before(s.From) || s.From.Before(c.day()) {
			return out, bad("days", Text{"Von wann bis wann?", "From when to when?"}, Text{"Elternzeit beginnt frühestens mit der Geburt, und der letzte Tag kommt nach dem ersten.", "Parental leave begins with the birth at the earliest, and its last day comes after the first."}, Text{"Nenn mir beide Tage noch einmal.", "Name both days again."})
		}
		// Sections that follow on each other are one.
		if n := len(all); n > 0 && s.From == all[n-1].To.Add(1) {
			all = append(slices.Clone(all[:n-1]), civil.Span{From: all[n-1].From, To: s.To})
		} else {
			all = append(slices.Clone(all), s)
		}
		leg := Leg{Span: s, Holds: law.ParentalFrom(d.today(), c.day(), s.From), Asks: len(all) > 3}
		leg.Best, _ = x.best(s.From)
		out.Sections = append(out.Sections, leg)
		out.Back = civil.Max(out.Back, s.To)
	}
	if len(k.Sections) == 0 {
		return out, bad("days", Text{"Von wann bis wann?", "From when to when?"}, Text{"Elternzeit geht in bis zu drei Abschnitten.", "Parental leave goes in up to three sections."}, Text{"Nenn mir den ersten und den letzten Tag.", "Name the first and the last day."})
	}
	protected := 0
	if c.Role == "mother" {
		protected = x.Rests.To.Sub(c.day()) + 1
	}
	third, eighth := c.day().AddMonths(36), c.day().AddMonths(96)
	for _, code := range law.CheckParental(c.day(), protected, all) {
		switch code {
		case law.ParentalOver:
			return out, bad(code, Text{"Das ist mehr als drei Jahre.", "That is more than three years."}, Text{"Jedes Elternteil hat für ein Kind drei Jahre. Was du schon hattest, zählt mit, auch der Mutterschutz nach der Geburt.", "Each parent has three years for a child. What you had already counts, the protection after the birth too."}, Text{"Kürze den letzten Abschnitt.", "Make the last section shorter."})
		case law.ParentalLateHalf:
			return out, bad(code, Text{"So viel geht nach dem dritten Geburtstag nicht.", "That much does not work after the third birthday."}, Text{"Von den drei Jahren kannst du zwei nach dem " + long(third).DE + " nehmen.", "Of the three years you can take two after " + long(third).EN + "."}, Text{"Nimm vorher mehr oder danach weniger.", "Take more before it or less after."})
		case law.ParentalEight:
			return out, bad(code, Text{"Das ist zu spät für Elternzeit.", "That is too late for parental leave."}, Text{"Sie geht bis zum Tag vor dem achten Geburtstag, dem " + long(eighth.Add(-1)).DE + ".", "It goes to the day before the eighth birthday, " + long(eighth.Add(-1)).EN + "."}, Text{"Wähle frühere Tage.", "Pick earlier days."})
		}
	}
	if two := c.day().AddMonths(24).Add(-1); len(had) == 0 && k.Sections[0].From.Before(two) {
		out.Binds = two
	}
	if out.Back, err = d.workday(p, out.Back.Add(1)); err != nil {
		return out, err
	}
	if out.Says, err = d.whenToAsk(p, c, out.Sections[0]); err != nil {
		return out, err
	}
	money := []Text{{"In der Elternzeit zahlt die Firma kein Gehalt. Elterngeld beantragt " + first(p.Name) + " selbst, bald nach der Geburt.", "The company pays nothing during parental leave. " + first(p.Name) + " applies for the parental allowance, soon after the birth."}}
	if p.ID == d.By.ID {
		if money, err = d.allowance(c, out.Sections[0].From); err != nil {
			return out, err
		}
	}
	out.Says = append(out.Says, money...)
	return out, nil
}

// whenToAsk says when parental leave is best asked for. It is never refused for
// being early: it is their right, and they know why they ask.
func (d *Do) whenToAsk(p Person, c Child, s Leg) ([]Text, error) {
	today := d.today()
	if s.Best.From.IsZero() || today.After(s.Best.To) {
		return []Text{}, nil
	}
	since, by, week := long(s.Best.From), long(s.Best.To), d.Stretch(s.Best.From, s.Best.To)
	if p.ID != d.By.ID {
		if !s.Best.From.After(today) {
			return []Text{}, nil
		}
		return []Text{{"Wegen der Elternzeit darf die Firma " + first(p.Name) + " ab dem " + since.DE + " nicht mehr kündigen.", "Because of the parental leave the company may not give " + first(p.Name) + " notice from " + since.EN + " on."}}, nil
	}
	if !s.Best.From.After(today) {
		return []Text{{"Jetzt ist die beste Zeit dafür: Sobald du fragst, darf dir die Firma nicht mehr kündigen, und bis zum " + by.DE + " gilt jeder Tag.", "Now is the best time for it: once you ask, the company may not give you notice, and until " + by.EN + " every day holds."}}, nil
	}
	x := Text{"Am besten meldest du sie erst " + week.DE + " an. Vor einer Kündigung schützt dich die Elternzeit ab dem " + since.DE + ", auch wenn du sie früher anmeldest. Nach dem " + by.DE + " ist es für die ersten Tage zu spät.",
		"It is best to ask for it only " + week.EN + ". Parental leave protects you from a notice from " + since.EN + " on, even if you ask for it sooner. After " + by.EN + " it is too late for the first days."}
	if n, _, err := one(d, count, `SELECT count(*) FROM steps WHERE person = ? AND plan = 'family' AND key = 'parental' AND done = '' AND due = ?`, p.ID, s.Best.From); err != nil {
		return nil, err
	} else if n > 0 && c.ID != "" {
		x = also(x, Text{"Ich erinnere dich daran.", "I remind you."})
	}
	return []Text{x}, nil
}

// TakeParental enters parental leave. It is a right: whoever asks in time has
// it, and the certificate the company owes is drafted at once (section 16
// BEEG). What was asked for too late, and a fourth section, waits for a yes.
func (d *Do) TakeParental(k ParentalAsk) (ParentalLook, error) {
	p, err := d.theirs(k.Person)
	if err != nil {
		return ParentalLook{}, err
	}
	c, news, err := d.parentOf(p, k.Born)
	if err != nil {
		return ParentalLook{}, err
	}
	out, err := d.lookAtParental(p, c, k)
	if err != nil {
		return out, err
	}
	for _, s := range out.Sections {
		if err := d.clash(p, s.Span, "parental", "maternity", "rest", "care", "cure"); err != nil {
			return out, err
		}
	}
	if news {
		if err := d.saveChild(c); err != nil {
			return out, err
		}
	}
	for _, s := range out.Sections {
		sure := s.Span
		sure.From = civil.Max(s.From, s.Holds)
		if s.Asks {
			sure.To = sure.From.Add(-1)
		}
		if ask := (civil.Span{From: s.From, To: sure.From.Add(-1)}); s.Asks || !ask.To.Before(ask.From) {
			if s.Asks {
				ask.To = s.To
			}
			w, err := d.wish(Wish{Person: p.ID, Kind: "parental", Since: ask.From, Until: civil.Min(ask.To, s.To), Rule: "beeg-16", Holds: s.Holds, AnswerBy: d.today().Add(28)})
			if err != nil {
				return out, err
			}
			out.Wishes = append(out.Wishes, w)
		}
		if sure.To.Before(sure.From) {
			continue
		}
		a, err := d.ruled(newID("a"), p.ID, "parental", sure)
		if err != nil {
			return out, err
		}
		if err := d.makeRoom(p.ID, sure, a.ID, timeOff...); err != nil {
			return out, err
		}
	}
	if s := out.Sections[0].Best.From; s.After(d.today()) && p.ID == d.By.ID { // no advice any more, only what holds
		out.Says[0] = Text{"Vor einer Kündigung schützt dich die Elternzeit ab dem " + long(s).DE + ".", "Parental leave protects you from a notice from " + long(s).EN + " on."}
	}
	return out, d.parentalChanged(p)
}

// parentalChanged sees to what hangs on the days of a parental leave: the
// certificate, who stands in, and the way back.
func (d *Do) parentalChanged(p Person) error {
	if err := d.stepDone(p.ID, "parental", d.By.ID, ""); err != nil {
		return err
	}
	if err := d.certify(p); err != nil {
		return err
	}
	if l, err := d.parentalOf(p.ID); err != nil {
		return err
	} else if n := len(l); n > 0 && l[n-1].To.After(d.today()) {
		if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'family' AND key = 'cover'`, p.ID); err != nil {
			return err
		}
		if err := d.plan(p.ID, "family", []planned{{"cover", "lead", d.today()}}); err != nil {
			return err
		}
	}
	return d.planReturn(p)
}

// clash refuses days that are taken by something a right does not push aside.
func (d *Do) clash(p Person, s civil.Span, kinds ...string) error {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND kind <> 'sick' AND first <= ? AND (last = '' OR last >= ?)`, p.ID, s.To, s.From)
	if err != nil {
		return err
	}
	for _, a := range l {
		if len(kinds) == 0 || slices.Contains(kinds, a.Kind) {
			return d.taken(p, a)
		}
	}
	return nil
}

// SickChild is a word that someone stays at home with a sick child.
type SickChild struct {
	Person string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
	First  civil.Date `json:"first,omitzero" jsonschema:"left out: today"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"left out: that one day"`
}

// ChildDays are the days at home with a sick child in a year.
type ChildDays struct {
	Year int     `json:"year"`
	Used float64 `json:"used"`
	// The insurer pays for so many days a year: with one child, and with
	// several together. Who is alone with a child has twice as many.
	One int `json:"one"`
	All int `json:"all"`
	// Paid are the working days the company goes on paying first, each time.
	Paid int  `json:"paid"`
	Says Text `json:"says" jsonschema:"who pays for such days, in sentences"`
}

// AtHome is a time at home for a child or a relative with what follows.
type AtHome struct {
	Absence
	Year ChildDays `json:"year"`
	// PaidTo: the company goes on paying to this day, the insurer from the
	// next one on.
	PaidTo civil.Date `json:"paidTo,omitzero"`
	Wish   *Wish      `json:"wish,omitempty"` // the part of a longer time that needs a yes
	// Says is what was entered where part of the days was free already.
	Says *Text `json:"says,omitempty"`
	// More are the other stretches of it, where time off lies in between.
	More []Absence `json:"more,omitempty"`
	// Holds is the first day of a longer time nobody can say no to.
	Holds civil.Date `json:"holds,omitzero"`
}

func (d *Do) childDays(p Person, year int) (ChildDays, error) {
	out := ChildDays{Year: year}
	out.One, out.All = law.ChildSickDays(year)
	var err error
	if out.Used, err = d.daysOf(p, "child", year); err != nil {
		return out, err
	}
	if out.Paid, err = d.paidDays(p, d.today()); err != nil {
		return out, err
	}
	say := func(de, en string) {
		if out.Says.DE != "" {
			de, en = " "+de, " "+en
		}
		out.Says = Text{out.Says.DE + de, out.Says.EN + en}
	}
	mine, name := p.ID == d.By.ID, first(p.Name)
	pick := func(you, they string) string {
		if mine {
			return you
		}
		return they
	}
	switch out.Paid {
	case 0:
		say("Die Firma zahlt an solchen Tagen kein Gehalt.", "The company does not pay such days.")
	case 1:
		say("Am ersten Arbeitstag läuft das Gehalt weiter, jedes Mal neu.", "Pay goes on for the first working day, each time anew.")
	default:
		say(fmt.Sprintf("In den ersten %d Arbeitstagen läuft das Gehalt weiter, jedes Mal neu.", out.Paid), fmt.Sprintf("Pay goes on for the first %d working days, each time anew.", out.Paid))
	}
	// Section 45 (1), (2) and (2a) SGB V.
	then, en := "Danach", "After that"
	if out.Paid == 0 {
		then, en = "Dafür", "Instead"
	}
	say(fmt.Sprintf("%s zahlt die Krankenkasse, meist 90 Prozent vom Netto: %d bis zu %d Tage für ein Kind und %d für alle zusammen, doppelt so viele, wenn %s allein %s.", then, year, out.One, out.All, pick("du", name), pick("erziehst", "erzieht")),
		fmt.Sprintf("%s the health insurer pays, mostly 90 percent of the net pay: in %d up to %d days for one child and %d for all together, twice as many for a single parent.", en, year, out.One, out.All))
	say("Das gilt für gesetzlich Versicherte mit Kindern unter zwölf, und die Praxis muss es vom ersten Tag an bescheinigen, oft genügt ein Anruf.", "That holds with statutory insurance and a child under twelve, and the practice has to certify it from the first day on, often a call is enough.")
	if out.Used > 0 {
		n := daysText(out.Used)
		say("Bisher waren es in dem Jahr "+n.DE+".", "So far it was "+n.EN+" that year.")
	}
	return out, nil
}

// paidDays are how many working days the company pays each time someone stays
// at home for a child or a relative (section 616 BGB), as the rules say, and
// six weeks for an apprentice (section 19 BBiG).
func (d *Do) paidDays(p Person, on civil.Date) (int, error) {
	set, err := d.Settings()
	if err != nil {
		return 0, err
	}
	t, err := d.terms(p.ID)
	n := set.CarePaid
	for _, x := range t {
		if x.Kind == "trainee" && !x.Since.After(on) {
			n = 30
		}
	}
	return n, err
}

// daysOf counts the working days of a kind of absence in a year.
func (d *Do) daysOf(p Person, kind string, year int) (n float64, err error) {
	in := civil.Span{From: civil.YearStart(year), To: civil.YearEnd(year)}
	l, err := list(d, scanSpan, `SELECT first, last FROM absences WHERE person = ? AND kind = ? AND state = 'yes' AND first <= ? AND last >= ?`, p.ID, kind, in.To, in.From)
	if err != nil || len(l) == 0 {
		return 0, err
	}
	c, err := d.calendar(p)
	for _, s := range l {
		if cut, ok := s.Cut(in); ok {
			n += c.days(Absence{}, cut)
		}
	}
	return n, err
}

// sudden is how many days ahead care still counts as needed at short notice.
// Only such days are paid (section 616 BGB), a planned care leave is not
// (section 3 PflegeZG).
const sudden = 7

// paidTo is the last day the company pays in such a time. Zero: none.
func (d *Do) paidTo(p Person, c calendar, a Absence) (to civil.Date, err error) {
	s := a.span(d.today())
	n, err := d.paidDays(p, s.From)
	if err != nil || a.Kind == "care" && s.From.Sub(d.date(a.Asked)) > sudden {
		return to, err
	}
	for day := range s.Each {
		if n > 0 && c.job.Due(c.state, day) > 0 && c.free[day] < 1 {
			to = day
			n--
		}
	}
	return to, nil
}

// atHome enters it, joined to a time of the same kind right before it, and
// says what follows.
func (d *Do) atHome(p Person, c calendar, kind string, s civil.Span) (AtHome, error) {
	a, on, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = ? AND state = 'yes' AND first <= ? AND last >= ? ORDER BY first DESC LIMIT 1`, p.ID, kind, s.To, s.From.Add(-4))
	if err != nil {
		return AtHome{}, err
	}
	between := s.From.Add(-1)
	for on && between.After(a.Last) && c.job.Due(c.state, between) == 0 {
		between = between.Add(-1)
	}
	if on && !between.After(a.Last) {
		s = civil.Span{From: civil.Min(a.First, s.From), To: civil.Max(a.Last, s.To)}
		a.First, a.Last = s.From, s.To
		err = d.saveAbsence(a)
	} else {
		a, err = d.ruled(newID("a"), p.ID, kind, s)
	}
	if err != nil {
		return AtHome{}, err
	}
	out := AtHome{Absence: a}
	out.Days = c.days(a, s)
	if out.PaidTo, err = d.paidTo(p, c, a); err != nil {
		return out, err
	}
	out.Year, err = d.childDays(p, s.To.Year())
	return out, err
}

// SickChild enters days at home with a sick child. Nobody agrees to them: the
// child needs someone (section 45 (3) SGB V, section 275 (3) BGB).
func (d *Do) SickChild(k SickChild) (AtHome, error) {
	if k.First.IsZero() {
		k.First = d.today()
	}
	if k.Last.IsZero() {
		k.Last = k.First
	}
	if k.Last.Sub(k.First) > 60 {
		return AtHome{}, bad("long", Text{"Das ist sehr lange für einmal.", "That is very long for one time."}, Text{"Die Krankenkasse zahlt nur eine begrenzte Zahl von Tagen im Jahr.", "The health insurer pays only a limited number of days a year."}, Text{"Trag erst einmal die nächsten Tage ein. Verlängern geht jederzeit.", "Enter the next days for now. You can add more at any time."})
	}
	p, err := d.may(k.Person)
	if err != nil {
		return AtHome{}, err
	}
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND kind NOT IN ('child', 'sick') AND half = 0 AND first <= ? AND (last = '' OR last >= ?) ORDER BY first`, p.ID, k.Last, k.First)
	if err != nil {
		return AtHome{}, err
	}
	// Days somebody is off anyway need nothing. The rest is entered.
	need, had := []civil.Span{{From: k.First, To: k.Last}}, []Absence{}
	for _, a := range l {
		had = append(had, a)
		last := need[len(need)-1]
		need = append(need[:len(need)-1], civil.Span{From: last.From, To: civil.Min(last.To, a.First.Add(-1))}, civil.Span{From: civil.Max(last.From, a.span(k.Last).To.Add(1)), To: last.To})
	}
	c, err := d.calendar(p)
	if err != nil {
		return AtHome{}, err
	}
	need = slices.DeleteFunc(need, func(s civil.Span) bool { return s.To.Before(s.From) || c.days(Absence{}, s) == 0 })
	if len(need) == 0 {
		if p.Start.IsZero() || k.Last.Before(k.First) {
			_, _, err := d.check(Ask{Person: p.ID, Kind: "unpaid", First: k.First, Last: k.Last})
			return AtHome{}, err
		}
		return AtHome{}, d.offThen(p, c, k, had)
	}
	out := AtHome{}
	for i, s := range need {
		// What still waits for an answer stands in the way, and says so.
		if _, _, err := d.check(Ask{Person: p.ID, Kind: "unpaid", First: s.From, Last: s.To, along: "child"}); err != nil {
			return AtHome{}, err
		}
		x, err := d.atHome(p, c, "child", s)
		if err != nil {
			return AtHome{}, err
		}
		if i == 0 {
			out = x
			continue
		}
		out.More, out.Year = append(out.More, x.Absence), x.Year
	}
	if len(had) > 0 {
		de, en := []string{}, []string{}
		for _, s := range need {
			de, en = append(de, stretch(s.From, s.To).DE), append(en, stretch(s.From, s.To).EN)
		}
		you, one := "hast du", "you are"
		if p.ID != d.By.ID {
			you, one = "hat "+first(p.Name), first(p.Name)+" is"
		}
		out.Says = &Text{"Eingetragen ist " + noStop(and(de, "und")) + ". An den anderen Tagen " + you + " ohnehin frei, da ändert sich nichts.", "Entered is " + and(en, "and") + ". On the other days " + one + " off anyway, nothing changes there."}
	}
	return out, nil
}

// offThen says why there is nothing to enter. Leave does not come back for a
// sick child: section 9 BUrlG is about one's own illness (LAG Berlin-Brandenburg,
// 11 Sa 1475/10).
func (d *Do) offThen(p Person, c calendar, k SickChild, had []Absence) error {
	mine, name := p.ID == d.By.ID, first(p.Name)
	why, leave := []Text{}, false
	for _, a := range had {
		what := kindText[a.Kind]
		if _, private := family[a.Kind]; private && !mine && !d.By.HR {
			what = Text{"frei", "time off"}
		}
		leave = leave || a.Kind == "leave"
		at := stretch(a.First, a.Last)
		why = append(why, Text{what.DE + " " + at.DE, what.EN + " " + at.EN})
	}
	for day := range (civil.Span{From: k.First, To: k.Last}).Each {
		if h := civil.Holiday(c.state, day); h != "" {
			why = append(why, Text{"Feiertag am " + short(day).DE, "a public holiday on " + short(day).EN})
		}
	}
	head, off := Text{"Da ist " + name + " ohnehin nicht bei der Arbeit.", name + " is not at work then anyway."}, Text{"An diesen Tagen arbeitet " + name + " nicht.", name + " does not work on these days."}
	next := Text{"Es ist nichts einzutragen.", "There is nothing to enter."}
	if mine {
		head, off = Text{"Du musst nichts melden.", "You do not have to report anything."}, Text{"An diesen Tagen arbeitest du nicht.", "You do not work on these days."}
		next = Text{"Bleib einfach bei deinem Kind. Gute Besserung.", "Just stay with your child. Get well soon."}
	}
	if len(why) > 0 {
		de, en := []string{}, []string{}
		for _, w := range why {
			de, en = append(de, w.DE), append(en, w.EN)
		}
		off = Text{name + " hat ohnehin frei: " + noStop(and(de, "und")) + ".", name + " is off anyway: " + and(en, "and") + "."}
		if mine {
			off = Text{"Du hast ohnehin frei: " + noStop(and(de, "und")) + ".", "You are off anyway: " + and(en, "and") + "."}
		}
	}
	if leave {
		off.DE += " Urlaubstage kommen für ein krankes Kind nicht zurück, nur wenn man selbst krank ist."
		off.EN += " Days of leave do not come back for a sick child, only if one is sick oneself."
	}
	return fault(409, "free-anyway", head, off, next, "")
}

// Care is a word that a close relative needs someone.
type Care struct {
	Person string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
	First  civil.Date `json:"first,omitzero" jsonschema:"left out: today"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"left out: that one day"`
	Hours  float64    `json:"hours,omitempty" jsonschema:"only if they want to go on working some hours a week meanwhile"`
}

// CareFor gives the days somebody needs for a relative: up to ten working
// days at once when it comes suddenly (section 2 PflegeZG), a longer time as a
// right with more than fifteen people here and ten working days ahead
// (section 3 PflegeZG), and as a wish otherwise.
func (d *Do) CareFor(k Care) (AtHome, error) {
	today := d.today()
	if k.First.IsZero() {
		k.First = today
	}
	if k.Last.IsZero() {
		k.Last = k.First
	}
	who, err := d.theirs(k.Person)
	if err != nil {
		return AtHome{}, err
	}
	p, c, err := d.check(Ask{Person: who.ID, Kind: "unpaid", First: k.First, Last: k.Last, along: "care"})
	if err != nil {
		return AtHome{}, err
	}
	if k.Last.After(k.First.AddMonths(24)) {
		return AtHome{}, bad("long", Text{"So lange geht es nicht am Stück.", "It does not go that long at a stretch."}, Text{"Für die Pflege sind höchstens zwei Jahre vorgesehen.", "Two years are the most for care."}, Text{"Wähle einen früheren letzten Tag.", "Pick an earlier last day."})
	}
	used, err := d.daysOf(p, "care", k.First.Year())
	if err != nil {
		return AtHome{}, err
	}
	now, rest := civil.Span{From: k.First, To: k.First.Add(-1)}, civil.Span{From: k.First, To: k.Last}
	if k.Hours == 0 && k.First.Sub(today) <= sudden {
		n := law.CareDays - int(used)
		for day := k.First; !day.After(k.Last); day = day.Add(1) {
			if c.job.Due(c.state, day) > 0 && c.free[day] < 1 {
				if n--; n < 0 {
					break
				}
			}
			now.To = day
		}
		rest.From = now.To.Add(1)
	}
	out := AtHome{}
	heads, err := d.heads(true)
	if err != nil {
		return out, err
	}
	if !rest.To.Before(rest.From) {
		if heads > law.CareHeads && k.Hours == 0 && !k.Last.After(k.First.AddMonths(law.CareMonths)) {
			out.Holds = today
			for n := 0; n <= law.CareWarn; {
				if out.Holds = out.Holds.Add(1); out.Holds.Weekday()%6 != 0 && civil.Holiday(c.state, out.Holds) == "" {
					n++
				}
			}
			if sure := (civil.Span{From: civil.Max(rest.From, out.Holds), To: rest.To}); !sure.To.Before(sure.From) {
				if now.To.Before(now.From) {
					now = sure
				} else {
					now.To = sure.To // the days until then are short; who would send them back in between
				}
				rest.To = now.From.Add(-1)
			}
		}
		if !rest.To.Before(rest.From) {
			w := Wish{Person: p.ID, Kind: "care", Since: rest.From, Until: rest.To, Rule: "pflegezg-3", Holds: rest.From, AnswerBy: today.Add(28)}
			if k.Hours > 0 {
				w.Week = scaled(c.job, rest.From, int(k.Hours*60+.5))
			}
			if w, err = d.wish(w); err != nil {
				return out, err
			}
			out.Wish = &w
		}
	}
	if now.To.Before(now.From) {
		out.Person, out.Kind, out.First, out.Last, out.State = p.ID, "care", k.First, k.Last, "asked"
		return out, nil
	}
	in, err := d.atHome(p, c, "care", now)
	in.Wish, in.Holds = out.Wish, out.Holds
	return in, err
}

// heads counts the people who work here today. Apprentices and interns count
// for care only (section 7 (1) PflegeZG, section 8 (7) TzBfG).
func (d *Do) heads(all bool) (int, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM people p WHERE start <> '' AND start <= ?1 AND (end = '' OR end >= ?1)
		AND (?2 OR coalesce((SELECT kind FROM terms t WHERE t.person = p.id AND since <= ?1 ORDER BY since DESC LIMIT 1), '') NOT IN ('trainee', 'intern'))`, d.today(), all)
	return n, err
}
