package hr

import (
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// These stand in the draft of a reference until somebody who worked with them has written it.
const (
	noTasks = "(Hier stehen die Aufgaben.)"
	noWord  = "(Hier steht dein Urteil. Es muss wahr und wohlwollend sein.)"
)

// refs are the two things only a person knows: the step that asks for it, and what stands in the draft until then.
var refs = []struct{ key, gap string }{{"tasks", noTasks}, {"judgement", noWord}}

// Reference drafts a simple reference, the facts only: what someone did and since when. How they did it is a person's
// word; ask puts the question to who leads them. One that is begun stays as it is.
func (d *Do) Reference(person string, ask bool) (Paper, error) {
	if !d.By.HR {
		return Paper{}, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return Paper{}, err
	}
	x, err := d.reference(p)
	if err != nil {
		return x, err
	}
	lacks := x.lacks()
	if len(lacks) == 0 {
		return x, nil
	}
	m := Missing(lacks)
	who, err := d.answers(p)
	if err != nil {
		return x, err
	}
	name := d.Name(who)
	switch {
	case who == "" || who == d.By.ID:
		if ask {
			return x, fault(409, "nobody-to-ask", Text{"Fragen kann ich hier niemanden.", "There is nobody I could ask."}, Text{"Als Leitung von " + first(p.Name) + " steht sonst niemand in der Akte.", "The file names nobody else who leads " + first(p.Name) + "."}, Text{"Schreib es selbst in den Entwurf, oder frag jemanden, der dabei war.", "Write it into the draft yourself, or ask somebody who was there."}, "keepPaper")
		}
		x.Says = Text{"Im Entwurf fehlt noch: " + m.DE + ".", "The draft still lacks: " + m.EN + "."}
	case !ask:
		x.Says = Text{"Im Entwurf fehlt noch: " + m.DE + ". Das weiß " + name + ", ich kann danach fragen.", "The draft still lacks: " + m.EN + ". " + name + " knows, I can ask."}
	default:
		for _, k := range lacks {
			if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'reference' AND key = ? AND done <> ''`, p.ID, k); err != nil {
				return x, err
			}
			if err := d.plan(p.ID, "reference", []planned{{k, "lead", d.today().Add(7)}}); err != nil {
				return x, err
			}
		}
		x.Says = Text{name + " ist gefragt: " + m.DE + ". Die Antwort steht danach im Entwurf.", name + " is asked for " + m.EN + ". The answer then stands in the draft."}
	}
	return x, nil
}

// reference is the draft that is begun, or a new one.
func (d *Do) reference(p Person) (Paper, error) {
	s, err := d.Settings()
	if err != nil {
		return Paper{}, err
	}
	to := "ist seit dem " + german(p.Start)
	kind := "Zwischenzeugnis"
	if !p.End.IsZero() {
		to, kind = "war vom "+german(p.Start)+" bis zum "+german(p.End), "Arbeitszeugnis"
	}
	if x, ok, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND kind = 'reference' AND state = 'draft' AND title = ? AND words <> '' ORDER BY made DESC LIMIT 1`, p.ID, kind); err != nil || ok {
		return x, err
	}
	born := ""
	if !p.Born.IsZero() {
		born = ", geboren am " + german(p.Born) + ","
	}
	as := ""
	if p.Title != "" {
		as = " als " + p.Title
	}
	words := "# " + kind + "\n\n" + p.Name + born + " " + to + " bei " + s.Company + as + " beschäftigt.\n\n## Aufgaben\n\n" + noTasks + "\n\n## Leistung und Verhalten\n\n" + noWord + "\n\n" + s.Town + ", " + german(civil.Max(p.End, d.today())) + "\n"
	x := Paper{ID: newID("d"), Person: p.ID, Kind: "reference", Title: kind, Words: words, Made: d.stamp(), State: "draft",
		OnPaper: true} // the law still wants ink on it, unless the person agrees to a signed file
	return x, d.savePaper(x)
}

// lacks is what a reference still has in brackets, or an empty place for.
func (p Paper) lacks() []string {
	open := map[string]bool{}
	at, empty := "", false // the part one is in, and whether nothing has come in it yet
	for _, l := range append(strings.Split(p.Words, "\n"), "## ") {
		switch l = strings.TrimSpace(l); {
		case strings.HasPrefix(l, "## "):
			if open[at] = open[at] || empty; strings.Contains(l, "ufgaben") {
				at = "tasks"
			} else {
				at = "judgement"
			}
			empty = true
		case l == "":
		case strings.HasPrefix(l, "(") && strings.HasSuffix(l, ")"), strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			if at == "" {
				at = "judgement"
			}
			open[at], empty = true, false
		default:
			empty = false
		}
	}
	var out []string
	for _, x := range refs {
		if open[x.key] {
			out = append(out, x.key)
		}
	}
	return out
}

// Answered puts what who leads somebody said about the work into the draft of the reference, and answers that draft.
func (d *Do) Answered(s Step, said string) (Paper, error) {
	if said = strings.TrimSpace(said); said == "" {
		return Paper{}, bad("words", Text{"Ein paar Worte braucht es dafür.", "It takes a few words."}, Text{"Sie kommen ins Zeugnis, und erfinden will ich nichts.", "They go into the reference, and I do not want to make anything up."}, Text{"Schreib sie dazu.", "Add them."})
	}
	p, err := d.person(s.Person)
	if err != nil {
		return Paper{}, err
	}
	x, err := d.reference(p)
	if err != nil {
		return x, err
	}
	for _, r := range refs {
		if r.key != s.Key {
			continue
		}
		if !strings.Contains(x.Words, r.gap) {
			return x, fault(409, "written", Text{"Das steht schon im Zeugnis.", "The reference has that already."}, Text{"Jemand hat es inzwischen hineingeschrieben.", "Somebody wrote it in meanwhile."}, Text{"Sag direkt Bescheid, wenn etwas fehlt.", "Say so directly if something is missing."}, "")
		}
		x.Words = strings.Replace(x.Words, r.gap, said, 1)
	}
	return x, d.savePaper(x)
}

// ReferenceDone is the id of the draft somebody's answer went into, once nothing is missing in it any more.
func (d *Do) ReferenceDone(person string) (string, error) {
	x, _, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND kind = 'reference' AND state = 'draft' ORDER BY made DESC LIMIT 1`, person)
	if len(x.lacks()) > 0 {
		return "", err
	}
	return x.ID, err
}

// unasked takes back the questions whose answer stands in the reference by now, or that nobody needs any more.
func (d *Do) unasked(p Paper) error {
	if p.Kind != "reference" {
		return nil
	}
	for _, r := range refs {
		if p.State == "draft" && strings.Contains(p.Words, r.gap) {
			continue
		}
		if err := d.exec(`DELETE FROM steps WHERE person = ? AND plan = 'reference' AND key = ? AND done = ''`, p.Person, r.key); err != nil {
			return err
		}
	}
	return nil
}
