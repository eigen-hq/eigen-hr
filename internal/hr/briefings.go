package hr

import (
	"cmp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Briefing is something people read and confirm, or hear in person and
// confirm: a privacy notice, house rules, the yearly safety briefing.
type Briefing struct {
	ID      string     `json:"id"`
	Key     string     `json:"key,omitempty" jsonschema:"the draft it came from: safety, hygiene, privacy, equal, idcard, report, house"`
	Title   string     `json:"title"`
	Held    bool       `json:"held" jsonschema:"somebody holds it in person"`
	Every   int        `json:"every,omitempty" jsonschema:"it comes back after so many months; 0: once"`
	Aim     Aim        `json:"aim"`
	No      int        `json:"no" jsonschema:"the version that holds"`
	By      string     `json:"by"`
	Since   civil.Date `json:"since"`
	Renewed civil.Date `json:"renewed"`
}

// Aim is who a briefing is for; nothing said is everyone.
type Aim struct {
	Lead     string   `json:"lead,omitempty" jsonschema:"only who this person leads"`
	Teams    []string `json:"teams,omitempty"`
	Titles   []string `json:"titles,omitempty" jsonschema:"people with one of these job titles"`
	NotTeams []string `json:"notTeams,omitempty" jsonschema:"everyone but these teams"`
}

func (a Aim) at(p Person) bool {
	switch {
	case a.Lead != "" && p.Lead != a.Lead, slices.Contains(a.NotTeams, p.Team):
		return false
	case len(a.Teams) == 0 && len(a.Titles) == 0:
		return true
	}
	return slices.Contains(a.Teams, p.Team) || slices.Contains(a.Titles, p.Title)
}

const briefingCols = `id, key, title, held, every, aim, no, by, since, renewed`

func scanBriefing(r scanner) (b Briefing, err error) {
	return b, r.Scan(&b.ID, &b.Key, &b.Title, &b.Held, &b.Every, js[Aim]{&b.Aim}, &b.No, &b.By, &b.Since, &b.Renewed)
}

// Confirm is one person's word that they read or heard something.
type Confirm struct {
	ID       string     `json:"id"`
	Briefing string     `json:"briefing"`
	Person   string     `json:"person"`
	No       int        `json:"no"`
	Held     civil.Date `json:"held,omitzero"`
	HeldBy   string     `json:"heldBy,omitempty"`
	At       string     `json:"at,omitempty"`
	Paper    bool       `json:"paper,omitempty"`
	Asks     string     `json:"asks,omitempty"`
}

const confirmCols = `id, briefing, person, no, held, held_by, at, paper, asks`

func scanConfirm(r scanner) (c Confirm, err error) {
	return c, r.Scan(&c.ID, &c.Briefing, &c.Person, &c.No, &c.Held, &c.HeldBy, &c.At, &c.Paper, &c.Asks)
}

// boss: who runs the company is not briefed by it.
func boss(p Person) bool {
	t := strings.ToLower(p.Title)
	return slices.ContainsFunc([]string{"geschäftsführer", "geschäftsführend", "inhaber", "managing director", "owner"}, func(x string) bool { return strings.HasPrefix(t, x) })
}

// How long before a briefing is due again it is said, and how much time there
// is for a first one: a week to read a text, four weeks to hold a briefing for
// people who have been here for a while. Who is new hears it before the first
// work (section 12 (1) ArbSchG).
const againAhead, readIn, holdIn = 14, 7, 28

// told is where the briefings of someone stand.
func (s *shelf) told(p Person) []Duty {
	out := []Duty{}
	if boss(p) {
		return out
	}
	for _, b := range s.briefs {
		if !b.Aim.at(p) || !b.Held && b.By == p.ID { // who gave it knows it
			continue
		}
		n := Duty{Topic: b.ID, Key: b.Key, Sort: "read", Title: Text{b.Title, b.Title}, State: "ok"}
		wait, from := readIn, b.Since
		if b.Held {
			n.Sort, wait = "held", holdIn
		}
		c, ok := s.said[b.ID+" "+p.ID]
		n.Asks, n.Paper = c.Asks, c.Paper
		ok = ok && (b.Held || c.At != "") // only a question so far
		switch {
		case ok && b.Held && c.At == "":
			n.State, n.On = "said", c.Held
			out = append(out, n)
			continue
		case ok && !b.Held && c.No < b.No:
			n.Due = b.Renewed.Add(wait)
		case !ok && p.Start.After(from) && b.Held:
			n.Due = p.Start
		case !ok:
			n.Due = civil.Max(from, p.Start).Add(wait)
		default:
			n.On = c.Held
			if n.On.IsZero() {
				n.On = civil.Must(c.At[:10])
			}
			if m := law.Again(b.Key, b.Every, !p.Born.IsZero() && law.Age(p.Born, s.day) < 18); m > 0 {
				n.Until = n.On.AddMonths(m)
			}
			switch {
			case n.Until.IsZero():
			case n.Until.Before(s.day):
				n.State, n.Due = "late", n.Until
			case n.Until.Add(-againAhead).Before(s.day.Add(1)):
				n.State, n.Due = "soon", n.Until
			}
			out = append(out, n)
			continue
		}
		if n.State = "open"; n.Due.Before(s.day) {
			n.State = "late"
		}
		out = append(out, n)
	}
	return out
}

// Version is one state of a briefing's words.
type Version struct {
	No    int    `json:"no"`
	Words string `json:"words,omitempty"`
	File  string `json:"file,omitempty"`
	At    string `json:"at"`
}

func scanVersion(r scanner) (v Version, err error) {
	return v, r.Scan(&v.No, &v.Words, &v.File, &v.At)
}

// BriefText is a briefing with its words.
type BriefText struct {
	Briefing
	Words string    `json:"words,omitempty"`
	File  string    `json:"file,omitempty"`
	ByWho string    `json:"byWho,omitempty"`
	Mine  *Duty     `json:"mine,omitempty" jsonschema:"where it stands for the person asking"`
	Old   []Version `json:"old,omitempty" jsonschema:"the versions before, for who looks after people"`
}

func (d *Do) briefing(id string) (Briefing, error) {
	b, ok, err := one(d, scanBriefing, `SELECT `+briefingCols+` FROM briefings WHERE id = ? AND ended = ''`, id)
	if err == nil && !ok {
		err = notFound("Diesen Text", "This text")
	}
	return b, err
}

// Briefing opens one: for who it is for, who gave it, who leads someone it is
// for, and who looks after people.
func (d *Do) Briefing(id string) (BriefText, error) {
	b, err := d.briefing(id)
	if err != nil {
		return BriefText{}, err
	}
	var mine *Duty
	if d.By.ID != "" {
		s, err := d.shelf(d.By.ID)
		if err != nil {
			return BriefText{}, err
		}
		for _, p := range s.people {
			for _, n := range s.told(p) {
				if n.Topic == id {
					mine = &n
				}
			}
		}
	}
	if mine == nil && !d.By.HR && b.By != d.By.ID {
		if lead, err := d.IsLead(); err != nil || !lead || b.Aim.Lead != "" {
			return BriefText{}, notFound("Diesen Text", "This text")
		}
	}
	return d.withWords(b, mine)
}

// Topic is what a reminder is about, by the name people know.
func (d *Do) Topic(topic string) (Text, error) {
	if x, paper := proofText[topic]; paper {
		return x.Name, nil
	}
	b, err := d.briefing(topic)
	return Text{b.Title, b.Title}, err
}

func (d *Do) withWords(b Briefing, mine *Duty) (BriefText, error) {
	out := BriefText{Briefing: b, ByWho: d.Name(b.By), Mine: mine}
	l, err := list(d, scanVersion, `SELECT no, words, file, at FROM briefing_texts WHERE briefing = ? ORDER BY no DESC`, b.ID)
	for _, v := range l {
		if v.No == b.No {
			out.Words, out.File = v.Words, v.File
		} else if d.By.HR || b.By == d.By.ID {
			out.Old = append(out.Old, v)
		}
	}
	return out, err
}

// Reading is what waits for the asker to be read or confirmed, with its words.
func (d *Do) Reading() ([]BriefText, error) {
	out := []BriefText{}
	if d.By.ID == "" {
		return out, nil
	}
	s, err := d.shelf(d.By.ID)
	if err != nil {
		return out, err
	}
	for _, p := range s.people {
		for _, n := range s.told(p) {
			if !n.yours() {
				continue
			}
			i := slices.IndexFunc(s.briefs, func(b Briefing) bool { return b.ID == n.Topic })
			b, err := d.withWords(s.briefs[i], &n)
			if err != nil {
				return out, err
			}
			out = append(out, b)
		}
	}
	return out, nil
}

// yours: the next step is the person's own, not that of who holds it.
func (n Duty) yours() bool { return n.Sort == "read" && n.due() || n.State == "said" }

// Give is something handed out to read, or a briefing to hold.
type Give struct {
	ID    string `json:"id,omitempty" jsonschema:"to change one that is there: its id. New words are a new version, and everyone is asked again"`
	Key   string `json:"key,omitempty" jsonschema:"the draft it came from, from draftBriefing"`
	Title string `json:"title,omitempty"`
	Words string `json:"words,omitempty" jsonschema:"the text, as Markdown"`
	File  string `json:"file,omitempty" jsonschema:"or an uploaded file, by its id"`
	Held  *bool  `json:"held,omitempty" jsonschema:"true: the lead of each person holds it in person, the words are the points to speak about"`
	Every *int   `json:"every,omitempty" jsonschema:"months until it comes back; 0: once"`
	Aim   *Aim   `json:"aim,omitempty" jsonschema:"who it is for; left out: everyone"`
}

// KeepBriefing gives people something to read or plans a briefing. A lead does
// it for who they lead, who looks after people for everyone. New words are a
// new version: everyone is asked again, and the old one stays.
func (d *Do) KeepBriefing(g Give) (Briefing, error) {
	lead, err := d.IsLead()
	if err != nil {
		return Briefing{}, err
	}
	if !d.By.HR && !lead {
		return Briefing{}, errNotYours
	}
	b := Briefing{ID: newID("br"), Key: g.Key, By: d.By.ID, Since: d.today(), Renewed: d.today()}
	fresh := g.ID == ""
	if !fresh {
		if b, err = d.briefing(g.ID); err != nil {
			return b, err
		}
		if !d.By.HR && b.By != d.By.ID {
			return b, errNotYours
		}
	}
	b.Title = cmp.Or(strings.TrimSpace(g.Title), b.Title)
	if g.Held != nil {
		b.Held = *g.Held
	}
	if g.Every != nil {
		b.Every = min(max(*g.Every, 0), 60)
	}
	if g.Aim != nil {
		b.Aim = *g.Aim
	}
	if !d.By.HR {
		b.Aim = Aim{Lead: d.By.ID, Titles: b.Aim.Titles}
	}
	if b.Title == "" {
		return b, bad("no-title", Text{"Wie heißt der Text?", "What is the text called?"}, Text{"So steht er bei allen auf der Startseite.", "That is how it stands on everyone's start page."}, Text{"Gib ihm einen kurzen Titel.", "Give it a short title."})
	}
	words := strings.TrimSpace(g.Words)
	if fresh && words == "" && g.File == "" {
		return b, bad("no-words", Text{"Was sollen alle lesen?", "What should everyone read?"}, Text{"Es fehlt noch ein Text oder eine Datei.", "There is no text and no file yet."}, Text{"Schreib ein paar Sätze oder leg eine Datei dazu.", "Write a few sentences or add a file."})
	}
	if !fresh && (words != "" || g.File != "") {
		was, _, err := one(d, scanVersion, `SELECT no, words, file, at FROM briefing_texts WHERE briefing = ? AND no = ?`, b.ID, b.No)
		if err != nil {
			return b, err
		}
		if words == was.Words && (g.File == "" || g.File == was.File) {
			words, g.File = "", "" // the same as before asks nobody again
		}
	}
	if words != "" || g.File != "" {
		b.No, b.Renewed = b.No+1, d.today()
	}
	if err := d.exec(`INSERT INTO briefings (`+briefingCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET title = excluded.title, held = excluded.held, every = excluded.every, aim = excluded.aim, no = excluded.no, renewed = excluded.renewed`,
		b.ID, b.Key, b.Title, b.Held, b.Every, asJSON(b.Aim), b.No, b.By, b.Since, b.Renewed); err != nil {
		return b, err
	}
	if words == "" && g.File == "" {
		return b, nil
	}
	return b, d.exec(`INSERT INTO briefing_texts (briefing, no, words, file, by, at) VALUES (?, ?, ?, ?, ?, ?)`, b.ID, b.No, words, g.File, d.By.ID, d.stamp())
}

// EndBriefing asks nobody any more. Who confirmed what stays.
func (d *Do) EndBriefing(id string) (Briefing, error) {
	b, err := d.briefing(id)
	if err != nil {
		return b, err
	}
	if !d.By.HR && b.By != d.By.ID {
		return b, errNotYours
	}
	return b, d.exec(`UPDATE briefings SET ended = ? WHERE id = ?`, d.today(), id)
}

// Hold says a briefing was held, with whom and on which day. Each of them
// confirms it on their own start page, or has signed on paper.
func (d *Do) Hold(id string, people []string, day civil.Date, paper bool) (Briefing, error) {
	b, err := d.briefing(id)
	if err != nil {
		return b, err
	}
	today := d.today()
	if day.IsZero() {
		day = today
	}
	switch {
	case day.After(today):
		return b, bad("ahead", Text{"Dieser Tag liegt noch vor euch.", "This day is still to come."}, Text{"Eintragen kann man eine Unterweisung erst, wenn sie war.", "A briefing can be entered once it took place."}, Text{"Komm danach noch einmal her.", "Come back afterwards."})
	case !b.Held && !paper:
		return b, fault(409, "to-read", Text{"Das liest jeder für sich.", "Everyone reads this by themselves."}, Text{"Bestätigen kann es deshalb nur der Mensch selbst.", "So only the person can confirm it."}, Text{"Erinnere die, die noch fehlen. Hat jemand auf Papier unterschrieben, trag das ein.", "Remind who is missing. If someone signed on paper, enter that."}, "remindAbout")
	case len(people) == 0:
		return b, bad("nobody", Text{"Wer war dabei?", "Who was there?"}, Text{"Nur wer dabei war, bestätigt es danach.", "Only who was there confirms it afterwards."}, Text{"Wähle die Leute aus.", "Pick the people."})
	}
	for _, who := range people {
		p, err := d.may(who)
		if err != nil {
			return b, err
		}
		if p.ID == d.By.ID && !d.By.HR || !b.Aim.at(p) {
			return b, errNotYours
		}
		at := ""
		if paper {
			at = d.stamp()
		}
		if err := d.exec(`INSERT INTO confirms (`+confirmCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, '')`, newID("cf"), b.ID, p.ID, b.No, day, d.By.ID, at, paper); err != nil {
			return b, err
		}
	}
	return b, nil
}

// Say is the person's own word: read and understood, or a question first. A
// question goes to who holds it, and the briefing stays open until it is
// answered; only then it is one (section 12 (1) ArbSchG asks for a briefing
// people understand, not for a tick).
func (d *Do) Say(id, asks string) (BriefText, error) {
	if d.By.ID == "" {
		return BriefText{}, errNotYours
	}
	b, err := d.Briefing(id)
	if err != nil {
		return b, err
	}
	asks = strings.TrimSpace(asks)
	if b.Mine == nil {
		return b, errNotYours // who gave it was not asked
	}
	if !b.Mine.yours() {
		if b.Held && b.Mine.due() {
			return b, fault(409, "not-held", Text{"Diese Unterweisung war noch nicht.", "This briefing has not been held yet."}, Text{"Deine Leitung macht sie mit euch zusammen, danach bestätigst du sie.", "Who leads you does it with you, then you confirm it."}, Text{"Du musst gerade nichts tun.", "There is nothing to do right now."}, "")
		}
		if asks != "" {
			return b, fault(409, "confirmed", Text{"Das hast du schon bestätigt.", "You have confirmed this already."}, Text{"Deshalb wartet hier niemand mehr auf dich.", "So nobody waits for you here any more."}, Text{"Stell deine Frage einfach so, sie landet bei denen, die sich um Personal kümmern.", "Just ask your question, it reaches who looks after people."}, "askHR")
		}
		return b, nil
	}
	c, ok, err := one(d, scanConfirm, `SELECT `+confirmCols+` FROM confirms WHERE briefing = ? AND person = ? AND at = '' ORDER BY rid DESC LIMIT 1`, id, d.By.ID)
	if err != nil {
		return b, err
	}
	if !ok {
		c = Confirm{ID: newID("cf"), Briefing: id, Person: d.By.ID}
	}
	if c.No, c.Asks = b.No, asks; asks == "" {
		c.At = d.stamp()
	}
	if err := d.exec(`INSERT INTO confirms (`+confirmCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET no = excluded.no, at = excluded.at, asks = excluded.asks`,
		c.ID, c.Briefing, c.Person, c.No, c.Held, c.HeldBy, c.At, c.Paper, c.Asks); err != nil {
		return b, err
	}
	b.Mine.Asks = c.Asks
	return b, nil
}

// Holder is who answers a question about a briefing: who held it, else the
// person's lead, else who gave it.
func (d *Do) Holder(b BriefText, person string) (Person, error) {
	c, _, err := one(d, scanConfirm, `SELECT `+confirmCols+` FROM confirms WHERE briefing = ? AND person = ? ORDER BY rid DESC LIMIT 1`, b.ID, person)
	if err != nil {
		return Person{}, err
	}
	p, err := d.person(person)
	if err != nil {
		return p, err
	}
	who := cmp.Or(c.HeldBy, b.By, p.Lead)
	if b.Held {
		who = cmp.Or(c.HeldBy, p.Lead, b.By)
	}
	return d.person(who)
}
