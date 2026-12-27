package hr

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Day is one day of someone's working time.
type Day struct {
	Person string        `json:"person"`
	Day    civil.Date    `json:"day"`
	Work   []law.Stretch `json:"work"`
	Break  int           `json:"break"`
	Note   string        `json:"note,omitempty"`
	// Running: the last stretch goes on.
	Running   bool   `json:"running,omitempty"`
	Confirmed string `json:"confirmed,omitempty"`
	By        string `json:"by,omitempty"` // who confirmed it, if not the person
	Changed

	Minutes  int       `json:"minutes"`
	Due      int       `json:"due"`
	Holiday  string    `json:"holiday,omitempty"`
	Away     string    `json:"away,omitempty"` // kind of absence
	HalfAway bool      `json:"halfAway,omitempty"`
	Lines    []Booking `json:"lines"`
	Findings []Finding `json:"findings"`
	// Proposed: nobody said this; it is how the day most likely was.
	Proposed *dayplan.Plan `json:"proposed,omitempty"`
	// Shift is what the plan says about the day, once it is out.
	Shift *law.Stretch `json:"shift,omitempty"`
	// State: free, away, open (not told yet), running, done, ahead, before (the record began later).
	State string `json:"state"`
	// Moves is what the day does to the hours account.
	Moves int `json:"moves"`
	// Sent: the payroll has this day already.
	Sent bool `json:"sent,omitempty"`
}

// Booking is time on a project.
type Booking struct {
	ID         string     `json:"id"`
	Person     string     `json:"person"`
	Day        civil.Date `json:"day"`
	Project    string     `json:"project"`
	Name       string     `json:"name,omitempty" jsonschema:"what the project is called"`
	Activity   string     `json:"activity,omitempty"`
	Minutes    int        `json:"minutes"`
	Note       string     `json:"note,omitempty"`
	Invoice    string     `json:"invoice,omitempty"`
	InvoiceURL string     `json:"invoiceUrl,omitempty"`
	Changed    string     `json:"changed"`
}

const bookingCols = `id, person, day, project, activity, minutes, note, invoice, invoice_url, changed`

func scanBooking(r scanner) (b Booking, err error) {
	return b, r.Scan(&b.ID, &b.Person, &b.Day, &b.Project, &b.Activity, &b.Minutes, &b.Note, &b.Invoice, &b.InvoiceURL, &b.Changed)
}

func scanDay(r scanner) (x Day, err error) {
	return x, r.Scan(&x.Person, &x.Day, js[[]law.Stretch]{&x.Work}, &x.Break, &x.Note, &x.Running, &x.Confirmed, &x.By, js[*Was]{&x.Was}, &x.seen, &x.ByName)
}

const dayCols = `person, day, work, brk, note, running, confirmed, confirmed_by, was, seen, coalesce((SELECT name FROM people WHERE id = confirmed_by), '')`

// Sheet is a stretch of days with what they add up to.
type Sheet struct {
	Person string `json:"person"`
	Days   []Day  `json:"days"`
	Due    int    `json:"due"`
	Worked int    `json:"worked"`
	// Balance is the hours account over all told days, in minutes.
	Balance  int       `json:"balance"`
	Open     int       `json:"open"` // days nobody has told yet
	Projects []Project `json:"projects"`
	Says     Text      `json:"says,omitzero" jsonschema:"what to know about these days: from when on working time is kept here"`
}

// Days shows someone's days. Days that lie behind and were not told yet come
// with a proposal; events are the person's own calendar, if the asker has it.
func (d *Do) Days(person string, span civil.Span, events map[civil.Date][]dayplan.Event) (Sheet, error) {
	p, err := d.may(person)
	if err != nil {
		return Sheet{}, err
	}
	if span.Days() > 370 || span.Days() < 1 {
		return Sheet{}, bad("span", Text{"Zu viele Tage auf einmal.", "Too many days at once."}, Text{"Hier passt höchstens ein Jahr hin.", "At most a year fits here."}, Text{"Wähle einen kürzeren Zeitraum.", "Pick a shorter span."})
	}
	return d.sheet(p, span, events)
}

// sheet is Days without its bounds: the account needs every day there is.
func (d *Do) sheet(p Person, span civil.Span, events map[civil.Date][]dayplan.Event) (Sheet, error) {
	c, err := d.calendar(p)
	if err != nil {
		return Sheet{}, err
	}
	today := d.today()
	// From the start of the record on: the account needs every day, a proposal
	// the last weeks.
	record := civil.Max(p.TimeFrom, p.Start)
	from := civil.Min(civil.Min(span.From, record), today.Add(-60))
	told, err := list(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? ORDER BY day DESC`, p.ID)
	if err != nil {
		return Sheet{}, err
	}
	// Nobody has to tell the days before the record began. Who does tell one
	// has it on the account like any other.
	start := civil.Min(span.From, record)
	for _, x := range told {
		if x.Confirmed != "" && x.Day.Before(start) {
			start = x.Day
		}
	}
	lines, err := list(d, scanBooking, `SELECT `+bookingCols+` FROM bookings WHERE person = ? AND day >= ? ORDER BY day, changed`, p.ID, civil.Min(span.From, today.Add(-60)))
	if err != nil {
		return Sheet{}, err
	}
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND (last = '' OR last >= ?)`, p.ID, from)
	if err != nil {
		return Sheet{}, err
	}
	if away, err = d.veil(p, away); err != nil {
		return Sheet{}, err
	}
	projects, err := d.Projects(false)
	if err != nil {
		return Sheet{}, err
	}
	entered, err := d.entered(p.ID)
	if err != nil {
		return Sheet{}, err
	}
	sent, err := d.handedOver(span.From)
	if err != nil {
		return Sheet{}, err
	}
	byDay := map[civil.Date]*Day{}
	past := []dayplan.Past{}
	for i := range told {
		t := &told[i]
		byDay[t.Day] = t
		for _, l := range lines {
			if l.Day == t.Day {
				if i := slices.IndexFunc(projects, func(p Project) bool { return p.ID == l.Project }); i >= 0 {
					l.Name = projects[i].Name
				}
				t.Lines = append(t.Lines, l)
			}
		}
		if t.Confirmed != "" {
			x := dayplan.Past{Day: t.Day, Work: t.Work, Break: t.Break}
			for _, l := range t.Lines {
				x.Lines = append(x.Lines, dayplan.Line{Project: l.Project, Minutes: l.Minutes})
			}
			past = append(past, x)
		}
	}
	pick := make([]dayplan.Project, len(projects))
	for i, x := range projects {
		pick[i] = dayplan.Project{ID: x.ID, Name: x.Name, Customer: x.Customer, Number: x.Number}
	}
	plan, err := d.onPlan(p, c.job.MinorOn, from)
	if err != nil {
		return Sheet{}, err
	}
	var before *law.Worked
	build := func(day civil.Date) Day {
		x := Day{Person: p.ID, Day: day, Work: []law.Stretch{}}
		if t := byDay[day]; t != nil {
			x = *t
		}
		x.Due = c.job.Due(c.state, day)
		x.Holiday = civil.Holiday(c.state, day)
		if f := c.free[day]; f > 0 {
			x.Due -= int(float64(x.Due) * f)
			for _, fd := range mustFree(d) {
				if fd.Day == day {
					x.Holiday = fd.Name
				}
			}
		}
		if on, ok := plan[day]; ok { // the week's hours lie where the shifts are
			if x.Due = on.due; on.shift != nil {
				x.Shift = &law.Stretch{From: on.shift.From, To: on.shift.To}
			}
		}
		w := law.Worked{Day: day, Work: x.Work, Breaks: x.Break}
		x.Minutes = w.Minutes()
		full, later := x.Due, false
		for _, a := range away {
			if !a.span(today).Has(day) || day.After(today) && a.Last.IsZero() {
				continue
			}
			x.Away, x.HalfAway, later = a.Kind, a.Half, a.First.Before(day)
			switch {
			case a.Kind == "comp":
				// Nothing is expected while someone is away; time in lieu is
				// the exception: there the account pays.
			case a.Half && a.Kind != "sick":
				x.Due -= full / 2
			case x.Minutes > 0 && !lost(a.Kind):
				// Who went home ill, or came for some hours all the same, has
				// worked what they worked: neither more than due nor less.
				x.Due = min(full, x.Minutes)
			case a.Half:
				x.Due -= full / 2
			default:
				x.Due = 0
			}
		}
		if x.Findings = findings(law.CheckDay(w, before, c.state, c.job.MinorOn(day))); x.Running {
			x.Findings = []Finding{}
		}
		switch whole := full > 0 && x.Minutes >= full; {
		case x.Confirmed == "" || full == 0 || x.Minutes == 0:
		case lost(x.Away) && (!x.HalfAway || whole), whole && (x.Away == "child" || x.Away == "care" || x.Away == "cure"):
			x.Findings = append(x.Findings, Finding{Finding: law.Finding{Code: onLeave, Day: day}})
		case x.Away == "sick" && (whole || later):
			// Some hours on the first day are of who went home then.
			x.Findings = append(x.Findings, Finding{Finding: law.Finding{Code: onSick, Day: day}})
		}
		if x.Lines == nil {
			x.Lines = []Booking{}
		}
		if len(x.Work) > 0 {
			before = &w
		}
		x.Look = x.By != "" && x.seen == ""
		switch {
		case x.Running && !d.forgot(x):
			x.State = "running"
		case x.Away != "" && len(x.Work) == 0 && (x.Due == 0 || !x.HalfAway):
			x.State = "away"
		case x.Confirmed != "":
			x.State = "done"
		case x.Due == 0 && len(x.Work) == 0:
			x.State = "free"
		case day.After(today):
			x.State = "ahead"
		case record.IsZero() || day.Before(record):
			// Nobody kept these hours here, so none are missing.
			x.State, x.Due = "before", 0
		default:
			x.State = "open"
		}
		return x
	}
	out := Sheet{Person: p.ID, Days: []Day{}, Projects: projects, Balance: p.TimeBefore + entered}
	early := false
	for day := range (civil.Span{From: start, To: civil.Max(span.To, today)}).Each {
		x := build(day)
		counts := !record.IsZero() && (!day.Before(record) || x.State == "done")
		if counts && !day.After(today) {
			switch {
			case c.hourly(day): // every hour is in the month's pay, none is left for the account
			case x.State == "done":
				x.Moves = x.Minutes - x.Due
			case x.State == "away":
				x.Moves = -x.Due
			}
			out.Balance += x.Moves
			if x.State == "open" && day.Before(today) {
				out.Open++
			}
		}
		if !span.Has(day) {
			continue
		}
		x.Sent = sent.has(day)
		for i := range x.Findings {
			switch x.Findings[i].Code {
			case onLeave:
				if x.Findings[i].Says, err = d.onLeaveWords(p, x.Away, day); err != nil {
					return out, err
				}
			case onSick:
				x.Findings[i].Says = d.onSickWords(p)
			}
		}
		if x.State == "open" && len(x.Work) == 0 {
			due, on := x.Due, plan[day].shift
			if on != nil {
				due = on.minutes(c.job.MinorOn(day))
			}
			likely := dayplan.Propose(day, due, c.job.MinorOn(day), past, events[day], pick)
			if on != nil {
				likely = on.propose(likely, c.job.MinorOn(day))
			}
			x.Proposed = &likely
		} else if x.State == "open" && day.Before(today) {
			x.Proposed = asPressed(x, past, c.job.MinorOn(day))
		}
		early = early || !record.IsZero() && day.Before(record) && len(x.Work) > 0
		if x.State == "before" && !record.IsZero() {
			from := long(record)
			out.Says = Text{"Arbeitszeiten gibt es hier erst ab dem " + from.DE + ". Davor fehlt also nichts.", "Working time is kept here from " + from.EN + " on. So nothing is missing before that."}
		}
		out.Due += x.Due
		out.Worked += x.Minutes
		out.Days = append(out.Days, x)
	}
	if early { // somebody entered days from before: then that sentence is wrong
		out.Says = Text{}
	}
	return out, nil
}

// ConfirmDays takes the proposals of a stretch of days as they are: every day
// behind the person that nobody told yet.
func (d *Do) ConfirmDays(person string, span civil.Span, events map[civil.Date][]dayplan.Event) (Sheet, error) {
	if today := d.today(); span.To.IsZero() || !span.To.Before(today) {
		span.To = today.Add(-1) // today is not over
	}
	if span.From.IsZero() { // from the first one open, at most a year ago
		s, err := d.Days(person, civil.Span{From: span.To.Add(-365), To: span.To}, nil)
		if err != nil {
			return s, err
		}
		if span.From = span.To; s.Open > 0 {
			if i := slices.IndexFunc(s.Days, func(x Day) bool { return x.Proposed != nil }); i >= 0 {
				span.From = s.Days[i].Day
			}
		}
	}
	if span.To.Before(span.From) {
		return d.Days(person, civil.Span{From: span.To, To: span.To}, nil)
	}
	s, err := d.Days(person, span, events)
	if err != nil {
		return s, err
	}
	for _, x := range s.Days {
		if x.Proposed == nil {
			continue
		}
		t := Tell{Person: x.Person, Day: x.Day, Work: x.Proposed.Work, Break: x.Proposed.Break, Note: x.Note, Lines: []TellLine{}}
		for _, l := range x.Proposed.Lines {
			if l.Project != "" {
				t.Lines = append(t.Lines, TellLine{Project: l.Project, Minutes: l.Minutes, Note: l.Note})
			}
		}
		if len(x.Work) > 0 {
			t.Lines = nil // what is booked on a day of the clock stays
		}
		if _, err := d.TellDay(t); err != nil {
			return s, err
		}
	}
	return d.Days(person, span, nil)
}

func mustFree(d *Do) []FreeDay { _, l, _ := d.freeDays(); return l }

// Tell is how a day was.
type Tell struct {
	Person string        `json:"person,omitempty" jsonschema:"whose day; left out: the person asking"`
	Day    civil.Date    `json:"day,omitzero" jsonschema:"left out: today"`
	Work   []law.Stretch `json:"work" jsonschema:"the stretches worked, in minutes from midnight: 8:00 to 12:00 is from 480 to 720. The gaps between them are breaks"`
	Break  int           `json:"break,omitempty" jsonschema:"minutes of break inside a stretch, not the gaps"`
	Note   string        `json:"note,omitempty"`
	Lines  []TellLine    `json:"lines,omitempty" jsonschema:"what the time went into; left out, what is booked stays"`
}

// TellLine is time on a project as a person or an agent says it.
type TellLine struct {
	Project  string `json:"project" jsonschema:"the project as the person calls it: its name, its number such as P-2041, or its id"`
	Activity string `json:"activity,omitempty" jsonschema:"what kind of work, by name or id, if the project has activities"`
	Minutes  int    `json:"minutes"`
	Note     string `json:"note,omitempty" jsonschema:"what was done, may stand on an invoice"`
}

// TellDay records a day as the person says it was, and so confirms it.
func (d *Do) TellDay(t Tell) (Day, error) {
	p, err := d.may(t.Person)
	if err != nil {
		return Day{}, err
	}
	if t.Day.IsZero() {
		t.Day = d.today()
	}
	if err := d.checkDay(p, t.Day); err != nil {
		return Day{}, err
	}
	sort.Slice(t.Work, func(i, k int) bool { return t.Work[i].From < t.Work[k].From })
	for i, s := range t.Work {
		if s.From < 0 || s.From >= 1440 || s.To <= s.From || s.To > s.From+1440 || i > 0 && s.From < t.Work[i-1].To {
			return Day{}, bad("hours", Text{"Diese Uhrzeiten passen nicht zusammen.", "These hours do not fit together."}, Text{"Ein Stück hört auf, bevor es beginnt, oder zwei überschneiden sich.", "A stretch ends before it begins, or two overlap."}, Text{"Schau noch einmal auf Beginn und Ende.", "Check begin and end once more."})
		}
	}
	w := law.Worked{Day: t.Day, Work: t.Work, Breaks: max(0, t.Break)}
	sum := 0
	for _, l := range t.Lines {
		if l.Minutes < 0 {
			return Day{}, bad("minutes", Text{"Auf einem Projekt steht weniger als nichts.", "A project holds less than nothing."}, Text{"Eine Zeile unter null würde Platz schaffen für Zeit, die niemand gearbeitet hat.", "A line below zero would make room for time nobody worked."}, Text{"Trag die Minuten ein, die es waren.", "Enter the minutes it was."})
		}
		sum += l.Minutes
	}
	if sum > w.Minutes() {
		return Day{}, bad("more-than-worked", Text{"Auf den Projekten steht mehr Zeit, als du gearbeitet hast.", "The projects hold more time than you worked."}, Text{clock(sum) + " auf Projekten, " + clock(w.Minutes()) + " gearbeitet.", clock(sum) + " on projects, " + clock(w.Minutes()) + " worked."}, Text{"Kürze ein Projekt oder verlängere den Tag.", "Shorten a project or lengthen the day."})
	}
	if t.Lines != nil {
		if err := d.book(p, t.Day, t.Lines); err != nil {
			return Day{}, err
		}
	}
	by, was, err := d.changed(p, t.Day, w)
	if err != nil {
		return Day{}, err
	}
	over, other, err := one(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND day = ? AND confirmed_by <> ''`, p.ID, t.Day)
	if err != nil {
		return Day{}, err
	}
	if err := d.exec(`INSERT INTO days (person, day, work, brk, note, running, confirmed, confirmed_by, was, seen, changed) VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?, '', ?)
		ON CONFLICT (person, day) DO UPDATE SET work = excluded.work, brk = excluded.brk, note = excluded.note, running = 0, confirmed = excluded.confirmed, confirmed_by = excluded.confirmed_by, was = excluded.was, seen = '', changed = excluded.changed`,
		p.ID, t.Day, asJSON(t.Work), w.Breaks, t.Note, d.stamp(), by, was, d.stamp()); err != nil {
		return Day{}, err
	}
	x, err := d.day(p.ID, t.Day)
	if err != nil {
		return x, err
	}
	x, err = d.freed(p, x)
	if other && by == "" && pausedText(over) != pausedText(x) {
		x.Over = &over
	}
	return x, err
}

func (d *Do) day(person string, day civil.Date) (Day, error) {
	s, err := d.Days(person, civil.Span{From: day, To: day}, nil)
	if err != nil {
		return Day{}, err
	}
	return s.Days[0], nil
}

// checkDay refuses days that cannot be told: ahead, or in a month the payroll
// already has.
func (d *Do) checkDay(p Person, day civil.Date) error {
	if day.After(d.today()) {
		return bad("ahead", Text{"Der Tag kommt erst noch.", "That day is yet to come."}, Text{"Arbeitszeit zählt erst, wenn sie war.", "Working time counts once it was."}, Text{"Für freie Tage frag nach Urlaub.", "For days off, ask for leave."})
	}
	if !(civil.Span{From: p.Start, To: p.End}).Has(day) || p.Start.IsZero() {
		return bad("not-here", Text{"An dem Tag gab es keinen Vertrag.", "There was no contract on that day."}, Text{"Zeit zählt nur während der Beschäftigung.", "Time counts only during the job."}, Text{"Prüf das Datum.", "Check the date."})
	}
	sent, err := d.handedOver(day)
	if err == nil && sent.has(day) && !d.By.HR {
		return fault(409, "handed-over", Text{"Der Monat ist schon abgerechnet.", "The month has been paid already."}, Text{"Die Stunden sind bei der Lohnabrechnung.", "Its hours are with the payroll."}, Text{"Sag der Personalstelle, was fehlt. Sie trägt es nach.", "Tell who looks after people what is missing. They add it."}, "")
	}
	return err
}

// projectBy finds a project by its id, its number or its name, as people say it.
// It takes what is meant only where it can be nothing else, and otherwise names
// what it could be.
func (d *Do) projectBy(said string) (Project, error) {
	l, err := list(d, scanProject, `SELECT `+projectCols+` FROM projects ORDER BY open DESC, name COLLATE NOCASE`)
	if err != nil {
		return Project{}, err
	}
	near, word := []Project{}, strings.ToLower(strings.TrimSpace(said))
	for _, same := range []func(Project) bool{
		func(p Project) bool { return p.ID == said },
		func(p Project) bool { return word != "" && strings.EqualFold(p.Number, word) },
		func(p Project) bool { return strings.EqualFold(p.Name, word) },
		func(p Project) bool {
			return p.Open && (strings.Contains(strings.ToLower(p.Name), word) || strings.Contains(strings.ToLower(p.Customer), word))
		},
	} {
		near = slices.DeleteFunc(slices.Clone(l), func(p Project) bool { return !same(p) })
		if open := slices.DeleteFunc(slices.Clone(near), func(p Project) bool { return !p.Open }); len(near) > 1 && len(open) == 1 {
			near = open
		}
		if len(near) == 1 {
			return near[0], nil
		}
		if len(near) > 1 {
			break
		}
	}
	if len(near) == 0 {
		near = slices.DeleteFunc(l, func(p Project) bool { return !p.Open })
	}
	names := []string{}
	for _, p := range near[:min(len(near), 8)] {
		if p.Number != "" {
			p.Name += " (" + p.Number + ")"
		}
		names = append(names, p.Name)
	}
	why := Text{"Zur Wahl stehen: " + join(names) + ".", "There are: " + join(names) + "."}
	if len(names) == 0 {
		why = Text{"Gerade ist keines offen.", "None is open right now."}
	}
	return Project{}, fault(404, "which-project", Text{"Welches Projekt ist gemeint?", "Which project is meant?"}, why, Text{"Nenn das Projekt mit seinem ganzen Namen oder seiner Nummer.", "Name the project by its full name or its number."}, "listProjects")
}

// book puts the day's time on projects. What an invoice holds stays as it is.
func (d *Do) book(p Person, day civil.Date, lines []TellLine) error {
	has, err := list(d, scanBooking, `SELECT `+bookingCols+` FROM bookings WHERE person = ? AND day = ?`, p.ID, day)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, l := range lines {
		if l.Project == "" || l.Minutes <= 0 {
			continue
		}
		pr, err := d.projectBy(l.Project)
		if err != nil {
			return err
		}
		l.Project = pr.ID
		if i := slices.IndexFunc(pr.Activities, func(a Activity) bool { return a.ID != l.Activity && strings.EqualFold(a.Name, l.Activity) }); i >= 0 {
			l.Activity = pr.Activities[i].ID
		}
		b := Booking{ID: newID("b")}
		for _, h := range has {
			if h.Project == l.Project && h.Activity == l.Activity && !keep[h.ID] {
				b = h
				break
			}
		}
		keep[b.ID] = true
		if b.Minutes == l.Minutes && b.Note == l.Note {
			continue
		}
		if b.Invoice != "" {
			return billed(b)
		}
		if !pr.Open && b.Minutes == 0 {
			return fault(409, "closed", Text{pr.Name + " ist abgeschlossen.", pr.Name + " is closed."}, Text{"Auf abgeschlossene Projekte geht keine neue Zeit.", "No new time goes on closed projects."}, Text{"Wähle ein anderes, oder lass es wieder öffnen.", "Pick another, or have it opened again."}, "")
		}
		if err := d.exec(`INSERT INTO bookings (`+bookingCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, '', '', ?) ON CONFLICT (id) DO UPDATE SET minutes = excluded.minutes, note = excluded.note, changed = excluded.changed`,
			b.ID, p.ID, day, l.Project, l.Activity, l.Minutes, l.Note, d.stamp()); err != nil {
			return err
		}
	}
	for _, h := range has {
		if keep[h.ID] {
			continue
		}
		if h.Invoice != "" {
			return billed(h)
		}
		if err := d.exec(`DELETE FROM bookings WHERE id = ?`, h.ID); err != nil {
			return err
		}
	}
	return nil
}

func billed(b Booking) error {
	return fault(409, "billed", Text{"Diese Zeit steht schon auf einer Rechnung.", "This time is on an invoice already."}, Text{"Rechnung " + b.Invoice + " enthält " + clock(b.Minutes) + " davon.", "Invoice " + b.Invoice + " holds " + clock(b.Minutes) + " of it."}, Text{"Wer die Rechnung geschrieben hat, muss sie zuerst zurücknehmen.", "Who wrote the invoice has to take it back first."}, "")
}

// now is the time of day in the company's zone, in minutes.
func (d *Do) minute() int {
	t := d.Now
	if d.In != nil {
		t = t.In(d.In)
	}
	return t.Hour()*60 + t.Minute()
}

// StartWork starts the clock now, StopWork stops it. Stopping confirms
// nothing: the person still says that the day was so.
func (d *Do) StartWork() (Day, error) { return d.clock(true) }
func (d *Do) StopWork() (Day, error)  { return d.clock(false) }

func (d *Do) clock(start bool) (Day, error) {
	p, err := d.may("me")
	if err != nil {
		return Day{}, err
	}
	today, now := d.today(), d.minute()
	// A shift over midnight ends on the day it began.
	x, open, err := one(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND running = 1 AND day >= ? ORDER BY day DESC LIMIT 1`, p.ID, today.Add(-1))
	if err != nil {
		return Day{}, err
	}
	if open && d.forgot(x) {
		if !start {
			return Day{}, fault(409, "forgot", Text{"Du hast dich am " + daysDE[x.Day.Weekday()] + " nicht abgemeldet.", "You did not clock out on " + x.Day.Weekday().String() + "."}, Text{"Seitdem läuft die Uhr, so lange hast du sicher nicht gearbeitet.", "The clock has been running since, you surely did not work that long."}, Text{"Sag mir, wann du gegangen bist.", "Tell me when you went."}, "tellDay")
		}
		open = false // that day waits for its end, today begins anew
	}
	if !open {
		if x, _, err = one(d, scanDay, `SELECT `+dayCols+` FROM days WHERE person = ? AND day = ?`, p.ID, today); err != nil {
			return Day{}, err
		}
		x.Day = today
	}
	at := today.Sub(x.Day)*1440 + now
	switch {
	case start && open:
		return Day{}, fault(409, "running", Text{"Die Uhr läuft schon.", "The clock is running."}, Text{"Du hast um " + hhmm(x.Work[len(x.Work)-1].From) + " angefangen.", "You started at " + hhmm(x.Work[len(x.Work)-1].From) + "."}, Text{"Halte sie an, wenn du Pause machst oder gehst.", "Stop it when you take a break or leave."}, "stopWork")
	case !start && !open:
		return Day{}, fault(409, "not-running", Text{"Die Uhr läuft nicht.", "The clock is not running."}, Text{"Für heute wurde sie nicht gestartet.", "It was not started today."}, Text{"Sag mir einfach, von wann bis wann du gearbeitet hast.", "Just tell me from when to when you worked."}, "tellDay")
	case start:
		if err := d.checkDay(p, today); err != nil {
			return Day{}, err
		}
		if n := len(x.Work); n > 0 && x.Work[n-1].To >= at {
			x.Work[n-1].To = at - 1
		}
		x.Work = append(x.Work, law.Stretch{From: at, To: at})
	default:
		x.Work[len(x.Work)-1].To = max(at, x.Work[len(x.Work)-1].From+1)
	}
	if err := d.exec(`INSERT INTO days (person, day, work, brk, note, running, confirmed, confirmed_by, changed) VALUES (?, ?, ?, ?, ?, ?, '', '', ?)
		ON CONFLICT (person, day) DO UPDATE SET work = excluded.work, running = excluded.running, confirmed = '', confirmed_by = '', was = '', seen = '', changed = excluded.changed`,
		p.ID, x.Day, asJSON(x.Work), x.Break, x.Note, start, d.stamp()); err != nil {
		return Day{}, err
	}
	return d.day(p.ID, x.Day)
}

// Project is something time is booked on.
type Project struct {
	ID         string     `json:"id"`
	Source     string     `json:"source,omitempty"`
	External   string     `json:"externalId,omitempty"`
	Number     string     `json:"number,omitempty"`
	Name       string     `json:"name"`
	Customer   string     `json:"customer,omitempty"`
	Billable   bool       `json:"billable"`
	Open       bool       `json:"open"`
	Activities []Activity `json:"activities"`
	Managers   []string   `json:"managers"`
	URL        string     `json:"url,omitempty"`
}

// Activity is a kind of work on a project, such as planning. Its id stays the
// same when its name changes, as prices may hang on it elsewhere.
type Activity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const projectCols = `id, source, external, number, name, customer, billable, open, activities, managers, url`

func scanProject(r scanner) (p Project, err error) {
	return p, r.Scan(&p.ID, &p.Source, &p.External, &p.Number, &p.Name, &p.Customer, &p.Billable, &p.Open, js[[]Activity]{&p.Activities}, js[[]string]{&p.Managers}, &p.URL)
}

// Projects lists what time can be booked on; with all, closed ones too.
func (d *Do) Projects(all bool) ([]Project, error) {
	return once(d, "projects/"+strconv.FormatBool(all), func() ([]Project, error) {
		return list(d, scanProject, `SELECT `+projectCols+` FROM projects WHERE open = 1 OR ? ORDER BY customer COLLATE NOCASE, name COLLATE NOCASE`, all)
	})
}

func (d *Do) manages(p Project) bool {
	return d.By.HR || d.By.Username != "" && slices.Contains(p.Managers, d.By.Username)
}

// KeepProject adds a project or brings it up to date. Another app that keeps
// the projects names itself and its own id; the same call again changes
// nothing.
func (d *Do) KeepProject(p Project) (Project, error) {
	var was Project
	var ok bool
	var err error
	switch {
	case p.Source != "" && p.External != "":
		was, ok, err = one(d, scanProject, `SELECT `+projectCols+` FROM projects WHERE source = ? AND external = ?`, p.Source, p.External)
	case p.ID != "":
		was, ok, err = one(d, scanProject, `SELECT `+projectCols+` FROM projects WHERE id = ?`, p.ID)
		if err == nil && !ok {
			err = notFound("Dieses Projekt", "This project")
		}
		p.Source, p.External = was.Source, was.External
	}
	if err != nil {
		return p, err
	}
	if p.Name == "" {
		return p, bad("no-name", Text{"Wie heißt das Projekt?", "What is the project called?"}, Text{"Danach suchen es alle beim Buchen.", "Everyone looks for it by its name."}, Text{"Gib ihm einen Namen.", "Give it a name."})
	}
	if ok {
		if !d.manages(was) {
			return p, fault(403, "not-yours", Text{"Dieses Projekt führen andere.", "Others run this project."}, Text{"Ändern kann es, wer es verantwortet.", "Who is responsible for it can change it."}, Text{"Frag " + join(was.Managers) + ". Die Personalabteilung kann es jemand anderem übergeben.", "Ask " + join(was.Managers) + ". HR can hand it to someone else."}, "")
		}
		p.ID = was.ID
	} else {
		p.ID = newID("j")
		if len(p.Managers) == 0 && d.By.Username != "" {
			p.Managers = []string{d.By.Username}
		}
	}
	if p.Managers == nil {
		p.Managers = was.Managers
	}
	if p.Activities == nil {
		p.Activities = was.Activities
	}
	for i := range p.Activities {
		if p.Activities[i].ID != "" {
			continue
		}
		p.Activities[i].ID = newID("k")
		for _, a := range was.Activities {
			if a.Name == p.Activities[i].Name {
				p.Activities[i].ID = a.ID
			}
		}
	}
	if p.Activities == nil {
		p.Activities = []Activity{}
	}
	return p, d.exec(`INSERT INTO projects (`+projectCols+`, changed) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET number = excluded.number, name = excluded.name, customer = excluded.customer, billable = excluded.billable, open = excluded.open, activities = excluded.activities, managers = excluded.managers, url = excluded.url, changed = excluded.changed`,
		p.ID, p.Source, p.External, p.Number, p.Name, p.Customer, p.Billable, p.Open, asJSON(p.Activities), asJSON(p.Managers), p.URL, d.stamp())
}

// AskTime is a question for the hours booked on a project.
type AskTime struct {
	Project  string     `json:"project"`
	Source   string     `json:"source"`
	External string     `json:"externalId"`
	From     civil.Date `json:"from"`
	To       civil.Date `json:"to"`
	Told     bool       `json:"confirmedOnly"` // only days the person confirmed
	Unbilled bool       `json:"unbilledOnly"`
}

// ProjectTime is a booking as whoever bills it may see it: who, which day,
// how long and on what. Never when someone began, broke off or was away.
type ProjectTime struct {
	Booking
	Name      string `json:"name"`
	Username  string `json:"username"`
	Billable  bool   `json:"billable"`
	Confirmed bool   `json:"confirmed"`
}

// ProjectTime lists what is booked on a project, for its managers.
func (d *Do) ProjectTime(q AskTime) ([]ProjectTime, error) {
	p, err := d.findProject(q.Project, q.Source, q.External)
	if err != nil {
		return nil, err
	}
	if !d.manages(p) {
		return nil, fault(403, "not-yours", Text{"Die Stunden dieses Projekts sind nicht für dich.", "The hours of this project are not for you."}, Text{"Sehen kann sie, wer das Projekt verantwortet oder abrechnet.", "Who runs or bills the project sees them."}, Text{"Lass dich beim Projekt eintragen.", "Have yourself added to the project."}, "")
	}
	if q.To.IsZero() {
		q.To = d.today()
	}
	return list(d, func(r scanner) (t ProjectTime, err error) {
		b := &t.Booking
		return t, r.Scan(&b.ID, &b.Person, &b.Day, &b.Project, &b.Activity, &b.Minutes, &b.Note, &b.Invoice, &b.InvoiceURL, &b.Changed, &t.Name, &t.Username, &t.Billable, &t.Confirmed)
	}, `SELECT b.id, b.person, b.day, b.project, b.activity, b.minutes, b.note, b.invoice, b.invoice_url, b.changed, p.name, p.username, ?, coalesce(y.confirmed, '') <> ''
		FROM bookings b JOIN people p ON p.id = b.person LEFT JOIN days y ON y.person = b.person AND y.day = b.day
		WHERE b.project = ? AND b.day >= ? AND b.day <= ? AND (NOT ? OR b.invoice = '') AND (NOT ? OR coalesce(y.confirmed, '') <> '') ORDER BY b.day, p.name`,
		p.Billable, p.ID, q.From, q.To, q.Unbilled, q.Told)
}

func (d *Do) findProject(id, source, external string) (Project, error) {
	p, ok, err := one(d, scanProject, `SELECT `+projectCols+` FROM projects WHERE id = ? OR source <> '' AND source = ? AND external = ?`, id, source, external)
	if err == nil && !ok {
		err = notFound("Dieses Projekt", "This project")
	}
	return p, err
}

// Billed says which bookings an invoice holds. Saying it twice is fine; with
// Release the invoice lets them go.
type Billed struct {
	IDs     []string `json:"ids"`
	Invoice string   `json:"invoice"`
	URL     string   `json:"url"`
	Release bool     `json:"release"`
}

func (d *Do) MarkBilled(b Billed) (int, error) {
	if b.Invoice == "" {
		return 0, bad("invoice", Text{"Welche Rechnung?", "Which invoice?"}, Text{"Ohne Nummer lässt sich die Zeit später nicht zuordnen.", "Without a number the time cannot be traced later."}, Text{"Nenn die Rechnungsnummer.", "Name the invoice number."})
	}
	n := 0
	for _, id := range b.IDs {
		x, ok, err := one(d, scanBooking, `SELECT `+bookingCols+` FROM bookings WHERE id = ?`, id)
		if err != nil {
			return n, err
		}
		if !ok {
			return n, notFound("Einer dieser Einträge", "One of these entries")
		}
		p, err := d.findProject(x.Project, "", "")
		if err != nil {
			return n, err
		}
		if !d.manages(p) {
			return n, errNotYours
		}
		if x.Invoice != "" && x.Invoice != b.Invoice {
			return n, billed(x)
		}
		no, url := b.Invoice, b.URL
		if b.Release {
			no, url = "", ""
		}
		if err := d.exec(`UPDATE bookings SET invoice = ?, invoice_url = ? WHERE id = ?`, no, url, id); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
