package hr

import (
	"fmt"
	"slices"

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
	DecidedBy string     `json:"decidedBy,omitempty"`
	Answer    string     `json:"answer,omitempty"`
	DoctorTo  civil.Date `json:"doctorTo,omitzero"`
	CutBy     string     `json:"-"`
	// Days is what it costs: working days of this person.
	Days float64 `json:"days"`
}

// Snag is something that keeps a leave from being agreed on by itself.
type Snag struct {
	Code string  `json:"code"` // few-days, unsure, team, soon, ask
	Left float64 `json:"left,omitempty"`
	// Who else is away then, by name.
	Who []string   `json:"who,omitempty"`
	Day civil.Date `json:"day,omitzero"`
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
	"parental":  {},
	"maternity": {paid: false},
	"care":      {},
	"rest":      {}, // after a loss: nobody but the person and who looks after people reads more
}

const absenceCols = `id, person, kind, first, last, half, state, note, asked, why_wait, decided, decided_by, answer, doctor_to, cut_by`

func scanAbsence(r scanner) (a Absence, err error) {
	return a, r.Scan(&a.ID, &a.Person, &a.Kind, &a.First, &a.Last, &a.Half, &a.State, &a.Note, &a.Asked, js[[]Snag]{&a.Waits}, &a.Decided, &a.DecidedBy, &a.Answer, &a.DoctorTo, &a.CutBy)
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
}

func (d *Do) calendar(p Person) (c calendar, err error) {
	s, err := d.Settings()
	if err != nil {
		return c, err
	}
	c.state = p.state(s)
	if c.job, _, err = d.job(p); err != nil {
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
	for i := range l {
		l[i].Days = c.days(l[i], l[i].span(d.today()))
	}
	return l, err
}

// LeaveYear is a person's leave account.
type LeaveYear struct {
	Year    int        `json:"year"`
	Days    float64    `json:"days"` // for this year
	ByLaw   float64    `json:"byLaw"`
	Carried float64    `json:"carried"`
	Lapsed  float64    `json:"lapsed"`
	Lapses  civil.Date `json:"lapses,omitzero"`
	Why     law.Keep   `json:"why,omitempty"` // why carried leave stays, or goes
	Taken   float64    `json:"taken"`
	Planned float64    `json:"planned"`
	Asked   float64    `json:"asked"`
	Left    float64    `json:"left"`
	Told    string     `json:"told,omitempty"` // when the person was told what they have left
	// Unsure: they were here before the app was, and nobody has said yet how
	// much of this year's leave they had taken by then.
	Unsure bool `json:"unsure,omitempty"`
}

// LeaveOf works out the account of a year. What is left of the year before
// comes along, back to the first year the person is in here.
func (d *Do) LeaveOf(id string, year int) (LeaveYear, error) {
	p, err := d.may(id)
	if err != nil {
		return LeaveYear{}, err
	}
	return d.leaveOf(p, year)
}

func (d *Do) leaveOf(p Person, year int) (out LeaveYear, err error) {
	out.Year = year
	if p.Start.IsZero() || p.Start.Year() > year {
		return out, nil
	}
	c, err := d.calendar(p)
	if err != nil {
		return out, err
	}
	all, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND kind IN ('leave', 'sick') ORDER BY first`, p.ID)
	if err != nil {
		return out, err
	}
	told, err := list(d, func(r scanner) (t struct {
		year int
		at   string
	}, err error) {
		return t, r.Scan(&t.year, &t.at)
	}, `SELECT year, at FROM told WHERE person = ?`, p.ID)
	if err != nil {
		return out, err
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	today := d.today()
	first := p.Start.Year()
	carried, before := 0.0, 0.0
	if p.CarriedYear != 0 {
		first = p.CarriedYear
		carried, before = max(0, p.Carried), max(0, -p.Carried)
	} else if !p.TimeFrom.IsZero() {
		// Nobody said what was left before they came in here: nothing is known,
		// so nothing is made up.
		first = max(first, p.TimeFrom.Year())
	}
	unsure := func(n int) bool {
		return p.CarriedYear == 0 && p.Start.Before(p.TimeFrom) && n == p.TimeFrom.Year()
	}
	if year < first {
		first = year
	}
	var y law.Year
	for n := first; n <= year; n++ {
		in := civil.Span{From: civil.YearStart(n), To: civil.YearEnd(n)}
		used := 0.0
		y = law.Year{Year: n, Entitled: c.job.Entitled(n), Carried: carried}
		if n == first {
			y.Taken, used = before, before
		}
		if n > first || carried > 0 {
			wasTold, sick := false, false
			for _, t := range told {
				wasTold = wasTold || t.year == n-1
			}
			end := civil.YearEnd(n - 1)
			for _, a := range all {
				sick = sick || a.Kind == "sick" && a.span(today).Has(end)
			}
			var lapse civil.Date
			lapse, _ = civil.Parse(fmt.Sprintf("%04d-%s", n, s.Lapse))
			if n == first && p.CarriedYear != 0 {
				// Entered by hand: whether they were told before is not known here.
				wasTold = false
			}
			if y.Carried > 0 {
				y.Lapses, y.Why = law.Carry(n-1, wasTold, sick, lapse)
			}
		}
		for _, a := range all {
			cut, ok := a.span(today).Cut(in)
			if a.Kind != "leave" || !ok {
				continue
			}
			switch {
			case a.State == "asked":
				y.Asked += c.days(a, cut)
			default:
				past, ok := cut.Cut(civil.Span{From: in.From, To: today})
				taken := 0.0
				if ok {
					taken = c.days(a, past)
				}
				y.Taken += taken
				y.Planned += c.days(a, cut) - taken
				if !y.Lapses.IsZero() {
					if before, ok := cut.Cut(civil.Span{From: in.From, To: y.Lapses}); ok {
						used += c.days(a, before)
					}
				}
			}
		}
		y = y.Settle(today, used)
		carried = y.Left() // below zero: taken in advance, next year has less
		if unsure(n) {
			carried = 0
		}
	}
	out = LeaveYear{Year: year, Days: y.Days, ByLaw: y.Law, Carried: y.Carried, Lapsed: y.Lapsed, Lapses: y.Lapses, Why: y.Why, Taken: y.Taken, Planned: y.Planned, Asked: y.Asked, Left: y.Left(), Unsure: unsure(year)}
	for _, t := range told {
		if t.year == year {
			out.Told = t.at
		}
	}
	return out, nil
}

// Ask is a wish for time off.
type Ask struct {
	Person string     `json:"person,omitempty" jsonschema:"whose time off; left out: the person asking"`
	Kind   string     `json:"kind" jsonschema:"leave: holiday from the account; special: a wedding, a funeral, moving; unpaid; comp: overtime taken as time off; training. For sickness use saySick, for a sick child sickChild, around a birth tellChild and takeParentalLeave, for a relative careForRelative"`
	First  civil.Date `json:"first" jsonschema:"the first day off"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"the last day off, left out for a single day"`
	Half   bool       `json:"half,omitempty" jsonschema:"only half of that one day"`
	Note   string     `json:"note,omitempty" jsonschema:"a word for who decides"`

	again Absence // looks at this request once more, as if it were not there
	along string  // a kind of absence that may already be there and goes on
}

// Look says what would become of a wish without asking for it: what it
// costs, whether it is clear, and which days close by would be.
type Look struct {
	Days   float64      `json:"days"`
	Left   float64      `json:"left"` // after it
	Snags  []Snag       `json:"snags"`
	Better []civil.Span `json:"better,omitempty"`
}

func (d *Do) check(k Ask) (p Person, c calendar, err error) {
	if p, err = d.may(k.Person); err != nil {
		return
	}
	if op := family[k.Kind]; op != "" {
		return p, c, fault(400, "family", Text{"Dafür gibt es einen eigenen Weg.", "There is a way of its own for this."}, Text{"Es ist ein Recht, und ich rechne gleich aus, was dazugehört.", "It is a right, and I work out at once what goes with it."}, Text{"Sag es mir dort.", "Tell me there."}, op)
	}
	if kind, ok := kinds[k.Kind]; !ok || !kind.asks {
		return p, c, bad("kind", Text{"Was für eine Zeit ist das?", "What kind of time off is it?"}, Text{"Davon hängt ab, ob es Urlaubstage kostet.", "It decides whether it costs days of leave."}, Text{"Sag zum Beispiel Urlaub, Sonderurlaub, unbezahlt oder Überstunden abbauen.", "Say leave, special leave, unpaid or time in lieu."})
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
	if p.Stage(d.today()) == "new" {
		return p, c, fault(409, "no-terms", Text{"Dein Vertrag steht hier noch nicht.", "Your contract is not in here yet."}, Text{"Ohne Arbeitstage und Urlaubstage lässt sich nichts ausrechnen.", "Without working days and days of leave there is nothing to work out."}, Text{"Wer sich um Personal kümmert, trägt ihn ein.", "Who looks after people enters it."}, "setTerms")
	}
	if c, err = d.calendar(p); err != nil {
		return
	}
	over, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND first <= ? AND (last = '' OR last >= ?)`, p.ID, k.Last, k.First)
	if err != nil {
		return
	}
	for _, a := range over {
		if a.ID != k.again.ID && a.Kind != "sick" && a.Kind != k.along && !(a.Half && k.Half && a.First == k.First) {
			return p, c, fault(409, "overlap", Text{"Da bist du schon weg.", "You are away then already."}, Text{"Für einen Teil dieser Tage steht hier schon etwas.", "Some of these days are taken already."}, Text{"Nimm den anderen Eintrag zurück oder wähle andere Tage.", "Take the other entry back or pick other days."}, "cancelAbsence")
		}
	}
	return
}

// LookAtLeave answers "could I take these days?".
func (d *Do) LookAtLeave(k Ask) (Look, error) {
	if k.Last.IsZero() {
		k.Last = k.First
	}
	p, c, err := d.check(k)
	if err != nil {
		return Look{}, err
	}
	l, err := d.look(p, c, k)
	if err != nil || len(l.Snags) == 0 {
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

func (d *Do) look(p Person, c calendar, k Ask) (Look, error) {
	span := civil.Span{From: k.First, To: k.Last}
	out := Look{Days: c.days(Absence{Half: k.Half}, span), Snags: []Snag{}}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	if out.Days == 0 {
		return out, bad("free-anyway", Text{"Da hast du ohnehin frei.", "You are off then anyway."}, Text{"An diesen Tagen arbeitest du nicht, oder es ist Feiertag.", "You do not work on these days, or it is a public holiday."}, Text{"Du brauchst nichts zu beantragen.", "There is nothing to ask for."})
	}
	if kinds[k.Kind].costs {
		// Each year pays for its own days.
		for y := k.First.Year(); y <= k.Last.Year(); y++ {
			cut, _ := span.Cut(civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)})
			acc, err := d.leaveOf(p, y)
			if err != nil {
				return out, err
			}
			if in, ok := k.again.span(d.today()).Cut(civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)}); ok && k.again.ID != "" && k.again.Kind == "leave" {
				acc.Asked -= c.days(k.again, in)
			}
			if acc.Unsure {
				out.Snags = append(out.Snags, Snag{Code: "unsure", Day: civil.YearStart(y)})
			}
			out.Left = acc.Left - acc.Asked - c.days(Absence{Half: k.Half}, cut)
			if out.Left < 0 {
				out.Snags = append(out.Snags, Snag{Code: "few-days", Left: acc.Left - acc.Asked, Day: civil.YearStart(y)})
			}
		}
	}
	snag, err := d.crowded(p, s, span)
	if err != nil {
		return out, err
	}
	if snag != nil {
		out.Snags = append(out.Snags, *snag)
	}
	// Two weeks off need two weeks' warning, a day off two days'.
	if ahead := k.First.Sub(d.today()); ahead < max(2, min(span.Days(), 14)) {
		out.Snags = append(out.Snags, Snag{Code: "soon", Day: k.First})
	}
	if s.LeaveAsk || k.Kind == "unpaid" || k.Kind == "special" || k.Kind == "training" {
		out.Snags = append(out.Snags, Snag{Code: "ask"})
	}
	return out, nil
}

// crowded finds the first day too many of the team would be away.
func (d *Do) crowded(p Person, s Settings, span civil.Span) (*Snag, error) {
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
	c, err := d.calendar(p)
	if err != nil {
		return nil, err
	}
	for day := range span.Each {
		if c.job.Due(c.state, day) == 0 {
			continue
		}
		var who []string
		for _, a := range away {
			if a.span(d.today()).Has(day) {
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
	a := Absence{ID: newID("a"), Person: p.ID, Kind: k.Kind, First: k.First, Last: k.Last, Half: k.Half && k.First == k.Last, Note: k.Note, Asked: d.stamp(), State: "asked"}
	l, err := d.look(p, c, k)
	if err != nil {
		return a, err
	}
	a.Days, a.Waits = l.Days, l.Snags
	lead, err := d.leads(p)
	if err != nil {
		return a, err
	}
	few := slices.ContainsFunc(l.Snags, func(s Snag) bool { return s.Code == "few-days" })
	switch {
	case len(l.Snags) == 0:
		a.State, a.Decided, a.DecidedBy = "yes", d.stamp(), "rule"
	case p.ID != d.By.ID && (lead || d.By.HR), p.Lead == "" && d.By.HR && !few:
		// Entered by who would decide on it anyway.
		a.State, a.Decided, a.DecidedBy = "yes", d.stamp(), d.By.ID
	}
	return a, d.saveAbsence(a)
}

func (d *Do) saveAbsence(a Absence) error {
	waits := ""
	if len(a.Waits) > 0 {
		waits = asJSON(a.Waits)
	}
	return d.exec(`INSERT INTO absences (`+absenceCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, first = excluded.first, last = excluded.last, half = excluded.half, state = excluded.state, note = excluded.note, why_wait = excluded.why_wait,
		decided = excluded.decided, decided_by = excluded.decided_by, answer = excluded.answer, doctor_to = excluded.doctor_to, cut_by = excluded.cut_by`,
		a.ID, a.Person, a.Kind, a.First, a.Last, a.Half, a.State, a.Note, a.Asked, waits, a.Decided, a.DecidedBy, a.Answer, a.DoctorTo, a.CutBy)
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
	a.State, a.Decided, a.DecidedBy, a.Answer = "no", d.stamp(), d.By.ID, answer
	if yes {
		a.State = "yes"
	}
	return a, d.saveAbsence(a)
}

// CancelAbsence takes an absence back. Leave that was agreed on is binding
// for both sides, so only the person can give it back, or who looks after
// people for them; what lies in the past stays.
func (d *Do) CancelAbsence(id string) (Absence, error) {
	a, err := d.absence(id)
	if err != nil {
		return a, err
	}
	if a.Person != d.By.ID && !d.By.HR {
		return a, fault(403, "binding", Text{"Zugesagter Urlaub gilt.", "Agreed leave holds."}, Text{"Eine Zusage kann die Firma nicht einseitig zurücknehmen.", "The company cannot take its word back on its own."}, Text{"Sprich mit dem Menschen. Nur er selbst kann die Tage zurückgeben.", "Talk to the person. Only they can give the days back."}, "")
	}
	if err := d.mayCancel(a); err != nil {
		return a, err
	}
	today := d.today()
	if a.State == "yes" && a.Kind != "sick" && a.First.Before(today) && !d.By.HR {
		if a.Last.Before(today) {
			return a, fault(409, "past", Text{"Das liegt schon hinter dir.", "That is behind you."}, Text{"Vergangene Tage ändert nur, wer sich um Personal kümmert.", "Only who looks after people changes past days."}, Text{"Sag dort Bescheid, was nicht stimmt.", "Tell them what is wrong."}, "")
		}
		a.Last = today.Add(-1) // the rest comes back
		return a, d.saveAbsence(a)
	}
	a.State = "off"
	return a, d.saveAbsence(a)
}

// Sick is a word that someone is sick, or better.
type Sick struct {
	Person string     `json:"person,omitempty" jsonschema:"who is sick; left out: the person asking"`
	First  civil.Date `json:"first,omitzero" jsonschema:"the first day, left out: today"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"the last day, only if it is known"`
	Half   bool       `json:"half,omitempty" jsonschema:"went home during the day"`
	// What someone has is never asked and never kept.
	DoctorTo civil.Date `json:"doctorTo,omitzero" jsonschema:"to this day a doctor signed them off. Never ask what they have"`
}

// SickState is a sickness with what follows from it.
type SickState struct {
	Absence
	DoctorBy  civil.Date  `json:"doctorBy,omitzero"` // a doctor's word is due then
	PaidTo    civil.Date  `json:"paidTo,omitzero"`   // the company pays to then
	Back      *civil.Span `json:"back,omitempty"`    // days of leave that come back
	BackDays  float64     `json:"backDays,omitempty"`
	NeedsWord bool        `json:"needsWord,omitempty"` // leave comes back only with a doctor's word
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
		return SickState{}, bad("days", Text{"Ab wann bist du krank?", "Since when are you sick?"}, Text{"Der Tag passt nicht.", "The day does not fit."}, Text{"Nenn mir den ersten Tag, den letzten nur, wenn du ihn schon weißt.", "Name the first day, the last one only if you know it."})
	}
	// The same sickness goes on: the entry that is open, or that ends right
	// before this one.
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND first <= ? AND (last = '' OR last >= ?) ORDER BY first DESC LIMIT 1`,
		p.ID, civil.Max(k.First, k.Last), k.First.Add(-1))
	if err != nil {
		return SickState{}, err
	}
	if ok {
		a.First = civil.Min(a.First, k.First)
		a.Last = k.Last
	} else {
		a = Absence{ID: newID("a"), Person: p.ID, Kind: "sick", First: k.First, Last: k.Last, Half: k.Half && k.First == k.Last, State: "yes", Asked: d.stamp(), Decided: d.stamp(), DecidedBy: "rule"}
	}
	if !k.DoctorTo.IsZero() {
		a.DoctorTo = civil.Max(a.DoctorTo, k.DoctorTo)
	}
	if err := d.saveAbsence(a); err != nil {
		return SickState{}, err
	}
	return d.sickState(p, a, true)
}

// Recovered ends the open sickness with the day before today, or the day
// named.
func (d *Do) Recovered(person string, last civil.Date) (SickState, error) {
	p, err := d.may(person)
	if err != nil {
		return SickState{}, err
	}
	a, ok, err := one(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND (last = '' OR last >= ?) ORDER BY first DESC LIMIT 1`, p.ID, d.today())
	if err != nil {
		return SickState{}, err
	}
	if !ok {
		return SickState{}, fault(409, "not-sick", Text{"Hier steht nicht, dass du krank bist.", "Nothing here says you are sick."}, Text{"Es gibt keine offene Krankmeldung.", "There is no open sick note."}, Text{"Dann ist alles gut.", "Then all is well."}, "")
	}
	if last.IsZero() {
		last = d.today().Add(-1)
	}
	if last.Before(a.First) {
		a.State = "off" // sick this morning, there at noon
	} else {
		a.Last = last
	}
	if err := d.saveAbsence(a); err != nil {
		return SickState{}, err
	}
	return d.sickState(p, a, true)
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
	r := law.SickFrom(c.job, span, s.DoctorOn)
	if a.DoctorTo.IsZero() || a.DoctorTo.Before(span.To) {
		if st.DoctorBy = r.Doctor; a.Last.IsZero() && st.DoctorBy.IsZero() {
			st.DoctorBy = a.First.Add(s.DoctorOn - 1)
		}
	}
	st.PaidTo = r.PaidTo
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
	First  civil.Date `json:"first"`
	Last   civil.Date `json:"last"`
	Half   bool       `json:"half,omitempty"`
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
		b := Bar{Person: a.Person, First: s.From, Last: s.To, Half: a.Half, Open: a.Last.IsZero(), State: a.State}
		if may {
			b.ID, b.Kind = a.ID, a.Kind
		}
		out = append(out, b)
	}
	return out, nil
}
