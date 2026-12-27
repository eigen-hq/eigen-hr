package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Whoever says yes in their own assistant reads there what goes out, word for word, and asking alone sends
// nothing. The same question asked twice is the same, or no yes would ever fit it.
func TestWhatGoesOutIsReadBeforeTheYes(t *testing.T) {
	s := open(t)
	ctx := who.With(t.Context(), who.Person{Sub: "rita", Name: "Rita Sommer", Lang: "de", Via: who.Assistant})
	see := func(do func(d *hr.Do) (string, error)) string {
		t.Helper()
		x, err := Look(ctx, s.h, do)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	applicant := func(stage string) string {
		return see(func(d *hr.Do) (string, error) {
			jobs, err := d.Jobs()
			for _, j := range jobs {
				l, _ := d.Applicants(j.ID)
				if i := slices.IndexFunc(l, func(a hr.Applicant) bool { return a.Stage == stage && (a.Meet != nil) == (stage == "talk") }); i >= 0 {
					return l[i].ID, nil
				}
			}
			return "", err
		})
	}
	mia, nele := s.id("Mia Novak"), s.id("Nele Friedrich")
	draft := see(func(d *hr.Do) (string, error) {
		j, err := d.Jobs()
		return j[slices.IndexFunc(j, func(j hr.Job) bool { return j.State == "draft" })].ID, err
	})
	mails := func() int {
		n, _ := store.One[int](ctx, s.k.DB, `SELECT count(*) FROM kit_job WHERE kind = 'mail'`)
		return n
	}
	// The month before is over on any day, and can go out once it is open again.
	last := s.today().MonthStart().AddMonths(-1)
	s.as("rita.sommer", "takeMonthBack", m{"month": last}, nil)
	before := mails()
	// Next year's summer: the year is said where it is not this one.
	summer := civil.Of(s.today().Year()+1, time.August, 7).Monday()
	week := fmt.Sprintf("vom %d.8. bis %d.8.%d", summer.Day(), summer.Day()+4, summer.Year())
	for _, c := range []struct {
		op    string
		in    m
		reads []string
		not   string
	}{
		{"mailApplicant", m{"id": applicant("new"), "subject": "Eine Frage", "words": "Hallo,\n\nkannst du auch samstags?"}, []string{"An: ", "Betreff: Eine Frage", "kannst du auch samstags?"}, ""},
		{"offerInterview", m{"id": applicant("new")}, []string{"Diese Zeiten haben wir für dich frei", "/meet/…", "Rita Sommer"}, ""},
		{"cancelInterview", m{"id": applicant("talk"), "words": "Der Ofen streikt."}, []string{"Der Ofen streikt."}, ""},
		{"cancelInterview", m{"id": applicant("talk"), "told": true}, []string{"geht keine Mail."}, "Der Ofen"},
		{"mailApplicant", m{"id": applicant("talk"), "subject": "Deine Bewerbung", "words": "Danke dir.", "no": true}, []string{"Der Termin fällt weg, auch in beiden Kalendern: ", "löscht sich am ", "Danke dir."}, ""},
		{"openJob", m{"id": draft}, []string{"Freude am Umgang mit Gästen", "30 Stunden"}, ""},
		{"tellPayroll", m{"person": mia}, []string{"Betreff: Anmeldung: Mia Novak", "IBAN: …2051"}, "DE02"},
		{"keepClosing", m{"first": summer, "last": summer.Add(4)}, []string{"Mails gehen hinaus, an: Ali Demir", "Eine davon:", "bleiben dir noch", week}, ""},
		{"forgetPerson", m{"person": nele, "tell": true}, []string{"Für immer weg:", "Danach geht eine Mail an Nele Friedrich"}, ""},
		{"giveBriefing", m{"title": "Hausordnung", "words": "Die Hintertür bleibt zu."}, []string{"Die Hintertür bleibt zu."}, ""},
		{"namePayroll", m{"mail": "neu@lohn.example"}, []string{"Bisher: ", "@", "Künftig: neu@lohn.example", "alle Gehälter mit Namen"}, ""},
		{"keepStandIn", m{"person": s.id("Lena Vogt"), "standIn": mia}, []string{"Mia sieht in dieser Zeit Abwesenheiten, Zeiten, Pläne und Wünsche von: Ali Demir", "Gehälter und Gründe, warum jemand fehlt, sieht Mia nicht"}, ""},
		{"openAccount", m{"person": nele}, []string{"das Konto nele.friedrich", "schickt die Einladung an nele"}, ""},
		{"takeMonthBack", m{"month": s.today().MonthStart()}, []string{"Was das Lohnbüro schon bekommen hat"}, ""},
		{"keepTrade", m{"trades": []string{"food"}}, []string{"- Bescheinigung vom Gesundheitsamt: Wer mit offenen"}, ""},
		{"handOverMonth", m{"month": last}, []string{"Für den Lohn fehlt bei Ben Krüger: die Bankverbindung.", "Betreff: Lohn " + last.String()[:7], "Anlagen: lohn-"}, ""},
	} {
		raw, _ := json.Marshal(c.in)
		ask := func(ctx context.Context) op.Question {
			t.Helper()
			var q op.Question
			if _, err := s.k.R.Run(op.Asking(ctx, "", true), c.op, raw); !errors.As(err, &q) {
				t.Fatalf("%s: %v", c.op, err)
			}
			return q
		}
		q := ask(ctx)
		for _, w := range c.reads {
			if !strings.Contains(q.Text, w) {
				t.Errorf("%s does not show %q:\n%s", c.op, w, q.Text)
			}
		}
		if c.not != "" && strings.Contains(q.Text, c.not) {
			t.Errorf("%s shows %q:\n%s", c.op, c.not, q.Text)
		}
		if again := ask(ctx); again.State() != q.State() {
			t.Errorf("%s asks something else the second time:\n%s", c.op, again.Text)
		}
	}
	if n := mails(); n != before {
		t.Errorf("only asking lined up %d mails", n-before)
	}
	nobody, _ := json.Marshal(m{"topic": "hours", "person": s.id("Klara Busch")})
	if _, err := s.k.R.Run(op.Asking(ctx, "", true), "remindAbout", nobody); fault.Of(err).Code != "nobody-to-remind" || !strings.Contains(fault.Of(err).Say("de").Detail, "Von Klara Busch fehlt nichts.") {
		t.Errorf("a reminder to nobody: %v", err)
	}
}
