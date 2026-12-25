package hr

import (
	"fmt"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Closing is a stretch of days on which the company, or some of its teams,
// shuts. Everyone it concerns has leave then, without asking for it.
type Closing struct {
	ID    string     `json:"id,omitempty"`
	Name  string     `json:"name,omitempty" jsonschema:"what people here call it, such as Christmas; left out: closing days"`
	First civil.Date `json:"first" jsonschema:"the first day the company is shut"`
	Last  civil.Date `json:"last" jsonschema:"the last day it is shut"`
	Teams []string   `json:"teams,omitempty" jsonschema:"only these teams; left out: everyone"`
	// Fill is what covers the days somebody has no leave for, by person.
	Fill map[string]string `json:"fill,omitempty" jsonschema:"for who has too few days of leave, by their id: comp (time in lieu from the hours account), unpaid (they are asked first) or paid (a gift of the company). Left out: what lookAtClosing recommends"`
}

// ClosedFor is what closing days mean for one person.
type ClosedFor struct {
	Person string  `json:"person"`
	Name   string  `json:"name"`
	Days   float64 `json:"days"`            // working days they are off for it
	Left   float64 `json:"left"`            // days of leave left after it
	Short  float64 `json:"short,omitempty"` // of the days, how many no leave is left for
	Fill   string  `json:"fill,omitempty" jsonschema:"what covers the short days: comp, unpaid or paid"`
	Away   bool    `json:"away,omitempty"` // off on all these days already
}

// ClosingLook answers what closing days would cost before anyone says yes.
type ClosingLook struct {
	Closing Closing     `json:"closing"`
	People  []ClosedFor `json:"people"`
	// Soon: it is less than four weeks away. Much: it takes more than three
	// fifths of somebody's leave of the year, which is about what courts let a
	// company fix (BAG 1 ABR 79/79).
	Soon bool `json:"soon,omitempty"`
	Much bool `json:"much,omitempty"`
}

func scanClosing(r scanner) (c Closing, err error) {
	return c, r.Scan(&c.ID, &c.Name, &c.First, &c.Last, js[[]string]{&c.Teams}, js[map[string]string]{&c.Fill})
}

const closingCols = `id, name, first, last, teams, fill`

// Closings are the closing days that are not over yet, for everyone to know.
func (d *Do) Closings() ([]Closing, error) {
	l, err := list(d, scanClosing, `SELECT `+closingCols+` FROM closings WHERE last >= ? ORDER BY first`, d.today())
	for i := range l {
		if !d.By.HR {
			l[i].Fill = nil // who lacks days is not everyone's business
		}
	}
	return l, err
}

func (d *Do) checkClosing(c Closing) (Closing, error) {
	if !d.By.HR {
		return c, errNotYours
	}
	if c.Last.IsZero() {
		c.Last = c.First
	}
	if c.First.IsZero() || c.Last.Before(c.First) {
		return c, bad("days", Text{"Von wann bis wann ist zu?", "From when to when are you closed?"}, Text{"Der letzte Tag liegt vor dem ersten.", "The last day lies before the first."}, Text{"Nenn mir den ersten und den letzten Tag.", "Name the first and the last day."})
	}
	if c.First.Before(d.today()) {
		return c, bad("past", Text{"Das liegt schon hinter euch.", "That is behind you."}, Text{"Urlaub lässt sich nicht im Nachhinein festlegen.", "Leave cannot be fixed after the fact."}, Text{"Nimm Tage, die noch kommen.", "Take days that are still to come."})
	}
	if c.Last.Sub(c.First) > 45 {
		return c, bad("long", Text{"Das ist sehr lange.", "That is very long."}, Text{"Mehr als sechs Wochen am Stück gehen hier nicht.", "More than six weeks at a stretch do not work here."}, Text{"Prüfe das Jahr.", "Check the year."})
	}
	if n, _, err := one(d, count, `SELECT count(*) FROM closings WHERE id <> ? AND first <= ? AND last >= ?`, c.ID, c.Last, c.First); err != nil || n > 0 {
		if err == nil {
			err = fault(409, "overlap", Text{"In der Zeit ist schon einmal zu.", "You are closed then already."}, Text{"Betriebsferien stehen für einen Teil dieser Tage schon da.", "There are closing days for some of these days."}, Text{"Nimm die Tage, die schon eingetragen sind, zuerst zurück.", "First take back the days that are entered already."}, "cancelClosing")
		}
		return c, err
	}
	return c, nil
}

// closed are the people closing days concern.
func (d *Do) closed(c Closing) ([]Person, error) {
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, c.Last, c.First)
	return slices.DeleteFunc(l, func(p Person) bool { return len(c.Teams) > 0 && !slices.Contains(c.Teams, p.Team) }), err
}

// yearly is what closing days take out of one year for somebody.
type yearly struct {
	free  []civil.Span // the stretches they are not away anyway
	days  float64      // how many working days that is
	short float64      // and how many of those no leave is left for
}

// shut works out what closing days mean for somebody, year by year: each one
// pays for its own days.
func (d *Do) shut(c Closing, p Person) (x ClosedFor, years []yearly, cal calendar, err error) {
	x = ClosedFor{Person: p.ID, Name: p.Name}
	span := civil.Span{From: civil.Max(c.First, p.Start), To: c.Last}
	if !p.End.IsZero() {
		span.To = civil.Min(span.To, p.End)
	}
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state IN ('yes', 'asked') AND half = 0 AND first <= ? AND (last = '' OR last >= ?) ORDER BY first`, p.ID, span.To, span.From)
	if err != nil {
		return
	}
	free, at := []civil.Span{}, span.From
	for _, a := range away {
		s := a.span(d.today())
		if s.From.After(at) {
			free = append(free, civil.Span{From: at, To: s.From.Add(-1)})
		}
		at = civil.Max(at, s.To.Add(1))
	}
	if !at.After(span.To) {
		free = append(free, civil.Span{From: at, To: span.To})
	}
	if cal, err = d.calendar(p); err != nil {
		return
	}
	for _, s := range free {
		x.Days += cal.job.WorkDays(cal.state, s, cal.free)
	}
	x.Away = x.Days == 0 && len(away) > 0
	if x.Days == 0 {
		return
	}
	less, said := 0.0, false // what one year pays does not come along into the next
	for y := span.From.Year(); y <= span.To.Year(); y++ {
		acc, e := d.leaveOf(p, y)
		if e != nil {
			return x, years, cal, e
		}
		part := yearly{}
		for _, s := range free {
			if cut, ok := s.Cut(civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)}); ok {
				part.free = append(part.free, cut)
				part.days += cal.job.WorkDays(cal.state, cut, cal.free)
			}
		}
		n := part.days
		had := acc.Left - acc.Asked - min(less, max(0, acc.Carried-acc.Lapsed))
		if acc.Unsure {
			had = max(had, n) // nobody knows yet, so nothing is held against them
		}
		// Whole days only: half a day of leave does not cover a day off.
		part.short = n - min(n, float64(int(max(0, had))))
		years, x.Short, less = append(years, part), x.Short+part.short, n-part.short
		if n > 0 && !said {
			x.Left, said = max(0, had-n), true // of the year it begins in
		}
	}
	return
}

// fill recommends what covers days without leave: overtime if there is enough
// of it, else a day without pay, for which the person has to say yes: that the
// company shuts is its own risk (section 615 BGB).
func (d *Do) fill(c Closing, p Person, x ClosedFor, cal calendar) (string, error) {
	if x.Short == 0 {
		return "", nil
	}
	if f := c.Fill[p.ID]; f == "comp" || f == "unpaid" || f == "paid" {
		return f, nil
	}
	today := d.today()
	s, err := d.Days(p.ID, civil.Span{From: today, To: today}, nil)
	if err != nil {
		return "", err
	}
	if t, _ := cal.job.At(civil.Max(c.First, p.Start)); t.Pattern.Days() > 0 && float64(s.Balance) >= x.Short*float64(t.Pattern.Weekly()/t.Pattern.Days()) {
		return "comp", nil
	}
	return "unpaid", nil
}

// LookAtClosing says what closing days would mean for each person: what it
// costs them, who has too few days, and what to do about those.
func (d *Do) LookAtClosing(c Closing) (ClosingLook, error) {
	c, err := d.checkClosing(c)
	if err != nil {
		return ClosingLook{}, err
	}
	out := ClosingLook{Closing: c, People: []ClosedFor{}, Soon: c.First.Sub(d.today()) < 28}
	l, err := d.closed(c)
	if err != nil {
		return out, err
	}
	for _, p := range l {
		x, _, cal, err := d.shut(c, p)
		if err != nil {
			return out, err
		}
		if x.Fill, err = d.fill(c, p, x, cal); err != nil {
			return out, err
		}
		if x.Days > 0 || x.Away {
			out.People = append(out.People, x)
		}
		if t, _ := cal.job.At(civil.Max(c.First, p.Start)); x.Days > 0 && !out.Much {
			fixed, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND closing <> '' AND kind = 'leave' AND state = 'yes' AND substr(first, 1, 4) = ?`, p.ID, itoa(c.First.Year()))
			if err != nil {
				return out, err
			}
			n := x.Days - x.Short
			for _, a := range fixed {
				n += cal.days(a, a.span(d.today()))
			}
			out.Much = n > .6*t.LeaveDays
		}
	}
	return out, nil
}

// Closed is what KeepClosing did.
type Closed struct {
	Closing Closing     `json:"closing"`
	People  []ClosedFor `json:"people"`
}

// KeepClosing shuts the company: it enters the days for everyone they concern
// and says so to each of them.
func (d *Do) KeepClosing(c Closing) (Closed, []Letter, error) {
	c.ID = ""
	c, err := d.checkClosing(c)
	if err != nil {
		return Closed{}, nil, err
	}
	c.ID = newID("c")
	if c.Teams == nil {
		c.Teams = []string{}
	}
	out := Closed{Closing: c, People: []ClosedFor{}}
	l, err := d.closed(c)
	if err != nil {
		return out, nil, err
	}
	fills, letters := map[string]string{}, []Letter{}
	for _, p := range l {
		x, letter, err := d.shutFor(c, p)
		if err != nil {
			return out, nil, err
		}
		if x.Days == 0 {
			continue
		}
		if x.Fill != "" {
			fills[p.ID] = x.Fill
		}
		out.People, letters = append(out.People, x), append(letters, letter)
	}
	out.Closing.Fill = fills
	return out, letters, d.exec(`INSERT INTO closings (`+closingCols+`, said, said_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, c.Name, c.First, c.Last, asJSON(c.Teams), asJSON(fills), d.stamp(), d.By.ID)
}

// shutFor enters the days for one person: in each year leave as far as it
// goes, the rest as agreed on. Days without pay wait for the person's yes.
func (d *Do) shutFor(c Closing, p Person) (ClosedFor, Letter, error) {
	x, years, cal, err := d.shut(c, p)
	if err != nil || x.Days == 0 {
		return x, Letter{}, err
	}
	if x.Fill, err = d.fill(c, p, x, cal); err != nil {
		return x, Letter{}, err
	}
	by := d.By.ID
	if d.By.App || !d.By.HR {
		by = "rule"
	}
	var out []Absence
	add := func(kind string, s civil.Span) {
		n, i := cal.job.WorkDays(cal.state, s, cal.free), len(out)-1
		if i >= 0 && out[i].Last.Add(1) == s.From && (n == 0 || out[i].Kind == kind) {
			out[i].Last = s.To
			return
		}
		if n > 0 {
			out = append(out, Absence{ID: newID("a"), Person: p.ID, Kind: kind, First: s.From, Last: s.To, State: "yes", Note: c.Name, Asked: d.stamp(), Decided: d.stamp(), DecidedBy: by, Closing: c.ID})
		}
	}
	rest := map[string]string{"comp": "comp", "unpaid": "unpaid", "paid": "special"}[x.Fill]
	for _, y := range years {
		leave := y.days - y.short // the first days are leave, the last ones are not
		for _, s := range y.free {
			to := s.To.Add(1) // the first day the leave does not cover
			if n := cal.job.WorkDays(cal.state, s, cal.free); n <= leave {
				leave -= n
			} else {
				for to = s.From; leave > 0; to = to.Add(1) {
					leave -= cal.job.WorkDays(cal.state, civil.Span{From: to, To: to}, cal.free)
				}
			}
			if to.After(s.From) {
				add("leave", civil.Span{From: s.From, To: to.Add(-1)})
			}
			if !to.After(s.To) {
				add(rest, civil.Span{From: to, To: s.To})
			}
		}
	}
	// Half a day off becomes part of the whole one.
	if err := d.exec(`UPDATE absences SET state = 'off' WHERE person = ? AND half = 1 AND kind <> 'sick' AND state IN ('yes', 'asked') AND first >= ? AND first <= ?`, p.ID, c.First, c.Last); err != nil {
		return x, Letter{}, err
	}
	for _, a := range out {
		if a.Kind == "unpaid" {
			a.State, a.Decided, a.DecidedBy = "asked", "", ""
		}
		if err := d.saveAbsence(a); err != nil {
			return x, Letter{}, err
		}
	}
	return x, closingLetter(d.Stretch(c.First, c.Last), c, p, x), nil
}

// stillShut enters closing days for somebody who gives back a leave that lay
// in them: the company is closed all the same.
func (d *Do) stillShut(person string, back civil.Span) error {
	l, err := list(d, scanClosing, `SELECT `+closingCols+` FROM closings WHERE first <= ? AND last >= ?`, back.To, civil.Max(back.From, d.today()))
	if err != nil || len(l) == 0 {
		return err
	}
	p, err := d.person(person)
	if err != nil {
		return err
	}
	for _, c := range l {
		c.First, c.Last = civil.Max(c.First, civil.Max(back.From, d.today())), civil.Min(c.Last, back.To)
		if len(c.Teams) == 0 || slices.Contains(c.Teams, p.Team) {
			if _, _, err := d.shutFor(c, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func closingLetter(at Text, c Closing, p Person, x ClosedFor) Letter {
	l := Letter{To: p, Page: "/leave", Button: Text{"Mein Urlaub", "My leave"}, Subject: Text{"Wir haben " + at.DE + " geschlossen", "We are closed " + at.EN}}
	de := fmt.Sprintf("Hallo %s,\n\n%s haben wir geschlossen", first(p.Name), at.DE)
	en := fmt.Sprintf("Hello %s,\n\nwe are closed %s", first(p.Name), at.EN)
	if c.Name != "" {
		de, en = de+" ("+c.Name+")", en+" ("+c.Name+")"
	}
	if n := daysText(x.Days - x.Short); x.Days > x.Short {
		de, en = de+". Dafür habe ich dir "+n.DE+" Urlaub eingetragen", en+". I entered "+n.EN+" of leave for you"
		switch left := daysText(x.Left); {
		case x.Left == 1:
			de, en = de+", danach bleibt dir noch ein Tag", en+", which leaves you with one"
		case x.Left > 0:
			de, en = de+", danach bleiben dir noch "+left.DE, en+", which leaves you with "+left.EN
		}
	}
	de, en = de+".", en+"."
	if x.Short > 0 {
		n := daysText(x.Short)
		switch x.Fill {
		case "comp":
			de += fmt.Sprintf("\n\nFür %s reicht dein Urlaub nicht. Dafür nehme ich deine Überstunden.", n.DE)
			en += fmt.Sprintf("\n\nYour leave does not cover %s of it. Your overtime does.", n.EN)
		case "paid":
			de += fmt.Sprintf("\n\nFür %s reicht dein Urlaub nicht. Die schenkt dir die Firma.", n.DE)
			en += fmt.Sprintf("\n\nYour leave does not cover %s of it. Those are a gift from the company.", n.EN)
		default:
			de += fmt.Sprintf("\n\nFür %s reicht dein Urlaub nicht. Magst du dafür unbezahlt frei nehmen? Das geht nur mit deinem Ja. Sagst du Nein oder nichts, wird die Zeit bezahlt.", n.DE)
			en += fmt.Sprintf("\n\nYour leave does not cover %s of it. Would you take that time off without pay? It takes your yes. If you say no, or nothing, the time is paid.", n.EN)
			l.Button = Text{"Antworten", "Answer"}
			l.Page = "/"
		}
	}
	l.Body = Text{de, en}
	return l
}

// CancelClosing opens again: every day that is still to come goes back to
// everyone who had it off for this.
func (d *Do) CancelClosing(id string) (Closed, []Letter, error) {
	if !d.By.HR {
		return Closed{}, nil, errNotYours
	}
	c, ok, err := one(d, scanClosing, `SELECT `+closingCols+` FROM closings WHERE id = ?`, id)
	if err != nil {
		return Closed{}, nil, err
	}
	if !ok {
		return Closed{}, nil, notFound("Diese Betriebsferien", "These closing days")
	}
	out, letters := Closed{Closing: c, People: []ClosedFor{}}, []Letter{}
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE closing = ? AND state IN ('yes', 'asked') AND last >= ? ORDER BY person`, id, d.today())
	if err != nil {
		return out, nil, err
	}
	at := d.Stretch(civil.Max(c.First, d.today()), c.Last)
	for _, a := range l {
		if err := d.cut(&a, civil.Span{From: civil.Max(a.First, d.today()), To: a.Last}); err != nil {
			return out, nil, err
		}
		if n := len(out.People); n > 0 && out.People[n-1].Person == a.Person {
			continue
		}
		p, err := d.person(a.Person)
		if err != nil {
			return out, nil, err
		}
		out.People = append(out.People, ClosedFor{Person: p.ID, Name: p.Name})
		letters = append(letters, Letter{To: p, Page: "/leave", Button: Text{"Mein Urlaub", "My leave"}, Subject: Text{"Wir haben " + at.DE + " doch geöffnet", "We are open " + at.EN + " after all"},
			Body: Text{fmt.Sprintf("Hallo %s,\n\n%s haben wir doch geöffnet. Die Tage stehen wieder auf deinem Urlaubskonto. Hast du für die Zeit schon etwas vor, nimm sie dir einfach wieder.", first(p.Name), at.DE),
				fmt.Sprintf("Hello %s,\n\nwe are open %s after all. The days are back on your leave account. If you have plans for that time, just take them again.", first(p.Name), at.EN)}})
	}
	return out, letters, d.exec(`DELETE FROM closings WHERE id = ?`, id)
}

// AnswerClosing is the person's word on days without pay while the company is
// closed. Without a yes the company pays them.
func (d *Do) AnswerClosing(id string, yes bool) (Absence, error) {
	a, err := d.absence(id)
	if err != nil {
		return a, err
	}
	if a.Person != d.By.ID && !d.By.HR {
		return a, errNotYours
	}
	if a.State != "asked" || a.Closing == "" {
		return a, fault(409, "decided", Text{"Das ist schon beantwortet.", "This is answered already."}, Text{"Es wartet niemand mehr darauf.", "Nobody is waiting for it any more."}, Text{"Lade die Seite neu.", "Load the page again."}, "")
	}
	err = d.answerClosing(&a, yes, d.By.ID)
	return a, err
}

func (d *Do) answerClosing(a *Absence, yes bool, by string) error {
	a.State, a.Decided, a.DecidedBy = "yes", d.stamp(), by
	if yes {
		return d.saveAbsence(*a)
	}
	a.Kind = "special"
	at, name := d.Stretch(a.First, a.Last), d.Name(a.Person)
	if err := d.note(Note{Key: "closing-paid-" + a.ID, About: a.Person, Kind: "closing", Words: Text{name + " hat " + at.DE + " bezahlt frei, unbezahlt war nicht recht", name + " is off with pay " + at.EN + ", without pay was not agreed on"}}); err != nil {
		return err
	}
	return d.saveAbsence(*a)
}

// waitClosing asks the person about days without pay.
func (d *Do) waitClosing() ([]Wait, error) {
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'asked' AND closing <> '' ORDER BY first`, d.By.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	p, err := d.person(d.By.ID)
	if err != nil {
		return nil, err
	}
	c, err := d.calendar(p)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, a := range l {
		at, n := d.Stretch(a.First, a.Last), daysText(c.days(a, a.span(d.today())))
		out = append(out, Wait{ID: "closing-" + a.ID, Kind: "leave", Person: p.ID, Page: "/leave", Due: a.First,
			Title: Text{"Nimmst du " + n.DE + " unbezahlt frei?", "Do you take " + n.EN + " off without pay?"},
			Why:   Text{"Wir haben zu, und " + at.DE + " reicht dein Urlaub nicht mehr. Unbezahlt ist es nur mit deinem Ja. Sagst du Nein oder nichts, wird die Zeit bezahlt.", "We are closed, and your leave does not cover it " + at.EN + ". It is only unpaid with your yes. If you say no, or nothing, the time is paid."},
			Do:    &Act{Op: "answerClosing", Label: Text{"Ja, unbezahlt", "Yes, without pay"}, In: map[string]any{"id": a.ID, "yes": true}},
			Other: []Act{{Op: "answerClosing", Label: Text{"Nein, bezahlt", "No, with pay"}, In: map[string]any{"id": a.ID, "yes": false}}}})
	}
	return out, nil
}

// closings enters closing days for who came after they were fixed, or gave
// back another leave, and settles what nobody answered in time.
func (r *round) closings() error {
	l, err := list(r.Do, scanClosing, `SELECT `+closingCols+` FROM closings WHERE last >= ? ORDER BY first`, r.day)
	if err != nil {
		return err
	}
	for _, c := range l {
		people, err := r.closed(c)
		if err != nil {
			return err
		}
		has, err := list(r.Do, text, `SELECT DISTINCT person FROM absences WHERE closing = ?`, c.ID)
		if err != nil {
			return err
		}
		c.First = civil.Max(c.First, r.day)
		for _, p := range people {
			if slices.Contains(has, p.ID) {
				continue // entered, or let off by a person
			}
			x, letter, err := r.shutFor(c, p)
			if err != nil {
				return err
			}
			if x.Days == 0 {
				continue
			}
			at := r.Stretch(c.First, c.Last)
			if err := r.once(Note{Key: "closing-" + c.ID + "-" + p.ID, Person: p.ID, About: p.ID, Kind: "closing", Words: Text{"Dir die Betriebsferien " + at.DE + " eingetragen", "Entered the closing days " + at.EN + " for you"}}, &letter); err != nil {
				return err
			}
		}
	}
	open, err := list(r.Do, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'asked' AND closing <> '' AND first <= ?`, r.day)
	for _, a := range open {
		if err := r.answerClosing(&a, false, "rule"); err != nil {
			return err
		}
	}
	return err
}
