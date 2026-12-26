package ops

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/letter"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// confirmations are the papers people need for others: a landlord, a bank, a visa.
func (h *HR) confirmations() {
	add(h, op.Op{Name: "lookAtConfirmation", Kind: op.Read, Rare: true, Title: t("Bescheinigung ansehen", "Look at a confirmation"),
		About: "Writes a confirmation of employment, of pay or of leave from someone's file and shows it, without asking for it: for a landlord, a bank, a visa, a nursery, the next employer. facts lists what it can say and what is switched on. Show the person the words before you ask for it."},
		func(d *hr.Do, in hr.WantConfirmation) (hr.Confirmation, error) { return d.LookAtConfirmation(in) })
	add(h, op.Op{Name: "askForConfirmation", Kind: op.Write, Rare: true, Title: t("Um eine Bescheinigung gebeten", "Asked for a confirmation"), Does: t("Um eine Bescheinigung bitten", "Ask for a confirmation"),
		About: "Asks who looks after people for a confirmation (or an interim reference) as lookAtConfirmation shows it. They confirm it with one press and it lies in the person's file, as a page and a PDF."},
		func(d *hr.Do, in hr.WantConfirmation) (hr.Confirmation, error) {
			c, err := d.AskForConfirmation(in)
			if err != nil {
				return c, err
			}
			h.about(d, c.Person)
			if d.By.HR && !c.Mine {
				return c, nil // whoever asked can confirm it themselves
			}
			return c, h.tellAskedHR(d, "confirmation-"+c.ID, Text{DE: c.Name + " braucht eine Bescheinigung", EN: c.Name + " needs a confirmation"},
				Text{DE: c.Name + " hat um eine Bescheinigung gebeten. Sie ist geschrieben, ein Blick und ein Klick genügen.", EN: c.Name + " has asked for a confirmation. It is written, one look and one click will do."}, "/confirmations/"+c.ID)
		})
	add(h, op.Op{Name: "getConfirmation", Kind: op.Read, Rare: true, Title: t("Bescheinigung lesen", "Read a confirmation"), About: "One confirmation someone asked for, as it would read today, for them and for who looks after people."},
		func(d *hr.Do, in byID) (hr.Confirmation, error) { return d.Confirmation(in.ID) })
	add(h, op.Op{Name: "listConfirmations", Kind: op.Read, Rare: true, Title: t("Offene Bescheinigungen", "Open confirmations"), About: "The confirmations someone has asked for and not got yet. Without a person: the asker's own. The finished ones are papers in the file."},
		func(d *hr.Do, in byPerson) (out struct {
			Confirmations []hr.Confirmation `json:"confirmations"`
		}, err error) {
			out.Confirmations, err = d.Confirmations(in.Person)
			return out, err
		})
	type yes struct {
		ID    string `json:"id"`
		Words string `json:"words,omitempty" jsonschema:"other words than getConfirmation shows, Markdown; place, day and name come by themselves"`
	}
	add(h, op.Op{Name: "handOutConfirmation", Kind: op.Reach, Rare: true, Title: t("Bescheinigung ausgehändigt", "Handed out a confirmation"), Does: t("Bescheinigung aushändigen", "Hand out a confirmation"), Lasting: t("Der Mensch hat sie schon bekommen.", "They have it already.").Both(),
		About: "The yes of who looks after people to a confirmation: it lies in the person's file at once, with the name of who confirmed it, and they get a mail."},
		func(d *hr.Do, in yes) (hr.Paper, error) {
			p, err := d.HandOutConfirmation(in.ID, in.Words)
			if err != nil {
				return p, err
			}
			store.Note(d.Ctx, ref("paper", p.ID), p.Title)
			return p, h.tellPaper(d, p)
		}, op.Card(func(ctx context.Context, in yes) (string, string) {
			c, err := Look(ctx, h, func(d *hr.Do) (hr.Confirmation, error) { return d.Confirmation(in.ID) })
			if err != nil {
				return "", ""
			}
			return t(c.Title+" für "+c.Name+" aushändigen", "Hand out to "+c.Name+": "+c.Title).In(who.From(ctx).Lang), ref("confirmation", c.ID)
		}), shows(h, func(d *hr.Do, in yes) (hr.Text, error) {
			c, err := d.Confirmation(in.ID)
			return same(cmp.Or(strings.TrimSpace(in.Words), c.Words)), err
		}))
	type no struct {
		ID  string `json:"id"`
		Why string `json:"why,omitempty" jsonschema:"for who asked, in a sentence; needed unless they take it back themselves"`
	}
	add(h, op.Op{Name: "closeConfirmation", Kind: op.Write, Rare: true, Title: t("Bescheinigung geschlossen", "Closed a confirmation"), Does: t("Bescheinigung schließen", "Close a confirmation"),
		About: "Ends a request for a confirmation without one: the person takes it back, or who looks after people says why not. Also ticks off an interim reference that was handed over on paper."},
		func(d *hr.Do, in no) (hr.Confirmation, error) {
			c, err := d.CloseConfirmation(in.ID, in.Why)
			if err == nil {
				h.about(d, c.Person)
			}
			return c, err
		})

	type asked struct {
		Words string `json:"words" jsonschema:"the question as the person put it"`
	}
	add(h, op.Op{Name: "askHR", Kind: op.Write, Title: t("Eine Frage gestellt", "Asked a question"), Does: t("Eine Frage stellen", "Ask a question"),
		About: "Hands a question that no rule and no paper answers to who looks after people, such as whether one may work from abroad for two weeks. Look at listHouseRules first: often it was answered before."},
		func(d *hr.Do, in asked) (hr.Question, error) {
			q, err := d.AskHR(in.Words)
			if err != nil {
				return q, err
			}
			return q, h.tellAskedHR(d, "question-"+q.ID, Text{DE: q.Name + " hat eine Frage", EN: q.Name + " has a question"},
				Text{DE: q.Name + " möchte etwas von dir wissen. Gilt deine Antwort für alle, kannst du sie als Hausregel behalten.", EN: q.Name + " would like to know something. If your answer holds for everyone, you can keep it as a house rule."}, "/settings#house")
		})
	add(h, op.Op{Name: "listQuestions", Kind: op.Read, Title: t("Offene Fragen", "Open questions"), About: "The questions that wait for an answer: the asker's own, or everyone's for who looks after people."},
		func(d *hr.Do, in none) (out struct {
			Questions []hr.Question `json:"questions"`
		}, err error) {
			out.Questions, err = d.Questions()
			return out, err
		})
	type answer struct {
		ID     string `json:"id"`
		Answer string `json:"answer"`
		Rule   string `json:"rule,omitempty" jsonschema:"to keep the answer as a house rule for everyone: the question in general words, without anything about who asked"`
	}
	add(h, op.Op{Name: "answerQuestion", Kind: op.Reach, Title: t("Eine Frage beantwortet", "Answered a question"), Does: t("Eine Frage beantworten", "Answer a question"),
		About: "Answers a question of someone who works here, for who looks after people. With rule the answer is kept as a house rule that everyone reads."},
		func(d *hr.Do, in answer) (hr.Question, error) {
			q, err := d.AnswerQuestion(in.ID, in.Answer, in.Rule)
			if err != nil {
				return q, err
			}
			h.about(d, q.Person)
			p, _, err := d.Lead(q.Person)
			if err != nil {
				return q, err
			}
			return q, h.letter(d, "answer-"+q.ID, d.Lang(), hr.Letter{To: p, Page: "/", Button: Text{DE: "Antwort lesen", EN: "Read the answer"},
				Subject: Text{DE: q.By + " hat dir geantwortet", EN: q.By + " has answered you"},
				Body:    Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nauf deine Frage gibt es eine Antwort.", EN: "Hello " + hr.First(p.Name) + ",\n\nthere is an answer to your question."}})
		}, op.Card(func(ctx context.Context, in answer) (string, string) {
			l, err := Look(ctx, h, func(d *hr.Do) ([]hr.Question, error) { return d.Questions() })
			i := slices.IndexFunc(l, func(q hr.Question) bool { return q.ID == in.ID })
			if err != nil || i < 0 {
				return "", ""
			}
			q, say := brief(l[i].Words, 100), brief(in.Answer, 200) // both, for whoever says yes to this line alone
			return t(l[i].Name+" auf „"+q+"“ antworten: „"+say+"“", "Answer "+l[i].Name+" on “"+q+"”: “"+say+"”").In(who.From(ctx).Lang), ref("question", in.ID)
		}), shows(h, func(d *hr.Do, in answer) (hr.Text, error) {
			x := hr.Text{}
			if len([]rune(in.Answer)) > 200 {
				x = same(in.Answer)
			}
			if in.Rule != "" {
				x.DE = strings.TrimSpace(x.DE + "\n\nDie Antwort steht danach als Hausregel für alle da: " + in.Rule)
				x.EN = strings.TrimSpace(x.EN + "\n\nThe answer then stands as a house rule for everyone: " + in.Rule)
			}
			return x, nil
		}))
	add(h, op.Op{Name: "readAnswer", Kind: op.Write, Title: t("Antwort gelesen", "Read an answer"), Does: t("Antwort als gelesen vermerken", "Mark an answer as read"), About: "The person has read the answer to their question, so it no longer waits for them. A question without an answer is taken back."},
		func(d *hr.Do, in byID) (hr.Question, error) { return d.ReadAnswer(in.ID) })
	add(h, op.Op{Name: "listHouseRules", Kind: op.Read, Title: t("Hausregeln", "House rules"),
		About: "How things are done in this company, as who looks after people has answered it before: each with the question, the answer, who said it and when. Look here first when someone asks what is allowed or usual here."},
		func(d *hr.Do, in none) (out struct {
			Rules []hr.HouseRule `json:"rules"`
		}, err error) {
			out.Rules, err = d.HouseRules()
			return out, err
		})
	type rule struct {
		ID       string `json:"id,omitempty" jsonschema:"to change one"`
		Question string `json:"question" jsonschema:"what it answers, in general words"`
		Answer   string `json:"answer"`
	}
	add(h, op.Op{Name: "keepHouseRule", Kind: op.Write, Retold: []string{"answer"}, Rare: true, Title: t("Hausregel geschrieben", "Wrote a house rule"), Does: t("Hausregel schreiben", "Write a house rule"), About: "Writes a house rule for everyone, or changes one. It tells nobody: when everyone should hear of it, giveBriefing comes next (next is that call). Only for who looks after people."},
		func(d *hr.Do, in rule) (hr.HouseRule, error) {
			if err := h.byPerson(d); err != nil {
				return hr.HouseRule{}, err
			}
			return d.KeepHouseRule(hr.HouseRule{ID: in.ID, Question: in.Question, Answer: in.Answer})
		})
	add(h, op.Op{Name: "dropHouseRule", Kind: op.Write, Rare: true, Title: t("Hausregel gelöscht", "Dropped a house rule"), Does: t("Hausregel löschen", "Drop a house rule"), About: "Takes a house rule away that no longer holds."},
		func(d *hr.Do, in byID) (none, error) { return none{}, d.DropHouseRule(in.ID) })
}

// tellAskedHR writes to who looks after people that someone needs them, without saying what it is
// about: a mail is read over shoulders.
func (h *HR) tellAskedHR(d *hr.Do, key string, subject, body Text, page string) error {
	to, err := d.HRPeople()
	if err != nil {
		return err
	}
	for _, p := range to {
		if p.ID == d.By.ID {
			continue
		}
		if err := h.letter(d, key+"-"+p.ID, d.Lang(), hr.Letter{To: p, Page: page, Button: Text{DE: "Ansehen", EN: "Have a look"}, Subject: subject,
			Body: Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + body.DE, EN: "Hello " + hr.First(p.Name) + ",\n\n" + body.EN}}); err != nil {
			return err
		}
	}
	return nil
}

// opened notes that someone reads a paper they had asked for, so the word about it goes.
func (h *HR) opened(d *hr.Do, paper string) error {
	if fresh, err := d.NewPaper(paper); err != nil || !fresh || who.From(d.Ctx).Via != who.Page {
		return err
	}
	return Quiet(d.Ctx, h, func(q *hr.Do) error { q.By = d.By; return q.OpenedPaper(paper) })
}

// paperPages is every paper that is written here as a PDF on the company's letterhead.
func (h *HR) paperPages(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /api/papers/{file}", h.signed(func(w http.ResponseWriter, r *http.Request) error {
		id, _ := strings.CutSuffix(r.PathValue("file"), ".pdf")
		type sheet struct {
			hr.Paper
			hr.Settings
		}
		x, err := Look(r.Context(), h, func(d *hr.Do) (x sheet, err error) {
			if x.Paper, err = d.Paper(id); err != nil {
				return x, err
			}
			x.Settings, err = d.Settings()
			return x, err
		})
		if err != nil {
			return err
		}
		b, err := paperPDF(x.Paper, x.Settings)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Security-Policy", "sandbox")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(x.Title)+".pdf")
		_, _ = w.Write(b)
		return nil
	}))
}

// paperPDF sets a paper. One that begins with its own headline keeps that as the title.
func paperPDF(p hr.Paper, s hr.Settings) ([]byte, error) {
	title, words := p.Title, strings.TrimSpace(p.Words)
	if rest, ok := strings.CutPrefix(words, "# "); ok {
		title, words, _ = strings.Cut(rest, "\n")
	}
	made, _ := time.Parse(time.RFC3339, cmp.Or(p.Agreed, p.Sent, p.Made))
	return letter.PDF(letter.Sheet{Lang: tongue(words, s.Lang), Company: s.Company, Street: s.Street, Town: s.Town, Title: title, Words: words, Made: made})
}
