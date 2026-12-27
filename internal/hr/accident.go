package hr

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Accident is one at work or on the way there, however small: the record of
// the first aid (section 24 (6) DGUV Vorschrift 1; section 8 SGB VII for the
// way) and what came after it.
type Accident struct {
	ID     string `json:"id"`
	Person string `json:"person"`
	Name   string `json:"name"`
	// Outside: a supplier's driver, a customer. They have no file here, and their accident is not the company's to report.
	Outside bool       `json:"outside,omitempty" jsonschema:"it happened to somebody who does not work here: name is theirs, person is empty"`
	Firm    string     `json:"firm,omitempty" jsonschema:"who somebody from outside works for; none: a customer or visitor; missing: nobody said"`
	Day     civil.Date `json:"day"`
	Minute  *int       `json:"minute,omitempty" jsonschema:"when, in minutes from midnight; missing: nobody said"`
	Way     bool       `json:"way,omitempty" jsonschema:"on the way to work or home"`
	Place   string     `json:"place,omitempty"`
	What    string     `json:"what,omitempty"`
	Injury  string     `json:"injury,omitempty"`
	Aid     string     `json:"aid,omitempty" jsonschema:"who helped, and how"`
	Witness string     `json:"witness,omitempty"`
	By      string     `json:"by" jsonschema:"who wrote it down, by name"`
	At      string     `json:"at"`
	// Closed: what happened and what was hurt is between the person and who
	// looks after people. A lead reads that it happened, when and where.
	Closed   bool           `json:"closed,omitempty" jsonschema:"what was hurt is not open to the asker: say so if asked, and do not guess"`
	Doctor   string         `json:"doctor,omitempty" jsonschema:"who treated it first, with the address"`
	Stopped  string         `json:"stopped,omitempty" jsonschema:"stopped working because of it: once, later or no"`
	Traits   []string       `json:"traits,omitempty" jsonschema:"home: working from home; violence: somebody attacked them; family: related to the owner; none"`
	Away     []AccidentAway `json:"away,omitempty" jsonschema:"when they were sick after it"`
	Days     int            `json:"days,omitempty" jsonschema:"calendar days they could not work because of it, the day itself not counted"`
	Due      civil.Date     `json:"due,omitzero" jsonschema:"the last day to report it to the accident insurer; missing: nothing to report"`
	Reported civil.Date     `json:"reported,omitzero"`
	Lesson   string         `json:"lesson,omitempty" jsonschema:"what helps so that it does not happen again"`
	Learned  string         `json:"learned,omitempty" jsonschema:"none, kept, or taught: it stands in the safety briefing"`

	by, openTo, lead, report string
	toLong                   civil.Date // unanswered ones counted: from then on the report would be due
}

// AccidentAway is a sickness after an accident.
type AccidentAway struct {
	Absence string     `json:"absence"`
	First   civil.Date `json:"first"`
	Last    civil.Date `json:"last,omitzero"`
	Answer  string     `json:"answer,omitempty" jsonschema:"yes or no: it comes from the accident. Missing: ask, and enter it with linkAccident"`

	to, long civil.Date
}

// How many days an accident may lie back when somebody is asked whether a
// sickness comes from it, and when their lead is asked what helps.
const soonAfter, askLesson = 14, 14

// accidents reads them with the days away, newest first. What the asker may
// not see is still in them: show takes it out.
func (d *Do) accidents(where string, args ...any) ([]Accident, error) {
	today := d.today()
	type row struct {
		Accident
		w     AccidentAway
		gone  bool
		note  civil.Date
		trait string
	}
	l, err := list(d, func(r scanner) (x row, err error) {
		var minute int
		err = r.Scan(&x.ID, &x.Person, &x.Name, &x.Firm, &x.lead, &x.Day, &minute, &x.Way, &x.Place, &x.What, &x.Injury, &x.Aid, &x.Witness, &x.by, &x.At, &x.openTo, &x.Doctor, &x.Stopped, &x.trait, &x.Reported, &x.report, &x.Lesson, &x.Learned, &x.By,
			&x.w.Absence, &x.w.Answer, &x.w.First, &x.w.Last, &x.w.long, &x.gone, &x.note)
		if minute >= 0 {
			x.Minute = &minute
		}
		x.Outside = x.Person == ""
		return x, err
	}, `SELECT a.id, coalesce(a.person, ''), coalesce(p.name, a.outsider), a.firm, coalesce(p.lead, ''), a.day, a.minute, a.way, a.place, a.what, a.injury, a.aid, a.witness, a.by, a.at, a.open_to, a.doctor, a.stopped, a.traits, a.reported, a.report, a.lesson, a.learned, coalesce(b.name, ''),
		coalesce(w.absence, ''), coalesce(w.answer, ''), coalesce(s.first, w.first, ''), coalesce(s.last, w.last, ''), coalesce(w.long, ''), coalesce(s.state <> 'yes', 0), coalesce(s.doctor_to, '')
		FROM accidents a LEFT JOIN people p ON p.id = a.person LEFT JOIN people b ON b.id = a.by
		LEFT JOIN accident_away w ON w.accident = a.id LEFT JOIN absences s ON s.id = w.absence
		WHERE `+where+` ORDER BY a.day DESC, a.rid DESC, w.first`, args...)
	if err != nil {
		return nil, err
	}
	out := []Accident{}
	for _, x := range l {
		if n := len(out); n == 0 || out[n-1].ID != x.ID {
			if x.trait != "" {
				x.Traits = strings.Split(x.trait, " ")
			}
			out = append(out, x.Accident)
		}
		if x.w.Absence == "" || x.gone {
			continue
		}
		// One without an end goes on until today, or as far as a doctor says.
		if x.w.to = x.w.Last; x.w.to.IsZero() {
			x.w.to = civil.Max(today, x.note)
		}
		a := &out[len(out)-1]
		a.Away = append(a.Away, x.w)
	}
	for i := range out {
		out[i].count(today, d.date(out[i].At))
	}
	return out, nil
}

// count works out what the law asks for from the days away; known is the day the company heard of it.
func (a *Accident) count(today, known civil.Date) {
	spans := func(ok func(AccidentAway) bool) (l []civil.Span, long civil.Date) {
		for _, w := range a.Away {
			if ok(w) {
				if l = append(l, civil.Span{From: w.First, To: w.to}); long.IsZero() || !w.long.IsZero() && w.long.Before(long) {
					long = w.long
				}
			}
		}
		if at := law.UnableLong(a.Day, l); at.IsZero() || long.IsZero() {
			long = at // nobody said so before: it is known once the day is there
		}
		return l, long
	}
	yes, long := spans(func(w AccidentAway) bool { return w.Answer == "yes" })
	if a.Days = law.UnableDays(a.Day, yes); !long.IsZero() {
		a.Due = law.ReportBy(known, long)
	}
	if _, long = spans(func(w AccidentAway) bool { return w.Answer != "no" }); !long.IsZero() {
		a.toLong = law.ReportBy(known, long)
	}
}

// show leaves the asker what is theirs to see. One of somebody from outside is
// for who wrote it down and who looks after people, and for nobody else.
func (d *Do) show(a Accident) Accident {
	if d.By.HR || a.Person == d.By.ID || a.Outside {
		return a
	}
	a.Doctor, a.Stopped, a.Traits, a.Away, a.Days, a.Due, a.Reported, a.toLong = "", "", nil, nil, 0, civil.Date{}, civil.Date{}, civil.Date{}
	if a.openTo != d.By.ID {
		a.What, a.Injury, a.Aid, a.Witness, a.Closed = "", "", "", "", true
	}
	return a
}

func (d *Do) accident(id string) (Accident, error) {
	l, err := d.accidents(`a.id = ?`, id)
	if err == nil && len(l) == 0 {
		err = notFound("Diesen Eintrag", "This record")
	}
	if err != nil {
		return Accident{}, err
	}
	if a := l[0]; a.Outside {
		if !d.By.HR && (d.By.ID == "" || a.by != d.By.ID) {
			err = errNotYours
		}
		return a, err
	}
	_, err = d.may(l[0].Person)
	return l[0], err
}

// Accidents are someone's records, or with all those of the whole company for
// who looks after people: an inspector may ask for them.
func (d *Do) Accidents(person string, all bool) ([]Accident, error) {
	where, args := `1`, []any{}
	if all {
		if !d.By.HR {
			return nil, errNotYours
		}
	} else {
		p, err := d.may(person)
		if err != nil {
			return nil, err
		}
		if where, args = `a.person = ?1`, []any{p.ID}; p.ID == d.By.ID { // and what they wrote down about somebody from outside
			where = `(a.person = ?1 OR a.person IS NULL AND a.by = ?1)`
		}
	}
	l, err := d.accidents(where, args...)
	for i := range l {
		l[i] = d.show(l[i])
	}
	return l, err
}

// AccidentIn is what somebody says about one. What nobody said stays empty.
type AccidentIn struct {
	ID      string     `json:"id,omitempty" jsonschema:"to add to one that is there or put it right: its id, and only what is new"`
	Person  string     `json:"person,omitempty" jsonschema:"who got hurt, if they work here; left out: the person asking"`
	Outside *string    `json:"outsider,omitempty" jsonschema:"who got hurt, if they do not work here, such as a supplier's driver or a customer: the name, or what people call them. Then person stays empty"`
	Firm    *string    `json:"firm,omitempty" jsonschema:"for somebody from outside: the company they work for, or none for a customer or visitor; only if they said it"`
	What    *string    `json:"what,omitempty" jsonschema:"what happened, in their own words"`
	Day     civil.Date `json:"day,omitzero" jsonschema:"left out: today"`
	Minute  *int       `json:"minute,omitempty" jsonschema:"when, in minutes from midnight, only if they said it"`
	Way     *bool      `json:"way,omitempty" jsonschema:"true: on the way to work or home"`
	Place   *string    `json:"place,omitempty" jsonschema:"where, only if they said it"`
	Injury  *string    `json:"injury,omitempty" jsonschema:"what was hurt and how, such as left forearm, burnt; only if they said it"`
	Aid     *string    `json:"aid,omitempty" jsonschema:"who helped and how, or that nobody had to; only if they said it"`
	Witness *string    `json:"witness,omitempty" jsonschema:"who saw it, or that nobody did; only if they said it"`
	Doctor  *string    `json:"doctor,omitempty" jsonschema:"the doctor or hospital that treated it first, with the address"`
	Stopped *string    `json:"stopped,omitempty" jsonschema:"whether they stopped working because of it: once, later (the same day) or no"`
	Traits  []string   `json:"traits,omitempty" jsonschema:"home, violence, family, or only none"`
	Second  bool       `json:"second,omitempty" jsonschema:"true: there is one of the same day already, and this is another"`
}

// NoteAccident writes one down, or adds to it: the person themselves, who
// leads them, or who looks after people.
func (d *Do) NoteAccident(in AccidentIn) (Accident, error) {
	today, a := d.today(), Accident{}
	var err error
	if in.ID != "" {
		if a, err = d.accident(in.ID); err != nil {
			return a, err
		}
		if d.show(a).Closed {
			return Accident{}, fault(403, "closed-record", Text{"Diesen Eintrag ergänzt du nicht.", "You do not add to this record."}, Text{"Was genau passiert ist, steht nur bei " + first(a.Name) + " und wer sich um Personal kümmert.", "What happened exactly is between " + first(a.Name) + " and who looks after people."},
				Text{"Weißt du etwas dazu, sag es " + first(a.Name) + ".", "If you know something about it, tell " + first(a.Name) + "."}, "")
		}
	} else {
		a = Accident{ID: newID("ac"), Outside: in.Outside != nil || in.Firm != nil, Day: today, by: d.By.ID, By: d.By.Name, At: d.stamp()}
		if !a.Outside || d.By.ID == "" && !d.By.HR {
			p, err := d.may(in.Person)
			if err != nil {
				return a, err
			}
			if a.Person, a.Name, a.lead = p.ID, p.Name, p.Lead; p.ID != d.By.ID && !d.By.HR {
				a.openTo = d.By.ID
			}
		}
	}
	mine := d.By.HR || a.Person == d.By.ID || a.Outside
	if a.Outside && in.Person != "" || !a.Outside && (in.Outside != nil || in.Firm != nil) {
		return Accident{}, bad("outsider", Text{"Arbeitet die Person hier oder nicht?", "Does that person work here or not?"}, Text{"Ein Eintrag gehört zu jemandem von hier oder zu jemandem von außen, nicht zu beiden.", "A record is about somebody who works here or somebody from outside, not both."}, Text{"Schreib für jemanden von außen einen eigenen Eintrag, nur mit Namen und Firma.", "Write a record of its own for somebody from outside, with their name and company only."})
	}
	if !mine && (in.Doctor != nil || in.Traits != nil) {
		return Accident{}, errNotYours // a lead is told neither
	}
	was := a
	if !in.Day.IsZero() {
		a.Day = in.Day
	}
	if a.Day.After(today) || a.Day != was.Day && a.Day.Before(today.AddMonths(-12)) {
		return Accident{}, bad("day", Text{"Wann war das?", "When was that?"}, Text{"Der Tag liegt noch vor uns oder mehr als ein Jahr zurück.", "The day is still to come or more than a year ago."}, Text{"Nenn mir den Tag, an dem es passiert ist.", "Name the day it happened."})
	}
	if in.Minute != nil {
		if *in.Minute < 0 || *in.Minute > 1439 {
			return Accident{}, bad("time", Text{"Wie spät war es?", "What time was it?"}, Text{"Diese Uhrzeit gibt es nicht.", "There is no such time of day."}, Text{"Ungefähr reicht, zum Beispiel 7:30.", "Roughly is enough, such as 7:30."})
		}
		a.Minute = in.Minute
	}
	if in.Way != nil {
		a.Way = *in.Way
	}
	for _, x := range []struct {
		to *string
		in *string
	}{{&a.Name, in.Outside}, {&a.Firm, in.Firm}, {&a.What, in.What}, {&a.Place, in.Place}, {&a.Injury, in.Injury}, {&a.Aid, in.Aid}, {&a.Witness, in.Witness}, {&a.Doctor, in.Doctor}} {
		if x.in == nil {
			continue
		}
		if utf8.RuneCountInString(*x.in) > 4000 {
			return Accident{}, bad("too-long", Text{"Das ist sehr viel Text.", "That is a lot of text."}, Text{"Hier passen etwa zwei Seiten hinein.", "About two pages fit in here."}, Text{"Schreib das Wichtigste in ein paar Sätzen.", "Write what matters in a few sentences."})
		}
		*x.to = strings.TrimSpace(*x.in)
	}
	if in.Stopped != nil {
		if !slices.Contains([]string{"once", "later", "no"}, *in.Stopped) {
			return Accident{}, bad("stopped", Text{"Wurde danach weitergearbeitet?", "Did the work go on afterwards?"}, Text{"Möglich sind: gleich aufgehört, später aufgehört, weitergearbeitet.", "Possible are: stopped at once, stopped later, went on."}, Text{"Wähle eins davon.", "Pick one of them."})
		}
		a.Stopped = *in.Stopped
	}
	if in.Traits != nil {
		a.Traits = []string{}
		for _, t := range []string{"home", "violence", "family"} {
			if slices.Contains(in.Traits, t) {
				a.Traits = append(a.Traits, t)
			}
		}
		if len(a.Traits) == 0 {
			a.Traits = []string{"none"}
		}
	}
	if a.What == "" {
		return Accident{}, bad("no-words", Text{"Was ist passiert?", "What happened?"}, Text{"Ein Satz reicht.", "One sentence is enough."}, Text{"Zum Beispiel: Ich habe mich am Blech verbrannt.", "Such as: I burnt myself on a tray."})
	}
	if a.Name == "" {
		return Accident{}, bad("outsider", Text{"Wer hat sich verletzt?", "Who got hurt?"}, Text{"Der Eintrag braucht einen Namen.", "The record needs a name."}, Text{"Kennst du ihn nicht, reicht zum Beispiel: Fahrer vom Lieferanten.", "If you do not know it, something like “the supplier's driver” is enough."})
	}
	if in.ID == "" && !in.Second {
		if n, _, err := one(d, count, `SELECT count(*) FROM accidents WHERE coalesce(person, outsider) = ? AND day = ?`, cmp.Or(a.Person, a.Name), a.Day); err != nil {
			return Accident{}, err
		} else if n > 0 {
			on := onDay(a.Day, today)
			return Accident{}, fault(409, "noted-already", Text{"Für " + on.DE + " steht schon ein Unfall da.", "There is an accident for " + on.EN + " already."}, Text{"Vielleicht hat ihn schon jemand aufgeschrieben.", "Somebody may have written it down already."}, Text{"War es ein zweiter, schreib ihn dazu. Sonst ergänze den ersten.", "If it was another one, add it. Otherwise add to the first."}, "listAccidents")
		}
	}
	// The words belong to who wrote them: once somebody else says what was
	// hurt, the lead who wrote it first no longer reads it.
	if !a.Outside && a.openTo != d.By.ID && (a.What != was.What || a.Injury != was.Injury) {
		a.openTo = ""
	}
	minute, outsider := -1, ""
	if a.Outside {
		outsider = a.Name
	}
	if a.Minute != nil {
		minute = *a.Minute
	}
	if err := d.exec(`INSERT INTO accidents (id, person, outsider, firm, day, minute, way, place, what, injury, aid, witness, by, at, open_to, doctor, stopped, traits) VALUES (?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET outsider = excluded.outsider, firm = excluded.firm, day = excluded.day, minute = excluded.minute, way = excluded.way, place = excluded.place, what = excluded.what, injury = excluded.injury, aid = excluded.aid, witness = excluded.witness, open_to = excluded.open_to, doctor = excluded.doctor, stopped = excluded.stopped, traits = excluded.traits`,
		a.ID, a.Person, outsider, a.Firm, a.Day, minute, a.Way, a.Place, a.What, a.Injury, a.Aid, a.Witness, a.by, a.At, a.openTo, a.Doctor, a.Stopped, strings.Join(a.Traits, " ")); err != nil {
		return Accident{}, err
	}
	if !a.Outside && (in.ID == "" || a.Day != was.Day) {
		if err := d.tie(a.Person); err != nil {
			return Accident{}, err
		}
	}
	if a, err = d.accident(a.ID); err != nil {
		return Accident{}, err
	}
	return d.show(a), nil
}

// tie connects a sickness with the accident shortly before it, so that somebody
// can be asked whether it comes from it, and keeps the day on which the
// company knew that it takes more than three days. It runs whenever one of
// the two changes.
func (d *Do) tie(person string) error {
	l, err := d.accidents(`a.person = ?`, person)
	if err != nil || len(l) == 0 {
		return err
	}
	ill, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND kind = 'sick' AND state = 'yes' AND first >= ? ORDER BY first`, person, l[len(l)-1].Day)
	if err != nil {
		return err
	}
	said := map[string]civil.Date{}
	for _, s := range ill {
		said[s.ID] = d.date(s.Asked)
		has := func(a Accident) bool {
			return slices.ContainsFunc(a.Away, func(w AccidentAway) bool { return w.Absence == s.ID })
		}
		i := slices.IndexFunc(l, func(a Accident) bool { return !a.Day.After(s.First) }) // the newest one before it
		if i < 0 || slices.ContainsFunc(l, has) || s.First.After(l[i].Day.Add(soonAfter)) {
			continue
		}
		if err := d.exec(`INSERT INTO accident_away (accident, person, absence, first, last) VALUES (?, ?, ?, ?, ?)`, l[i].ID, person, s.ID, s.First, s.Last); err != nil {
			return err
		}
	}
	if l, err = d.accidents(`a.person = ?`, person); err != nil {
		return err
	}
	for _, a := range l {
		away, noted := []civil.Span{}, false
		for _, w := range a.Away {
			if w.Answer != "no" {
				away = append(away, civil.Span{From: w.First, To: w.to})
				noted = noted || !w.long.IsZero()
			}
		}
		fourth := law.UnableLong(a.Day, away)
		if fourth.IsZero() {
			if noted {
				if err := d.exec(`UPDATE accident_away SET long = '' WHERE accident = ?`, a.ID); err != nil {
					return err
				}
			}
			continue
		}
		for _, w := range a.Away {
			if noted || w.Answer == "no" || fourth.Before(w.First) || fourth.After(w.to) {
				continue
			}
			if err := d.exec(`UPDATE accident_away SET long = ? WHERE accident = ? AND absence = ?`, civil.Max(civil.Min(fourth, d.today()), said[w.Absence]), a.ID, w.Absence); err != nil {
				return err
			}
		}
	}
	return nil
}

// Link is the answer to whether a sickness comes from an accident.
type Link struct {
	ID      string `json:"id" jsonschema:"the accident"`
	Absence string `json:"absence,omitempty" jsonschema:"which sickness; left out: the one that waits for an answer"`
	Yes     bool   `json:"yes" jsonschema:"true: it comes from the accident"`
}

// LinkAccident keeps the answer. Only the person and who looks after people
// give it: a lead knows that somebody is away, and not why.
func (d *Do) LinkAccident(in Link) (Accident, error) {
	a, err := d.accident(in.ID)
	if err != nil {
		return Accident{}, err
	}
	if n := first(a.Name); !d.By.HR && a.Person != d.By.ID {
		return Accident{}, fault(403, "not-yours", Text{"Das sagt nur " + n + ".", "Only " + n + " says that."}, Text{"Ob eine Krankheit von einem Unfall kommt, bleibt zwischen " + n + " und wer sich um Personal kümmert.", "Whether a sickness comes from an accident stays between " + n + " and who looks after people."}, Text{"Du musst nichts tun. Die Frage steht bei " + n + " auf der Startseite.", "There is nothing for you to do. The question is on " + n + "'s start page."}, "")
	}
	i := slices.IndexFunc(a.Away, func(w AccidentAway) bool {
		return w.Absence == in.Absence || in.Absence == "" && w.Answer == ""
	})
	if i < 0 {
		return Accident{}, fault(409, "not-sick-after", Text{"Dazu gibt es keine Krankmeldung.", "There is no sickness that goes with it."}, Text{"Nach diesem Unfall war niemand krank gemeldet, oder die Frage ist schon beantwortet.", "Nobody was sick after this accident, or the question is answered already."}, Text{"Trag zuerst die Krankheit ein.", "Enter the sickness first."}, "saySick")
	}
	if err := d.exec(`UPDATE accident_away SET answer = ? WHERE accident = ? AND absence = ?`, map[bool]string{true: "yes", false: "no"}[in.Yes], a.ID, a.Away[i].Absence); err != nil {
		return Accident{}, err
	}
	if err := d.tie(a.Person); err != nil {
		return Accident{}, err
	}
	return d.accident(a.ID)
}

// AccidentLink is the question a new sick note brings up.
type AccidentLink struct {
	ID   string `json:"id" jsonschema:"the accident, for linkAccident"`
	Asks Text   `json:"asks"`
}

// asksLink is that question, for who may answer it.
func (d *Do) asksLink(p Person, absence string) (*AccidentLink, error) {
	if !d.By.HR && p.ID != d.By.ID {
		return nil, nil
	}
	l, err := d.accidents(`a.id = (SELECT accident FROM accident_away WHERE absence = ? AND answer = '')`, absence)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &AccidentLink{l[0].ID, d.linkWords(l[0])}, nil
}

func (d *Do) linkWords(a Accident) Text {
	on := onDay(a.Day, d.today())
	if a.Person == d.By.ID {
		return Text{"Kommt das von dem Unfall " + on.DE + "?", "Does that come from the accident " + on.EN + "?"}
	}
	return Text{"Ist " + first(a.Name) + " wegen des Unfalls " + on.DE + " krank?", "Is " + first(a.Name) + " sick because of the accident " + on.EN + "?"}
}

// sickAfter is what a new word on a sickness means, with the question it brings
// up after an accident. because is the accident, where that was said already.
func (d *Do) sickAfter(p Person, a Absence, because string) (SickState, error) {
	s, err := d.sickState(p, a, true)
	if err != nil {
		return s, err
	}
	if err := d.tie(p.ID); err != nil {
		return s, err
	}
	if s.Accident, err = d.asksLink(p, a.ID); err == nil && s.Accident != nil && s.Accident.ID == because {
		_, err = d.LinkAccident(Link{ID: because, Absence: a.ID, Yes: true})
		s.Accident = nil
	}
	if err == nil && !d.By.HR && p.ID != d.By.ID {
		l, err := d.accidents(`a.id = (SELECT accident FROM accident_away WHERE absence = ? AND answer = '')`, a.ID)
		if err != nil {
			return s, err
		}
		for _, x := range l {
			s.Says = append(s.Says, whoSays(x, d.today()))
		}
	}
	return s, err
}

// whoSays tells a lead who is asked about a sickness after an accident, and not what they answered.
func whoSays(a Accident, today civil.Date) Text {
	n, on := first(a.Name), onDay(a.Day, today)
	return Text{"Ob eine Krankmeldung nach dem Unfall " + on.DE + " damit zu tun hat, frage ich nur " + n + ". Wenn ja, meldet ihn, wer sich um Personal kümmert. Du musst nichts tun.", "Whether a sick note after the accident " + on.EN + " has to do with it I ask only " + n + ". If so, who looks after people reports it. There is nothing for you to do."}
}

// fromAccident says whether a sickness comes from an accident at work: the
// payroll office needs to know that, and nothing more.
func (d *Do) fromAccident(absence string) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM accident_away WHERE absence = ? AND answer = 'yes'`, absence)
	return n > 0, err
}

// ReportedAccident notes that somebody told the insurer, and keeps what the
// report said. The app itself sends nothing there. After an accident of somebody
// from outside it is their employer or the liability insurance that was told.
func (d *Do) ReportedAccident(id string, on civil.Date) (Accident, error) {
	if !d.By.HR {
		return Accident{}, errNotYours
	}
	r, err := d.AccidentPaper(id)
	if err != nil {
		return Accident{}, err
	}
	today := d.today()
	if on.IsZero() {
		on = today
	}
	if on.After(today) || on.Before(r.Day) {
		return Accident{}, bad("day", Text{"Wann habt ihr es gemeldet?", "When did you report it?"}, Text{"Der Tag liegt vor dem Unfall oder noch vor uns.", "The day is before the accident or still to come."}, Text{"Nenn den Tag, an dem die Meldung rausging.", "Name the day the report went out."})
	}
	said := ""
	if len(r.Lines) > 0 {
		said = asJSON(r.Lines)
	}
	if err := d.exec(`UPDATE accidents SET reported = ?, report = ? WHERE id = ?`, on, said, id); err != nil {
		return Accident{}, err
	}
	return d.accident(id)
}

// Lesson is what somebody says would help.
type Lesson struct {
	ID    string `json:"id" jsonschema:"the accident"`
	Words string `json:"words,omitempty" jsonschema:"one sentence on what helps so that it does not happen again, without names and without blame; left out: nothing to change"`
}

// LearnFrom keeps what could prevent the next one, and adds it to the points
// of the safety briefing. A company checks whether what it does for safety
// works, and changes it where it does not (section 3 (1) ArbSchG); whether there is
// anything to change is for the people who work there to say.
func (d *Do) LearnFrom(in Lesson) (Accident, error) {
	a, err := d.accident(in.ID)
	if err != nil {
		return Accident{}, err
	}
	p := Person{} // of somebody from outside: whoever wrote it down says it for the place they work at
	if who := cmp.Or(a.Person, a.by); who != "" {
		if p, err = d.person(who); err != nil {
			return Accident{}, err
		}
	}
	if ok, err := d.leads(p); err != nil || !ok && !d.By.HR && !a.Outside {
		return Accident{}, cmp.Or(err, errNotYours)
	}
	words := strings.Join(strings.Fields(in.Words), " ")
	if utf8.RuneCountInString(words) > 400 {
		return Accident{}, bad("too-long", Text{"Ein Satz reicht.", "One sentence is enough."}, Text{"Die Unterweisung dauert zehn Minuten, jeder Punkt soll kurz sein.", "The briefing takes ten minutes, each point should be short."}, Text{"Schreib nur, was ihr ändert.", "Write only what you change."})
	}
	a.Lesson, a.Learned = words, "none"
	if words != "" {
		if a.Learned = "kept"; !a.Way {
			ok, err := d.addToSafety(p, words)
			if err != nil {
				return Accident{}, err
			}
			if ok {
				a.Learned = "taught"
			}
		}
	}
	if err := d.exec(`UPDATE accidents SET lesson = ?, learned = ? WHERE id = ?`, a.Lesson, a.Learned, a.ID); err != nil {
		return Accident{}, err
	}
	return d.show(a), nil
}

// addToSafety puts a point into the safety briefing of someone's place of
// work. It is spoken about the next time it is held; nobody is asked again
// for it. A lead may add a point, also where the briefing is everyone's.
func (d *Do) addToSafety(p Person, words string) (bool, error) {
	l, err := list(d, scanBriefing, `SELECT `+briefingCols+` FROM briefings WHERE key = 'safety' AND ended = '' ORDER BY rid DESC`)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(l, func(b Briefing) bool { return b.Held && b.Aim.at(p) })
	if i < 0 {
		return false, nil
	}
	b, err := d.withWords(l[i], nil)
	if err != nil || b.Words == "" { // a file has no place for it
		return false, err
	}
	s, err := d.Settings()
	if err != nil {
		return false, err
	}
	head := Text{"## Was wir seit einem Unfall anders machen", "## What we do differently since an accident"}.In(s.Lang)
	text := strings.TrimSpace(b.Words)
	if before, after, ok := strings.Cut(text, head); ok {
		text = before + head + "\n\n- " + words + "\n" + strings.TrimSpace(after)
	} else {
		text += "\n\n" + head + "\n\n- " + words
	}
	as := *d
	as.By.HR = true
	_, err = as.KeepBriefing(Give{ID: b.ID, Words: text})
	return err == nil, err
}
