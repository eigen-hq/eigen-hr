package hr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// HoursAccount is someone's hours account and how it came about: Before, and what
// each month did, add up to Balance. Nothing else touches it.
type HoursAccount struct {
	Person  string     `json:"person"`
	Name    string     `json:"name"`
	Balance int        `json:"balance"`
	Before  int        `json:"before"`         // brought along from before the first day here
	Since   civil.Date `json:"since,omitzero"` // the first day that has to be told here
	// Months are those with something in them, the oldest first.
	Months []HoursMonth `json:"months"`
	// Limit is how far it may go either way before the app recommends something.
	Limit int `json:"limit"`
	// Planned are the hours that days off in lieu will still take.
	Planned int `json:"planned"`
	// Hourly: every hour is paid with its month, so the account stands still.
	Hourly bool         `json:"hourly,omitempty"`
	Advice *HoursAdvice `json:"advice,omitempty"`
	// Suggest is the advice in words, with its button for who may press it.
	Suggest *Wait `json:"suggest,omitempty"`
	// PayMonth is the payroll month hours paid out now go into, for who pays them.
	PayMonth civil.Date `json:"payMonth,omitzero"`
}

// HoursMonth is what a month did to the account: Worked less Due, and what
// was entered by hand.
type HoursMonth struct {
	Month   civil.Date   `json:"month"`
	Worked  int          `json:"worked"` // on days that count
	Due     int          `json:"due"`
	Entries []HoursEntry `json:"entries"`
	Moves   int          `json:"moves"`         // all of it together
	Balance int          `json:"balance"`       // after this month
	Open    int          `json:"open"`          // days nobody has told; they do not count yet
	Sent    bool         `json:"sent,omitzero"` // the payroll has it
}

// HoursEntry is time put on the account or taken off it by hand.
type HoursEntry struct {
	ID      string     `json:"id"`
	Kind    string     `json:"kind"` // paid: overtime paid out, corrected
	Day     civil.Date `json:"day"`
	Minutes int        `json:"minutes"`
	Why     string     `json:"why,omitempty"`
	By      string     `json:"by,omitempty"` // who did it, by name
}

// HoursAdvice is the one thing to do about an account that went far.
type HoursAdvice struct {
	Kind    string      `json:"kind"`           // off: days off in lieu, pay: pay hours out, more: work a little longer
	Days    *civil.Span `json:"days,omitempty"` // the days off the team can spare
	Month   civil.Date  `json:"month,omitzero"` // the payroll month it goes into
	Minutes int         `json:"minutes"`        // what it evens out; for more: a day
	Until   civil.Date  `json:"until,omitzero"` // when it is even that way
	Why     Text        `json:"why"`
}

// Overtime paid out leaves the account the moment it is in a payroll month,
// also one that has not gone out yet.
const entries = `SELECT id, 'paid' kind, month day, -minutes minutes, title why, by, person FROM extras WHERE minutes <> 0
	UNION ALL SELECT id, 'corrected', day, minutes, why, by, person FROM corrections`

// entered is what all entries of someone's account add up to.
func (d *Do) entered(person string) (int, error) {
	n, _, err := one(d, count, `SELECT coalesce(sum(minutes), 0) FROM (`+entries+`) WHERE person = ?`, person)
	return n, err
}

// hourly says that someone was paid by the hour on a day.
func (c calendar) hourly(day civil.Date) bool {
	hour := false
	for _, t := range c.terms {
		if !t.Since.After(day) {
			hour = t.PayPer == "hour"
		}
	}
	return hour
}

// weekly are the minutes agreed on for a week now.
func (c calendar) weekly(day civil.Date) int {
	t, _ := c.job.At(day)
	return t.Pattern.Weekly()
}

// limit is how far an account may go for someone with these weekly hours: the
// company's rule is for a week of forty.
func (s Settings) limit(weekly int) int { return s.Hours * 60 * weekly / 2400 }

// HoursAccount shows how someone's hours account came about, and what to do if it
// went far.
func (d *Do) HoursAccount(person string) (HoursAccount, error) {
	p, err := d.may(person)
	if err != nil {
		return HoursAccount{}, err
	}
	today := d.today()
	since := civil.Max(p.TimeFrom, p.Start)
	out := HoursAccount{Person: p.ID, Name: p.Name, Before: p.TimeBefore, Since: since, Months: []HoursMonth{}}
	span := civil.Span{From: today, To: today}
	told, _, err := one(d, text, `SELECT coalesce(min(day), '') FROM days WHERE person = ? AND confirmed <> ''`, p.ID)
	if err != nil {
		return out, err
	}
	for _, day := range []civil.Date{since, civil.Must(told)} {
		if !since.IsZero() && !day.IsZero() && day.Before(span.From) {
			span.From = day
		}
	}
	s, err := d.sheet(p, span, nil)
	if err != nil {
		return out, err
	}
	by := map[civil.Date]*HoursMonth{}
	month := func(day civil.Date) *HoursMonth {
		first := day.MonthStart()
		if by[first] == nil {
			by[first] = &HoursMonth{Month: first, Entries: []HoursEntry{}}
		}
		return by[first]
	}
	for _, x := range s.Days {
		if since.IsZero() || x.Day.Before(since) && x.State != "done" {
			continue
		}
		m := month(x.Day)
		if x.State == "open" && x.Day.Before(today) {
			m.Open++
		}
		if x.State == "done" || x.State == "away" {
			m.Worked += x.Minutes
			m.Due += x.Minutes - x.Moves // what is due where the day counts, all of it where the hour is paid
		}
	}
	l, err := list(d, func(r scanner) (e HoursEntry, err error) {
		return e, r.Scan(&e.ID, &e.Kind, &e.Day, &e.Minutes, &e.Why, &e.By)
	}, `SELECT id, kind, day, minutes, why, coalesce((SELECT name FROM people WHERE id = by), '') FROM (`+entries+`) WHERE person = ? ORDER BY day, id`, p.ID)
	if err != nil {
		return out, err
	}
	for _, e := range l {
		m := month(e.Day)
		m.Entries = append(m.Entries, e)
	}
	sent, err := d.handedOver(civil.Date{})
	if err != nil {
		return out, err
	}
	for _, m := range by {
		m.Moves = m.Worked - m.Due
		for _, e := range m.Entries {
			m.Moves += e.Minutes
		}
		m.Sent = slices.Contains(sent, m.Month)
		out.Months = append(out.Months, *m)
	}
	slices.SortFunc(out.Months, func(a, b HoursMonth) int { return a.Month.Sub(b.Month) })
	out.Balance = out.Before
	for i := range out.Months {
		out.Balance += out.Months[i].Moves
		out.Months[i].Balance = out.Balance
	}
	return out, d.advise(p, &out)
}

// advise says what to do about an account that went far: days off in lieu
// where the team can spare the person, else hours paid out; with hours
// missing, a little more a day.
func (d *Do) advise(p Person, a *HoursAccount) error {
	today := d.today()
	c, err := d.calendar(p)
	if err != nil {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	a.Hourly = c.hourly(today)
	weekly := c.weekly(today)
	a.Limit = s.limit(weekly)
	if a.Limit == 0 || p.Stage(today) != "here" {
		return nil
	}
	if a.Planned, err = d.inLieuAhead(p, c, ""); err != nil {
		return err
	}
	over := a.Balance - a.Planned
	why, old := Text{}, 0
	if c.mini(today) {
		// Section 2 (2) MiLoG: hours above the agreed ones are made up for
		// within twelve calendar months. Only a mini job is close enough to the
		// minimum wage for it to matter.
		if old = max(0, a.old(today)-a.Planned); old > 0 {
			why = Text{fmt.Sprintf("%s davon sind bald ein Jahr alt, und bei einem Minijob müssen sie dann ausgeglichen sein.", clock(old)), fmt.Sprintf("%s of them are nearly a year old, and with a mini job they have to be made up for by then.", clock(old))}
		}
	}
	switch {
	case over > a.Limit || old > 0:
		days, n, err := d.spare(p, c, s)
		if err != nil {
			return err
		}
		if days != nil && n <= over {
			a.Advice = &HoursAdvice{Kind: "off", Days: days, Minutes: n, Why: also(why, Text{"An den Tagen bleiben genug andere da.", "Enough others are there on these days."})}
			return nil
		}
		pay := old
		if over > a.Limit { // down to half of it, so it does not come back next week
			pay = max(old, min(over, max(30, round30(over-a.Limit/2))))
		}
		month, err := d.payMonth()
		a.Advice = &HoursAdvice{Kind: "pay", Month: month, Minutes: pay, Why: also(why, Text{"In den nächsten Wochen kann das Team niemanden entbehren.", "The team cannot spare anyone in the next weeks."})}
		return err
	case a.Balance < -a.Limit:
		// Half an hour a day is what a day can take without breaking a rule.
		n := (-a.Balance + 29) / 30
		until := today
		for ; n > 0 && until.Sub(today) < 400; n-- {
			for until = until.Add(1); c.due(until) == 0 && until.Sub(today) < 400; until = until.Add(1) {
			}
		}
		a.Advice = &HoursAdvice{Kind: "more", Minutes: 30, Until: until,
			// Section 615 BGB: who was there and got no work owes no hours.
			Why: Text{"Gab es an manchen Tagen nichts zu tun, sind das keine Minusstunden. Dann stellt die Personalstelle das Konto richtig.", "If there was nothing to do on some days, those are no missing hours. Who looks after people then puts the account right."}}
	}
	return nil
}

// inLieuAhead are the minutes that days off in lieu from tomorrow on will take,
// but for one request.
func (d *Do) inLieuAhead(p Person, c calendar, but string) (n int, err error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'comp' AND state IN ('yes', 'asked') AND last > ? AND id <> ?`, p.ID, d.today(), but)
	for _, a := range l {
		n += c.costs(a, d.today().Add(1))
	}
	return n, err
}

// inLieu are the minutes there are to take as time off: what the account holds
// less what is planned already.
func (d *Do) inLieu(p Person, c calendar, but string) (*int, error) {
	today := d.today()
	s, err := d.sheet(p, civil.Span{From: today, To: today}, nil)
	if err != nil {
		return nil, err
	}
	n, err := d.inLieuAhead(p, c, but)
	n = s.Balance - n
	return &n, err
}

// tooFew says that time in lieu costs more than there is, once the days off
// planned already are taken off.
func tooFew(costs, have, ahead int) Text {
	out := Text{"Das kostet " + clock(costs) + " vom Zeitkonto,", "It takes " + clock(costs) + " off the time account,"}
	switch {
	case have > 0:
		out = also(out, Text{"da sind aber nur " + clock(have) + ".", "which holds only " + clock(have) + "."})
	case have == 0:
		out = also(out, Text{"da ist aber nichts mehr drauf.", "which holds nothing any more."})
	default:
		out = also(out, Text{"da fehlen aber schon " + clock(-have) + ".", "which is " + clock(-have) + " short already."})
	}
	if ahead > 0 {
		out = also(out, Text{"Die freien Tage, die schon geplant sind, habe ich abgezogen.", "The days off planned already are taken off."})
	}
	return out
}

// costs is what time in lieu takes off the account from a day on.
func (c calendar) costs(a Absence, from civil.Date) (n int) {
	for day := range (civil.Span{From: civil.Max(a.First, from), To: a.Last}).Each {
		n += c.due(day)
	}
	if a.Half {
		n /= 2
	}
	return n
}

func also(a, b Text) Text {
	return Text{strings.TrimSpace(a.DE + " " + b.DE), strings.TrimSpace(a.EN + " " + b.EN)}
}

func round30(n int) int { return (n + 15) / 30 * 30 }

func (c calendar) due(day civil.Date) int {
	n := c.job.Due(c.state, day)
	return n - int(float64(n)*c.free[day])
}

func (c calendar) mini(day civil.Date) bool {
	mini := false
	for _, t := range c.terms {
		if !t.Since.After(day) {
			mini = t.Kind == "mini"
		}
	}
	return mini
}

// old is how much of the balance came about more than eleven months ago: what
// is taken always comes off the oldest hours. How old the hours are that
// someone brought along, nobody knows until the account itself is that old.
func (a HoursAccount) old(today civil.Date) int {
	young, since := 0, today.MonthStart().AddMonths(-11)
	if a.Since.After(since) {
		return 0
	}
	for _, m := range a.Months {
		if m.Month.After(since) {
			young += max(0, m.Worked-m.Due)
			for _, e := range m.Entries {
				young += max(0, e.Minutes)
			}
		}
	}
	return max(0, a.Balance-young)
}

// spare finds two working days beside free ones, two weeks to ten weeks
// ahead, on which the team can do without the person: enough others are there,
// and where it works by a plan, no shift of theirs stays empty. A plan reaches
// less far, and what lies behind it nobody can promise.
func (d *Do) spare(p Person, c calendar, s Settings) (*civil.Span, int, error) {
	today := d.today()
	taken, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND (last = '' OR last >= ?)`, p.ID, today)
	if err != nil {
		return nil, 0, err
	}
	r, err := d.staffed(p)
	if err != nil {
		return nil, 0, err
	}
	till := today.Add(70)
	if r != nil {
		till = today.Monday().Add(7*planWeeks - 2)
	}
	for first := range (civil.Span{From: today.Add(15), To: till}).Each {
		x := civil.Span{From: first, To: first.Add(1)}
		n := c.due(x.From) + c.due(x.To)
		if c.due(x.From) == 0 || c.due(x.To) == 0 || c.due(x.From.Add(-1)) > 0 && c.due(x.To.Add(1)) > 0 ||
			slices.ContainsFunc(taken, func(a Absence) bool { _, ok := a.span(today).Cut(x); return ok }) {
			continue
		}
		if _, ok := r.empty(p, x); ok {
			continue
		}
		snag, err := d.crowded(p, c, s, Ask{Person: p.ID, Kind: "comp", First: x.From, Last: x.To})
		if err != nil || snag == nil {
			return &x, n, err
		}
	}
	return nil, 0, nil
}

// payMonth is the payroll month an entry of today goes into: the one before
// while it is still here, or the next one that has not gone out.
func (d *Do) payMonth() (civil.Date, error) {
	m := d.today().MonthStart()
	if d.today().Day() < 15 {
		m = m.AddMonths(-1)
	}
	for {
		_, sent, err := one(d, text, `SELECT month FROM months WHERE month = ?`, m)
		if err != nil || !sent {
			return m, err
		}
		m = m.AddMonths(1)
	}
}

// TeamHours is one person's account at a glance.
type TeamHours struct {
	Person  string `json:"person"`
	Name    string `json:"name"`
	Balance int    `json:"balance"`
	Limit   int    `json:"limit"`
	Over    bool   `json:"over,omitempty" jsonschema:"more hours than the limit the company set"`
	Hourly  bool   `json:"hourly,omitempty" jsonschema:"paid by the hour: nothing gathers on the account"`
}

// TeamAccounts are the hours accounts of who the asker leads or looks after,
// by name: each against its own limit, never against another.
type TeamAccounts struct {
	People []TeamHours `json:"people"`
	Me     *TeamHours  `json:"me,omitempty" jsonschema:"the asker's own account, not part of total"`
	Total  int         `json:"total" jsonschema:"minutes of all in people together, more and less against each other"`
	Says   []Text      `json:"says,omitempty" jsonschema:"what they are together, and who is over their limit"`
}

func (d *Do) TeamHours() (TeamAccounts, error) {
	out := TeamAccounts{People: []TeamHours{}}
	l, err := d.led()
	if err != nil || len(l) == 0 {
		return out, err
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	today, more, less, over := d.today(), 0, 0, []TeamHours{}
	account := func(p Person) (TeamHours, error) {
		c, err := d.calendar(p)
		if err != nil {
			return TeamHours{}, err
		}
		x, err := d.sheet(p, civil.Span{From: today, To: today}, nil)
		t := TeamHours{Person: p.ID, Name: p.Name, Balance: x.Balance, Limit: s.limit(c.weekly(today)), Hourly: c.hourly(today)}
		t.Over = !t.Hourly && t.Limit > 0 && t.Balance > t.Limit
		return t, err
	}
	for _, p := range l {
		t, err := account(p)
		if err != nil {
			return out, err
		}
		if out.People = append(out.People, t); t.Hourly {
			continue
		}
		if out.Total += t.Balance; t.Balance > 0 {
			more += t.Balance
		} else {
			less -= t.Balance
		}
		if t.Over {
			over = append(over, t)
		}
	}
	say := func(de, en string) { out.Says = append(out.Says, Text{de, en}) }
	switch {
	case more > 0 && less > 0:
		say("Zusammen sind es "+balance(out.Total)+": "+clock(more)+" im Plus und "+clock(less)+" im Minus.", "Together it is "+balance(out.Total)+": "+clock(more)+" over and "+clock(less)+" short.")
	default:
		say("Zusammen sind es "+balance(out.Total)+".", "Together it is "+balance(out.Total)+".")
	}
	if len(over) == 0 && s.Hours > 0 {
		say("Über der Grenze, die ihr gesetzt habt, ist niemand.", "Nobody is over the limit you set.")
	}
	for i, t := range over {
		if i == 0 {
			say("Über der Grenze, die ihr gesetzt habt:", "Over the limit you set:")
		}
		x := &out.Says[len(out.Says)-1]
		sep := map[bool]string{true: ",", false: ""}[i > 0]
		x.DE += fmt.Sprintf("%s %s mit %s statt höchstens %s", sep, first(t.Name), clock(t.Balance), clock(t.Limit))
		x.EN += fmt.Sprintf("%s %s with %s instead of %s at most", sep, first(t.Name), clock(t.Balance), clock(t.Limit))
		if i == len(over)-1 {
			x.DE, x.EN = x.DE+".", x.EN+"."
		}
	}
	me, err := d.person(d.By.ID)
	if err != nil || me.Stage(today) != "here" {
		return out, nil // an admin from outside has none
	}
	mine, err := account(me)
	if err != nil || mine.Hourly {
		return out, err
	}
	out.Me = &mine
	if mine.Over {
		say("Du selbst bist mit "+clock(mine.Balance)+" über deiner Grenze von "+clock(mine.Limit)+".", "You are over your own limit of "+clock(mine.Limit)+", with "+clock(mine.Balance)+".")
	} else {
		say("Bei dir selbst sind es "+balance(mine.Balance)+".", "Your own account is at "+balance(mine.Balance)+".")
	}
	return out, nil
}

// led are the people here now whom the asker leads, or all others for who
// looks after people.
func (d *Do) led() ([]Person, error) {
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	lead := map[string]string{}
	for _, p := range all {
		lead[p.ID] = p.Lead
	}
	return slices.DeleteFunc(all, func(p Person) bool {
		if p.Stage(d.today()) != "here" || p.ID == d.By.ID {
			return true
		}
		at := p.Lead
		for range all { // a circle ends too
			if at == d.By.ID || at == "" {
				break
			}
			at = lead[at]
		}
		return !d.By.HR && (at == "" || at != d.By.ID)
	}), nil
}

// Correct puts hours on an account or takes them off.
type Correct struct {
	Person  string     `json:"person" jsonschema:"whose account"`
	Day     civil.Date `json:"day,omitzero" jsonschema:"the day it is about; left out: today"`
	Minutes int        `json:"minutes" jsonschema:"what to add, below zero: to take off"`
	Why     string     `json:"why" jsonschema:"one plain sentence, the person reads it"`
}

// CorrectHours puts an account right, with a reason the person reads.
func (d *Do) CorrectHours(c Correct) (HoursAccount, error) {
	if !d.By.HR {
		return HoursAccount{}, errNotYours
	}
	p, err := d.may(c.Person)
	if err != nil {
		return HoursAccount{}, err
	}
	if ok, err := d.decider(p); err != nil || !ok {
		if err == nil {
			err = fault(403, "own-account", Text{"Dein eigenes Zeitkonto stellt jemand anderes richtig.", "Someone else puts your own time account right."}, Text{"So bleibt für alle klar, dass es stimmt.", "That way everyone can trust it."}, Text{"Bitte deine Leitung oder eine Kollegin aus der Personalstelle darum.", "Ask your lead or a colleague who looks after people."}, "")
		}
		return HoursAccount{}, err
	}
	if c.Why = strings.TrimSpace(c.Why); c.Why == "" {
		return HoursAccount{}, bad("why", Text{"Warum stimmt das Konto nicht?", "Why is the account not right?"}, Text{first(p.Name) + " liest den Grund und soll ihn verstehen.", first(p.Name) + " reads the reason and should understand it."}, Text{"Schreib einen Satz dazu.", "Add a sentence."})
	}
	if c.Minutes == 0 || c.Minutes > 60000 || c.Minutes < -60000 {
		return HoursAccount{}, bad("minutes", Text{"Um wie viele Stunden geht es?", "How many hours is it about?"}, Text{"Ohne eine Zahl kann ich nichts ändern, und mehr als tausend Stunden sind sicher ein Versehen.", "Without a number I cannot change anything, and more than a thousand hours are surely a slip."}, Text{"Nenn die Stunden, die dazukommen oder wegfallen.", "Name the hours to add or to take off."})
	}
	if c.Day.IsZero() {
		c.Day = d.today()
	}
	if c.Day.After(d.today()) {
		return HoursAccount{}, bad("ahead", Text{"Der Tag kommt erst noch.", "That day is yet to come."}, Text{"Richtigstellen lässt sich nur, was war.", "Only what was can be put right."}, Text{"Nimm heute oder einen Tag davor.", "Use today or a day before."})
	}
	id := newID("h")
	if err := d.exec(`INSERT INTO corrections (id, person, day, minutes, why, by, at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, p.ID, c.Day, c.Minutes, c.Why, d.By.ID, d.stamp()); err != nil {
		return HoursAccount{}, err
	}
	if p.ID != d.By.ID {
		more, less := Text{"dazugebucht", "added"}, Text{"abgezogen", "taken off"}
		word, n := more, c.Minutes
		if n < 0 {
			word, n = less, -n
		}
		if err := d.note(Note{Key: "hours-" + id, Person: p.ID, About: p.ID, Kind: "hours",
			Words: Text{fmt.Sprintf("%s hat auf deinem Zeitkonto %s %s: %s", first(d.By.Name), clock(n), word.DE, c.Why), fmt.Sprintf("%s has %s %s on your time account: %s", first(d.By.Name), word.EN, clock(n), c.Why)}}); err != nil {
			return HoursAccount{}, err
		}
	}
	return d.HoursAccount(p.ID)
}

// forgetCorrections lets corrections go with the days they are about; what
// they did stays in what someone brought along.
func (d *Do) forgetCorrections(g *Gone, keep civil.Date) error {
	if err := d.exec(`UPDATE people SET time_before = time_before + (SELECT sum(minutes) FROM corrections WHERE person = people.id AND day < ?1)
		WHERE id IN (SELECT person FROM corrections WHERE day < ?1 AND minutes <> 0)`, keep); err != nil {
		return err
	}
	if err := d.exec(`UPDATE corrections SET minutes = 0 WHERE day < ? AND minutes <> 0`, keep); err != nil {
		return err
	}
	_, err := d.gone(g, "corrections", `day < ?`, keep)
	return err
}

// Was is a day as the person had it before someone else changed it.
type Was struct {
	Work    []law.Stretch `json:"work"`
	Break   int           `json:"break"`
	Minutes int           `json:"minutes"`
}

// Changed says that a day came from someone else.
type Changed struct {
	ByName string `json:"byName,omitempty"`
	Was    *Was   `json:"was,omitempty"` // how the person had it
	Look   bool   `json:"look,omitempty" jsonschema:"somebody else entered or changed the day, and the person has not looked at it yet: they are asked, and agreeDays says it is right"`
	seen   string
	// Over is the day as somebody else had it until the person told it again.
	Over *Day `json:"-"`
}

// ToldAgain is what to say when a person tells a day again that somebody else had entered or changed: to them, and to
// who it was, where a mail reaches them.
func (d *Do) ToldAgain(x Day, mails bool) (says Finding, l *Letter, err error) {
	who, err := d.person(x.Over.By)
	if err != nil {
		return says, nil, err
	}
	p, err := d.person(x.Person)
	if err != nil {
		return says, nil, err
	}
	n, at := first(who.Name), Text{daysDE[x.Day.Weekday()] + ", " + long(x.Day).DE, x.Day.Weekday().String() + ", " + long(x.Day).EN}
	was, now := pausedText(*x.Over), pausedText(x)
	says = Finding{law.Finding{Code: "told-again", Day: x.Day}, Text{n + " hatte dort " + was.DE + " eingetragen. Jetzt gilt, was du sagst.", n + " had entered " + was.EN + ". What you say counts now."}}
	if !mails || who.Reach() == "" || !who.End.IsZero() && who.End.Before(d.today()) {
		says.Says = also(says.Says, Text{n + " erfährt davon nicht von selbst. Sag kurz Bescheid.", n + " does not hear of it by itself. Best tell them."})
		return says, nil, nil
	}
	says.Says = also(says.Says, Text{n + " bekommt eine Mail dazu.", n + " gets a mail about it."})
	return says, &Letter{To: who, Page: "/time?person=" + p.ID + "&day=" + x.Day.String(), Button: Text{"Tag ansehen", "See the day"},
		Subject: Text{first(p.Name) + " hat einen Tag anders eingetragen als du", first(p.Name) + " entered a day differently than you"},
		Body: Text{"Hallo " + n + ",\n\nfür " + at.DE + ", hattest du bei " + p.Name + " " + was.DE + " eingetragen. " + first(p.Name) + " hat den Tag jetzt selbst eingetragen: " + now.DE + ". Das gilt. Siehst du es anders, redet kurz miteinander.",
			"Hello " + n + ",\n\nfor " + at.EN + ", you had entered " + was.EN + " for " + p.Name + ". " + first(p.Name) + " has now entered the day themselves: " + now.EN + ". That counts. If you see it differently, have a quick word with each other."}}, nil
}

// pausedText is a day with its break.
func pausedText(x Day) Text {
	t := workText(x)
	if gaps := (law.Worked{Work: x.Work, Breaks: x.Break}); len(x.Work) > 0 {
		if n := x.Work[len(x.Work)-1].To - x.Work[0].From - gaps.Minutes(); n > 0 {
			t = Text{t.DE + " mit " + itoa(n) + " Minuten Pause", t.EN + " with a break of " + itoa(n) + " minutes"}
		}
	}
	return t
}

// changed says who else is telling someone's day, and how the person had it.
func (d *Do) changed(p Person, day civil.Date, w law.Worked) (by, was string, err error) {
	if p.ID == d.By.ID {
		return "", "", nil
	}
	x, ok, err := one(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND day = ?`, p.ID, day)
	switch {
	case err != nil || !ok:
		return d.By.ID, "", err
	case x.By != "" && x.Was != nil: // changed twice: the person's own word stays
		return d.By.ID, asJSON(x.Was), nil
	case x.By != "" || len(x.Work) == 0 && x.Confirmed == "":
		return d.By.ID, "", nil
	}
	return d.By.ID, asJSON(Was{x.Work, x.Break, law.Worked{Work: x.Work, Breaks: x.Break}.Minutes()}), nil
}

// AgreeDays says that days someone else entered are right. No days: all.
func (d *Do) AgreeDays(days []civil.Date) (int, error) {
	p, err := d.may("me")
	if err != nil {
		return 0, err
	}
	l, err := d.unseen(p.ID)
	n := 0
	for _, x := range l {
		if err != nil || len(days) > 0 && !slices.Contains(days, x.Day) {
			continue
		}
		n++
		err = d.exec(`UPDATE days SET seen = ? WHERE person = ? AND day = ?`, d.stamp(), p.ID, x.Day)
	}
	return n, err
}

func (d *Do) unseen(person string) ([]Day, error) {
	return list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND confirmed_by <> '' AND seen = '' ORDER BY day`, person)
}

// forgot says that nobody stopped the clock: eleven hours of rest (section 5
// ArbZG) leave a day at most thirteen long, so after fourteen it is over.
func (d *Do) forgot(x Day) bool {
	return x.Running && x.Day.Before(d.today()) && len(x.Work) > 0 && d.today().Sub(x.Day)*1440+d.minute()-x.Work[0].From > 14*60
}

// asPressed proposes a day of the clock nobody has said yes to: as it was
// pressed, and where the stop was forgotten, with the end the person usually
// has.
func asPressed(x Day, past []dayplan.Past, minor bool) *dayplan.Plan {
	p := dayplan.Plan{Work: slices.Clone(x.Work), Break: x.Break}
	for _, l := range x.Lines {
		p.Lines = append(p.Lines, dayplan.Line{Project: l.Project, Minutes: l.Minutes, Note: l.Note})
	}
	if !x.Running {
		return &p
	}
	last := &p.Work[len(p.Work)-1]
	if last.To, p.Usual = dayplan.End(x.Day, last.From, past), true; last.To == 0 {
		last.To, p.Usual = last.From+max(60, x.Due-x.Minutes), false
	}
	w := law.Worked{Work: p.Work, Breaks: p.Break}
	p.Break += max(0, law.NeedBreak(w.Minutes(), minor)-w.Rested())
	return &p
}
