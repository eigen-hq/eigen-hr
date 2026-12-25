package hr

import (
	"regexp"
	"strings"
)

// Question is what someone asked who looks after people, with the answer.
type Question struct {
	ID       string `json:"id"`
	Person   string `json:"person,omitempty"`
	Name     string `json:"name,omitempty"`
	Words    string `json:"words"`
	Asked    string `json:"asked"`
	Answer   string `json:"answer,omitempty"`
	Answered string `json:"answered,omitempty"`
	By       string `json:"by,omitempty"` // who answered
}

// HouseRule is how things are done here, in the words of who looks after people.
type HouseRule struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	By       string `json:"by"`
	At       string `json:"at"`
	Says     Text   `json:"says,omitzero" jsonschema:"after writing it: who hears of it"`
	Next     *Act   `json:"next,omitempty" jsonschema:"after writing it: the call that has everyone read and confirm it, when they should know"`
}

const questionCols = `q.id, coalesce(q.person, ''), coalesce(p.name, ''), q.words, q.asked, q.answer, q.answered, coalesce(b.name, '')`
const questionFrom = ` FROM questions q LEFT JOIN people p ON p.id = q.person LEFT JOIN people b ON b.id = q.answered_by `

func scanQuestion(r scanner) (q Question, err error) {
	return q, r.Scan(&q.ID, &q.Person, &q.Name, &q.Words, &q.Asked, &q.Answer, &q.Answered, &q.By)
}

// HouseRules are what was answered for everyone, by question. Everyone may read them.
func (d *Do) HouseRules() ([]HouseRule, error) {
	return list(d, func(r scanner) (h HouseRule, err error) {
		q, err := scanQuestion(r)
		return HouseRule{ID: q.ID, Question: q.Words, Answer: q.Answer, By: q.By, At: q.Answered}, err
	}, `SELECT `+questionCols+questionFrom+`WHERE q.person IS NULL ORDER BY q.words COLLATE NOCASE`)
}

// Questions are the open ones: the asker's own, or everyone's for who looks after people.
func (d *Do) Questions() ([]Question, error) {
	return list(d, scanQuestion, `SELECT `+questionCols+questionFrom+`WHERE q.answered = '' AND (q.person = ? OR ?) ORDER BY q.asked`, d.By.ID, d.By.HR)
}

func (d *Do) question(id string) (Question, error) {
	q, ok, err := one(d, scanQuestion, `SELECT `+questionCols+questionFrom+`WHERE q.id = ?`, id)
	if err == nil && (!ok || !d.By.HR && q.Person != d.By.ID) {
		return Question{}, notFound("Diese Frage", "This question")
	}
	return q, err
}

// AskHR asks who looks after people something no rule answers.
func (d *Do) AskHR(words string) (Question, error) {
	if words = strings.TrimSpace(words); words == "" {
		return Question{}, bad("no-question", Text{"Was möchtest du wissen?", "What would you like to know?"}, Text{"Die Frage ist noch leer.", "The question is still empty."}, Text{"Schreib sie in einem Satz.", "Write it in a sentence."})
	}
	p, err := d.may("")
	if err != nil {
		return Question{}, err
	}
	id := newID("q")
	if err := d.exec(`INSERT INTO questions (id, person, words, asked) VALUES (?, ?, ?, ?)`, id, p.ID, clip(words, 2000), d.stamp()); err != nil {
		return Question{}, err
	}
	return d.question(id)
}

// AnswerQuestion answers it. With a rule, the answer stands there for everyone from now on: rule is
// the question in general words, for what someone wrote about themselves is nobody else's business.
func (d *Do) AnswerQuestion(id, answer, rule string) (Question, error) {
	if !d.By.HR {
		return Question{}, errNotYours
	}
	q, err := d.question(id)
	if err != nil {
		return q, err
	}
	if q.Answered != "" {
		return q, fault(409, "answered", Text{"Darauf hat " + q.By + " schon geantwortet.", q.By + " has answered this already."}, Text{"„" + clip(q.Answer, 200) + "“", "“" + clip(q.Answer, 200) + "”"}, Text{"Ist etwas anders, schreib es als Hausregel.", "If something is different, write it as a house rule."}, "keepHouseRule")
	}
	if answer = strings.TrimSpace(answer); answer == "" {
		return q, errNoAnswer
	}
	if err := d.exec(`UPDATE questions SET answer = ?, answered = ?, answered_by = ? WHERE id = ?`, clip(answer, 4000), d.stamp(), d.By.ID, id); err != nil {
		return q, err
	}
	if strings.TrimSpace(rule) != "" {
		if _, err := d.KeepHouseRule(HouseRule{Question: rule, Answer: answer}); err != nil {
			return q, err
		}
	}
	return d.question(id)
}

var errNoAnswer = bad("no-answer", Text{"Die Antwort ist noch leer.", "The answer is still empty."}, Text{"Damit ist niemandem geholfen.", "That helps nobody."}, Text{"Ein Satz genügt.", "One sentence is enough."})

// ReadAnswer notes that who asked has read the answer. One that has none yet is taken back.
func (d *Do) ReadAnswer(id string) (Question, error) {
	q, err := d.question(id)
	switch {
	case err != nil:
		return q, err
	case q.Person != d.By.ID:
		return q, errNotYours
	case q.Answered == "":
		return q, d.exec(`DELETE FROM questions WHERE id = ?`, id)
	}
	return q, d.exec(`UPDATE questions SET opened = ? WHERE id = ? AND opened = ''`, d.stamp(), id)
}

// KeepHouseRule writes a rule or changes one; whoever did it last stands behind it.
func (d *Do) KeepHouseRule(h HouseRule) (HouseRule, error) {
	if !d.By.HR {
		return h, errNotYours
	}
	h.Question, h.Answer = clip(strings.TrimSpace(h.Question), 300), clip(strings.TrimSpace(h.Answer), 4000)
	if h.Question == "" {
		return h, bad("no-question", Text{"Worum geht es in der Regel?", "What is the rule about?"}, Text{"Daran findet man sie wieder.", "It is found by that."}, Text{"Schreib eine kurze Frage dazu.", "Write a short question for it."})
	}
	if h.Answer == "" {
		return h, errNoAnswer
	}
	h.By, h.At = d.Name(d.By.ID), d.stamp()
	h.Says = Text{"Sie steht jetzt bei den Hausregeln. Eine Nachricht hat niemand bekommen. Sollen alle sie kennen, gib sie ihnen zum Lesen und Bestätigen.", "It stands with the house rules now. Nobody got a message. If everyone should know it, give it to them to read and confirm."}
	h.Next = &Act{Op: "giveBriefing", Label: Text{"Allen zum Lesen geben", "Give it to everyone to read"}, In: map[string]any{"title": h.Question, "words": h.Answer}}
	if h.ID == "" {
		h.ID = newID("q")
		return h, d.exec(`INSERT INTO questions (id, words, asked, answer, answered, answered_by, opened) VALUES (?1, ?2, ?4, ?3, ?4, ?5, ?4)`, h.ID, h.Question, h.Answer, h.At, d.By.ID)
	}
	ok, err := d.touched(`UPDATE questions SET words = ?, answer = ?, answered = ?, answered_by = ? WHERE id = ? AND person IS NULL`, h.Question, h.Answer, h.At, d.By.ID, h.ID)
	if err == nil && !ok {
		err = notFound("Diese Regel", "This rule")
	}
	return h, err
}

// DropHouseRule takes a rule away that no longer holds.
func (d *Do) DropHouseRule(id string) error {
	if !d.By.HR {
		return errNotYours
	}
	ok, err := d.touched(`DELETE FROM questions WHERE id = ? AND person IS NULL`, id)
	if err == nil && !ok {
		err = notFound("Diese Regel", "This rule")
	}
	return err
}

func clip(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most])) + " …"
	}
	return s
}

// firstSentence ends at a mark that no abbreviation has: "z. B." goes on.
var firstSentence = regexp.MustCompile(`^[^\n]*?(?:[?!]|\pL{3,}\.)(?:\s|$)|^[^\n]+`)

func (d *Do) waitQuestions() ([]Wait, error) {
	out := []Wait{}
	mine, err := list(d, scanQuestion, `SELECT `+questionCols+questionFrom+`WHERE q.person = ? AND q.answered <> '' AND q.opened = '' ORDER BY q.answered`, d.By.ID)
	if err != nil {
		return nil, err
	}
	for _, q := range mine {
		out = append(out, Wait{ID: q.ID, Kind: "question", Title: Text{q.By + " hat dir geantwortet", q.By + " has answered you"},
			Why: Text{"Du hast gefragt: „" + clip(q.Words, 160) + "“\n\n" + q.Answer, "You asked: “" + clip(q.Words, 160) + "”\n\n" + q.Answer}, Do: &Act{Op: "readAnswer", In: map[string]any{"id": q.ID}, Label: Text{"Danke", "Thanks"}}})
	}
	if !d.By.HR {
		return out, nil
	}
	open, err := d.Questions()
	for _, q := range open {
		if q.Person != d.By.ID {
			// A long one is a headline by its first words, and stands below as they wrote it.
			ask, why := clip(strings.TrimSpace(firstSentence.FindString(q.Words)), 80), Text{"Gilt deine Antwort für alle, behalte sie als Hausregel. Dann bekommt der Nächste sie sofort.", "If your answer holds for everyone, keep it as a house rule. Then the next one gets it at once."}
			if ask != q.Words {
				why = Text{"„" + clip(q.Words, 1200) + "“", "“" + clip(q.Words, 1200) + "”"}
			}
			out = append(out, Wait{ID: q.ID, Kind: "question", Person: q.Person, Name: q.Name, Title: Text{q.Name + " fragt: " + ask, q.Name + " asks: " + ask},
				Why: why, Do: &Act{Op: "answerQuestion", In: map[string]any{"id": q.ID}, Label: Text{"Antworten", "Answer"}, Asks: "answer"}})
		}
	}
	return out, err
}
