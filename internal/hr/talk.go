package hr

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// The talk once a year, and one somebody asks for. It is between two people:
// who leads somebody, or who looks after people where nobody leads them, and
// they. There are no grades and nothing is judged: the app finds a quiet day,
// lays out what both know, and keeps what both agreed on.
//
// Who reads what:
//   - the two of them read all of it, but for thoughts one keeps for themselves;
//   - who looks after people reads that a yearly talk was and when, and what the
//     two ask of the company, for that is theirs to do;
//   - who leads somebody from today on reads what is still open from the yearly
//     talks before, and nothing else;
//   - nobody else reads anything, not that somebody asked for a talk either.

// Talk is one of them, as one of the two reads it.
type Talk struct {
	ID       string     `json:"id"`
	Person   string     `json:"person"`
	Lead     string     `json:"lead" jsonschema:"who talks with them"`
	Name     string     `json:"name"`
	LeadName string     `json:"leadName"`
	Yearly   bool       `json:"yearly" jsonschema:"the one a year; false: any other"`
	State    string     `json:"state" jsonschema:"asked: somebody would like one and there is no day yet; set: it has a day; said: what was agreed is written down and waits for the other one's yes; done; ahead: there is none yet, and mine is kept for the next yearly one, about on day"`
	Day      civil.Date `json:"day,omitzero"`
	At       int        `json:"at,omitempty" jsonschema:"when that day, in minutes from midnight; missing: nobody named a time"`
	About    string     `json:"about,omitempty" jsonschema:"what it is about, if they said so"`
	Turn     bool       `json:"turn" jsonschema:"the next step is the asker's"`
	Mine     *Thoughts  `json:"mine,omitempty" jsonschema:"what the asker thought about before"`
	Theirs   *Thoughts  `json:"theirs,omitempty" jsonschema:"what the other one lets them read"`
	Points   []Point    `json:"points" jsonschema:"what was agreed"`
	Facts    []TalkFact `json:"facts,omitempty" jsonschema:"what both know, the same for both, for a yearly talk that is still to come"`
	Suggest  civil.Date `json:"suggest,omitzero" jsonschema:"where the asker is to pick a day: the first quiet one that suits both"`
	Says     *Text      `json:"says,omitempty" jsonschema:"who reads what of it, or what a step did besides"`

	by, at string
	told   bool
}

// Thoughts are somebody's answers to the three questions, all of them free.
type Thoughts struct {
	Well   string `json:"well,omitempty" jsonschema:"what goes well"`
	Change string `json:"change,omitempty" jsonschema:"what should change"`
	Next   string `json:"next,omitempty" jsonschema:"what they would like to learn or do next"`
	Shared bool   `json:"shared,omitempty" jsonschema:"the other one may read it before the talk; left out: only they do"`
}

// Point is one thing agreed on.
type Point struct {
	ID    string     `json:"id,omitempty"`
	Words string     `json:"words"`
	Who   string     `json:"who" jsonschema:"who does it: person, lead (the one who talks with them) or company (who looks after people reads it and sees to it)"`
	Day   civil.Date `json:"day,omitzero" jsonschema:"by when, only if they said so"`
	Done  civil.Date `json:"done,omitzero"`
}

const talkCols = `t.id, t.person, t.lead, (SELECT name FROM people WHERE id = t.person), (SELECT name FROM people WHERE id = t.lead), t.yearly, t.state, t.day, t.begins, t.about, t.by, t.at, t.told`

func scanTalk(r scanner) (t Talk, err error) {
	t.Points = []Point{}
	return t, r.Scan(&t.ID, &t.Person, &t.Lead, &t.Name, &t.LeadName, &t.Yearly, &t.State, &t.Day, &t.At, &t.About, &t.by, &t.at, &t.told)
}

func scanPoint(r scanner) (p Point, err error) {
	return p, r.Scan(&p.ID, &p.Words, &p.Who, &p.Day, &p.Done)
}

const pointCols = `a.id, a.words, a.who, a.day, a.done`

// other is the one of the two who is not the asker.
func (t Talk) other(me string) string {
	if t.Person == me {
		return t.Lead
	}
	return t.Person
}

// With is the other one's name.
func (t Talk) With(me string) string {
	if t.Person == me {
		return t.LeadName
	}
	return t.Name
}

// between says whether the asker is one of the two. Who no longer leads
// somebody has no more business with the talks they had once a year.
func (d *Do) between(t Talk, p Person) bool {
	return d.By.ID != "" && (t.Person == d.By.ID || t.Lead == d.By.ID && (!t.Yearly || t.State != "done" || d.talks(p)))
}

// talks says whether the asker is who talks with p once a year.
func (d *Do) talks(p Person) bool {
	return d.By.ID != "" && p.ID != d.By.ID && (p.Lead == d.By.ID || p.Lead == "" && d.By.HR)
}

// talk is one of the asker's own.
func (d *Do) talk(id string) (Talk, Person, error) {
	t, ok, err := one(d, scanTalk, `SELECT `+talkCols+` FROM x_talks t WHERE t.id = ? AND t.state <> 'off'`, id)
	if err != nil {
		return t, Person{}, err
	}
	if ok {
		p, err := d.person(t.Person)
		if err != nil || d.between(t, p) {
			t.Turn = t.by != d.By.ID
			return t, p, err
		}
	}
	return Talk{}, Person{}, notFound("Dieses Gespräch", "This talk")
}

// fillTalk adds what belongs to a talk.
func (d *Do) fillTalk(t *Talk) (err error) {
	if t.Points, err = list(d, scanPoint, `SELECT `+pointCols+` FROM x_agreements a WHERE a.talk = ? ORDER BY a.rid`, t.ID); err != nil {
		return err
	}
	type thought struct {
		by string
		Thoughts
	}
	l, err := list(d, func(r scanner) (x thought, err error) {
		return x, r.Scan(&x.by, &x.Well, &x.Change, &x.Next, &x.Shared)
	}, `SELECT by, well, change, next, shared FROM x_thoughts WHERE talk = ? AND (by = ? OR shared = 1)`, t.ID, d.By.ID)
	for i := range l {
		if l[i].by == d.By.ID {
			t.Mine = &l[i].Thoughts
		} else {
			t.Theirs = &l[i].Thoughts
		}
	}
	return err
}

// OneTalk is a talk with everything to have at hand for it.
func (d *Do) OneTalk(id string) (Talk, error) {
	t, p, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if err := d.fillTalk(&t); err != nil {
		return t, err
	}
	people, err := d.HRPeople()
	if err != nil {
		return t, err
	}
	says := reads(t.With(d.By.ID), people, true, d.By)
	switch t.Says = &says; {
	case t.Yearly:
	case slices.ContainsFunc(t.Points, func(p Point) bool { return p.Who == "company" }):
		says = Text{"Das bleibt zwischen euch beiden. Nur was die Firma tun soll, liest auch, wer sich um Personal kümmert.", "This stays between the two of you. Only what the company is to do is read by who looks after people too."}
	default:
		says = Text{"Das bleibt zwischen euch beiden, sonst sieht niemand, dass ihr redet.", "This stays between the two of you, nobody else sees that you talk."}
	}
	switch {
	case t.Yearly && t.State == "set":
		t.Facts, err = d.facts(t, p, people)
	case t.State == "asked" && t.Turn:
		if day, err := d.quietDay(p, t.Lead, d.today().Add(1), false); err == nil { // else they pick one
			t.Suggest = day
		}
	}
	return t, err
}

// Talks is what there is about somebody's talks, for who asks.
type Talks struct {
	Person string     `json:"person"`
	Name   string     `json:"name"`
	With   string     `json:"with,omitempty" jsonschema:"who talks with them once a year, by name"`
	Can    bool       `json:"can,omitempty" jsonschema:"the asker may propose a day for the yearly talk"`
	May    bool       `json:"may,omitempty" jsonschema:"the asker may propose any other talk"`
	Last   civil.Date `json:"last,omitzero" jsonschema:"when the last yearly talk was"`
	Next   civil.Date `json:"next,omitzero" jsonschema:"about when the next yearly talk is due, while none is under way"`
	Due    *Text      `json:"due,omitempty" jsonschema:"that in a sentence, and who does what then"`
	Ahead  *Thoughts  `json:"ahead,omitempty" jsonschema:"what the asker noted for the next yearly talk"`
	Now    []Talk     `json:"now" jsonschema:"what is under way"`
	Before []Talk     `json:"before" jsonschema:"what was, the newest first"`
	// Open is what somebody else agreed on with them and is still to do.
	Open []Point `json:"open"`
	Ask  []Whom  `json:"ask,omitempty" jsonschema:"whom they may ask for a talk"`
	Says Text    `json:"says" jsonschema:"who reads what"`
}

// Whom is somebody to ask for a talk.
type Whom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	HR   bool   `json:"hr,omitempty" jsonschema:"they look after people"`
}

// Talks lists somebody's talks as far as the asker may read them.
func (d *Do) Talks(person string) (Talks, error) {
	p, err := d.may(person)
	if err != nil {
		return Talks{}, err
	}
	mine, does := p.ID == d.By.ID, d.talks(p)
	if !mine && !does && !d.By.HR {
		return Talks{}, errNotYours
	}
	s, err := d.Settings()
	if err != nil {
		return Talks{}, err
	}
	out := Talks{Person: p.ID, Name: p.Name, Now: []Talk{}, Before: []Talk{}, Open: []Point{}, May: !mine && (does || d.By.HR) && p.Stage(d.today()) == "here"}
	out.Can = does && s.Talks && out.May
	people, err := d.HRPeople()
	if err != nil {
		return out, err
	}
	people = slices.DeleteFunc(people, func(x Person) bool { return x.ID == p.ID })
	if p.Lead != "" {
		out.With = d.Name(p.Lead)
	} else if len(people) > 0 && !boss(p) {
		out.With = people[0].Name
	}
	if mine {
		if p.Lead != "" {
			out.Ask = append(out.Ask, Whom{ID: p.Lead, Name: out.With, HR: slices.Contains(s.HR, p.Lead)})
		}
		for _, x := range people {
			if x.ID != p.Lead {
				out.Ask = append(out.Ask, Whom{ID: x.ID, Name: x.Name, HR: true})
			}
		}
	}
	all, err := list(d, scanTalk, `SELECT `+talkCols+` FROM x_talks t WHERE t.person = ? AND t.state <> 'off' ORDER BY t.day DESC, t.rid DESC`, p.ID)
	if err != nil {
		return out, err
	}
	for _, t := range all {
		if t.Yearly && t.State == "done" {
			out.Last = civil.Max(out.Last, t.Day)
		}
		if !d.between(t, p) {
			if t.State != "done" {
				continue
			}
			// Who leads them now reads what is open from the talk a year, who
			// looks after people what is asked of the company.
			l, err := list(d, scanPoint, `SELECT `+pointCols+` FROM x_agreements a WHERE a.talk = ? AND a.done = '' AND (? OR a.who = 'company' AND ?) ORDER BY a.rid`, t.ID, does && t.Yearly, d.By.HR)
			if err != nil {
				return out, err
			}
			out.Open = append(out.Open, l...)
			continue
		}
		if err := d.fillTalk(&t); err != nil {
			return out, err
		}
		if t.Turn = t.by != d.By.ID; t.State == "done" {
			out.Before = append(out.Before, t)
		} else {
			out.Now = append(out.Now, t)
		}
	}
	out.Says = reads(out.With, people, mine || does, d.By)
	if out.With == "" || !s.Talks {
		return out, nil
	}
	if !slices.ContainsFunc(out.Now, func(t Talk) bool { return t.Yearly }) {
		if out.Next = nextTalk(p, out.Last); !out.Next.IsZero() {
			out.Due = dueText(out.Next, out.With, mine, does, d.today())
		}
	}
	if mine || does {
		x, ok, err := one(d, scanThoughts, `SELECT well, change, next, shared FROM x_ahead WHERE person = ? AND by = ?`, p.ID, d.By.ID)
		if err != nil {
			return out, err
		}
		if ok {
			out.Ahead = &x
		}
	}
	return out, nil
}

// nextTalk is about when the next yearly talk is due: a year after the last,
// not in the first half year, and not right after the app came (waitTalks). None
// before a farewell.
func nextTalk(p Person, last civil.Date) civil.Date {
	next := civil.Max(p.Start.AddMonths(6), p.TimeFrom.Add(28))
	if !last.IsZero() {
		next = last.AddMonths(12)
	}
	if p.Start.IsZero() || !p.End.IsZero() && next.After(p.End.Add(-90)) {
		return civil.Date{}
	}
	return next
}

func dueText(next civil.Date, with string, mine, does bool, today civil.Date) *Text {
	who := Text{first(with) + " bekommt dann von mir einen passenden Tag vorgeschlagen.", "I then suggest a day that fits to " + first(with) + "."}
	if does {
		who = Text{"Ich schlage dir dann einen passenden Tag vor.", "I then suggest a day that fits to you."}
	}
	when := Text{"Das nächste jährliche Gespräch steht um den " + long(next).DE + " an.", "The next yearly talk is due around " + long(next).EN + "."}
	if !next.After(today) {
		when = Text{"Das jährliche Gespräch ist jetzt dran.", "The yearly talk is due now."}
		switch who = (Text{first(with) + " kann jederzeit einen Tag vorschlagen.", first(with) + " can propose a day at any time."}); {
		case mine:
			who = also(who, Text{"Du kannst auch selbst danach fragen.", "You can ask for it yourself too."})
		case does:
			who = Text{"Schlag einen Tag vor, wann es euch passt.", "Propose a day whenever it suits the two of you."}
		}
	}
	x := also(when, who)
	return &x
}

func scanThoughts(r scanner) (x Thoughts, err error) {
	return x, r.Scan(&x.Well, &x.Change, &x.Next, &x.Shared)
}

// reads says in two sentences who reads what of a talk.
func reads(with string, people []Person, does bool, by Actor) Text {
	others := []string{}
	for _, x := range people {
		if x.ID != by.ID && x.Name != with {
			others = append(others, first(x.Name))
		}
	}
	two := Text{"Was ihr besprecht, lest nur ihr beide.", "Only the two of you read what you talk about."}
	const de, en = " nur, wann das jährliche Gespräch war und was ihr von der Firma braucht.", " when the yearly talk was, and what you need from the company."
	switch {
	case !does && by.HR:
		return Text{"Was die beiden besprechen, bleibt bei ihnen. Hier steht nur, wann das jährliche Gespräch war und was sie von der Firma brauchen.", "What the two talk about stays with them. Here you only see when the yearly talk was, and what they need from the company."}
	case len(people) > 0 && len(others) == 0:
		return two
	case len(others) == 1:
		return Text{two.DE + " " + others[0] + " sieht" + de, two.EN + " " + others[0] + " only sees" + en}
	case len(others) == 2:
		return Text{two.DE + " " + and(others, "und") + " sehen" + de, two.EN + " " + and(others, "and") + " only see" + en}
	}
	return Text{two.DE + " Wer sich um Personal kümmert, sieht" + de, two.EN + " Who looks after people only sees" + en}
}

var errTwice = fault(409, "one-already", Text{"Ihr habt schon eines vor euch.", "You have one ahead already."}, Text{"Zwei Gespräche nebeneinander braucht niemand.", "Nobody needs two talks side by side."}, Text{"Nimm das, das schon da ist. Den Tag könnt ihr ändern.", "Take the one that is there. You can change the day."}, "moveOneOnOne")

func (d *Do) begin(t Talk) (Talk, error) {
	// The one a year and another one get along with each other.
	if _, open, err := one(d, text, `SELECT id FROM x_talks WHERE person = ? AND lead = ? AND yearly = ? AND state IN ('asked', 'set')`, t.Person, t.Lead, t.Yearly); err != nil || open {
		if err == nil {
			err = errTwice
		}
		return t, err
	}
	t.ID = newID("o")
	if err := d.exec(`INSERT INTO x_talks (id, person, lead, yearly, state, day, begins, about, by, at, made) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?10)`, t.ID, t.Person, t.Lead, t.Yearly, t.State, t.Day, t.At, t.About, d.By.ID, d.stamp()); err != nil {
		return t, err
	}
	if t.Yearly {
		if err := d.exec(`DELETE FROM x_talks WHERE person = ? AND lead = ? AND yearly AND state = 'off'`, t.Person, t.Lead); err != nil {
			return t, err
		}
		// What the two noted for it while there was none.
		if err := d.exec(`INSERT INTO x_thoughts (talk, by, well, change, next, shared) SELECT ?1, by, well, change, next, shared FROM x_ahead WHERE person = ?2 AND by IN (?2, ?3)`, t.ID, t.Person, t.Lead); err != nil {
			return t, err
		}
		if err := d.exec(`DELETE FROM x_ahead WHERE person = ?`, t.Person); err != nil {
			return t, err
		}
	}
	t, _, err := d.talk(t.ID)
	return t, err
}

// NewTalk is a talk somebody proposes to somebody they lead or look after.
type NewTalk struct {
	Person string     `json:"person" jsonschema:"their id from listStaff"`
	Yearly bool       `json:"yearly,omitempty" jsonschema:"only for the talk once a year, with three questions to think about; left out: any other talk"`
	Day    civil.Date `json:"day,omitzero" jsonschema:"left out: the first quiet day that suits both"`
	At     int        `json:"at,omitempty" jsonschema:"when that day, in minutes from midnight: 14:00 is 840; only if they named a time"`
	About  string     `json:"about,omitempty" jsonschema:"what it is about, in the asker's words: the other one reads it and need not worry. Not for the yearly one"`
}

// ProposeTalk sets a day for a talk with somebody. Without a day the app takes
// the first quiet one that suits both.
func (d *Do) ProposeTalk(n NewTalk) (Talk, error) {
	p, err := d.may(n.Person)
	if err != nil {
		return Talk{}, err
	}
	if !n.Yearly {
		if p.ID == d.By.ID || !d.talks(p) && !d.By.HR {
			return Talk{}, fault(403, "not-with-them", Text{"Das geht nur mit Menschen, die du leitest.", "This only works with people you lead."}, Text{"Einen Termin schlägt hier vor, wer jemanden direkt leitet oder sich um Personal kümmert.", "Here a day is proposed by who leads somebody directly or looks after people."}, Text{"Sprich " + first(p.Name) + " einfach an. Willst du mit deiner Leitung reden, frag hier danach.", "Just speak to " + first(p.Name) + ". If you want to talk with who leads you, ask for it here."}, "askForOneOnOne")
		}
		if n.About = strings.TrimSpace(n.About); len(n.About) > 400 {
			return Talk{}, errMuch
		}
	} else if !d.talks(p) {
		return Talk{}, fault(403, "not-with-them", Text{"Dieses Gespräch führt jemand anderes.", "Somebody else has this talk."}, Text{"Einmal im Jahr spricht mit einem Menschen, wer ihn direkt leitet.", "Once a year, who leads somebody directly talks with them."}, Text{"Möchtest du aus einem anderen Grund mit " + first(p.Name) + " reden, geht das auch ohne das jährliche Gespräch.", "If you would like to talk with " + first(p.Name) + " for another reason, that works without the yearly talk."}, "proposeOneOnOne")
	} else if n.About = ""; !d.yearlyOn() {
		return Talk{}, errTalksOff
	}
	if p.Stage(d.today()) != "here" {
		return Talk{}, bad("not-here", Text{first(p.Name) + " arbeitet gerade nicht hier.", first(p.Name) + " does not work here at the moment."}, Text{"Das Gespräch ist für Menschen, die da sind.", "The talk is for people who are here."}, Text{"Warte bis nach dem ersten Tag.", "Wait until after the first day."})
	}
	if n.Day.IsZero() {
		soon := 1
		if n.Yearly {
			soon = 7
		}
		if n.Day, err = d.quietDay(p, d.By.ID, d.today().Add(soon), n.Yearly); err != nil {
			return Talk{}, err
		}
	}
	if err := d.sensible(n.Day, n.At); err != nil {
		return Talk{}, err
	}
	// They asked for one before: this is the day for it.
	if id, ok, err := one(d, text, `SELECT id FROM x_talks WHERE person = ? AND lead = ? AND by = person AND state = 'asked'`, p.ID, d.By.ID); err != nil {
		return Talk{}, err
	} else if ok && !n.Yearly {
		t, _, err := d.talk(id)
		if err != nil {
			return t, err
		}
		t.At, t.About = n.At, n.About
		if err := d.exec(`UPDATE x_talks SET about = ? WHERE id = ?`, t.About, t.ID); err != nil {
			return t, err
		}
		return t, d.step(&t, "set", n.Day)
	}
	return d.begin(Talk{Person: p.ID, Lead: d.By.ID, Yearly: n.Yearly, State: "set", Day: n.Day, At: n.At, About: n.About})
}

var errTalksOff = fault(409, "talks-off", Text{"Das jährliche Gespräch ist bei euch ausgeschaltet.", "The yearly talk is turned off here."}, Text{"So steht es in den Einstellungen.", "That is what the settings say."}, Text{"Reden könnt ihr trotzdem jederzeit. Wer sich um Personal kümmert, kann es wieder einschalten.", "You can talk at any time all the same. Who looks after people can turn it on again."}, "keepRules")

func (d *Do) sensible(day civil.Date, at int) error {
	if at < 0 || at >= 1440 || at > 0 && day == d.today() && at < d.minute() {
		return bad("at", Text{"Um wie viel Uhr?", "At what time?"}, Text{"Diese Uhrzeit gibt es nicht, oder sie ist heute schon vorbei.", "That time does not exist, or it has passed today."}, Text{"Nenn eine andere Uhrzeit oder nur den Tag.", "Name another time, or only the day."})
	}
	if day.Before(d.today()) || day.After(d.today().Add(366)) {
		return bad("day", Text{"An welchem Tag?", "On which day?"}, Text{"Der Tag muss vor euch liegen, höchstens ein Jahr.", "The day has to lie ahead, a year at most."}, Text{"Wähl einen Tag ab heute.", "Pick a day from today on."})
	}
	return nil
}

// AskForTalk says that somebody would like to talk with who leads them or who
// looks after people. No reason is asked.
func (d *Do) AskForTalk(with string) (Talk, error) {
	me, err := d.may("")
	if err != nil {
		return Talk{}, err
	}
	l, err := d.Talks(me.ID)
	if err != nil {
		return Talk{}, err
	}
	if with == "" && len(l.Ask) > 0 {
		with = l.Ask[0].ID
	}
	if !slices.ContainsFunc(l.Ask, func(w Whom) bool { return w.ID == with }) {
		return Talk{}, bad("whom", Text{"Mit wem möchtest du sprechen?", "Whom would you like to talk with?"}, Text{"Fragen kannst du, wer dich leitet und wer sich um Personal kümmert.", "You can ask who leads you and who looks after people."}, Text{"Nenn einen von ihnen.", "Name one of them."})
	}
	return d.begin(Talk{Person: me.ID, Lead: with, State: "asked"})
}

// MoveTalk sets the day, or another one, or another time. Either of the two
// may. What is not said stays.
func (d *Do) MoveTalk(id string, day civil.Date, at int) (Talk, error) {
	t, _, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if t.State != "asked" && t.State != "set" {
		return t, errTalked
	}
	if day.IsZero() {
		day = t.Day
	}
	if at != 0 {
		t.At = at
	}
	if err := d.sensible(day, t.At); err != nil {
		return t, err
	}
	return t, d.step(&t, "set", day)
}

var errTalked = fault(409, "talked", Text{"Das Gespräch war schon.", "The talk has been already."}, Text{"Hier steht, was ihr vereinbart habt.", "What you agreed on is written down."}, Text{"Möchtet ihr wieder reden, frag nach einem neuen.", "If you would like to talk again, ask for a new one."}, "askForOneOnOne")

func (d *Do) step(t *Talk, state string, day civil.Date) error {
	t.State, t.Day, t.Turn = state, day, false
	return d.exec(`UPDATE x_talks SET state = ?, day = ?, begins = ?, by = ?, at = ?, told = 0 WHERE id = ?`, t.State, t.Day, t.At, d.By.ID, d.stamp(), t.ID)
}

// DropTalk calls a talk off that has not been yet. What was written for it
// goes too; for a yearly one each keeps their own for the next. After that one
// the app leaves the two in peace for four weeks (round.talks) before it finds
// a day again; who takes back what they just did starts over at once.
func (d *Do) DropTalk(id string) (Talk, error) {
	t, _, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if t.State != "asked" && t.State != "set" {
		return t, errTalked
	}
	if t.State == "asked" && t.Turn {
		name := first(t.With(d.By.ID))
		return t, fault(409, "asked-for", Text{name + " wartet auf einen Tag.", name + " is waiting for a day."}, Text{"Wer um ein Gespräch bittet, bekommt eines.", "Who asks for a talk gets one."}, Text{"Schlag einen Tag vor, es darf auch ein späterer sein.", "Propose a day, a later one is fine too."}, "moveOneOnOne")
	}
	if t.Yearly {
		if err := d.exec(`INSERT OR REPLACE INTO x_ahead (person, by, well, change, next, shared, at) SELECT ?1, by, well, change, next, shared, ?3 FROM x_thoughts WHERE talk = ?2`, t.Person, t.ID, d.stamp()); err != nil {
			return t, err
		}
	}
	t.State = "gone"
	since, _ := time.Parse(time.RFC3339, t.at)
	if undone := t.by == d.By.ID && d.Now.Sub(since) < 10*time.Minute; undone || !t.Yearly {
		return t, d.exec(`DELETE FROM x_talks WHERE id = ?`, t.ID)
	}
	if err := d.exec(`DELETE FROM x_thoughts WHERE talk = ?`, t.ID); err != nil {
		return t, err
	}
	return t, d.exec(`UPDATE x_talks SET state = 'off', at = ? WHERE id = ?`, d.stamp(), t.ID)
}

// KeepThoughts keeps what somebody thinks about before a talk.
func (d *Do) KeepThoughts(id string, x Thoughts) (Talk, error) {
	t, _, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if t.State != "asked" && t.State != "set" {
		return t, errTalked
	}
	if err := x.tidy(); err != nil {
		return t, err
	}
	if x.Well+x.Change+x.Next == "" {
		err = d.exec(`DELETE FROM x_thoughts WHERE talk = ? AND by = ?`, t.ID, d.By.ID)
	} else {
		err = d.exec(`INSERT INTO x_thoughts (talk, by, well, change, next, shared) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (talk, by) DO UPDATE SET well = excluded.well, change = excluded.change, next = excluded.next, shared = excluded.shared`, t.ID, d.By.ID, x.Well, x.Change, x.Next, x.Shared)
	}
	if err != nil {
		return t, err
	}
	return d.OneTalk(id)
}

func (x *Thoughts) tidy() error {
	for _, s := range []*string{&x.Well, &x.Change, &x.Next} {
		if *s = strings.TrimSpace(*s); len(*s) > 4000 {
			return errMuch
		}
	}
	return nil
}

// ThinkAhead keeps what somebody thinks about for the yearly talk with a
// person. Is there one under way, it goes there; else it waits for the next one
// and nobody else hears of it.
func (d *Do) ThinkAhead(person string, x Thoughts) (Talk, error) {
	l, err := d.Talks(person)
	if err != nil {
		return Talk{}, err
	}
	mine := l.Person == d.By.ID
	if i := slices.IndexFunc(l.Now, func(t Talk) bool { return t.Yearly && t.State != "said" }); i >= 0 {
		return d.KeepThoughts(l.Now[i].ID, x)
	}
	p, err := d.person(l.Person)
	switch {
	case err != nil:
		return Talk{}, err
	case !d.yearlyOn():
		return Talk{}, errTalksOff
	case !mine && !d.talks(p) || l.With == "":
		return Talk{}, fault(403, "not-with-them", Text{"Dieses Gespräch führst nicht du.", "You do not have this talk."}, Text{"Einmal im Jahr spricht mit einem Menschen, wer ihn direkt leitet. Nur die beiden schreiben etwas dafür auf.", "Once a year, who leads somebody directly talks with them. Only the two write something down for it."}, Text{"Sprich mit der Leitung, wenn du etwas beitragen willst.", "Talk to who leads them if you want to add something."}, "")
	}
	if err := x.tidy(); err != nil {
		return Talk{}, err
	}
	t := Talk{Person: p.ID, Lead: cmp.Or(p.Lead, d.By.ID), Name: p.Name, LeadName: l.With, Yearly: true, State: "ahead", Day: l.Next, Points: []Point{}, Says: &Text{}}
	if x.Well+x.Change+x.Next == "" {
		return t, d.exec(`DELETE FROM x_ahead WHERE person = ? AND by = ?`, p.ID, d.By.ID)
	}
	t.Mine = &x
	with := first(t.With(d.By.ID))
	*t.Says = Text{"Das liest nur du, auch wenn der Tag feststeht.", "Only you read this, also once there is a day."}
	if x.Shared {
		*t.Says = Text{with + " kann es lesen, sobald der Tag feststeht. Bis dahin liest es nur du.", with + " can read it once there is a day. Until then only you do."}
	}
	if !t.Day.IsZero() && t.Day.After(d.today()) {
		*t.Says = also(Text{"Ich lege es zum nächsten jährlichen Gespräch, etwa " + monthOf(t.Day).DE + ".", "I put it with the next yearly talk, about " + monthOf(t.Day).EN + "."}, *t.Says)
	} else {
		*t.Says = also(Text{"Ich lege es zum nächsten jährlichen Gespräch.", "I put it with the next yearly talk."}, *t.Says)
	}
	return t, d.exec(`INSERT OR REPLACE INTO x_ahead (person, by, well, change, next, shared, at) VALUES (?, ?, ?, ?, ?, ?, ?)`, p.ID, d.By.ID, x.Well, x.Change, x.Next, x.Shared, d.stamp())
}

func monthOf(d civil.Date) Text {
	y := d.Time().Format(" 2006")
	return Text{"im " + monthName(d).DE + y, "in " + monthName(d).EN + y}
}

// yearlyOn says whether the company has the yearly talk.
func (d *Do) yearlyOn() bool {
	s, err := d.Settings()
	return err != nil || s.Talks
}

var errMuch = bad("much", Text{"Das ist sehr viel Text.", "That is a lot of text."}, Text{"Ein paar Sätze reichen, den Rest besprecht ihr.", "A few sentences do, the rest you talk about."}, Text{"Kürz es etwas.", "Shorten it a little."})

// KeepAgreements writes down what the two agreed on. It counts once the other
// one says yes to it; who changes something waits for the other's yes again.
// Where nothing was agreed there is nothing to say yes to.
func (d *Do) KeepAgreements(id string, l []Point) (Talk, error) {
	t, _, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if err := d.fillTalk(&t); err != nil {
		return t, err
	}
	if t.State == "done" && len(t.Points) > 0 {
		return t, fault(409, "agreed", Text{"Darauf habt ihr euch schon geeinigt.", "You have agreed on this already."}, Text{"Was beide bestätigt haben, ändert keiner allein.", "What both said yes to, nobody changes alone."}, Text{"Setzt euch noch einmal zusammen.", "Sit down together once more."}, "askForOneOnOne")
	}
	if len(l) > 12 {
		return t, errMuch
	}
	for i := range l {
		if l[i].Words = strings.TrimSpace(l[i].Words); l[i].Words == "" || !slices.Contains([]string{"person", "lead", "company"}, l[i].Who) {
			return t, bad("point", Text{"Bei einem Punkt fehlt noch etwas.", "One point is not complete yet."}, Text{"Jeder Punkt sagt, was geschieht und wer es macht.", "Every point says what is to happen and who does it."}, Text{"Ergänz ihn oder nimm ihn weg.", "Complete it or take it out."})
		}
		if len(l[i].Words) > 1000 {
			return t, errMuch
		}
	}
	day, state := t.Day, "said"
	if day.IsZero() || day.After(d.today()) {
		day, t.At = d.today(), 0 // they met sooner
	}
	if len(l) == 0 {
		state = "done"
	}
	if err := d.exec(`DELETE FROM x_agreements WHERE talk = ?`, t.ID); err != nil {
		return t, err
	}
	for _, p := range l {
		if err := d.exec(`INSERT INTO x_agreements (id, talk, words, who, day) VALUES (?, ?, ?, ?, ?)`, newID("g"), t.ID, p.Words, p.Who, p.Day); err != nil {
			return t, err
		}
	}
	planned, set := t.Day, t.State == "set"
	if err := d.step(&t, state, day); err != nil {
		return t, err
	}
	other := first(t.With(d.By.ID))
	says := Text{other + " bekommt eine Mail und liest es. Es gilt, sobald " + other + " Ja sagt.", other + " gets a mail and reads it. It counts as soon as " + other + " says yes."}
	if state == "done" {
		says = Text{other + " bekommt eine Mail und kann noch etwas ergänzen.", other + " gets a mail and can still add something."}
	}
	if set && planned.After(day) {
		at := OnDay(planned)
		says = also(Text{"Damit habt ihr heute gesprochen, und der Termin " + at.DE + " entfällt.", "So you talked today, and the talk " + at.EN + " is off."}, says)
	}
	t.Says = &says
	return t, d.fillTalk(&t)
}

// ConfirmAgreements is the other one's yes: from now on it counts.
func (d *Do) ConfirmAgreements(id string) (Talk, error) {
	t, _, err := d.talk(id)
	if err != nil {
		return t, err
	}
	if t.State != "said" || !t.Turn {
		return t, fault(409, "not-your-turn", Text{"Hier gibt es für dich nichts zu bestätigen.", "There is nothing for you to say yes to here."}, Text{"Ja sagt immer, wer es nicht aufgeschrieben hat.", "The yes comes from the one who did not write it down."}, Text{"Warte kurz auf " + first(t.With(d.By.ID)) + ".", "Wait a moment for " + first(t.With(d.By.ID)) + "."}, "")
	}
	if err := d.step(&t, "done", t.Day); err != nil {
		return t, err
	}
	return t, d.fillTalk(&t)
}

// TickAgreement says that something agreed on is done, or not after all. Each
// of the two may, and for the company who looks after people.
func (d *Do) TickAgreement(id string, done bool) (Point, error) {
	of, ok, err := one(d, text, `SELECT talk FROM x_agreements WHERE id = ?`, id)
	if err != nil {
		return Point{}, err
	}
	gone := notFound("Diesen Punkt", "This point")
	if !ok {
		return Point{}, gone
	}
	t, _, err := one(d, scanTalk, `SELECT `+talkCols+` FROM x_talks t WHERE t.id = ?`, of)
	if err != nil {
		return Point{}, err
	}
	p, err := d.person(t.Person)
	if err != nil {
		return Point{}, err
	}
	x, _, err := one(d, scanPoint, `SELECT `+pointCols+` FROM x_agreements a WHERE a.id = ?`, id)
	if err != nil {
		return x, err
	}
	if t.State != "done" || !d.between(t, p) && !(t.Yearly && d.talks(p)) && !(x.Who == "company" && d.By.HR) {
		return Point{}, gone
	}
	if x.Done = (civil.Date{}); done {
		x.Done = d.today()
	}
	return x, d.exec(`UPDATE x_agreements SET done = ? WHERE id = ?`, x.Done, x.ID)
}

// quietDay is the first day from one on that suits two people: both work and
// neither is away, in the middle of the week if that works out within three
// weeks. A yearly talk gets a week without another one of the same lead.
func (d *Do) quietDay(p Person, lead string, from civil.Date, alone bool) (civil.Date, error) {
	l, err := d.person(lead)
	if err != nil {
		return civil.Date{}, err
	}
	span := civil.Span{From: from, To: from.Add(70)}
	away, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person IN (?, ?) AND state IN ('yes', 'asked') AND first <= ? AND (last = '' OR last >= ?)`, p.ID, l.ID, span.To, span.From)
	if err != nil {
		return civil.Date{}, err
	}
	busy, err := list(d, text, `SELECT day FROM x_talks WHERE lead = ? AND yearly = 1 AND state = 'set'`, l.ID)
	if err != nil {
		return civil.Date{}, err
	}
	of := [2]calendar{}
	for i, x := range []Person{p, l} {
		if of[i], err = d.calendar(x); err != nil {
			return civil.Date{}, err
		}
	}
	fits := func(day civil.Date) bool {
		for _, a := range away {
			if a.span(day).Has(day) {
				return false
			}
		}
		for _, b := range busy {
			if alone && civil.Must(b).Monday() == day.Monday() {
				return false
			}
		}
		for _, c := range of {
			if wd := day.Weekday(); len(c.terms) == 0 && (wd == 0 || wd == 6) || len(c.terms) > 0 && c.job.WorkDays(c.state, civil.Span{From: day, To: day}, c.free) < 1 {
				return false
			}
		}
		return true
	}
	for day := range (civil.Span{From: from, To: from.Add(20)}).Each {
		if wd := day.Weekday(); wd >= 2 && wd <= 4 && fits(day) {
			return day, nil
		}
	}
	for day := range span.Each {
		if fits(day) {
			return day, nil
		}
	}
	return civil.Date{}, fault(409, "no-day", Text{"Einen Tag für euch beide finde ich gerade nicht.", "I cannot find a day for both of you right now."}, Text{"In den nächsten zehn Wochen ist immer einer von euch nicht da.", "One of you is away on every day of the next ten weeks."}, Text{"Wähl selbst einen Tag.", "Pick a day yourself."}, "proposeOneOnOne")
}

// OnDay is a day with its name: on Wednesday, 13 January.
func OnDay(d civil.Date) Text {
	return Text{fmt.Sprintf("am %s, %d. %s", daysDE[d.Weekday()], d.Day(), monthName(d).DE), "on " + d.Time().Format("Monday, 2 January")}
}

// When is the day of a talk, with the time if there is one.
func (t Talk) When() Text {
	at := OnDay(t.Day)
	if t.At > 0 {
		at = Text{at.DE + " um " + hhmm(t.At) + " Uhr", at.EN + " at " + hhmm(t.At)}
	}
	return at
}

// LetterTo is a mail to one of the two about their talk.
func (d *Do) LetterTo(id string, t Talk, subject, body Text) (Letter, error) {
	to, err := d.person(id)
	hello := first(to.Name)
	l := Letter{To: to, Between: true, Subject: subject, Page: "/oneonone/" + t.ID, Button: Text{"Ansehen", "Have a look"},
		Body: Text{"Hallo " + hello + ",\n\n" + body.DE, "Hello " + hello + ",\n\n" + body.EN}}
	if t.State == "asked" || t.State == "gone" {
		l.Page = "/"
	}
	return l, err
}

// TalkFact is something both know, laid out for the talk.
type TalkFact struct {
	Kind string     `json:"kind" jsonschema:"agreed, hours, pay, account, leave, proof, wish, course"`
	Big  Text       `json:"big"`
	Text Text       `json:"text"`
	Done civil.Date `json:"done,omitzero" jsonschema:"agreed: the day it was done"`
	Day  civil.Date `json:"day,omitzero"`
}

// facts are what both know, by the program and the same for both: nothing the
// lead could not see anyway, no sick day, no opinion, nobody else. Pay is in it
// only where who looks after people has the talk, for no one else sees it. Who
// leads them no more reads none.
func (d *Do) facts(t Talk, p Person, people []Person) ([]TalkFact, error) {
	as, out := *d, []TalkFact{}
	// Where nobody is named, the platform's admins look after people.
	as.By = Actor{ID: t.Lead, HR: p.Lead == "" && (len(people) == 0 || slices.ContainsFunc(people, func(x Person) bool { return x.ID == t.Lead }))}
	if !as.talks(p) {
		return out, nil
	}
	before, had, err := one(d, scanTalk, `SELECT `+talkCols+` FROM x_talks t WHERE t.person = ? AND t.yearly = 1 AND t.state = 'done' ORDER BY t.day DESC LIMIT 1`, p.ID)
	if err != nil {
		return out, err
	}
	since := d.today().AddMonths(-12)
	if had {
		since = before.Day
		l, err := list(d, scanPoint, `SELECT `+pointCols+` FROM x_agreements a WHERE a.talk = ? AND (? OR a.done = '') ORDER BY a.rid`, before.ID, before.Lead == t.Lead)
		if err != nil {
			return out, err
		}
		for _, x := range l {
			who := map[string]Text{"person": {first(t.Name), first(t.Name)}, "lead": {first(t.LeadName), first(t.LeadName)}, "company": {"Die Firma", "The company"}}[x.Who]
			f := TalkFact{Kind: "agreed", Big: Text{x.Words, x.Words}, Text: who, Done: x.Done, Day: x.Day}
			out = append(out, f)
		}
	}
	f, err := as.File(p.ID)
	if err != nil {
		return out, err
	}
	for i, x := range f.Terms {
		if i == 0 || x.Since.Before(since) || x.Since.After(d.today()) {
			continue
		}
		was, at := f.Terms[i-1], monthName(x.Since)
		if a, b := was.Week.Weekly(), x.Week.Weekly(); a != b {
			out = append(out, TalkFact{Kind: "hours", Big: Text{hours(b).DE, hours(b).EN}, Text: Text{"in der Woche seit " + at.DE + ", vorher " + decimal(float64(a)/60), "a week since " + at.EN + ", " + point(float64(a)/60) + " before"}})
		}
		if x.Pay != was.Pay && was.Pay > 0 && x.PayPer == was.PayPer {
			out = append(out, TalkFact{Kind: "pay", Big: Text{euro(x.Pay), euro(x.Pay)}, Text: Text{"seit " + at.DE + ", vorher " + euro(was.Pay), "since " + at.EN + ", " + euro(was.Pay) + " before"}})
		}
	}
	if y := f.Leave; !y.Unsure && y.Days > 0 {
		n := daysText(max(0, y.Left))
		if y.Left == 1 {
			n = Text{"1 Tag", "1 day"}
		}
		out = append(out, TalkFact{Kind: "leave", Big: n, Text: Text{fmt.Sprintf("Urlaub sind %d noch frei", y.Year), fmt.Sprintf("of leave still free in %d", y.Year)}})
	}
	a, err := as.HoursAccount(p.ID)
	if err != nil {
		return out, err
	}
	if n := inHours(a.Balance); !a.Hourly && !a.Since.IsZero() && a.Balance != 0 {
		out = append(out, TalkFact{Kind: "account", Big: n, Text: Text{"auf dem Zeitkonto", "on the time account"}})
	}
	h, err := as.shelf(p.ID)
	if err != nil {
		return out, err
	}
	for _, n := range h.shown(p) {
		if _, ok := mayText[n.Topic]; ok && !n.Until.IsZero() && n.Until.Before(d.today().AddMonths(6)) {
			out = append(out, TalkFact{Kind: "proof", Big: n.Title, Text: Text{"läuft am " + long(n.Until).DE + " ab", "runs out on " + long(n.Until).EN}, Day: n.Until})
		}
	}
	w, err := as.wishesOf(p, false)
	if err != nil {
		return out, err
	}
	stands := map[string]Text{"asked": {"wartet auf eine Antwort", "waits for an answer"}, "yes": {"zugesagt", "agreed"}, "no": {"ging nicht", "did not work"}}
	for _, x := range w {
		if !d.date(x.Asked).Before(since) {
			out = append(out, TalkFact{Kind: "wish", Big: x.Says, Text: Text{"gewünscht im " + monthName(d.date(x.Asked)).DE + ", " + stands[x.State].DE, "asked for in " + monthName(d.date(x.Asked)).EN + ", " + stands[x.State].EN}})
		}
	}
	for _, x := range f.Absences {
		if x.Kind == "education" && x.State == "yes" && !x.First.Before(since) && !x.First.After(d.today()) {
			big := Text{"Ein Kurs", "A course"}
			if x.Course != nil && x.Course.Title != "" {
				big = Text{x.Course.Title, x.Course.Title}
			}
			out = append(out, TalkFact{Kind: "course", Big: big, Text: Text{"besucht im " + monthName(x.First).DE, "attended in " + monthName(x.First).EN}})
		}
	}
	return out, nil
}
