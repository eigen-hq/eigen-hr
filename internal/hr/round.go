package hr

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Note is something the app did by rule or told someone.
type Note struct {
	Key    string `json:"-"`
	Person string `json:"person,omitempty"` // who it is for; empty: who looks after people
	About  string `json:"about,omitempty"`
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Words  Text   `json:"words"`
}

func scanNote(r scanner) (n Note, err error) {
	return n, r.Scan(&n.Key, &n.Person, &n.About, &n.Kind, &n.At, js[Text]{&n.Words})
}

func (d *Do) note(n Note) error {
	return d.exec(`INSERT INTO notes (key, person, about, kind, at, words) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (key) DO NOTHING`, n.Key, n.Person, n.About, n.Kind, d.stamp(), asJSON(n.Words))
}

// Notes are what was done without the asker, newest first.
func (d *Do) Notes(since civil.Date, most int) ([]Note, error) {
	return list(d, scanNote, `SELECT key, person, about, kind, at, words FROM notes WHERE at >= ? AND (person = ? AND person <> '' OR person = '' AND ?) ORDER BY at DESC LIMIT ?`, since, d.By.ID, d.By.HR, most)
}

// Letter is a mail to someone who works here, or soon will.
type Letter struct {
	To      Person
	Subject Text
	Body    Text
	Page    string // where the button leads
	Button  Text
}

// Round is the app's own work once a day: it tells people what they need to
// know in time, does what a rule can do, and deletes what has to go. Each
// thing happens once; the round can run again at any time.
func (d *Do) Round() ([]Letter, error) {
	r := &round{Do: d, day: d.today()}
	for _, f := range []func() error{r.leaveWord, r.waiting, r.openDays, r.jobSeeking, r.hello, r.steps, r.forget} {
		if err := f(); err != nil {
			return r.out, err
		}
	}
	return r.out, nil
}

type round struct {
	*Do
	day civil.Date
	out []Letter
}

// once notes a thing and sends its letter, unless that happened before.
func (r *round) once(n Note, l *Letter) error {
	if ok, err := r.touched(`INSERT INTO notes (key, person, about, kind, at, words) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (key) DO NOTHING`, n.Key, n.Person, n.About, n.Kind, r.stamp(), asJSON(n.Words)); err != nil || !ok {
		return err
	}
	if l != nil && (l.To.Mail != "" || l.To.OwnMail != "") {
		r.out = append(r.out, *l)
	}
	return nil
}

func (r *round) here() ([]Person, error) {
	return list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND (end = '' OR end >= ?) ORDER BY name`, r.day, r.day)
}

func (r *round) hr() ([]Person, error) {
	s, err := r.Settings()
	if err != nil {
		return nil, err
	}
	all, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE active = 1`)
	return slices.DeleteFunc(all, func(p Person) bool { return p.Username == "" || !slices.Contains(s.HR, p.Username) }), err
}

// leaveWord tells everyone at the start of the year, and once more in
// October, how much leave they have and when it lapses. Leave only lapses
// for who was told (BAG 9 AZR 541/15).
func (r *round) leaveWord() error {
	year := r.day.Year()
	autumn := r.day.Month() >= time.October
	if r.day.Month() > time.March && !autumn || r.day.Month() == time.January && r.day.Day() < 2 {
		return nil
	}
	people, err := r.here()
	if err != nil {
		return err
	}
	for _, p := range people {
		y, err := r.leaveOf(p, year)
		if err != nil {
			return err
		}
		key := fmt.Sprintf("leave-%d-%s", year, p.ID)
		open := y.Left
		if autumn {
			key += "-autumn"
			if open <= 0 {
				continue
			}
		}
		if _, was, err := one(r.Do, text, `SELECT key FROM notes WHERE key = ?`, key); err != nil || was {
			if err != nil {
				return err
			}
			continue
		}
		days := daysText(open)
		de := fmt.Sprintf("Hallo %s,\n\nfür %d hast du noch %s Urlaub", first(p.Name), year, strings.Replace(days.DE, "einen Tag", "1 Tag", 1))
		en := fmt.Sprintf("Hello %s,\n\nyou have %s of leave left for %d", first(p.Name), days.EN, year)
		if y.Carried-y.Lapsed > 0 {
			c := daysText(y.Carried - y.Lapsed)
			de += fmt.Sprintf(", davon %s aus %d", c.DE, year-1)
			en += fmt.Sprintf(", %s of them from %d", c.EN, year-1)
		}
		if y.Planned > 0 {
			c := daysText(y.Planned)
			de += fmt.Sprintf(". Weitere %s sind schon geplant", c.DE)
			en += fmt.Sprintf(". Another %s are planned already", c.EN)
		}
		de += fmt.Sprintf(".\n\nBitte nimm ihn so rechtzeitig, dass du ihn bis zum 31. Dezember %d genommen hast. Tust du das nicht, obwohl du es könntest, verfällt er am Ende des Jahres.", year)
		en += fmt.Sprintf(".\n\nPlease take it in time, so that it is taken by 31 December %d. If you do not, although you could, it lapses at the end of the year.", year)
		if !y.Lapses.IsZero() {
			de += " Was aus dem letzten Jahr übrig ist, verfällt am " + german(y.Lapses) + "."
			en += " What is left from last year lapses on " + y.Lapses.Time().Format("2 January 2006") + "."
		}
		de += " Können dringende Gründe in der Firma oder bei dir das verhindern, sag uns Bescheid, dann nehmen wir ihn mit ins nächste Jahr."
		en += " If urgent reasons at work or on your side keep you from it, tell us and it comes along into the next year."
		if err := r.once(Note{Key: key, Person: p.ID, About: p.ID, Kind: "leave-word", Words: Text{"Dir gesagt, wie viel Urlaub du noch hast", "Told you how much leave you have left"}},
			&Letter{To: p, Subject: Text{fmt.Sprintf("Dein Urlaub %d", year), fmt.Sprintf("Your leave in %d", year)}, Body: Text{de, en}, Page: "/leave", Button: Text{"Urlaub planen", "Plan leave"}}); err != nil {
			return err
		}
		if err := r.exec(`INSERT INTO told (person, year, at, days, words) VALUES (?, ?, ?, ?, ?) ON CONFLICT (person, year) DO UPDATE SET at = excluded.at, days = excluded.days, words = excluded.words`, p.ID, year, r.stamp(), open, de); err != nil {
			return err
		}
	}
	return nil
}

// waiting reminds who decides of a leave they have not answered.
func (r *round) waiting() error {
	l, err := list(r.Do, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'asked' AND asked < ?`, r.Now.UTC().Add(-48*time.Hour).Format(time.RFC3339))
	if err != nil {
		return err
	}
	for _, a := range l {
		p, err := r.person(a.Person)
		if err != nil {
			return err
		}
		if p.Lead == "" {
			continue
		}
		lead, err := r.person(p.Lead)
		if err != nil {
			return err
		}
		at := stretch(a.First, a.Last)
		if err := r.once(Note{Key: "waits-" + a.ID, Person: lead.ID, About: p.ID, Kind: "leave-waits", Words: Text{"An den Antrag von " + p.Name + " erinnert", "Reminded you of the request by " + p.Name}},
			&Letter{To: lead, Subject: Text{first(p.Name) + " wartet auf deine Antwort", first(p.Name) + " is waiting for your answer"}, Page: "/", Button: Text{"Antworten", "Answer"},
				Body: Text{fmt.Sprintf("Hallo %s,\n\n%s hat %s um freie Tage gebeten und wartet seit zwei Tagen auf eine Antwort. Was dafür und dagegen spricht, steht dabei.", first(lead.Name), p.Name, at.DE), fmt.Sprintf("Hello %s,\n\n%s asked for time off %s and has been waiting for an answer for two days. What speaks for and against it is next to it.", first(lead.Name), p.Name, at.EN)}}); err != nil {
			return err
		}
	}
	return nil
}

// openDays reminds people on Mondays of days they have not told.
func (r *round) openDays() error {
	if r.day.Weekday() != time.Monday {
		return nil
	}
	people, err := r.here()
	if err != nil {
		return err
	}
	for _, p := range people {
		s, err := r.Days(p.ID, civil.Span{From: r.day, To: r.day}, nil)
		if err != nil {
			return err
		}
		if s.Open == 0 || s.Days[0].State == "away" {
			continue
		}
		n := Text{fmt.Sprintf("%d Tage", s.Open), fmt.Sprintf("%d days", s.Open)}
		if s.Open == 1 {
			n = Text{"ein Tag", "one day"}
		}
		if err := r.once(Note{Key: "days-" + r.day.String() + "-" + p.ID, Person: p.ID, About: p.ID, Kind: "days", Words: Text{"An offene Tage erinnert", "Reminded you of open days"}},
			&Letter{To: p, Subject: Text{"Stimmt das so? Deine letzten Tage", "Is that right? Your last days"}, Page: "/time", Button: Text{"Ansehen und bestätigen", "Look and confirm"},
				Body: Text{"Hallo " + first(p.Name) + ",\n\nbei deiner Arbeitszeit fehlt noch dein Ja: " + n.DE + ". Ich habe alles so ausgefüllt, wie deine Tage sonst sind. Einmal ansehen genügt.", "Hello " + first(p.Name) + ",\n\nyour working time still needs your yes: " + n.EN + ". I filled everything in the way your days usually are. One look is enough."}}); err != nil {
			return err
		}
	}
	return nil
}

// jobSeeking tells people whose job ends to register in time: three months
// before, or within three days if it is sooner (section 38 SGB III). The
// company has to say so (section 2 (2) SGB III).
func (r *round) jobSeeking() error {
	l, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? AND end >= ? AND end <= ?`, r.day, r.day, r.day.Add(100))
	if err != nil {
		return err
	}
	for _, p := range l {
		by := civil.Max(p.End.AddMonths(-3), r.day.Add(3))
		if err := r.once(Note{Key: "seek-" + p.ID + "-" + p.End.String(), Person: p.ID, About: p.ID, Kind: "job-seeking", Words: Text{"Dir gesagt, dass du dich arbeitsuchend melden solltest", "Told you to register as looking for work"}},
			&Letter{To: p, Subject: Text{"Bitte melde dich rechtzeitig arbeitsuchend", "Please register as looking for work in time"}, Page: "/me", Button: Text{"Meine Akte", "My file"},
				Body: Text{"Hallo " + first(p.Name) + ",\n\ndein Vertrag endet am " + german(p.End) + ". Falls du danach noch nichts Neues hast, melde dich bis zum " + german(by) + " bei der Agentur für Arbeit arbeitsuchend, das geht online. Sonst kann das Arbeitslosengeld eine Woche später beginnen. Such auch selbst nach einer neuen Stelle.\n\nBleibst du bei uns, brauchst du nichts zu tun.",
					"Hello " + first(p.Name) + ",\n\nyour contract ends on " + p.End.Time().Format("2 January 2006") + ". If you have nothing new after that, register as looking for work with the employment agency by " + by.Time().Format("2 January 2006") + ", it works online. Otherwise unemployment benefit may start a week later. Do look for a new job yourself as well.\n\nIf you stay with us, there is nothing to do."}}); err != nil {
			return err
		}
	}
	return nil
}

// hello tells the team the day before that someone new comes.
func (r *round) hello() error {
	next := r.day.Add(1)
	for next.Weekday() == time.Saturday || next.Weekday() == time.Sunday {
		next = next.Add(1)
	}
	l, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE start > ? AND start <= ?`, r.day, next)
	if err != nil {
		return err
	}
	for _, p := range l {
		team, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE id <> ? AND active = 1 AND start <> '' AND start <= ? AND (end = '' OR end > ?) AND (team <> '' AND team = ? OR id = ?)`, p.ID, r.day, r.day, p.Team, p.Lead)
		if err != nil {
			return err
		}
		as := Text{"", ""}
		if p.Title != "" {
			as = Text{" als " + p.Title, " as " + p.Title}
		}
		for _, t := range team {
			if err := r.once(Note{Key: "hello-" + p.ID + "-" + t.ID, Person: t.ID, About: p.ID, Kind: "hello", Words: Text{p.Name + " fängt am " + short(p.Start).DE + " an", p.Name + " starts on " + short(p.Start).EN}},
				&Letter{To: t, Subject: Text{p.Name + " fängt bei euch an", p.Name + " is joining you"}, Page: "/people", Button: Text{"Wer ist wer", "Who is who"},
					Body: Text{"Hallo " + first(t.Name) + ",\n\nam " + german(p.Start) + " fängt " + p.Name + as.DE + " in eurem Team an. Ein freundliches Hallo am ersten Morgen macht viel aus.", "Hello " + first(t.Name) + ",\n\non " + p.Start.Time().Format("2 January 2006") + " " + p.Name + " starts in your team" + as.EN + ". A friendly hello on the first morning means a lot."}}); err != nil {
				return err
			}
		}
		if err := r.stepDone(p.ID, "hello", "rule", ""); err != nil {
			return err
		}
	}
	return nil
}

// steps writes one mail a day to who has something to do for someone who
// comes or goes, on the day it is due.
func (r *round) steps() error {
	l, err := list(r.Do, scanStep, `SELECT `+stepCols+` FROM steps WHERE done = '' AND who <> 'app' AND due <> '' AND due <= ? ORDER BY due, pos`, r.day)
	if err != nil {
		return err
	}
	hr, err := r.hr()
	if err != nil {
		return err
	}
	type todo struct {
		p     Person
		lines []Text
	}
	to := map[string]*todo{}
	order := []string{}
	for _, s := range l {
		p, err := r.person(s.Person)
		if err != nil {
			return err
		}
		var who []Person
		switch {
		case s.Who == "person":
			who = []Person{p}
		case s.Who == "lead" && p.Lead != "":
			lead, err := r.person(p.Lead)
			if err != nil {
				return err
			}
			who = []Person{lead}
		default:
			who = hr
		}
		t := Text{s.Title, s.Title}
		if x, ok := StepText[s.Plan+"/"+s.Key]; ok {
			t = x.Title
		}
		if s.Who != "person" {
			t = Text{p.Name + ": " + t.DE, p.Name + ": " + t.EN}
		}
		for _, w := range who {
			ok, err := r.touched(`INSERT INTO notes (key, person, about, kind, at, words) VALUES (?, ?, ?, 'step', ?, ?) ON CONFLICT (key) DO NOTHING`, "step-"+s.ID+"-"+w.ID, w.ID, p.ID, r.stamp(), asJSON(Text{"Erinnert: " + t.DE, "Reminded: " + t.EN}))
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			if to[w.ID] == nil {
				to[w.ID] = &todo{p: w}
				order = append(order, w.ID)
			}
			to[w.ID].lines = append(to[w.ID].lines, t)
		}
	}
	for _, id := range order {
		t := to[id]
		var de, en strings.Builder
		for _, x := range t.lines {
			de.WriteString("\n- " + x.DE)
			en.WriteString("\n- " + x.EN)
		}
		s := t.lines[0]
		if n := len(t.lines); n > 1 {
			s = Text{fmt.Sprintf("%d Dinge für heute", n), fmt.Sprintf("%d things for today", n)}
		}
		if t.p.Mail != "" || t.p.OwnMail != "" {
			r.out = append(r.out, Letter{To: t.p, Subject: s, Page: "/", Button: Text{"Ansehen", "Have a look"}, Body: Text{"Hallo " + first(t.p.Name) + ",\n\ndas ist jetzt dran:\n" + de.String(), "Hello " + first(t.p.Name) + ",\n\nthis is up now:\n" + en.String()}})
		}
	}
	return nil
}

// forget deletes what may not be kept any longer.
func (r *round) forget() error {
	gone := func(kind string, n int64, one, many Text) error {
		if n == 0 {
			return nil
		}
		t := many
		t.DE, t.EN = fmt.Sprintf(t.DE, n), fmt.Sprintf(t.EN, n)
		if n == 1 {
			t = one
		}
		return r.note(Note{Key: kind + "-" + r.day.String(), Kind: "gone", Words: t})
	}
	del := func(q string, args ...any) (int64, error) {
		x, err := r.DB.ExecContext(r.Ctx, q, args...)
		if err != nil {
			return 0, err
		}
		return x.RowsAffected()
	}
	n, err := del(`DELETE FROM applicants WHERE gone_on <> '' AND gone_on < ?`, r.day)
	if err != nil {
		return err
	}
	if err := gone("gone-applicants", n, Text{"Eine alte Bewerbung gelöscht, die Frist war um", "Deleted an old application, its time was up"}, Text{"%d alte Bewerbungen gelöscht, die Frist war um", "Deleted %d old applications, their time was up"}); err != nil {
		return err
	}
	// The oldest day that may stay: the first whose keep-until is today or later.
	keep := civil.YearStart(r.day.Year() - 2)
	if !law.TimeTo(keep).Before(r.day) {
		if n, err = del(`DELETE FROM days WHERE day < ?`, keep); err != nil {
			return err
		}
		if err := gone("gone-days", n, Text{"Eine Arbeitszeit gelöscht, die Frist war um", "Deleted the working time of a day, its time was up"}, Text{"Arbeitszeiten von %d Tagen gelöscht, die Frist war um", "Deleted the working time of %d days, their time was up"}); err != nil {
			return err
		}
	}
	left, err := list(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE end <> '' AND end < ?`, r.day)
	if err != nil {
		return err
	}
	for _, p := range left {
		if law.FileTo(p.End).Before(r.day) {
			// Time on projects belongs to the projects; without a name it may stay
			// no longer than the file itself.
			if err := r.exec(`DELETE FROM people WHERE id = ?`, p.ID); err != nil {
				return err
			}
			if err := gone("gone-file-"+p.ID, 1, Text{"Eine Personalakte gelöscht, drei Jahre nach dem Ende des Jahres", "Deleted a personnel file, three years after the end of the year"}, Text{}); err != nil {
				return err
			}
		}
	}
	_, err = del(`DELETE FROM notes WHERE at < ? AND kind NOT IN ('return', 'leave-word')`, r.day.AddMonths(-14))
	return err
}
