package hr

import (
	"fmt"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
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

// Letter is a mail to someone who works here, or soon will.
type Letter struct {
	To      Person
	Subject Text
	Body    Text
	Page    string // where the button leads
	Button  Text
	// Calendar is an entry that goes along.
	Calendar []byte
	Answer   Person // who reads what they answer to the mail; nobody: it is not meant to be answered
	Between  bool   // two people: nobody else hears of it, not even that it did not get out
}

// Round is the app's own work once a day: it tells people what they need to
// know in time and does what a rule can do. Each thing happens once; the
// round can run again at any time. What has to go is in Due.
func (d *Do) Round() ([]Letter, error) {
	r := &round{Do: d, day: d.today()}
	for _, f := range []func() error{r.comes, r.leaveWord, r.closings, r.cleared, r.waiting, r.wishes, r.courses, r.talks, r.openDays, r.jobSeeking, r.hello, r.heirs, r.farewell, r.adsOver, r.meets, r.steps, r.proofs, r.far, r.shifts, r.accidents} {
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

// leaveWord tells everyone how much leave they have and until when they can
// take it: in the first days of the year or of their job, and once more in
// autumn. The word has to come within a week, else a long illness later keeps
// the leave (BAG 9 AZR 107/20), and leave only lapses for who was told (BAG 9
// AZR 541/15). Who has no address is not told and keeps it.
func (r *round) leaveWord() error {
	year := r.day.Year()
	if r.day == civil.YearStart(year) {
		return nil
	}
	s, err := r.Settings()
	if err != nil {
		return err
	}
	people, err := r.here()
	if err != nil {
		return err
	}
	l, err := list(r.Do, text, `SELECT person || ' ' || substr(at, 1, 10) FROM told WHERE year = ?`, year)
	if err != nil {
		return err
	}
	said := map[string]civil.Date{}
	for _, x := range l {
		who, at, _ := strings.Cut(x, " ")
		said[who], _ = civil.Parse(at)
	}
	for _, p := range people {
		key := fmt.Sprintf("leave-%d-%s", year, p.ID)
		if at, ok := said[p.ID]; ok {
			if key += "-autumn"; r.day.Month() < time.October || at.After(r.day.Add(-60)) {
				continue
			}
		}
		if _, was, err := one(r.Do, text, `SELECT key FROM notes WHERE key = ?`, key); err != nil {
			return err
		} else if was || p.Mail == "" && p.OwnMail == "" {
			continue
		}
		y, err := r.leaveOf(p, year)
		if err != nil {
			return err
		}
		if y.Unsure || y.Left+y.Planned <= 0 {
			continue // how much it is has to be known first; nothing is left to say
		}
		// The word itself decides when older days go, so the account is read
		// again with it.
		tell := func(words string) error {
			return r.exec(`INSERT INTO told (person, year, at, days, words) VALUES (?, ?, ?, ?, ?) ON CONFLICT (person, year) DO UPDATE SET at = excluded.at, days = excluded.days, words = excluded.words`, p.ID, year, r.stamp(), y.Left, words)
		}
		if err := tell(""); err != nil {
			return err
		}
		if y, err = r.leaveOf(p, year); err != nil {
			return err
		}
		body := leaveLetter(p, y, facts(year, p.Start, r.day, nil, true, s.Lapse).March)
		if err := tell(body.DE); err != nil {
			return err
		}
		if err := r.once(Note{Key: key, Person: p.ID, About: p.ID, Kind: "leave-word", Words: Text{"Dir gesagt, wie viel Urlaub du noch hast", "Told you how much leave you have left"}},
			&Letter{To: p, Subject: Text{fmt.Sprintf("Dein Urlaub %d", year), fmt.Sprintf("Your leave in %d", year)}, Body: body, Page: "/leave", Button: Text{"Urlaub planen", "Plan leave"}}); err != nil {
			return err
		}
	}
	return nil
}

// leaveLetter says how much there is and until when. gone is the day the
// account drops what is left of the year: the letter and the account name the
// same one.
func leaveLetter(p Person, y LeaveYear, gone civil.Date) Text {
	days := daysText(y.Left)
	de := fmt.Sprintf("Hallo %s,\n\nfür %d hast du noch %s Urlaub", first(p.Name), y.Year, strings.Replace(days.DE, "einen Tag", "1 Tag", 1))
	en := fmt.Sprintf("Hello %s,\n\nyou have %s of leave left for %d", first(p.Name), days.EN, y.Year)
	if y.Left <= 0 {
		de, en = fmt.Sprintf("Hallo %s,\n\ndein Urlaub für %d ist ganz verplant", first(p.Name), y.Year), fmt.Sprintf("Hello %s,\n\nyour leave for %d is all planned", first(p.Name), y.Year)
	}
	if n := y.Carried - y.Lapsed; n > 0 && y.Left > 0 {
		c := daysText(min(n, y.Left))
		de += fmt.Sprintf(", davon %s aus der Zeit davor", c.DE)
		en += fmt.Sprintf(", %s of them from before", c.EN)
	}
	if y.Planned > 0 && y.Left > 0 {
		c := daysText(y.Planned)
		de += ". " + strings.ToUpper(c.DE[:1]) + c.DE[1:] + " mehr sind schon geplant"
		en += ". Another " + strings.TrimPrefix(c.EN, "a ") + " are planned already"
		if y.Planned == 1 {
			de, en = strings.Replace(de, "Einen Tag mehr sind", "Ein Tag mehr ist", 1), strings.Replace(en, "Another day are", "Another day is", 1)
		}
	}
	if y.Going > 0 && !y.Lapses.IsZero() {
		c := daysText(y.Going)
		de += fmt.Sprintf(".\n\nZuerst dran: %s musst du bis zum %s nehmen, sonst verfällt das", c.DE, german(y.Lapses))
		en += fmt.Sprintf(".\n\nFirst of all: take %s by %s, or they lapse", c.EN, dayEN(y.Lapses))
	}
	if !p.End.IsZero() && p.End.Year() == y.Year {
		return Text{de + ".\n\nBitte nimm ihn bis zu deinem letzten Tag am " + german(p.End) + ". Was dann noch offen ist, wird ausgezahlt.",
			en + ".\n\nPlease take it by your last day, " + dayEN(p.End) + ". What is still open then is paid out."}
	}
	return Text{de + fmt.Sprintf(".\n\nBitte nimm ihn bis zum 31. Dezember %d. Was dann noch übrig ist, kannst du bis zum %s nehmen. Danach verfällt es, wenn du es hättest nehmen können.\n\nGeht es im Betrieb oder bei dir nicht, sag uns früh Bescheid.", y.Year, german(gone)),
		en + fmt.Sprintf(".\n\nPlease take it by 31 December %d. What is left then can be taken until %s. After that it lapses, if you could have taken it.\n\nIf work or something on your side is in the way, tell us early.", y.Year, dayEN(gone))}
}

// cleared agrees on what waited for a reason that is gone: someone gave their
// week back, or the team grew. It is the rule that would have said yes at
// once, had it been like this when they asked.
func (r *round) cleared() error {
	l, err := list(r.Do, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'asked' AND closing = '' AND first > ? ORDER BY asked`, r.day)
	if err != nil {
		return err
	}
	for _, a := range l {
		if len(a.Waits) == 0 {
			continue // nothing stood in the way, so a person wanted to decide
		}
		p, err := r.person(a.Person)
		if err != nil {
			return err
		}
		c, err := r.calendar(p)
		if err != nil {
			return err
		}
		x, err := r.look(p, c, Ask{Person: p.ID, Kind: a.Kind, First: a.First, Last: a.Last, Half: a.Half, Part: a.Part, Occasion: a.Occasion, again: a})
		if err != nil || len(x.Snags) > 0 {
			continue // still open, or they are off then anyway: a person looks at it
		}
		a.State, a.Decided, a.DecidedBy = "yes", r.stamp(), "rule"
		if err := r.saveAbsence(a); err != nil {
			return err
		}
		at := stretch(a.First, a.Last)
		if err := r.once(Note{Key: "clear-" + a.ID, Person: p.ID, About: p.ID, Kind: "leave-clear", Words: Text{"Deinen Urlaub " + at.DE + " zugesagt, jetzt passt es", "Agreed on your leave " + at.EN + ", it works now"}},
			&Letter{To: p, Subject: Text{"Ja, du hast " + at.DE + " frei", "Yes, you are off " + at.EN}, Page: "/leave", Button: Text{"Mein Urlaub", "My leave"},
				Body: Text{fmt.Sprintf("Hallo %s,\n\ndein Wunsch hatte noch gewartet. Jetzt passt es: Du hast %s frei. Es steht schon im Kalender.", first(p.Name), at.DE), fmt.Sprintf("Hello %s,\n\nyour wish was still waiting. Now it works: you are off %s. It is in the calendar already.", first(p.Name), at.EN)}}); err != nil {
			return err
		}
		if p.Lead == "" {
			continue
		}
		if err := r.once(Note{Key: "clear-lead-" + a.ID, Person: p.Lead, About: p.ID, Kind: "leave-clear", Words: Text{first(p.Name) + " hat " + at.DE + " frei, es kommt niemandem mehr in die Quere", first(p.Name) + " is off " + at.EN + ", it is in nobody's way any more"}}, nil); err != nil {
			return err
		}
	}
	return nil
}

// waiting reminds who decides of a leave they have not answered.
func (r *round) waiting() error {
	l, err := list(r.Do, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE state = 'asked' AND closing = '' AND asked < ?`, r.Now.UTC().Add(-48*time.Hour).Format(time.RFC3339))
	if err != nil {
		return err
	}
	for _, a := range l {
		p, err := r.person(a.Person)
		if err != nil {
			return err
		}
		who, err := r.answers(p)
		if err != nil {
			return err
		}
		if who == "" {
			continue
		}
		lead, err := r.person(who)
		if err != nil {
			return err
		}
		at := stretch(a.First, a.Last)
		if err := r.once(Note{Key: "waits-" + a.ID + "-" + lead.ID, Person: lead.ID, About: p.ID, Kind: "leave-waits", Words: Text{"An den Antrag von " + p.Name + " erinnert", "Reminded you of the request by " + p.Name}},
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
		// Not after an apprenticeship in a company (section 38 (1) SGB III).
		if t, err := r.terms(p.ID); err != nil {
			return err
		} else if len(t) > 0 && t[len(t)-1].Kind == "trainee" {
			continue
		}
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
	hr, err := r.HRPeople()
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
		if r.stands(s, p).State == "done" {
			continue
		}
		if _, sent, err := r.lies(p.ID); err != nil {
			return err
		} else if sent && s.Key == "contract" {
			continue // it lies with them already
		}
		var who []Person
		switch {
		case s.Who == "person":
			who = []Person{p}
		case s.Who == "lead":
			id, err := r.answers(p)
			if err != nil {
				return err
			}
			if id == "" {
				who = hr
				break
			}
			lead, err := r.person(id)
			if err != nil {
				return err
			}
			who = []Person{lead}
		default:
			who = hr
		}
		t := s.Title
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
