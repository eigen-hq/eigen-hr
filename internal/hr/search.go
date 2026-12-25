package hr

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Hit is one thing the words named, in a line: enough to know it by and to open it.
type Hit struct {
	Kind  string `json:"kind" jsonschema:"person, applicant, job, rule (how things are done here), paper, project or accident (of somebody from outside)"`
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  Text   `json:"text,omitzero"`
	URL   string `json:"url,omitempty"`
}

// most is how many hits an answer has: whoever finds more says one word more.
const most = 12

// dress is what a line of a paper has for its looks: a number in front, and bold words.
var dress = regexp.MustCompile(`^\(\d+\) |\*\*`)

// inside is how many papers are shown for what stands in them: contracts are all alike.
const inside = 5

// Words nobody means when they ask for something. The rest of a question names what it is about. Those that say
// where something is are half of many others: neben and Nebenjob, über and Überstunden.
var filler = regexp.MustCompile(`^(aber|alle|and|auch|beim|dann|darf|das|dass|dein|deine|dem|den|denn|der|des|die|diese|dieser|does|duerfen|durch|ein|eine|einem|einen|einer|for|from|fuer|gegen|gibt|habe|haben|have|hier|hinter|how|ihre|ist|kann|koennen|lange|machen|mein|meine|mich|mit|muss|nach|neben|neue|neues|nicht|noch|oder|sein|seine|sich|sind|soll|stehen|steht|that|the|there|this|ueber|und|unser|unsere|unter|viel|viele|von|wann|warum|was|welche|wenn|wer|werden|what|when|who|wie|wieviel|wird|with|your|zum|zur|zwischen)$`)

// aim are the words somebody searches with.
type aim struct{ words, stems []string }

func aims(q string) (a aim) {
	a.words = strings.Fields(fold(q))
	a.stems = stems(q)
	return a
}

// stems are the words that carry a sentence.
func stems(s string) (out []string) {
	for _, w := range strings.Fields(fold(s)) {
		if len(w) > 3 && !filler.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

// kin says whether two words are forms of one: Hund and Hunde, bezahlt and bezahlen, Urlaub and Urlaubstage, but
// not Arbeitsvertrag and arbeitet. A short word that only begins the longer one asked for is another: Zeit
// is not what Zeitkonto asks for.
func kin(a, b string) bool {
	n, short := 0, min(len(a), len(b))
	for n < short && a[n] == b[n] {
		n++
	}
	switch {
	case n == len(a) && n < 5 && 3*n < 2*len(b), n < short && max(len(a), len(b)) > short+3:
		return false
	}
	return n >= max(4, short-2)
}

// passage is the line of a text that has what somebody asks for, the nearest to their words first.
func (a aim) passage(text string) string {
	best, out := 0, ""
	for l := range strings.Lines(text) {
		if strings.HasPrefix(l, "#") {
			continue
		}
		n := 0
		for _, w := range a.stems {
			switch in := stems(l); {
			case slices.ContainsFunc(in, func(h string) bool { return strings.HasPrefix(h, w) }):
				n += 2
			case slices.ContainsFunc(in, func(h string) bool { return kin(h, w) }):
				n++
			}
		}
		if n > best {
			best, out = n, strings.TrimSpace(dress.ReplaceAllString(l, ""))
		}
	}
	return clip(out, 300)
}

// named says how well a thing is meant: 2 when every word begins one of its own, 1 when one of the longer words
// is a word of its name, as in a whole question about somebody, and else 0.
func (a aim) named(name string, more ...string) int {
	in := strings.Fields(fold(name))
	all := slices.Concat(in, strings.Fields(fold(strings.Join(more, " "))))
	begins := func(w string) bool {
		return slices.ContainsFunc(all, func(h string) bool { return strings.HasPrefix(h, w) })
	}
	switch {
	case len(a.words) == 0:
		return 0
	case !slices.ContainsFunc(a.words, func(w string) bool { return !begins(w) }):
		return 2
	case slices.ContainsFunc(a.words, func(w string) bool { return len(w) > 2 && !filler.MatchString(w) && slices.Contains(in, w) }):
		return 1
	}
	return 0
}

// meant says the same of a text: 2 when all that carries the question is in it, 1 when most of it is.
func (a aim) meant(text string) int {
	in, n := stems(text), 0
	for _, w := range a.stems {
		if slices.ContainsFunc(in, func(h string) bool { return kin(h, w) }) {
			n++
		}
	}
	switch {
	case n == 0 || 3*n < 2*len(a.stems):
		return 0
	case n == len(a.stems):
		return 2
	}
	return 1
}

// Search finds what somebody means by a few words or a whole question: people, applications, jobs, how things are
// done here, papers by title and by what stands in them, and projects, each only where the asker sees it anyway.
func (d *Do) Search(q string) ([]Hit, error) {
	type found struct {
		Hit
		how int
	}
	a, all := aims(clip(q, 500)), []found{}
	add := func(how int, h Hit) {
		if how > 0 {
			all = append(all, found{h, how})
		}
	}
	people, err := d.People()
	if err != nil {
		return nil, err
	}
	called := map[string]string{}
	for _, p := range people {
		called[p.ID] = p.Name
		about := Text{p.Title, p.Title}
		join := func(t Text) {
			if about.DE != "" {
				about.DE, about.EN = about.DE+", ", about.EN+", "
			}
			about.DE, about.EN = about.DE+t.DE, about.EN+t.EN
		}
		if p.Team != "" {
			join(Text{"Team " + p.Team, "team " + p.Team})
		}
		switch {
		case p.Stage == "left":
			join(Text{"arbeitet nicht mehr hier", "no longer works here"})
		case p.Stage == "coming" && !p.Start.IsZero():
			join(Text{"fängt am " + german(p.Start) + " an", "starts on " + dayEN(p.Start)})
		case !p.Away.IsZero():
			join(Text{"nicht da bis " + german(p.Away), "away until " + dayEN(p.Away)})
		}
		add(a.named(p.Name, p.Title, p.Team, p.Mail), Hit{Kind: "person", ID: p.ID, Title: p.Name, Text: about})
	}
	jobs, err := d.Jobs()
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		state := map[string]Text{"draft": {"Stelle, noch nicht veröffentlicht", "Job, not published yet"}, "closed": {"Stelle, geschlossen", "Job, closed"}}[j.State]
		if state.IsZero() {
			state = Text{"Offene Stelle", "Open job"}
		}
		if j.State != "standing" {
			add(a.named(j.Title, j.Team), Hit{Kind: "job", ID: j.ID, Title: j.Title, Text: state})
		}
		if !d.fills(j) {
			continue
		}
		l, err := list(d, func(r scanner) (x [4]string, err error) { return x, r.Scan(&x[0], &x[1], &x[2], &x[3]) },
			`SELECT id, name, mail, stage FROM applicants WHERE job = ? ORDER BY came DESC`, j.ID)
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			at := map[string]Text{"new": {"neu", "new"}, "talk": {"im Gespräch", "in talks"}, "offer": {"mit Angebot", "with an offer"}, "no": {"abgesagt", "turned down"}, "hired": {"eingestellt", "hired"}}[x[3]]
			as := Text{"Bewerbung als " + j.Title, "Application as " + j.Title}
			if j.State == "standing" {
				as = Text{"Bewerbung ohne Stelle", "Application without a job"}
			}
			add(a.named(x[1], x[2]), Hit{Kind: "applicant", ID: x[0], Title: x[1], Text: Text{as.DE + ", " + at.DE, as.EN + ", " + at.EN}})
		}
	}
	rules, err := d.HouseRules()
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		add(a.meant(r.Question+" "+r.Answer), Hit{Kind: "rule", ID: r.ID, Title: r.Question, Text: Text{clip(r.Answer, 400), clip(r.Answer, 400)}})
	}
	papers, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE ? OR person = ? AND seen = 1 AND state <> 'draft' ORDER BY made DESC`, d.By.HR, d.By.ID)
	if err != nil {
		return nil, err
	}
	read := []Hit{}
	for _, p := range papers {
		name := called[p.Person]
		h := Hit{Kind: "paper", ID: p.ID, Title: p.Title, Text: Text{name, name}}
		if how := a.named(p.Title, name); how == 2 && a.named(name) < 2 { // the person's name alone finds them, not all they ever signed
			add(how, h)
		} else if a.meant(name+" "+p.Title+" "+p.Words) == 2 {
			if s := a.passage(p.Words); s != "" {
				h.Text = Text{name + ": " + s, name + ": " + s}
				read = append(read, h)
			}
		}
	}
	// Who from outside got hurt here has no file, and may ask what is kept about them all the same.
	hurt, err := d.accidents(`a.person IS NULL AND (? OR a.by = ?)`, d.By.HR, cmp.Or(d.By.ID, "-"))
	if err != nil {
		return nil, err
	}
	for _, x := range hurt {
		add(a.named(x.Name, x.Firm), Hit{Kind: "accident", ID: x.ID, Title: x.Name, Text: Text{"Unfall bei euch am " + german(x.Day), "Accident at your place on " + dayEN(x.Day)}})
	}
	projects, err := d.Projects(false)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		add(a.named(p.Name, p.Customer, p.Number), Hit{Kind: "project", ID: p.ID, Title: p.Name, Text: Text{"Projekt " + strings.TrimSpace(p.Number+" "+p.Customer), "Project " + strings.TrimSpace(p.Number+" "+p.Customer)}})
	}
	slices.SortStableFunc(all, func(x, y found) int { return cmp.Compare(y.how, x.how) })
	out := []Hit{}
	for _, f := range all[:min(len(all), most)] {
		if all[0].how == 2 && f.how < 2 {
			break // who said it exactly is not shown what only sounds like it
		}
		out = append(out, f.Hit)
	}
	// What stands in papers comes after what is called so, and not where a name was meant.
	if len(all) == 0 || all[0].how < 2 || all[0].Kind == "rule" || all[0].Kind == "paper" {
		out = append(out, read[:min(len(read), inside, most-len(out))]...)
	}
	return out, nil
}
