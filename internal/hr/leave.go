package hr

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Absence is a time someone is away.
type Absence struct {
	ID        string     `json:"id"`
	Person    string     `json:"person"`
	Kind      string     `json:"kind"`
	First     civil.Date `json:"first"`
	Last      civil.Date `json:"last,omitzero"` // none: nobody knows yet, only when sick
	Half      bool       `json:"half,omitempty"`
	State     string     `json:"state"`
	Note      string     `json:"note,omitempty"`
	Asked     string     `json:"asked"`
	Waits     []Snag     `json:"waits,omitempty"`
	Decided   string     `json:"decided,omitempty"`
	DecidedBy string     `json:"decidedBy,omitempty"` // a person's id, or rule
	Decider   string     `json:"decider,omitempty"`   // their name
	Answer    string     `json:"answer,omitempty"`
	DoctorTo  civil.Date `json:"doctorTo,omitzero"`
	CutBy     string     `json:"-"`
	Closing   string     `json:"closing,omitempty"`  // the closing days it stands for
	Part      string     `json:"part,omitempty"`     // of a half day: morning or afternoon is off
	Occasion  string     `json:"occasion,omitempty"` // what a special leave is for, see the settings
	// Days is what it costs: working days of this person.
	Days float64 `json:"days"`
	// Answers is who decides on it while it is asked, by name; empty: who
	// looks after people.
	Answers string `json:"answers,omitempty"`
	// Course is what an education leave is for.
	Course *Course `json:"course,omitempty"`
	// Behind is what somebody leaves behind with it, see behind.
	// Says is what holds for a cure, once it is entered.
	Says   []Text `json:"says,omitempty" jsonschema:"what holds from now on. Say it"`
	Behind []Text `json:"behind,omitempty" jsonschema:"what a time off to come means for the others: shifts that open, who answers for a lead, plans that fall due. Say it"`
	// Wanted: whoever leads them asks for days of it back.
	Wanted *Wanted `json:"wanted,omitempty"`
	sameAs string  // the first sickness with the same illness, see asBefore
}

// Wanted is a question for days of an agreed leave: the person says yes or no.
type Wanted struct {
	First civil.Date `json:"first"`
	Last  civil.Date `json:"last"`
	Why   string     `json:"why"`
	By    string     `json:"by"`
}

// Snag is something that keeps a leave from being agreed on by itself.
type Snag struct {
	Code string  `json:"code"` // few-days, few-hours, unsure, team, plan, soon, ask
	Left float64 `json:"left,omitempty"`
	Lack int     `json:"lack,omitempty"` // with few-hours: the minutes the hours account is short
	// Who else is away then, by name.
	Who []string   `json:"who,omitempty"`
	Day civil.Date `json:"day,omitzero"`
	// Says is the reason in a sentence. It is not kept, see words.
	Says Text `json:"says,omitzero"`
}

// Kinds of absence, and what each means for the leave account and the hours.
var kinds = map[string]struct {
	costs bool // leave days
	asks  bool // someone may have to agree
	paid  bool // the hours count as worked
}{
	"leave":     {costs: true, asks: true, paid: true},
	"sick":      {paid: true},
	"child":     {},
	"special":   {asks: true, paid: true},
	"unpaid":    {asks: true},
	"comp":      {asks: true}, // overtime taken as time off: the hours stay due, so the account goes down
	"training":  {asks: true, paid: true},
	"education": {asks: true, paid: true}, // for a course, by the law of the state
	"parental":  {},
	"maternity": {paid: false},
	"care":      {},
	"cure":      {asks: true, paid: true}, // with an insurer's approval, see goToCure
	"rest":      {},                       // after a loss: nobody but the person and who looks after people reads more
}

const absenceCols = `id, person, kind, first, last, half, state, note, asked, why_wait, decided, decided_by, answer, doctor_to, cut_by, closing, part, occasion, wanted, same_as`

func scanAbsence(r scanner) (a Absence, err error) {
	err = r.Scan(&a.ID, &a.Person, &a.Kind, &a.First, &a.Last, &a.Half, &a.State, &a.Note, &a.Asked, js[[]Snag]{&a.Waits}, &a.Decided, &a.DecidedBy, &a.Answer, &a.DoctorTo, &a.CutBy, &a.Closing, &a.Part, &a.Occasion, js[*Wanted]{&a.Wanted}, &a.sameAs)
	told(a.Waits)
	return a, err
}

func (d *Do) absence(id string) (Absence, error) {
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE id = ?`, id)
	if err == nil && !ok {
		err = notFound("Diesen Antrag", "This request")
	}
	return a, err
}

// span is the absence with an end: an open sickness runs to today.
func (a Absence) span(today civil.Date) civil.Span {
	if a.Last.IsZero() {
		return civil.Span{From: a.First, To: civil.Max(a.First, today)}
	}
	return civil.Span{From: a.First, To: a.Last}
}

type calendar struct {
	job   law.Job
	state civil.State
	free  map[civil.Date]float64
	terms []Terms
}

func (d *Do) calendar(p Person) (c calendar, err error) {
	s, err := d.Settings()
	if err != nil {
		return c, err
	}
	c.state = p.state(s)
	if c.job, c.terms, err = d.job(p); err != nil {
		return c, err
	}
	c.free, _, err = d.freeDays()
	return c, err
}

func (c calendar) days(a Absence, s civil.Span) float64 {
	n := c.job.WorkDays(c.state, s, c.free)
	if a.Half {
		return min(n, .5)
	}
	return n
}

func (d *Do) absencesOf(p Person) ([]Absence, error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? ORDER BY first DESC`, p.ID)
	if err != nil {
		return nil, err
	}
	c, err := d.calendar(p)
	if err != nil {
		return nil, err
	}
	for i := range l {
		l[i].Days = c.days(l[i], l[i].span(d.today()))
		if l[i].State == "asked" && l[i].Closing == "" {
			if l[i].Answers, err = d.answersName(p); err != nil {
				return nil, err
			}
			if l[i].Behind, err = d.behind(p, l[i]); err != nil {
				return nil, err
			}
		}
		if p.ID != d.By.ID && !d.By.HR {
			l[i].Occasion = ""
		}
	}
	if !slices.ContainsFunc(l, func(a Absence) bool { return a.Kind == "education" }) {
		return l, nil
	}
	courses, err := list(d, scanCourse, `SELECT `+courseCols+` FROM courses WHERE person = ?`, p.ID)
	for i := range courses {
		if j := slices.IndexFunc(l, func(a Absence) bool { return a.ID == courses[i].Absence }); j >= 0 {
			l[j].Course = &courses[i]
		}
	}
	return l, err
}

// LeaveYear is a person's leave account.
type LeaveYear struct {
	Year    int        `json:"year"`
	Days    float64    `json:"days"` // for this year
	ByLaw   float64    `json:"byLaw,omitzero"`
	Extra   float64    `json:"extra,omitempty"` // of these for a severe disability
	Carried float64    `json:"carried"`
	Lapsed  float64    `json:"lapsed"`
	Lapses  civil.Date `json:"lapses,omitzero"` // the next carried days go then, or the last ones went
	Going   float64    `json:"going,omitempty"` // how many go then, if they are not taken
	Why     law.Keep   `json:"why,omitempty"`   // why carried leave stays, or goes
	Taken   float64    `json:"taken"`
	Planned float64    `json:"planned"`
	Asked   float64    `json:"asked"`
	Left    float64    `json:"left"`           // neither taken nor planned; what is asked for is still in it
	Free    float64    `json:"free"`           // left once all that is asked for is agreed: what can still be asked for
	Told    string     `json:"told,omitempty"` // when the person was told what they have left
	// Unsure: they were here before the app was, and nobody has said yet how
	// much of this year's leave they had taken by then.
	Unsure bool `json:"unsure,omitempty"`
	// Says is why it is not the days of the contract, how much of what is left
	// is asked for, and what lapses when.
	Says Text `json:"says,omitzero"`
}

// words says what of the account is still open, and what lapses when.
func (d *Do) words(p Person, y LeaveYear) (Text, error) {
	hat, has := "hat "+first(p.Name), first(p.Name)+" has"
	if p.ID == d.By.ID {
		hat, has = "hast du", "you have"
	}
	x := y.Says
	if y.Asked > 0 {
		left, asked, free := daysText(max(0, y.Left)), daysText(y.Asked), daysText(y.Free)
		after := Text{"Nach einem Ja " + hat + " noch " + free.DE + ".", "After a yes " + has + " " + free.EN + " left."}
		if y.Free == 0 {
			after = Text{"Nach einem Ja bleibt davon nichts übrig.", "After a yes nothing of it is left."}
		} else if y.Free < 0 {
			after = Text{"Das ist mehr, als da ist.", "That is more than there is."}
		}
		x = also(x, also(Text{"Übrig " + hat + " noch " + left.DE + ". Angefragt " + hat + " schon " + asked.DE + ".", strings.ToUpper(has[:1]) + has[1:] + " " + left.EN + " left. Asked for already: " + asked.EN + "."}, after))
	}
	l, err := d.lapseSays(p, y)
	return also(x, l), err
}

// lapseSays says what of the days from before goes when unless it is taken, and from October on, as for a year that is
// over, what becomes of what is left of the year itself.
func (d *Do) lapseSays(p Person, y LeaveYear) (x Text, err error) {
	must, has := "muss "+first(p.Name), first(p.Name)+" has"
	if p.ID == d.By.ID {
		must, has = "musst du", "you have"
	}
	gone := func(y LeaveYear, old, before string) {
		if y.Lapsed <= 0 {
			return
		}
		n, on, sind, have := daysText(y.Lapsed), Text{}, " sind", " have lapsed"
		if y.Lapsed <= 1 {
			n.DE, sind, have = strings.Replace(n.DE, "einen", "ein", 1), " ist", " has lapsed"
		}
		if y.Going == 0 { // else the day is the next one's
			on, have = Text{" am " + long(y.Lapses).DE, " on " + long(y.Lapses).EN}, " lapsed"
		}
		x = also(x, Text{upper(n.DE) + old + sind + on.DE + " verfallen.", upper(n.EN) + before + have + on.EN + "."})
	}
	goes := func(y LeaveYear, old, before string) {
		if y.Going <= 0 || y.Lapses.Before(d.today()) {
			return
		}
		n, to, sonst, or := daysText(y.Going), long(y.Lapses), "verfallen sie", "they lapse"
		if y.Going <= 1 {
			sonst, or = "verfällt er", "it lapses"
		}
		x = also(x, Text{upper(n.DE) + old + " " + must + " bis zum " + to.DE + " nehmen, sonst " + sonst + ". Was bis dahin geplant ist, ist schon abgezogen.",
			upper(has) + " to take " + n.EN + before + " by " + to.EN + ", or " + or + ". What is planned until then is already counted."})
	}
	today, end, next := d.today(), civil.YearEnd(y.Year), LeaveYear{}
	// In the year of a last day what is left is paid out.
	if y.Left > 0 && !today.Before(civil.Of(y.Year, 10, 1)) && (p.End.IsZero() || p.End.After(end)) {
		if next, err = d.leaveOf(p, y.Year+1); err != nil {
			return x, err
		}
	}
	gone(y, " aus früheren Jahren", " from earlier years")
	if next.Going == 0 || next.Lapses != y.Lapses { // else all of it is named at once below
		goes(y, " aus früheren Jahren", " from earlier years")
	}
	if next.Carried <= 0 {
		return x, nil
	}
	n := itoa(y.Year)
	over := Text{"Was Ende " + n + " übrig ist, geht mit ins neue Jahr", "What is left at the end of " + n + " moves into the new year"}
	if end.Before(today) {
		over = Text{"Was Ende " + n + " übrig war, ging mit ins neue Jahr", "What was left at the end of " + n + " moved into the new year"}
	}
	switch {
	case next.Going > 0 || next.Lapsed > 0:
		x = also(x, Text{over.DE + ".", over.EN + "."})
		gone(next, " davon", " of it")
		goes(next, " davon", " of it")
	case next.Why == law.KeepNotTold:
		x = also(x, Text{over.DE + " und verfällt bisher nicht.", over.EN + " and does not lapse so far."})
	default:
		x = also(x, Text{over.DE + ". Es ist alles schon verplant, davon verfällt nichts.", over.EN + ". All of it is planned already, none of it lapses."})
	}
	return x, nil
}

// LeaveOf works out the account of a year. What is left of the year before
// comes along, back to the first year the person is in here. Who leads them
// sees what is left, not why it is that much: that can be a disability, an
// illness or a child.
func (d *Do) LeaveOf(id string, year int) (LeaveYear, error) {
	p, err := d.may(id)
	if err != nil {
		return LeaveYear{}, err
	}
	y, err := d.leaveOf(p, year)
	if !d.By.HR && p.ID != d.By.ID {
		y.ByLaw, y.Extra, y.Why, y.Says = 0, 0, "", Text{}
	}
	if err != nil {
		return y, err
	}
	if y.Unsure {
		y.Says = Text{"Was " + itoa(year) + " genommen wurde, bevor es diese App gab, hat noch niemand eingetragen. Wie viel übrig ist, weiß ich deshalb nicht.", "Nobody has entered yet what was taken in " + itoa(year) + " before this app. So I do not know how much is left."}
		if year < d.today().Year() {
			y.Says = Text{itoa(year) + " war diese App noch neu oder nicht da. Was damals genommen wurde, steht hier nicht.", "In " + itoa(year) + " this app was new or not there yet. What was taken then is not in here."}
		}
	}
	if !y.Unsure {
		y.Says, err = d.words(p, y)
	}
	return y, err
}

func (d *Do) leaveOf(p Person, year int) (LeaveYear, error) {
	return d.leaveWithout(p, year, civil.Date{}, d.today())
}

// leaveAtEnd is the account of a job's last year as it stands on its last day:
// what lapses before that day and was not taken is not paid out either.
func (d *Do) leaveAtEnd(p Person) (LeaveYear, error) {
	return d.leaveWithout(p, p.End.Year(), civil.Date{}, civil.Max(p.End, d.today()))
}

// leaveWithout works the account out as if nothing were known of sickness that
// was over before a day, with everything gone that has lapsed by the day on.
func (d *Do) leaveWithout(p Person, year int, sick, on civil.Date) (out LeaveYear, err error) {
	out.Year = year
	if p.Start.IsZero() || p.Start.Year() > year {
		return out, nil
	}
	c, err := d.calendar(p)
	if err != nil {
		return out, err
	}
	all, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND kind IN ('leave', 'sick', 'cure', 'maternity', 'parental') AND (kind NOT IN ('sick', 'cure') OR last = '' OR last >= ?) ORDER BY first`, p.ID, sick)
	if err != nil {
		return out, err
	}
	told := map[int]string{}
	if _, err := list(d, func(r scanner) (_ struct{}, err error) {
		var y int
		var at string
		err = r.Scan(&y, &at)
		told[y] = at
		return struct{}{}, err
	}, `SELECT year, at FROM told WHERE person = ?`, p.ID); err != nil {
		return out, err
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	today := d.today()
	first, before := p.Start.Year(), 0.0
	var rests []law.Rest
	if p.CarriedYear != 0 {
		first, before = p.CarriedYear, max(0, -p.Carried)
		if p.Carried > 0 {
			// Entered by hand: whether they were told before is not known here.
			rests = append(rests, law.Rest{Days: p.Carried, Why: law.KeepNotTold})
		}
	} else if !p.TimeFrom.IsZero() {
		// Nobody said what was left before they came in here: nothing is known,
		// so nothing is made up.
		first = max(first, p.TimeFrom.Year())
	}
	unsure := func(n int) bool { // of the time before this app nobody told anything here
		return n < p.CarriedYear || p.CarriedYear == 0 && p.Start.Before(p.TimeFrom) && n <= p.TimeFrom.Year()
	}
	if year < first {
		first = year
	}
	var y law.Year
	for n := first; n <= year; n++ {
		in := civil.Span{From: civil.YearStart(n), To: civil.YearEnd(n)}
		y = law.Year{Year: n, Entitled: c.job.Entitled(n)}
		used := func(s civil.Span) (n float64) {
			if s.From == in.From {
				n = before // before they were in here
			}
			for _, a := range all {
				if cut, ok := a.span(today).Cut(s); ok && a.Kind == "leave" && a.State == "yes" {
					n += c.days(a, cut)
				}
			}
			return n
		}
		if past := (civil.Span{From: in.From, To: civil.Min(today, in.To)}); !past.To.Before(past.From) {
			y.Taken = used(past)
		}
		y.Planned = used(in) - y.Taken
		for _, a := range all {
			if cut, ok := a.span(today).Cut(in); ok && a.Kind == "leave" && a.State == "asked" {
				y.Asked += c.days(a, cut)
			}
		}
		own := law.Rest{}
		own.Lapses, own.Why = law.Carry(n, facts(n, c.job.Start, today, all, told[n] != "", s.Lapse))
		for i := range rests {
			if told[n] != "" && rests[i].Lapses.IsZero() {
				// The word of this year names what is left of the years before too,
				// so from now on it goes with this year's (BAG 9 AZR 423/16).
				rests[i].Lapses, rests[i].Why = own.Lapses, own.Why
			}
		}
		y = y.Settle(on, rests, used, own)
		before = 0
		if rests = y.Rests; unsure(n) {
			rests = nil
		}
	}
	if y.Lapses.IsZero() {
		y.Going = 0 // it stays
	}
	return LeaveYear{Says: partly(c.job, year), Year: year, Days: y.Days, ByLaw: y.Law, Extra: y.Extra, Carried: y.Carried, Lapsed: y.Lapsed, Lapses: y.Lapses, Going: y.Going, Why: y.Why,
		Taken: y.Taken, Planned: y.Planned, Asked: y.Asked, Left: y.Left(), Free: y.Left() - y.Asked, Told: told[year], Unsure: unsure(year)}, nil
}

// partly explains the days of a year somebody came or goes in: they are fewer than the contract names, and not simply
// its share, because the law's part comes whole after six months.
func partly(j law.Job, year int) Text {
	e, whole := j.Entitled(year), 0.0
	for _, t := range j.Terms {
		if t.From.Year() <= year {
			whole = t.LeaveDays
		}
	}
	if e.Full || e.Days == 0 || e.Extra != 0 || e.Days >= whole {
		return Text{}
	}
	y := itoa(year)
	x := Text{"Für ein ganzes Jahr sind es " + daysText(whole).DE + ". " + y + " zählt mit " + itoa(e.Months) + " von 12 Monaten, das macht " + decimal(e.Days) + ".",
		"For a whole year it is " + daysText(whole).EN + ". " + y + " counts with " + itoa(e.Months) + " of 12 months, which makes " + point(e.Days) + "."}
	if e.Law >= law.LeastLeave(j.Terms[len(j.Terms)-1].Pattern.Days(), -1) {
		x = Text{"Für ein ganzes Jahr sind es " + daysText(whole).DE + ". Davon gibt es die " + decimal(e.Law) + " Tage des Gesetzes nach sechs Monaten ganz, der Rest zählt für " + y + " mit " + itoa(e.Months) + " von 12 Monaten. Das macht " + decimal(e.Days) + ".",
			"For a whole year it is " + daysText(whole).EN + ". The " + point(e.Law) + " days of the law come whole after six months, the rest counts for " + y + " with " + itoa(e.Months) + " of 12 months. That makes " + point(e.Days) + "."}
	}
	return x
}

// facts is what decides how long the leave left over from a year stays.
func facts(year int, start, today civil.Date, all []Absence, told bool, lapse string) law.Facts {
	f := law.Facts{Told: told}
	f.March, _ = civil.Parse(fmt.Sprintf("%04d-%s", year+1, lapse))
	from := civil.Max(start, civil.YearStart(year))
	// Sick without a gap up to at; and the family's leave that began before the
	// days would have gone, a second one right after it too (BAG 9 AZR 219/07).
	at, to := from, f.March
	for _, a := range all {
		s := a.span(today)
		switch {
		case a.State != "yes" || s.To.Before(from):
		case a.Kind == "sick" || a.Kind == "cure":
			f.SickAtEnd = f.SickAtEnd || s.Has(civil.YearEnd(year))
			if !s.From.After(at) {
				at = civil.Max(at, s.To.Add(1))
			}
		case a.Kind != "leave" && !s.From.After(to):
			f.Family = civil.Max(f.Family, s.To)
			to = civil.Max(to, civil.YearEnd(f.Family.Year()+1))
		}
	}
	f.SickAll = from == civil.YearStart(year) && f.SickAtEnd && at.After(civil.Min(today, civil.Of(year+2, 3, 31)))
	return f
}

// Ask is a wish for time off.
type Ask struct {
	Person string     `json:"person,omitempty" jsonschema:"whose time off; left out: the person asking"`
	Kind   string     `json:"kind" jsonschema:"leave: holiday from the account; special: a wedding, a funeral, moving; unpaid; comp: overtime taken as time off; training: the company sends them; education: a course of their own that the state gives paid days for (Bildungszeit, Bildungsurlaub), costs no leave; cure: a stay for their health in a clinic (Kur, Reha), see approved. For sickness use saySick, for a sick child sickChild, around a birth tellChild and takeParentalLeave, for a relative careForRelative"`
	First  civil.Date `json:"first" jsonschema:"the first day off"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"the last day off, left out for a single day"`
	Half   bool       `json:"half,omitempty" jsonschema:"only half of that one day"`
	Part   string     `json:"part,omitempty" jsonschema:"with half: which half is off, morning or afternoon"`
	Note   string     `json:"note,omitempty" jsonschema:"a word for who decides"`
	// Occasion is private: who leads them does not see it.
	Occasion string `json:"occasion,omitempty" jsonschema:"with special: what for, an id of the settings' list: wedding (their own), birth (of their child), death (of someone close), move, or one the company added. When it is on the list and short enough it is agreed on at once"`

	Approved bool `json:"approved,omitempty" jsonschema:"with cure: they said that the health or pension insurer approved it, or a doctor ordered it for who is privately insured. Pay goes on then and no leave is spent. Never ask what it is for, and take no file of it"`

	Course string `json:"course,omitempty" jsonschema:"with education: what the course is called"`
	File   int64  `json:"file,omitempty" jsonschema:"with education: the uploaded paper that says the state recognizes the course, a photo is enough; it comes from who runs the course"`

	again Absence // looks at this request once more, as if it were not there
	clear bool    // asks only whether it is clear, not what it means for the others
	along string  // a kind of absence that may already be there and goes on
	crew  *crew   // the plan of their team, once it is read
	have  *int    // the minutes there are for time in lieu, once they are counted
}

// Look says what would become of a wish without asking for it: what it
// costs, whether it is clear, and which days close by would be.
type Look struct {
	Days float64  `json:"days"`
	Left *float64 `json:"left,omitempty" jsonschema:"days of leave left after it and all others asked for; only where it costs leave"`
	// Year is whose account Left is of, From what it holds: next year's leave
	// is another account than the one the page shows today.
	Year int   `json:"year,omitempty" jsonschema:"the year left is counted in, where it is not this one: say it"`
	From *Text `json:"from,omitempty" jsonschema:"what that year's account holds"`
	// Costs and Holds are for overtime taken as time off, in minutes.
	Costs  int          `json:"costs,omitempty" jsonschema:"minutes it takes off the hours account, for time in lieu"`
	Holds  *int         `json:"holds,omitempty" jsonschema:"minutes the hours account holds after it and all other time in lieu to come, below zero: more than is there"`
	Says   *Text        `json:"says,omitempty"`
	Snags  []Snag       `json:"snags"`
	Better []civil.Span `json:"better,omitempty"`
	Behind []Text       `json:"behind,omitempty" jsonschema:"what it means for the others: shifts that open, who answers for a lead, plans that fall due. Say it"`
	// Gives is how many days off the company gives for this occasion.
	Gives float64 `json:"gives,omitempty"`
	// Answers is who decides, by name, where the rule does not; empty: who
	// looks after people.
	Answers string `json:"answers,omitempty"`
	// Study is what the law of the state gives, for education leave.
	Study *StudyLook `json:"study,omitempty"`
	// Took is there when the days came as words.
	Took *Took `json:"took,omitempty" jsonschema:"with words: the days read out of them. Name them"`
}

func (d *Do) check(k Ask) (p Person, c calendar, err error) {
	if p, err = d.may(k.Person); err != nil {
		return
	}
	if op := family[k.Kind]; op != "" {
		return p, c, fault(400, "family", Text{"Dafür gibt es einen eigenen Weg.", "There is a way of its own for this."}, Text{"Es ist ein Recht, und ich rechne gleich aus, was dazugehört.", "It is a right, and I work out at once what goes with it."}, Text{"Sag es mir dort.", "Tell me there."}, op)
	}
	if k.Kind == "cure" { // about somebody's health: not for who leads them
		if _, err = d.theirs(p.ID); err != nil {
			return
		}
	}
	if kind, ok := kinds[k.Kind]; !ok || !kind.asks {
		return p, c, bad("kind", Text{"Was für eine Zeit ist das?", "What kind of time off is it?"}, Text{"Davon hängt ab, ob es Urlaubstage kostet.", "It decides whether it costs days of leave."}, Text{"Sag zum Beispiel Urlaub, Sonderurlaub, unbezahlt, Überstunden abbauen oder Kur.", "Say leave, special leave, unpaid, time in lieu or a cure."})
	}
	if k.Last.IsZero() {
		k.Last = k.First
	}
	if k.First.IsZero() || k.Last.Before(k.First) {
		return p, c, bad("days", Text{"Von wann bis wann?", "From when to when?"}, Text{"Der letzte Tag liegt vor dem ersten.", "The last day lies before the first."}, Text{"Nenn mir den ersten und den letzten Tag.", "Name the first and the last day."})
	}
	if k.Last.Sub(k.First) > 3*366 {
		return p, c, bad("long", Text{"Das ist sehr lange.", "That is very long."}, Text{"Mehr als drei Jahre am Stück gehen hier nicht.", "More than three years at a stretch do not work here."}, Text{"Prüfe das Jahr.", "Check the year."})
	}
	if p.Start.IsZero() {
		return p, c, noTerms(p, Text{"Ohne Arbeitstage und Urlaubstage lässt sich nichts ausrechnen.", "Without working days and days of leave there is nothing to work out."})
	}
	if err = d.leftBy(p, k.First, Text{}, ""); err != nil {
		return
	}
	if c, err = d.calendar(p); err != nil {
		return
	}
	over, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND first <= ? AND (last = '' OR last >= ?)`, p.ID, k.Last, k.First)
	if err != nil {
		return
	}
	for _, a := range over {
		if k.Kind == "cure" && (a.Kind == "cure" || slices.Contains(timeOff, a.Kind)) {
			continue // it is the same one, or gives way
		}
		if a.ID != k.again.ID && a.Kind != "sick" && a.Kind != k.along && !k.beside(a) {
			return p, c, d.taken(p, a)
		}
	}
	if k.First.After(d.today()) || k.Kind == "training" || k.Kind == "education" {
		return
	}
	l, err := d.atWork(p, Absence{Kind: cmp.Or(k.along, k.Kind), First: k.First, Last: k.Last, Half: k.Half}, k.First)
	if err == nil && len(l) > 0 {
		err = d.worked(p, l, false)
	}
	return p, c, err
}

// taken says what already stands on the days somebody asks for.
func (d *Do) taken(p Person, a Absence) error {
	at, mine := stretch(a.First, a.Last), p.ID == d.By.ID
	what := kindText[a.Kind]
	if _, private := family[a.Kind]; private && !mine && !d.By.HR {
		what = Text{"frei", "time off"}
	}
	n := first(p.Name)
	head := Text{"Da ist " + n + " schon weg.", n + " is away then already."}
	if mine {
		head = Text{"Da bist du schon weg.", "You are away then already."}
	}
	why := Text{"Eingetragen ist schon: " + what.DE + " " + noStop(at.DE) + ".", "Entered already: " + what.EN + " " + at.EN + "."}
	next, op := Text{"Wähle andere Tage.", "Pick other days."}, ""
	switch {
	case a.State == "asked":
		head = Text{"Für diese Tage wartet schon ein Wunsch von " + n + ".", "A wish by " + n + " is waiting for these days already."}
		why = Text{"Gefragt ist: " + what.DE + " " + noStop(at.DE) + ".", "Asked for: " + what.EN + " " + at.EN + "."}
		next, op = Text{"Entscheide zuerst darüber.", "Decide on it first."}, "decideLeave"
		if mine {
			head = Text{"Für diese Tage hast du schon gefragt.", "You have asked for these days already."}
			next, op = Text{"Warte die Antwort ab, oder zieh den Wunsch zurück.", "Wait for the answer, or withdraw the wish."}, "cancelAbsence"
		}
	case mine || d.By.HR:
		next, op = Text{"Wähle andere Tage, oder nimm den Eintrag zurück.", "Pick other days, or take the entry back."}, "cancelAbsence"
	}
	return fault(409, "overlap", head, why, next, op)
}

// noStop is a day at the end of a sentence, which already has its full stop.
func noStop(s string) string { return strings.TrimSuffix(s, ".") }

// waits finds the request somebody is looking at: the same days, still waiting.
func (d *Do) waits(p Person, k Ask) (Absence, error) {
	a, _, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'asked' AND closing = '' AND kind = ? AND first = ? AND last = ? AND half = ?`, p.ID, k.Kind, k.First, k.Last, k.Half)
	return a, err
}

// beside says that a wish and an absence are the two halves of one day.
func (k Ask) beside(a Absence) bool {
	return a.Half && k.Half && a.First == k.First && k.First == k.Last && (a.Part == "" || k.Part == "" || a.Part != k.Part)
}

// LookAtLeave answers "could I take these days?".
func (d *Do) LookAtLeave(k Ask) (Look, error) {
	if k.Last.IsZero() {
		k.Last = k.First
	}
	p, err := d.may(k.Person)
	if err != nil {
		return Look{}, err
	}
	if k.again.ID == "" { // whoever is to decide looks at the very request
		if k.again, err = d.waits(p, k); err != nil {
			return Look{}, err
		}
	}
	p, c, err := d.check(k)
	if err != nil {
		return Look{}, err
	}
	if k.Kind == "comp" {
		if k.crew, err = d.staffed(p); err != nil {
			return Look{}, err
		}
		if k.have, err = d.inLieu(p, c, k.again.ID); err != nil {
			return Look{}, err
		}
	}
	l, err := d.look(p, c, k)
	if err != nil {
		return l, err
	}
	if !k.clear {
		l.Behind, err = d.behind(p, Absence{Person: p.ID, Kind: k.Kind, First: k.First, Last: k.Last, Half: k.Half})
	}
	if err != nil || len(l.Snags) == 0 {
		return l, err
	}
	if l.Answers, err = d.answersName(p); err != nil || k.Kind == "education" { // a course has its days
		return l, err
	}
	// The nearest days of the same length that are clear, before and after.
	n := k.Last.Sub(k.First)
	for _, off := range []int{7, -7, 14, -14, 21, -21, 28, -28} {
		t := k
		t.First, t.Last = k.First.Add(off), k.First.Add(off+n)
		if t.First.Before(d.today()) || len(l.Better) == 2 {
			continue
		}
		if _, _, err := d.check(t); err != nil {
			continue
		}
		if x, err := d.look(p, c, t); err == nil && len(x.Snags) == 0 {
			l.Better = append(l.Better, civil.Span{From: t.First, To: t.Last})
		}
	}
	return l, nil
}

// yearHolds says what a coming year's account is made of.
func (d *Do) yearHolds(p Person, y LeaveYear) *Text {
	de, en := "hast du", "you have"
	if p.ID != d.By.ID {
		de, en = "hat "+first(p.Name), first(p.Name)+" has"
	}
	own, old := daysText(y.Days), max(0, y.Carried-y.Lapsed)
	x := Text{fmt.Sprintf("Für %d %s %s.", y.Year, de, own.DE), fmt.Sprintf("For %d %s %s.", y.Year, en, own.EN)}
	if old > 0 {
		x.DE = fmt.Sprintf("%s, dazu %s aus %d.", noStop(x.DE), decimal(old), y.Year-1)
		x.EN = fmt.Sprintf("%s, and %s from %d.", noStop(x.EN), strings.Replace(decimal(old), ",", ".", 1), y.Year-1)
	}
	return &x
}

func (d *Do) look(p Person, c calendar, k Ask) (Look, error) {
	span := civil.Span{From: k.First, To: k.Last}
	out := Look{Days: c.days(Absence{Half: k.Half}, span), Snags: []Snag{}}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	if out.Days == 0 {
		return out, d.freeAnyway(p)
	}
	if k.Kind == "cure" { // a right: nothing is weighed
		l, err := d.cureSays(p, c, Absence{Person: p.ID, First: k.First, Last: k.Last}, k.Approved)
		x := Text{}
		for _, s := range l {
			x = also(x, s)
		}
		out.Says = &x
		return out, err
	}
	if k.Kind == "special" {
		fits, err := d.fits(p, c, s, k)
		if i := slices.IndexFunc(s.Special, func(o Occasion) bool { return o.ID == k.Occasion }); i >= 0 {
			out.Gives = s.Special[i].Days
		}
		if err != nil || fits {
			return out, err // the company gives these days, there is nothing to decide
		}
	}
	if k.Kind == "education" {
		if out.Study, err = d.study(p, c, k, math.Ceil(out.Days)); err != nil {
			return out, err
		}
	}
	if kinds[k.Kind].costs {
		// Each year pays for its own days. What a year has less by then, for
		// this wish and others that wait, does not come along into the next.
		less := 0.0
		for y := k.First.Year(); y <= k.Last.Year(); y++ {
			cut, _ := span.Cut(civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)})
			acc, err := d.leaveOf(p, y)
			if err != nil {
				return out, err
			}
			if in, ok := k.again.span(d.today()).Cut(civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)}); ok && k.again.ID != "" && k.again.Kind == "leave" {
				own := c.days(k.again, in)
				acc.Asked, acc.Free = acc.Asked-own, acc.Free+own
			}
			if acc.Unsure {
				out.Snags = append(out.Snags, Snag{Code: "unsure", Day: civil.YearStart(y)})
			}
			had := acc.Free - min(less, max(0, acc.Carried-acc.Lapsed))
			left := had - c.days(Absence{Half: k.Half}, cut)
			if n := daysText(acc.Asked); acc.Asked > 0 && !acc.Unsure {
				out.Says = &Text{"Dabei ist schon abgezogen, was sonst noch auf ein Ja wartet: " + n.DE + ".", "This already counts what else waits for a yes: " + n.EN + "."}
			}
			if out.Left = &left; acc.Unsure {
				out.Left = nil // what was taken before the app is missing in it
			} else if y != d.today().Year() {
				out.Year, out.From = y, d.yearHolds(p, acc)
			}
			if left < 0 {
				out.Snags = append(out.Snags, Snag{Code: "few-days", Left: had, Day: civil.YearStart(y)})
			}
			less = max(0, acc.Left) - max(0, left)
		}
	}
	if k.Kind == "comp" {
		// Only what is there is taken without a word: whoever leads decides on
		// more, as the person would owe the hours.
		if k.have == nil {
			if k.have, err = d.inLieu(p, c, k.again.ID); err != nil {
				return out, err
			}
		}
		out.Costs = c.costs(Absence{First: k.First, Last: k.Last, Half: k.Half}, k.First)
		holds := *k.have - out.Costs
		out.Holds = &holds
		if holds < 0 {
			out.Snags = append(out.Snags, Snag{Code: "few-hours", Lack: -holds})
			ahead, err := d.inLieuAhead(p, c, k.again.ID)
			if err != nil {
				return out, err
			}
			out.Says = new(tooFew(out.Costs, *k.have, ahead))
		} else {
			out.Says = &Text{fmt.Sprintf("Das kostet %s vom Zeitkonto. Danach sind noch %s darauf.", clock(out.Costs), clock(holds)), fmt.Sprintf("It takes %s off the time account. After that %s are left on it.", clock(out.Costs), clock(holds))}
		}
	}
	snag, err := d.crowded(p, c, s, k)
	if err != nil {
		return out, err
	}
	if snag != nil {
		out.Snags = append(out.Snags, *snag)
	} else if k.Kind == "comp" && !k.Half {
		// Time off for extra hours is there to lie where it leaves no hole.
		if k.crew == nil {
			if k.crew, err = d.staffed(p); err != nil {
				return out, err
			}
		}
		if day, ok := k.crew.empty(p, span); ok {
			out.Snags = append(out.Snags, Snag{Code: "plan", Day: day})
		}
	}
	// Two weeks off need two weeks' warning, a day off two days'.
	if ahead := k.First.Sub(d.today()); ahead < max(2, min(span.Days(), 14)) && k.Kind != "education" {
		out.Snags = append(out.Snags, Snag{Code: "soon", Day: k.First})
	}
	if s.LeaveAsk || k.Kind == "unpaid" || k.Kind == "special" || k.Kind == "training" || k.Kind == "education" {
		out.Snags = append(out.Snags, Snag{Code: "ask"})
	}
	told(out.Snags)
	return out, nil
}

func (d *Do) freeAnyway(p Person) error {
	if n := first(p.Name); p.ID != d.By.ID {
		return bad("free-anyway", Text{"Da hat " + n + " ohnehin frei.", n + " is off then anyway."}, Text{"An diesen Tagen arbeitet " + n + " nicht, oder es ist Feiertag.", n + " does not work on these days, or it is a public holiday."}, Text{"Es ist nichts einzutragen.", "There is nothing to enter."})
	}
	return bad("free-anyway", Text{"Da hast du ohnehin frei.", "You are off then anyway."}, Text{"An diesen Tagen arbeitest du nicht, oder es ist Feiertag.", "You do not work on these days, or it is a public holiday."}, Text{"Du brauchst nichts zu beantragen.", "There is nothing to ask for."})
}

// crowded finds the first day too many of the team would be away.
func (d *Do) crowded(p Person, c calendar, s Settings, k Ask) (*Snag, error) {
	span := civil.Span{From: k.First, To: k.Last}
	if p.Team == "" || s.Away >= 100 {
		return nil, nil
	}
	team, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE team = ? AND id <> ? AND start <> '' AND start <= ? AND (end = '' OR end >= ?)`, p.Team, p.ID, span.To, span.From)
	if err != nil || len(team) == 0 {
		return nil, err
	}
	most := max(1, (len(team)+1)*s.Away/100)
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'yes' AND first <= ? AND (last = '' OR last >= ?) AND person IN (SELECT id FROM people WHERE team = ? AND id <> ?) AND NOT `+hushed, span.To, span.From, p.Team, p.ID, d.today())
	if err != nil {
		return nil, err
	}
	for day := range span.Each {
		if c.job.Due(c.state, day) == 0 {
			continue
		}
		var who []string
		for _, a := range away {
			if a.span(d.today()).Has(day) && !k.beside(a) {
				for _, t := range team {
					if t.ID == a.Person && !slices.Contains(who, t.Name) {
						who = append(who, t.Name)
					}
				}
			}
		}
		if len(who)+1 > most {
			return &Snag{Code: "team", Who: who, Day: day}, nil
		}
	}
	return nil, nil
}

// AskLeave asks for time off. A clear wish is agreed on at once, by rule: the
// days are there, enough of the team stays, and it comes early enough. The
// rest waits for who leads the person.
func (d *Do) AskLeave(k Ask) (Absence, error) {
	if k.Last.IsZero() {
		k.Last = k.First
	}
	p, c, err := d.check(k)
	if err != nil {
		return Absence{}, err
	}
	if k.Kind == "cure" {
		return d.goToCure(p, c, k)
	}
	a := Absence{ID: newID("a"), Person: p.ID, Kind: k.Kind, First: k.First, Last: k.Last, Half: k.Half && k.First == k.Last, Note: k.Note, Asked: d.stamp(), State: "asked"}
	if a.Half && (k.Part == "morning" || k.Part == "afternoon") {
		a.Part = k.Part
	}
	if k.Kind == "special" {
		a.Occasion = k.Occasion
	}
	l, err := d.look(p, c, k)
	if err != nil {
		return a, err
	}
	a.Days, a.Waits = l.Days, l.Snags
	if a.Behind, err = d.behind(p, a); err != nil {
		return a, err
	}
	lead, err := d.leads(p)
	if err != nil {
		return a, err
	}
	few := slices.ContainsFunc(l.Snags, func(s Snag) bool { return s.Code == "few-days" || s.Code == "few-hours" })
	switch {
	case len(l.Snags) == 0:
		a.State, a.Decided, a.DecidedBy = "yes", d.stamp(), "rule"
	case p.ID != d.By.ID && (lead || d.By.HR), p.Lead == "" && d.By.HR && !few:
		// Entered by who would decide on it anyway.
		a.State, a.Decided, a.DecidedBy = "yes", d.stamp(), d.By.ID
	default:
		if a.Answers, err = d.answersName(p); err != nil {
			return a, err
		}
	}
	if err := d.saveAbsence(a); err != nil || l.Study == nil {
		return a, err
	}
	x, err := d.keepCourse(a, k, l.Study)
	a.Course = &x
	return a, err
}

func (d *Do) saveAbsence(a Absence) error {
	waits := ""
	if len(a.Waits) > 0 {
		l := slices.Clone(a.Waits)
		for i := range l {
			l[i].Says = Text{}
		}
		waits = asJSON(l)
	}
	wanted := ""
	if a.Wanted != nil {
		wanted = asJSON(a.Wanted)
	}
	if err := d.exec(`INSERT INTO absences (`+absenceCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, first = excluded.first, last = excluded.last, half = excluded.half, state = excluded.state, note = excluded.note, why_wait = excluded.why_wait,
		decided = excluded.decided, decided_by = excluded.decided_by, answer = excluded.answer, doctor_to = excluded.doctor_to, cut_by = excluded.cut_by, part = excluded.part, wanted = excluded.wanted, same_as = excluded.same_as`,
		a.ID, a.Person, a.Kind, a.First, a.Last, a.Half, a.State, a.Note, a.Asked, waits, a.Decided, a.DecidedBy, a.Answer, a.DoctorTo, a.CutBy, a.Closing, a.Part, a.Occasion, wanted, a.sameAs); err != nil {
		return err
	}
	return d.sweep(a.Person, false) // their shifts open, or come back
}

// decider says whether the asker decides on p's time off. Nobody decides on
// their own, unless nobody leads them and they look after people.
func (d *Do) decider(p Person) (bool, error) {
	if p.ID == d.By.ID {
		return d.By.HR && p.Lead == "", nil
	}
	if d.By.HR {
		return true, nil
	}
	return d.leads(p)
}

// DecideLeave says yes or no. A no needs a word why.
func (d *Do) DecideLeave(id string, yes bool, answer string) (Absence, error) {
	a, err := d.absence(id)
	if err != nil {
		return a, err
	}
	p, err := d.person(a.Person)
	if err != nil {
		return a, err
	}
	if ok, err := d.decider(p); err != nil || !ok {
		if err == nil {
			err = errNotYours
		}
		return a, err
	}
	if a.State != "asked" {
		return a, fault(409, "decided", Text{"Das ist schon entschieden.", "This is decided already."}, Text{"Jemand war schneller, oder der Antrag wurde zurückgenommen.", "Someone was faster, or the request was taken back."}, Text{"Lade die Seite neu.", "Load the page again."}, "")
	}
	if !yes && answer == "" {
		return a, bad("why", Text{"Warum nicht?", "Why not?"}, Text{p.Name + " soll verstehen, woran es liegt.", p.Name + " should understand what it is about."}, Text{"Schreib einen Satz dazu, am besten mit einem anderen Vorschlag.", "Add a sentence, best with another suggestion."})
	}
	if c, _, err := d.course(a.ID); err != nil {
		return a, err
	} else if !yes && c.Silence && d.today().After(c.AnswerBy) {
		return a, c.tooLate()
	}
	cal, err := d.calendar(p)
	if err != nil {
		return a, err
	}
	a.Days = cal.days(a, a.span(d.today()))
	a.State, a.Decided, a.DecidedBy, a.Answer = "no", d.stamp(), d.By.ID, answer
	if yes {
		a.State = "yes"
		if a.Behind, err = d.behind(p, a); err != nil {
			return a, err
		}
	}
	return a, d.saveAbsence(a)
}

// Back is an absence to take back, all of it or some of its days.
type Back struct {
	ID    string     `json:"id"`
	First civil.Date `json:"first,omitzero" jsonschema:"the first day to give back; left out: all of it, or what is still to come"`
	Last  civil.Date `json:"last,omitzero" jsonschema:"the last day to give back; left out with first: only that day"`
}

// CancelAbsence takes an absence back, or some days of it. Leave that was
// agreed on is binding for both sides, so only the person can give it back,
// or who looks after people for them; what lies in the past stays. But for a
// day somebody worked: whoever decides on their leave gives it back.
func (d *Do) CancelAbsence(b Back) (Absence, error) {
	a, err := d.absence(b.ID)
	if err != nil {
		return a, err
	}
	worked, err := d.workedOn(a, b)
	if err != nil {
		return a, err
	}
	if a.Person != d.By.ID && !d.By.HR && !worked {
		p, err := d.may(a.Person)
		if err != nil {
			return a, err
		}
		n := first(p.Name)
		return a, fault(403, "binding", Text{"Zugesagter Urlaub gilt.", "Agreed leave holds."}, Text{"Eine Zusage kann die Firma nicht einseitig zurücknehmen. Nur " + n + " kann die Tage zurückgeben.", "The company cannot take its word back on its own. Only " + n + " can give the days back."}, Text{"Frag " + n + ", ob es geht. Ein Nein ist dann in Ordnung.", "Ask " + n + " whether it is possible. A no is fine then."}, "askForDaysBack")
	}
	if a.Closing != "" && !d.By.HR && !worked {
		return a, fault(409, "closed-then", Text{"Da hat die Firma geschlossen.", "The company is closed then."}, Text{"Die Tage gelten für alle, die es betrifft.", "The days hold for everyone it concerns."}, Text{"Brauchst du eine Ausnahme, sprich mit dem Menschen, der sich um das Personal kümmert.", "If you need an exception, talk to who looks after people."}, "")
	}
	if err := d.mayCancel(a); err != nil {
		return a, err
	}
	today := d.today()
	if a.State == "yes" && a.Kind != "sick" && !d.By.HR && !worked && a.First.Before(today) {
		if a.Last.Before(today) || !b.First.IsZero() && b.First.Before(today) {
			// Never another day than the one asked for.
			return a, fault(409, "past", Text{"Das liegt schon hinter dir.", "That is behind you."}, Text{"Einen vergangenen Tag gibt es nur zurück, wenn du da gearbeitet hast.", "A day that is over only comes back if you worked on it."}, Text{"Hast du gearbeitet, trag die Zeit ein. Alles Weitere geht dann von selbst. Stimmt etwas anderes nicht, sag es der Personalstelle.", "If you worked, enter the time. The rest follows by itself. If something else is wrong, tell who looks after people."}, "tellDay")
		}
		if b.First.IsZero() {
			b.First, b.Last = today, a.Last // the rest comes back
		}
	}
	if a.Kind == "sick" || a.Last.IsZero() {
		a.State = "off"
		return a, d.saveAbsence(a)
	}
	if b.First.IsZero() {
		b.First, b.Last = a.First, a.Last
	}
	if b.Last.IsZero() {
		b.Last = b.First
	}
	back, ok := (civil.Span{From: a.First, To: a.Last}).Cut(civil.Span{From: b.First, To: b.Last})
	if !ok || back.To.Before(back.From) {
		return a, bad("days", Text{"Diese Tage gehören nicht dazu.", "These days are not part of it."}, Text{"Frei ist " + noStop(stretch(a.First, a.Last).DE) + ".", "The time off is " + stretch(a.First, a.Last).EN + "."}, Text{"Wähle Tage daraus.", "Pick days from it."})
	}
	if worked {
		return a, d.giveBack(&a, back.From)
	}
	if err := d.gaveBack(&a, back); err != nil {
		return a, err
	}
	if err = d.cut(&a, back); err == nil && a.Closing == "" {
		err = d.stillShut(a.Person, back)
	}
	if err == nil && a.Kind == "cure" && a.State == "off" {
		err = d.roomBack(a.ID) // the leave that lay in it is there again
	}
	return a, err
}

// cut takes some days out of an absence: what lies before stays the entry,
// what lies after becomes one of its own. A holiday alone is no leave.
func (d *Do) cut(a *Absence, back civil.Span) error {
	was := *a
	before, err := d.rest(was, civil.Span{From: was.First, To: back.From.Add(-1)})
	if err != nil {
		return err
	}
	after, err := d.rest(was, civil.Span{From: back.To.Add(1), To: was.Last})
	if err != nil {
		return err
	}
	if a.Last = back.From.Add(-1); !before {
		a.Last, a.State = was.Last, "off"
	}
	if err := d.saveAbsence(*a); err != nil || !after {
		return err
	}
	was.ID, was.First = newID("a"), back.To.Add(1)
	return d.saveAbsence(was)
}

// rest says whether something of an absence is left in these days.
func (d *Do) rest(a Absence, in civil.Span) (bool, error) {
	if in.To.Before(in.From) || a.Kind != "leave" {
		return !in.To.Before(in.From), nil
	}
	p, err := d.person(a.Person)
	if err != nil {
		return false, err
	}
	c, err := d.calendar(p)
	return err == nil && c.days(a, in) > 0, err
}

// Sick is a word that someone is sick, or better.
type Sick struct {
	Person string     `json:"person,omitempty" jsonschema:"who is sick; left out: the person asking"`
	First  civil.Date `json:"first,omitzero" jsonschema:"the first day, left out: today"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"the last day, if it is known or guessed; with doctorTo that day"`
	Half   bool       `json:"half,omitempty" jsonschema:"went home during the day"`
	// What someone has is never asked and never kept.
	DoctorTo civil.Date `json:"doctorTo,omitzero" jsonschema:"to this day a doctor signed them off. Never ask what they have"`
	Accident string     `json:"accident,omitempty" jsonschema:"the id of the accident at work it comes from, only if they said so"`
	SameAs   civil.Date `json:"sameAs,omitzero" jsonschema:"a day of an earlier sickness, only if they say themselves that it is the same illness again; the six weeks of pay go on counting then. Never ask which illness"`
	Clear    bool       `json:"clear,omitempty" jsonschema:"take out the hours of work that stand on these days, after they said that those are wrong"`
}

// SickState is a sickness with what follows from it.
type SickState struct {
	Absence
	DoctorBy  civil.Date  `json:"doctorBy,omitzero"` // a doctor's word is due then
	PaidTo    civil.Date  `json:"paidTo,omitzero"`   // the company pays to then; none: not at all
	AtMost    bool        `json:"atMost,omitempty"`  // or shorter: there was an illness before, and only the insurer knows whether it is the same
	Back      *civil.Span `json:"back,omitempty"`    // days of leave that come back
	BackDays  float64     `json:"backDays,omitempty"`
	NeedsWord bool        `json:"needsWord,omitempty"` // leave comes back only with a doctor's word
	// Accident: there was one shortly before. Ask, and enter the answer with linkAccident.
	Accident *AccidentLink `json:"accident,omitempty"`
	Shifts   []civil.Date  `json:"shifts,omitempty" jsonschema:"days they still stand in the plan, as nobody knows until when they are sick"`
	Told     *Text         `json:"told,omitempty" jsonschema:"who knows of it by now: say it first, it is what somebody who is sick wants to know"`
	Says     []Text        `json:"says,omitempty" jsonschema:"until when pay goes on, and what is open; with recovered what became of the sick note, the shifts and who was asked to step in. Say it, and ask for the last day where it asks"`
}

// SaySick starts a sickness or moves its end. It is the person's word:
// nobody agrees to a sickness.
func (d *Do) SaySick(k Sick) (SickState, error) {
	p, err := d.may(k.Person)
	if err != nil {
		return SickState{}, err
	}
	today := d.today()
	if k.First.IsZero() {
		k.First = today
	}
	if k.First.After(today.Add(7)) || !k.Last.IsZero() && k.Last.Before(k.First) {
		since := Text{"Ab wann bist du krank?", "Since when are you sick?"}
		if p.ID != d.By.ID {
			since = Text{"Ab wann ist " + first(p.Name) + " krank?", "Since when is " + first(p.Name) + " sick?"}
		}
		return SickState{}, bad("days", since, Text{"Der Tag passt nicht.", "The day does not fit."}, Text{"Nenn mir den ersten Tag, den letzten nur, wenn er schon klar ist.", "Name the first day, the last one only if it is known."})
	}
	if err := d.leftBy(p, k.First, Text{}, ""); err != nil {
		return SickState{}, err
	}
	c, err := d.calendar(p)
	if err != nil {
		return SickState{}, err
	}
	// The same sickness goes on: the entry that is open, or that ended with
	// nothing but days off since.
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND first <= ? AND (last = '' OR last >= ?) ORDER BY first DESC LIMIT 1`,
		p.ID, civil.Max(k.First, k.Last), k.First.Add(-8))
	if err != nil {
		return SickState{}, err
	}
	// Who went home during the day is sick from the next one on.
	if k.Last.IsZero() && !k.DoctorTo.IsZero() {
		k.Last = civil.Max(k.DoctorTo, a.Last) // signed off to then
	}
	if ok && (a.Last.IsZero() || !a.Last.Before(k.First) || !a.Half && law.Joins(c.job, c.state, a.Last, k.First)) {
		a.First = civil.Min(a.First, k.First)
		if k.Last.IsZero() && (k.Accident != "" || !k.SameAs.IsZero()) && !a.Last.Before(k.First) {
			k.Last = a.Last // a word on it, not on how long it takes
		}
		a.Last = k.Last
		a.Half = a.Half && a.First == a.Last
	} else {
		a = Absence{ID: newID("a"), Person: p.ID, Kind: "sick", First: k.First, Last: k.Last, Half: k.Half && k.First == k.Last, State: "yes", Asked: d.stamp(), Decided: d.stamp(), DecidedBy: "rule"}
	}
	if !k.DoctorTo.IsZero() {
		a.DoctorTo = civil.Max(a.DoctorTo, k.DoctorTo)
	}
	l, err := d.atWork(p, a, k.First)
	if err != nil {
		return SickState{}, err
	}
	if len(l) > 0 && !k.Clear {
		return SickState{}, d.worked(p, l, true)
	}
	for _, x := range l {
		if _, err := d.TellDay(Tell{Person: p.ID, Day: x.Day, Work: []law.Stretch{}, Note: x.Note, Lines: []TellLine{}}); err != nil {
			return SickState{}, err
		}
	}
	if !k.SameAs.IsZero() {
		if a.sameAs, err = d.asBefore(p, a, k.SameAs); err != nil {
			return SickState{}, err
		}
		if err := d.exec(`UPDATE absences SET same_as = ? WHERE same_as = ?`, a.sameAs, a.ID); err != nil {
			return SickState{}, err
		}
	}
	if err := d.saveAbsence(a); err != nil {
		return SickState{}, err
	}
	return d.sickAfter(p, a, k.Accident)
}

// Recovered ends the open sickness with the day before today, or the day
// named.
func (d *Do) Recovered(person string, last civil.Date) (SickState, error) {
	p, err := d.may(person)
	if err != nil {
		return SickState{}, err
	}
	on := d.today()
	if !last.IsZero() {
		on = civil.Min(on, last.Add(1)) // they were back then, and say so only now
	}
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND (last = '' OR last >= ?) ORDER BY first <= ? DESC, first DESC LIMIT 1`, p.ID, on, on)
	if err != nil {
		return SickState{}, err
	}
	if !ok {
		well := Text{"Hier steht nicht, dass du krank bist.", "Nothing here says you are sick."}
		if p.ID != d.By.ID {
			well = Text{"Hier steht nicht, dass " + first(p.Name) + " krank ist.", "Nothing here says " + first(p.Name) + " is sick."}
		}
		return SickState{}, fault(409, "not-sick", well, Text{"Es gibt keine offene Krankmeldung.", "There is no open sick note."}, Text{"Dann ist alles gut.", "Then all is well."}, "")
	}
	was, kept := a, false
	if last.IsZero() {
		// Whoever a doctor signed off was sick, if only for the first day.
		if last = d.today().Add(-1); last.Before(a.First) && !a.DoctorTo.IsZero() {
			last, kept = a.First, true
		}
	}
	if last.Before(a.First) {
		a.State = "off" // sick this morning, there at noon
	} else {
		a.Last = last
	}
	if err := d.saveAbsence(a); err != nil {
		return SickState{}, err
	}
	st, err := d.sickAfter(p, a, "")
	if err != nil {
		return st, err
	}
	if !st.PaidTo.IsZero() && !a.Last.After(st.PaidTo) {
		st.Says = nil // all of it was paid: nothing to say
	}
	l, err := d.backSays(p, was, a, kept)
	st.Says = append(l, st.Says...)
	return st, err
}

// sickState works out what a sickness means, and with give it hands back the
// leave it fell into.
func (d *Do) sickState(p Person, a Absence, give bool) (SickState, error) {
	c, err := d.calendar(p)
	if err != nil {
		return SickState{}, err
	}
	s, err := d.Settings()
	if err != nil {
		return SickState{}, err
	}
	span := a.span(d.today())
	st := SickState{Absence: a}
	st.Days = c.days(a, span)
	ill, same, err := d.illBefore(p, a)
	if err != nil {
		return SickState{}, err
	}
	r := law.SickFrom(c.job, c.state, span, s.DoctorOn, ill, same)
	if a.DoctorTo.IsZero() || a.DoctorTo.Before(span.To) {
		if st.DoctorBy = r.Doctor; a.Last.IsZero() && st.DoctorBy.IsZero() {
			st.DoctorBy = law.DoctorBy(c.job, c.state, a.First, s.DoctorOn)
		}
	}
	if st.PaidTo, st.AtMost = r.PaidTo, r.Before > 0; !p.End.IsZero() {
		st.PaidTo = civil.Min(st.PaidTo, p.End) // the claim ends with the job (section 8 (2) EntgFG)
	}
	if st.PaidTo.Before(r.PaidFrom) {
		st.PaidTo = civil.Date{}
	}
	if a.State == "yes" {
		st.Says = d.paySays(p, a, r, st)
	}
	if st.Shifts, err = d.planned(a); err != nil {
		return SickState{}, err
	}
	if a.Last.IsZero() && a.State == "yes" {
		st.Says = append(st.Says, d.openSays(p, st.Shifts))
	}
	leave, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'leave' AND state = 'yes' AND first <= ? AND last >= ?`, p.ID, span.To, span.From)
	if err != nil {
		return st, err
	}
	for _, l := range leave {
		covered := span
		if !a.DoctorTo.IsZero() {
			covered.To = civil.Min(covered.To, a.DoctorTo)
		}
		back, ok := law.GivenBack(l.span(d.today()), covered, !a.DoctorTo.IsZero())
		if !ok {
			st.NeedsWord = a.DoctorTo.IsZero()
			continue
		}
		st.Back = &back
		st.BackDays += c.days(l, back)
		if !give {
			continue
		}
		// What lies before and after the sickness stays leave.
		rest := l
		l.State, l.CutBy = "off", a.ID
		if err := d.saveAbsence(l); err != nil {
			return st, err
		}
		for _, part := range []civil.Span{{From: rest.First, To: back.From.Add(-1)}, {From: back.To.Add(1), To: rest.Last}} {
			if !part.To.Before(part.From) {
				n := rest
				n.ID, n.First, n.Last, n.CutBy = newID("a"), part.From, part.To, ""
				if err := d.saveAbsence(n); err != nil {
					return st, err
				}
			}
		}
	}
	return st, nil
}

// Bar is a stretch in the calendar everyone sees. Kind is empty where the
// asker may only know that someone is away.
type Bar struct {
	ID     string     `json:"id,omitempty"`
	Person string     `json:"person"`
	Name   string     `json:"name"`
	First  civil.Date `json:"first"`
	Last   civil.Date `json:"last"`
	Half   bool       `json:"half,omitempty"`
	Part   string     `json:"part,omitempty"` // of a half day: morning or afternoon is off
	Open   bool       `json:"open,omitempty"` // no end known
	Kind   string     `json:"kind,omitempty"`
	State  string     `json:"state"`
}

// Calendar is who is away between two days. Colleagues see that, not why.
func (d *Do) Calendar(span civil.Span) ([]Bar, error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences a WHERE (state IN ('yes', 'asked') OR state = 'off' AND EXISTS (SELECT 1 FROM absences m WHERE m.id = a.cut_by AND m.kind = 'maternity' AND m.first > ?)) AND first <= ? AND (last = '' OR last >= ?) ORDER BY first`, d.today(), span.To, span.From)
	if err != nil {
		return nil, err
	}
	called, err := d.names()
	if err != nil {
		return nil, err
	}
	out, open := []Bar{}, map[string]bool{}
	for _, a := range l {
		may, known := open[a.Person]
		if !known {
			_, err := d.may(a.Person)
			may = err == nil
			open[a.Person] = may
		}
		if _, private := family[a.Kind]; private || a.CutBy != "" {
			// Its reason stays with the person and who looks after people, and
			// so does a birth ahead that nobody was told of.
			l, err := d.veil(Person{ID: a.Person}, []Absence{a})
			if err != nil {
				return nil, err
			}
			if len(l) == 0 || l[0].State == "off" {
				continue
			}
			a = l[0]
			may = may && a.Kind != "away"
		}
		if !may && a.State == "asked" {
			continue
		}
		s := a.span(civil.Max(d.today(), a.First))
		b := Bar{Person: a.Person, Name: called[a.Person], First: s.From, Last: s.To, Half: a.Half, Part: a.Part, State: a.State}
		if may {
			b.ID, b.Kind, b.Open = a.ID, a.Kind, a.Last.IsZero() // only sickness has no end: to others it would name the reason
		}
		out = append(out, b)
	}
	return out, nil
}
