package ops

import (
	"context"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// forgets is what everyone may ask of whoever keeps data about them: that it goes (article 17 GDPR), how long it
// stays, and who looked at it. exportPerson, the copy of it all, is in archive.go.
func (h *HR) forgets() {
	type in struct {
		Person    string   `json:"person,omitempty" jsonschema:"somebody who has left, or who was entered by mistake: their id from listStaff"`
		Applicant string   `json:"applicant,omitempty" jsonschema:"instead of person: somebody who applied, the id of the application"`
		Keep      []string `json:"keep,omitempty" jsonschema:"ids of loose papers that are still needed for a claim and stay with the file"`
		Tell      bool     `json:"tell,omitempty" jsonschema:"write to them what was deleted, what stays, why and until when: the law wants them to get an answer within a month"`
	}
	look := func(d *hr.Do, in in, do bool) (hr.Forgetting, hr.Gone, error) {
		if in.Applicant != "" {
			return d.ForgetApplicant(in.Applicant)
		}
		if in.Person == "" {
			return hr.Forgetting{}, hr.Gone{}, fault.New(400, "whom", "Um wen geht es? | | Nenn den Menschen oder die Bewerbung.", "Who is it about? | | Name the person or the application.")
		}
		return d.Forget(in.Person, in.Keep, do)
	}
	add(h, op.Op{Name: "lookAtForgetting", Kind: op.Read, Rare: true, Title: t("Nachgesehen, was gelöscht werden kann", "See what can be deleted"),
		About: "What forgetPerson would do for somebody who left or applied: what goes for good, what has to stay by which law and until when, which loose papers go with it, and what is better done before (first). It changes nothing. Read it out before you ask for the yes. Somebody who still works here cannot be deleted; the answer says so and why."},
		func(d *hr.Do, in in) (hr.Forgetting, error) {
			f, _, err := look(d, in, false)
			return f, err
		})
	try := checks(h, func(d *hr.Do, in in) (hr.Forgetting, error) {
		f, _, err := look(d, in, false)
		return f, err
	})
	op.Add(h.k.R, op.Op{Name: "forgetPerson", Kind: op.Final, Rare: true, Title: t("Daten eines Menschen gelöscht", "Deleted somebody's data"), Does: t("Daten eines Menschen löschen", "Delete somebody's data"), Lasting: t("Gelöscht ist gelöscht, so will es der Datenschutz.", "Deleted for good, as data protection wants it.").Both(),
		About: "Deletes for good what nobody needs any more about somebody who left, who applied, or who was entered by mistake, when they ask for it (article 17 GDPR), from the history, the cards and the talks too. What a law asks for stays, and goes by itself on the day the answer names. Old applications go by themselves eight months after a no, files three years after the year somebody left. Call lookAtForgetting first."},
		func(ctx context.Context, in in) (out hr.Forgetting, err error) {
			if err = h.meet(ctx); err != nil {
				return out, err
			}
			err = h.k.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				var g hr.Gone
				if out, err = Work(ctx, h, func(d *hr.Do) (f hr.Forgetting, err error) {
					f, g, err = look(d, in, true)
					if err == nil && in.Tell && f.Mail != "" {
						err = h.canMail(d.Ctx)
					}
					return f, err
				}); err != nil {
					return err
				}
				if err := h.drop(ctx, g); err != nil || !in.Tell || out.Mail == "" {
					return err
				}
				// After the deleting, or the answer would go with everything else that names them.
				_, err := Work(ctx, h, func(d *hr.Do) (none, error) {
					s, err := d.Settings()
					if err != nil {
						return none{}, err
					}
					lang := h.k.Lang()
					subject, body := out.Answer(s.Company)
					return none{}, h.post(d, "forgotten-"+in.Person+in.Applicant, mailOut{To: out.Mail, Name: out.Name, Subject: subject.In(lang), Text: body.In(lang)})
				})
				return err
			})
			lang := who.From(ctx).Lang
			for _, l := range [][]hr.Portion{out.Goes, out.Stays} {
				for i := range l {
					l[i].What.Speak(lang)
					if l[i].Why != nil {
						why := *l[i].Why
						why.Speak(lang)
						l[i].Why = &why
					}
				}
			}
			return out, err
		}, try, op.Card(func(ctx context.Context, in in) (string, string) {
			f, _ := Look(ctx, h, func(d *hr.Do) (hr.Forgetting, error) {
				f, _, err := look(d, in, false)
				return f, err
			})
			lang := who.From(ctx).Lang
			if in.Applicant != "" {
				return t("Bewerbung von "+f.Name+" für immer löschen", "Delete the application by "+f.Name+" for good").In(lang), ref("applicant", in.Applicant)
			}
			return t("Daten von "+f.Name+" für immer löschen", "Delete the data of "+f.Name+" for good").In(lang), ref("person", in.Person)
		}), shows(h, func(d *hr.Do, in in) (hr.Text, error) {
			f, _, err := look(d, in, false)
			return f.Before(in.Keep, in.Tell), err
		}))
	paperTry := tries(h, func(d *hr.Do, in byID) (hr.Paper, error) {
		p, _, err := d.ForgetPaper(in.ID)
		return p, err
	})
	op.Add(h.k.R, op.Op{Name: "forgetPaper", Kind: op.Final, Rare: true, Title: t("Dokument gelöscht", "Deleted a paper"), Does: t("Dokument löschen", "Delete a paper"), Lasting: t("Gelöscht ist gelöscht, so will es der Datenschutz.", "Deleted for good, as data protection wants it.").Both(),
		About: "Deletes one paper of a file for good, with its file and what the history says about it: a warning that has had its time, a draft nobody needs, one that got into the wrong file. The contract somebody works by stays."},
		func(ctx context.Context, in byID) (done, error) {
			if err := h.meet(ctx); err != nil {
				return done{}, err
			}
			err := h.k.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				var g hr.Gone
				if _, err := Work(ctx, h, func(d *hr.Do) (p hr.Paper, err error) {
					p, g, err = d.ForgetPaper(in.ID)
					return p, err
				}); err != nil {
					return err
				}
				return h.drop(ctx, g)
			})
			return done{err == nil}, err
		}, paperTry, op.Card(func(ctx context.Context, in byID) (string, string) {
			x, err := Look(ctx, h, func(d *hr.Do) (string, error) {
				p, err := d.Paper(in.ID)
				if err != nil {
					return "", err
				}
				return p.Title + " (" + d.Name(p.Person) + ")", nil
			})
			if err != nil {
				return "", ""
			}
			return t(x+" für immer löschen", "Delete "+x+" for good").In(who.From(ctx).Lang), ref("paper", in.ID)
		}))
	type looks struct {
		Looks []hr.Glance `json:"looks"`
	}
	add(h, op.Op{Name: "listLooks", Kind: op.Read, Rare: true, Title: t("Wer in eine Akte gesehen hat", "Who looked into a file"),
		About: "The days on which who looks after people opened somebody's file, a paper, a payslip or an accident of theirs, for the last year. Without a person: the asker's own. The person reads the day and what was opened; the names of colleagues only who looks after people reads."},
		func(d *hr.Do, in byPerson) (looks, error) {
			l, err := d.Looks(in.Person)
			return looks{l}, err
		})
	type periods struct {
		Periods []hr.Period `json:"periods"`
	}
	add(h, op.Op{Name: "listPeriods", Kind: op.Read, Title: t("Wie lange was bleibt", "How long things stay"),
		About: "How long the app keeps what it knows about people, by which law, before it deletes it by itself every night. For anyone who asks how long something stays."},
		func(*hr.Do, none) (periods, error) { return periods{hr.Periods()}, nil })
}

// looked writes down that who looks after people opened something of somebody's file, once a day.
func (h *HR) looked(d *hr.Do, person, what string) error {
	if fresh, err := d.NewLook(person, what); err != nil || !fresh {
		return err
	}
	return Quiet(d.Ctx, h, func(q *hr.Do) error { q.By = d.By; return q.Looked(person, what) })
}
