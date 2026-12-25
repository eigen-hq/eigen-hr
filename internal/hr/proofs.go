package hr

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Watch is what the company does and which proofs the app looks after for it.
// Nobody chose anything yet while Since is empty.
type Watch struct {
	Trades []string   `json:"trades" jsonschema:"what the company does"`
	Proofs []string   `json:"proofs" jsonschema:"the kinds of proof the app asks people for"`
	NoFood []string   `json:"noFood" jsonschema:"teams that do not work with open food"`
	Since  civil.Date `json:"since,omitzero" jsonschema:"since when; empty: nobody has said what the company does"`
	Seen   []string   `json:"seen,omitempty"` // headcounts somebody read about
}

func (d *Do) watch() (w Watch, err error) {
	_, _, err = one(d, func(r scanner) (struct{}, error) { return struct{}{}, r.Scan(js[Watch]{&w}) }, `SELECT value FROM settings WHERE key = 'proofs'`)
	return w, err
}

func (d *Do) keepWatch(w Watch) error {
	return d.exec(`INSERT INTO settings (key, value) VALUES ('proofs', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, asJSON(w))
}

// Proof is something a person showed, or said about it.
type Proof struct {
	ID     string     `json:"id"`
	Person string     `json:"person"`
	Kind   string     `json:"kind"`
	Title  string     `json:"title,omitempty"`
	Issued civil.Date `json:"issued,omitzero"`
	Until  civil.Date `json:"until,omitzero" jsonschema:"the last day it holds; empty: for good"`
	File   string     `json:"file,omitempty"`
	State  string     `json:"state" jsonschema:"kept; none: they need none; lost: they have none to show"`
	By     string     `json:"-"`
	At     string     `json:"at"`
	Over   bool       `json:"over,omitempty" jsonschema:"a newer one took its place"`
}

const proofCols = `id, person, kind, title, issued, until, file, state, by, at, over`

func scanProof(r scanner) (p Proof, err error) {
	return p, r.Scan(&p.ID, &p.Person, &p.Kind, &p.Title, &p.Issued, &p.Until, &p.File, &p.State, &p.By, &p.At, &p.Over)
}

// name is what the proof is called.
func (p Proof) name() Text {
	if p.Title != "" {
		return Text{p.Title, p.Title}
	}
	return proofText[p.Kind].Name
}

// Duty is something a person has to show, read or hear, and where it stands.
type Duty struct {
	Topic string     `json:"topic" jsonschema:"the kind of proof, or the briefing's id"`
	Sort  string     `json:"sort" jsonschema:"proof, read (a text to confirm) or held (a briefing in person)"`
	Title Text       `json:"title"`
	State string     `json:"state" jsonschema:"ok; soon: it runs out or is due again; open: asked for, there is still time; late; said: a briefing was held and the person's yes is missing"`
	Until civil.Date `json:"until,omitzero" jsonschema:"when it runs out or comes back"`
	Due   civil.Date `json:"due,omitzero" jsonschema:"when it is to be there"`
	On    civil.Date `json:"on,omitzero" jsonschema:"the day it was given, read or held"`
	File  string     `json:"file,omitempty"`
	ID    string     `json:"id,omitempty" jsonschema:"the proof's own id"`
	Lost  bool       `json:"lost,omitempty" jsonschema:"they say they have none to show"`
	Asks  string     `json:"asks,omitempty" jsonschema:"a question they have about it"`
	Paper bool       `json:"paper,omitempty" jsonschema:"signed on paper"`
	Seen  bool       `json:"seen,omitempty" jsonschema:"somebody looks at the original; a picture does not do"`
	Key   string     `json:"key,omitempty"`
	named bool       // somebody named the day
}

// due says whether a person has to do something about it.
func (n Duty) due() bool { return n.State != "ok" }

// shelf is everything about proofs and briefings, read at once: the page, the
// waits and the round look at many people, and none of them asks one by one.
type shelf struct {
	day    civil.Date
	watch  Watch
	people []Person // who works here, or starts within two weeks
	names  map[string]string
	above  map[string]string // who leads whom, people who left included
	kinds  map[string]string // what kind of job everyone has
	away   map[string]bool
	proofs map[string][]Proof // by person, the ones that hold
	briefs []Briefing
	said   map[string]Confirm // by briefing and person, the latest
}

// shelf reads it for everyone, or for one person.
func (d *Do) shelf(only string) (*shelf, error) {
	s := &shelf{day: d.today(), names: map[string]string{}, above: map[string]string{}, kinds: map[string]string{}, away: map[string]bool{}, proofs: map[string][]Proof{}, said: map[string]Confirm{}}
	var err error
	if s.watch, err = d.watch(); err != nil {
		return nil, err
	}
	if s.people, err = list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE (? = '' OR id = ?) AND start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, only, only, s.day.Add(14), s.day); err != nil {
		return nil, err
	}
	for _, p := range s.people {
		s.names[p.ID] = p.Name
	}
	leads, err := list(d, func(r scanner) (x [2]string, err error) { return x, r.Scan(&x[0], &x[1]) }, `SELECT id, lead FROM people WHERE lead <> ''`)
	if err != nil {
		return nil, err
	}
	for _, x := range leads {
		s.above[x[0]] = x[1]
	}
	kinds, err := list(d, func(r scanner) (x [2]string, err error) { return x, r.Scan(&x[0], &x[1]) }, `SELECT person, kind FROM terms WHERE since <= ? OR rid IN (SELECT min(rid) FROM terms GROUP BY person) ORDER BY since`, s.day)
	if err != nil {
		return nil, err
	}
	for _, x := range kinds {
		s.kinds[x[0]] = x[1]
	}
	away, err := list(d, text, `SELECT person FROM absences WHERE state = 'yes' AND first <= ? AND (last = '' OR last >= ?)`, s.day, s.day)
	if err != nil {
		return nil, err
	}
	for _, id := range away {
		s.away[id] = true
	}
	all, err := list(d, scanProof, `SELECT `+proofCols+` FROM proofs WHERE over = 0 AND (? = '' OR person = ?) ORDER BY rid`, only, only)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		s.proofs[p.Person] = append(s.proofs[p.Person], p)
	}
	if s.briefs, err = list(d, scanBriefing, `SELECT `+briefingCols+` FROM briefings WHERE ended = '' ORDER BY rid`); err != nil {
		return nil, err
	}
	said, err := list(d, scanConfirm, `SELECT `+confirmCols+` FROM confirms WHERE rid IN (SELECT max(rid) FROM confirms WHERE ? = '' OR person = ? GROUP BY briefing, person)`, only, only)
	for _, c := range said {
		s.said[c.Briefing+" "+c.Person] = c
	}
	return s, err
}

// leads says whether who leads p, or anyone above them. It is Do.leads without
// asking the database for each of them.
func (s *shelf) leads(who string, p Person) bool {
	at := p.Lead
	for range len(s.above) {
		if at == "" || at == who {
			break
		}
		at = s.above[at]
	}
	return at != "" && at == who
}

// light is the work that begins without the doctor's paper under 18: a little
// of it, or an internship (section 32 (2) JArbSchG).
var light = []string{"mini", "intern"}

// asks says whether someone has to show a kind of proof they have not shown,
// and by when: before the first day, or two weeks after the company began to
// look after it.
func (s *shelf) asks(p Person, k law.Proof) (civil.Date, bool) {
	if !slices.Contains(s.watch.Proofs, k.Key) {
		return civil.Date{}, false
	}
	fresh := !p.Start.Before(s.watch.Since)
	due := civil.Max(p.Start, s.watch.Since.Add(14))
	if fresh {
		due = p.Start
	}
	switch k.Key {
	case "hygiene":
		return due, !slices.Contains(s.watch.NoFood, p.Team)
	case "measles":
		return due, p.Born.IsZero() || p.Born.Year() > 1970
	case "right":
		// Everyone who is new hears the same question. Whoever was here before
		// was asked back then: nobody is picked out for how they look.
		return due, fresh
	case "youth":
		return due, !p.Born.IsZero() && law.Age(p.Born, civil.Max(p.Start, s.day)) < 18 && !slices.Contains(light, s.kinds[p.ID])
	}
	return due, false
}

// shown is where the proofs of someone stand.
func (s *shelf) shown(p Person) []Duty {
	out := []Duty{}
	for _, k := range law.Proofs {
		has := false
		for _, x := range s.proofs[p.ID] {
			if x.Kind != k.Key {
				continue
			}
			has = true
			n := Duty{Topic: k.Key, Sort: "proof", Title: x.name(), State: "ok", Until: x.Until, On: x.Issued, File: x.File, ID: x.ID, Seen: k.Seen}
			switch {
			case x.State == "none":
				continue
			case x.State == "lost":
				n.Lost, n.State = true, "late"
			case x.Until.IsZero():
			case x.Until.Before(s.day):
				n.State, n.Due = "late", x.Until
			case x.Until.Add(-k.Ahead).Before(s.day.Add(1)):
				n.State, n.Due = "soon", x.Until
			}
			out = append(out, n)
		}
		if due, ok := s.asks(p, k); ok && !has {
			n := Duty{Topic: k.Key, Sort: "proof", Title: proofText[k.Key].Name, State: "open", Due: due, Seen: k.Seen}
			if due.Before(s.day) {
				n.State = "late"
			}
			out = append(out, n)
		}
	}
	return out
}

// stuck says whether who looks after people has to step in: the person is
// asked first, and they hear of it only when time runs out.
func (s *shelf) stuck(n Duty) bool {
	return n.Sort == "proof" && !n.Seen && (n.State == "late" || n.State == "soon" && n.Until.Sub(s.day) <= 14)
}

// Holding is what the file of a person shows of all this.
type Holding struct {
	Proofs []Duty  `json:"proofs,omitempty" jsonschema:"left out: none, unless hidden says otherwise"`
	Hidden Text    `json:"hidden,omitzero" jsonschema:"what this answer leaves out because it is not the asker's to see: say so, and never take it for zero or missing"`
	Briefs []Duty  `json:"briefs"`
	Things []Thing `json:"things"`
	May    []Text  `json:"may" jsonschema:"what they may do, for who leads them: drive, lift with the forklift, first aid"`
	Used   bool    `json:"used" jsonschema:"the company uses proofs, briefings or hands things out"`
}

// Holding is one person's part. Who leads them sees what they may do, what
// they were told and what they were handed, not the papers behind it.
func (d *Do) Holding(id string) (Holding, error) {
	out := Holding{Briefs: []Duty{}, Things: []Thing{}, May: []Text{}}
	p, err := d.may(id)
	if err != nil {
		return out, err
	}
	s, err := d.shelf(p.ID)
	if err != nil {
		return out, err
	}
	shown, told := s.shown(p), s.told(p)
	left := p.Stage(d.today()) == "left"
	if left { // nothing is asked of them any more, what is there stays to be seen
		past := func(n Duty) bool { return n.ID == "" && n.On.IsZero() }
		shown, told = slices.DeleteFunc(shown, past), slices.DeleteFunc(told, past)
	}
	if d.By.HR || p.ID == d.By.ID {
		out.Proofs = shown
	} else {
		out.Hidden = onlyFor(p, Text{"Welche Nachweise da sind und welche fehlen", "Which proofs are there and which are missing"})
	}
	for _, n := range shown {
		if m, ok := mayText[n.Topic]; ok && n.State != "late" {
			out.May = append(out.May, m)
		}
	}
	out.Briefs = told
	if out.Things, err = list(d, scanThing, `SELECT `+thingCols+` FROM things WHERE person = ? ORDER BY back <> '', rid`, p.ID); err != nil {
		return out, err
	}
	out.Used = !left && (!s.watch.Since.IsZero() || len(s.briefs) > 0) || len(shown)+len(told)+len(out.Things) > 0
	return out, nil
}

// Topic is one kind of proof or one briefing across everyone.
type Topic struct {
	ID    string `json:"id"`
	Sort  string `json:"sort"`
	Title Text   `json:"title"`
	Why   Text   `json:"why"`
	Every int    `json:"every,omitempty" jsonschema:"months until it comes back"`
	By    string `json:"by,omitempty" jsonschema:"who gave it"`
	Mine  bool   `json:"mine,omitempty" jsonschema:"the asker may change it"`
	Seen  bool   `json:"seen,omitempty" jsonschema:"the original has to be shown to someone"`
	Quiet bool   `json:"quiet,omitempty" jsonschema:"about health or where someone is from: for who looks after people alone, and not on a list for an inspector by itself"`
	Open  int    `json:"open" jsonschema:"for how many people something is to do"`
	// People are the ones it is for, the pressing ones first.
	People []Mark `json:"people"`
}

// Mark is one person in a topic.
type Mark struct {
	Person string     `json:"person"`
	Name   string     `json:"name"`
	Starts civil.Date `json:"starts,omitzero" jsonschema:"their first day, while it is still to come"`
	Bare   bool       `json:"noAccount,omitempty" jsonschema:"they have no account, so they sign on paper"`
	Duty
}

func (s *shelf) mark(p Person, n Duty) Mark {
	m := Mark{Person: p.ID, Name: p.Name, Bare: p.Sub == "", Duty: n}
	if p.Start.After(s.day) {
		m.Starts = p.Start
	}
	return m
}

// byState puts first who it waits for most.
func byState(l []Mark) {
	rank := []string{"late", "soon", "open", "said", "ok"}
	slices.SortStableFunc(l, func(a, b Mark) int { return slices.Index(rank, a.State) - slices.Index(rank, b.State) })
}

// Overview is the page of proofs.
type Overview struct {
	Company string  `json:"company" jsonschema:"whose list it is"`
	Watch   Watch   `json:"watch"`
	AtOnce  bool    `json:"atOnce" jsonschema:"new people are registered before their first hour, contracts are on paper, hours are noted within seven days"`
	Topics  []Topic `json:"topics"`
	Hidden  Text    `json:"hidden,omitzero" jsonschema:"what this answer leaves out because it is not the asker's to see: say so, and never take it for zero or missing"`
	Things  []Kept  `json:"things" jsonschema:"what people have been handed and still have"`
	// Ends is what runs out by itself, about the job as well as the papers.
	Ends []Ending `json:"ends" jsonschema:"what runs out within a year, the soonest first: trial periods, fixed terms, last days and, for who looks after people, permits, licences and courses. A day that is over is overdue"`
}

// Ending is something that runs out for somebody.
type Ending struct {
	Kind   string     `json:"kind" jsonschema:"trial, term, job (the last day) or proof"`
	Title  Text       `json:"title"`
	Person string     `json:"person"`
	Name   string     `json:"name"`
	Day    civil.Date `json:"day"`
}

var endText = map[string]Text{"trial": {"Probezeit", "Trial period"}, "term": {"Befristeter Vertrag", "Fixed term"}, "training": {"Ausbildung", "Apprenticeship"}, "job": {"Letzter Tag", "Last day"}}

// endings is everything that runs out within a year. A lead gets what the
// files of their people show them, not the papers.
func (d *Do) endings(s *shelf) ([]Ending, error) {
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, s.day)
	if err != nil {
		return nil, err
	}
	past, err := list(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE ? OR `+untold+` ORDER BY since`, d.By.HR)
	if err != nil {
		return nil, err
	}
	out := []Ending{}
	for _, p := range people {
		if !d.By.HR && !s.leads(d.By.ID, p) {
			continue
		}
		l := []Terms{}
		for _, t := range past {
			if t.Person == p.ID {
				l = append(l, t)
			}
		}
		for _, e := range endsOf(p, l, s.day) {
			title := endText[e.Kind]
			if e.Kind == "term" && l[len(l)-1].Kind == "trainee" {
				title = endText["training"]
			}
			out = append(out, Ending{e.Kind, title, p.ID, p.Name, e.Day})
		}
		if !d.By.HR {
			continue
		}
		for _, n := range s.shown(p) {
			if !n.Until.IsZero() && (p.End.IsZero() || n.Until.Before(p.End)) {
				out = append(out, Ending{"proof", n.Title, p.ID, p.Name, n.Until})
			}
		}
	}
	out = slices.DeleteFunc(out, func(e Ending) bool { return e.Day.After(s.day.AddMonths(12)) })
	slices.SortStableFunc(out, func(a, b Ending) int { return a.Day.Sub(b.Day) })
	return out, nil
}

// Kept is what one person has been handed.
type Kept struct {
	Person string  `json:"person"`
	Name   string  `json:"name"`
	Things []Thing `json:"things"`
}

// ShowsProofs says whether the page belongs into the asker's way: not for a
// company that uses nothing of it and said so, nor for a lead before that.
func (d *Do) ShowsProofs() (bool, error) {
	lead, err := d.IsLead()
	if err != nil || !d.By.HR && !lead {
		return false, err
	}
	w, err := d.watch()
	if err != nil || len(w.Proofs) > 0 || d.By.HR && w.Since.IsZero() {
		return err == nil, err
	}
	n, _, err := one(d, count, `SELECT (SELECT count(*) FROM briefings WHERE ended = '') + (SELECT count(*) FROM proofs) + (SELECT count(*) FROM things)`)
	return n > 0, err
}

// Proofs is where everything stands: for who looks after people about
// everyone, for who leads a team about their own people, and there only what
// they may do, not a paper and not a day.
func (d *Do) Proofs() (Overview, error) {
	out := Overview{Topics: []Topic{}, Things: []Kept{}}
	lead, err := d.IsLead()
	if err != nil {
		return out, err
	}
	if !d.By.HR && !lead {
		return out, errNotYours
	}
	s, err := d.shelf("")
	if err != nil {
		return out, err
	}
	rules, err := d.Settings()
	if err != nil {
		return out, err
	}
	out.Company, out.Watch, out.AtOnce = rules.Company, s.watch, rules.AtOnce
	if !d.By.HR {
		var de, en []string
		for _, k := range s.watch.Proofs { // what the company watches, not who has it
			if _, may := mayText[k]; !may && !law.ProofOf(k).Quiet {
				de, en = append(de, proofText[k].Name.DE), append(en, proofText[k].Name.EN)
			}
		}
		if len(de) > 0 {
			out.Hidden = Text{"Nicht dabei: " + strings.Join(de, ", ") + ". Ob das da ist oder fehlt, sehen nur die Leute selbst und wer sich um Personal kümmert.",
				"Left out: " + strings.Join(en, ", ") + ". Whether that is there or missing is seen only by the people themselves and by who looks after people."}
		}
	}
	at := map[string]int{}
	add := func(p Person, n Duty, t Topic) {
		key := t.ID + "\x00" + n.Title.DE
		i, ok := at[key]
		if !ok {
			i = len(out.Topics)
			at[key], out.Topics = i, append(out.Topics, t)
		}
		out.Topics[i].People = append(out.Topics[i].People, s.mark(p, n))
		// A lead looks at licences; the other papers are not theirs to chase.
		if n.due() && (d.By.HR || n.Sort != "proof" || n.Seen) {
			out.Topics[i].Open++
		}
	}
	for _, p := range s.people {
		if !d.By.HR && !s.leads(d.By.ID, p) {
			continue
		}
		for _, n := range s.shown(p) {
			k := law.ProofOf(n.Topic)
			t := Topic{ID: n.Topic, Sort: "proof", Title: n.Title, Why: proofText[n.Topic].Why, Every: k.Months, Seen: k.Seen, Quiet: k.Quiet, Mine: d.By.HR || k.Seen}
			if !d.By.HR {
				may, ok := mayText[n.Topic]
				if !ok {
					continue
				}
				n = Duty{Topic: n.Topic, Sort: n.Sort, Title: may, State: n.State, Seen: n.Seen}
				if n.State == "soon" && !n.Seen { // only a licence is theirs to look at
					n.State = "ok"
				}
				t.Title = may
			}
			add(p, n, t)
		}
		for _, n := range s.told(p) {
			b := s.briefs[slices.IndexFunc(s.briefs, func(b Briefing) bool { return b.ID == n.Topic })]
			add(p, n, Topic{ID: b.ID, Sort: n.Sort, Title: n.Title, Why: briefWhy(b), Every: b.Every, By: d.Name(b.By), Mine: d.By.HR || b.By == d.By.ID})
		}
	}
	for i := range out.Topics {
		byState(out.Topics[i].People)
	}
	slices.SortStableFunc(out.Topics, func(a, b Topic) int { return cmp.Compare(min(b.Open, 1), min(a.Open, 1)) })
	if out.Ends, err = d.endings(s); err != nil {
		return out, err
	}
	out.Things, err = d.handed(s)
	return out, err
}

// KeepProof enters what someone showed: they do it themselves, or who looks
// after people does. An original that has to be shown is entered by who looked
// at it, never by the person.
func (d *Do) KeepProof(x Proof) (Proof, error) {
	p, err := d.may(x.Person)
	if err != nil {
		return x, err
	}
	k := law.ProofOf(x.Kind)
	own := p.ID == d.By.ID && !d.By.HR
	if k.Seen && own {
		return x, errShow
	}
	if _, ok := proofText[x.Kind]; !ok {
		x.Kind = "own"
	}
	switch {
	case !k.Seen && !own && !d.By.HR:
		return x, errNotYours
	case x.State == "none" && own && k.Key != "right":
		return x, errNotYours // whether someone needs one is not theirs to say, but whether they need a permit is
	}
	if err := d.elsewhere(p, x.Kind); err != nil {
		return x, err
	}
	if x.Title = strings.TrimSpace(x.Title); x.Title == "" && (x.Kind == "own" || x.Kind == "training") {
		return x, bad("no-title", Text{"Was ist das für ein Nachweis?", "What is it a proof of?"}, Text{"Unter dem Namen findet man ihn wieder.", "It is found by its name."}, Text{"Gib ihm einen kurzen Namen, zum Beispiel Kranschein.", "Give it a short name, such as crane licence."})
	}
	if x.Kind != "own" && x.Kind != "training" {
		x.Title = ""
	}
	x.ID, x.Person, x.By, x.At, x.State, x.Over = newID("pr"), p.ID, d.By.ID, d.stamp(), cmp.Or(x.State, "kept"), false
	if x.State != "kept" {
		x.Issued, x.Until, x.File = civil.Date{}, civil.Date{}, ""
	} else if err := d.checkProof(p, k, &x); err != nil {
		return x, err
	}
	if err := d.exec(`UPDATE proofs SET over = 1 WHERE person = ? AND kind = ? AND title = ? AND over = 0`, x.Person, x.Kind, x.Title); err != nil {
		return x, err
	}
	if err := d.keepFile(x.File); err != nil {
		return x, err
	}
	return x, d.exec(`INSERT INTO proofs (`+proofCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`, x.ID, x.Person, x.Kind, x.Title, x.Issued, x.Until, x.File, x.State, x.By, x.At)
}

// elsewhere refuses a proof of somebody who has left, and names who has one of the kind that runs out: that is who is
// meant when a name was mixed up.
func (d *Do) elsewhere(p Person, kind string) error {
	if p.Stage(d.today()) != "left" {
		return nil
	}
	next := Text{}
	if d.By.HR {
		l, err := list(d, func(r scanner) (x [2]string, err error) { return x, r.Scan(&x[0], &x[1]) }, `SELECT people.name, min(proofs.until) FROM proofs JOIN people ON people.id = proofs.person
			WHERE proofs.kind = ? AND proofs.over = 0 AND proofs.state = 'kept' AND proofs.until <> '' AND proofs.until <= ? AND (people.end = '' OR people.end >= ?) GROUP BY people.id ORDER BY 2 LIMIT 3`, kind, d.today().Add(180), d.today())
		if err != nil {
			return err
		}
		if len(l) > 0 {
			var who []string
			for _, x := range l {
				who = append(who, x[0])
			}
			until := long(civil.Must(l[0][1]))
			next = Text{"Meinst du " + and(who, "oder") + "? Dort läuft so ein Nachweis bald ab.", "Do you mean " + and(who, "or") + "? They have one that runs out soon."}
			if len(l) == 1 {
				next = Text{"Meinst du " + who[0] + "? Dort läuft so ein Nachweis am " + until.DE + " ab.", "Do you mean " + who[0] + "? Theirs runs out on " + until.EN + "."}
			}
		}
	}
	return d.leftBy(p, d.today(), next, "")
}

// checkProof looks at the days on a proof and works out its end where the law
// says how long it holds.
func (d *Do) checkProof(p Person, k law.Proof, x *Proof) error {
	today := d.today()
	if k.Seen && x.Issued.IsZero() {
		x.Issued = today
	}
	switch {
	case x.Issued.After(today):
		return bad("ahead", Text{"Dieser Tag liegt in der Zukunft.", "This day is still to come."}, Text{"Ein Nachweis kann nicht später ausgestellt sein als heute.", "A proof cannot be issued later than today."}, Text{"Schau noch einmal auf das Papier.", "Look at the paper once more."})
	case !x.Until.IsZero() && x.Until.Before(x.Issued):
		return bad("turned", Text{"Der Nachweis endet, bevor er beginnt.", "The proof ends before it begins."}, Text{"Die beiden Tage sind wohl vertauscht.", "The two days are probably swapped."}, Text{"Tausche sie, dann passt es.", "Swap them, then it fits."})
	}
	if x.Kind == "youth" {
		if x.Issued.IsZero() {
			return errNoDay
		}
		x.Until = law.YouthTo(p.Born, p.Start, x.Issued)
	}
	if k.Months > 0 && x.Until.IsZero() {
		if x.Issued.IsZero() {
			return errNoDay
		}
		x.Until = x.Issued.AddMonths(k.Months)
	}
	if x.Kind == "right" && x.Until.IsZero() && x.File == "" {
		return errNoDay
	}
	if !x.Until.IsZero() && x.Until.Before(today) {
		return fault(409, "over", Text{"Dieser Nachweis ist schon abgelaufen.", "This proof has run out already."}, Text{"Er galt bis zum " + german(x.Until) + ".", "It held until " + full(x.Until).EN + "."}, Text{"Nimm den neuen, sobald du ihn hast. Bis dahin bleibt der Eintrag offen.", "Take the new one once you have it. Until then this stays open."}, "")
	}
	return nil
}

// LookAtProof says how a proof would be kept, without keeping it: until when
// it holds, and what is odd about it.
func (d *Do) LookAtProof(x Proof) (Proof, []Text, error) {
	notes := []Text{}
	p, err := d.may(x.Person)
	if err != nil {
		return x, notes, err
	}
	if p.ID != d.By.ID && !d.By.HR {
		return x, notes, errNotYours
	}
	x.Person = p.ID
	if law.ProofOf(x.Kind).Seen && !d.By.HR {
		return x, notes, errShow
	}
	if err := d.checkProof(p, law.ProofOf(x.Kind), &x); err != nil {
		f := faultOf(err)
		if f == nil {
			return x, notes, err
		}
		notes = append(notes, *f)
	}
	// Section 43 (1) IfSG: at the first work with food it is no older than
	// three months; it then holds for good, also in the next job.
	if x.Kind == "hygiene" && !x.Issued.IsZero() && !law.FreshInstruction(x.Issued, p.Start) {
		notes = append(notes, Text{"Das Blatt ist vom " + german(x.Issued) + ". Hast du bald danach schon einmal mit Lebensmitteln gearbeitet, gilt es weiter. Sonst brauchst du vor dem ersten Tag ein neues.", "The sheet is from " + full(x.Issued).EN + ". If you already worked with food soon after, it still holds. Otherwise you need a new one before your first day."})
	}
	return x, notes, nil
}

// faultOf is what a refusal says, in one text.
func faultOf(err error) *Text {
	var f *kf.Fault
	if !errors.As(err, &f) {
		return nil
	}
	de, en := f.Say("de"), f.Say("en")
	return &Text{de.Error + " " + de.Detail, en.Error + " " + en.Detail}
}

// LooseFile notes an upload nobody said yes to yet, or one that was let go: it
// is deleted after so many days. The list of handed in staff lists does it.
func (d *Do) LooseFile(file string, days int) error {
	if file == "" {
		return nil
	}
	return d.exec(`INSERT INTO x_lists (file, at) SELECT ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM proofs WHERE file = ?1) AND NOT EXISTS (SELECT 1 FROM briefing_texts WHERE file = ?1) AND NOT EXISTS (SELECT 1 FROM papers WHERE file = ?1) AND NOT EXISTS (SELECT 1 FROM courses WHERE file = ?1)
			AND NOT EXISTS (SELECT 1 FROM applicants a, json_each(a.files) f WHERE f.value ->> 'id' = ?1)
		ON CONFLICT (file) DO UPDATE SET at = excluded.at`, file, d.today().Add(days))
}

// keepFile takes a file back off that list: it is part of somebody's file now.
func (d *Do) keepFile(file string) error {
	return d.exec(`DELETE FROM x_lists WHERE file = ?`, file)
}

var errShow = fault(403, "show-it", Text{"Den Führerschein schaut sich deine Leitung an.", "Who leads you looks at your licence."}, Text{"Es zählt das Original in der Hand, kein Foto.", "What counts is the original in the hand, not a picture."}, Text{"Zeig ihn deiner Leitung, sie drückt dann auf Gesehen.", "Show it to who leads you, they press Seen."}, "")

var errNoDay = bad("no-day", Text{"Von wann ist der Nachweis?", "What day is it from?"}, Text{"Aus dem Tag rechne ich aus, wann er wieder dran ist.", "From the day I work out when it is due again."}, Text{"Trag den Tag ein, der darauf steht.", "Enter the day that is on it."})

// DropProof takes out a proof that is wrong; the one before it holds again.
func (d *Do) DropProof(id string) (Proof, error) {
	x, ok, err := one(d, scanProof, `SELECT `+proofCols+` FROM proofs WHERE id = ?`, id)
	if err != nil {
		return x, err
	}
	if !ok || !d.By.HR && x.Person != d.By.ID {
		return Proof{}, notFound("Diesen Nachweis", "This proof")
	}
	if err := d.exec(`DELETE FROM proofs WHERE id = ?`, id); err != nil {
		return x, err
	}
	// The picture stays as long as this can be taken back, a week.
	if err := d.LooseFile(x.File, 8); err != nil || x.Over {
		return x, err
	}
	return x, d.exec(`UPDATE proofs SET over = 0 WHERE rid = (SELECT max(rid) FROM proofs WHERE person = ? AND kind = ? AND title = ?)`, x.Person, x.Kind, x.Title)
}

// mayProof says whether the asker may open a file of this part: their own
// proof, or a text that was given to them.
func (d *Do) mayProof(file string) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM proofs WHERE file = ? AND person = ?`, file, d.By.ID)
	if err != nil || n > 0 {
		return n > 0, err
	}
	of, err := list(d, text, `SELECT briefing FROM briefing_texts WHERE file = ?`, file)
	for _, id := range of {
		if _, err := d.Briefing(id); err == nil {
			return true, nil
		}
	}
	return false, err
}

// goneProofs lets go of what may not wait for the rest of the file: a permit
// is kept while the job lasts (section 4a (5) no. 2 AufenthG) and the four
// weeks the immigration office may ask, papers about health no longer than
// they are needed, a young person's check-up until they are 18 (section 41 (1)
// JArbSchG).
func (d *Do) goneProofs(g *Gone) error {
	today := d.today()
	const where = `kind IN ('right', 'measles', 'youth') AND person IN (SELECT id FROM people WHERE end <> '' AND end < ?) OR kind = 'youth' AND person IN (SELECT id FROM people WHERE born <> '' AND born <= ?)`
	files, err := list(d, text, `SELECT file FROM proofs WHERE file <> '' AND (`+where+`)`, today.Add(-28), today.AddMonths(-18*12))
	if err != nil {
		return err
	}
	g.Files = append(g.Files, files...)
	_, err = d.gone(g, "proofs", where, today.Add(-28), today.AddMonths(-18*12))
	return err
}
