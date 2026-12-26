package hr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// waitTalks is what waits of the talks between two people, and the paper a
// course still needs. One query finds all of it: talks under way, what was
// agreed on and is due, and for who leads somebody the one whose yearly talk
// has been waiting longest.
func (d *Do) waitTalks() ([]Wait, error) {
	if d.By.ID == "" {
		return nil, nil
	}
	today := d.today()
	type row struct {
		what, id, person, lead, name, leadName, state, by, words string
		yearly, wrote                                            bool
		day                                                      civil.Date
	}
	l, err := list(d, func(r scanner) (x row, err error) {
		return x, r.Scan(&x.what, &x.id, &x.person, &x.lead, &x.name, &x.leadName, &x.yearly, &x.state, &x.day, &x.by, &x.words, &x.wrote)
	}, `SELECT 'course', absence, person, '', '', '', 0, '', '', '', '', 0
		FROM courses c WHERE person = ?1 AND file = '' AND EXISTS (SELECT 1 FROM absences WHERE id = c.absence AND state = 'asked')
	UNION ALL
	SELECT 'talk', t.id, t.person, t.lead, p.name, l.name, t.yearly, t.state, t.day, t.by, '', EXISTS (SELECT 1 FROM x_thoughts WHERE talk = t.id AND by = ?1)
		FROM x_talks t JOIN people p ON p.id = t.person JOIN people l ON l.id = t.lead WHERE t.state NOT IN ('done', 'off') AND (t.person = ?1 OR t.lead = ?1)
	UNION ALL
	SELECT 'point', a.id, t.person, t.lead, p.name, l.name, t.yearly, a.who, a.day, '', a.words, 0
		FROM x_agreements a JOIN x_talks t ON t.id = a.talk JOIN people p ON p.id = t.person JOIN people l ON l.id = t.lead
		WHERE t.state = 'done' AND a.done = '' AND CASE a.who WHEN 'company' THEN ?2 ELSE a.day <> '' AND a.day <= ?4 AND
			CASE a.who WHEN 'person' THEN t.person ELSE CASE WHEN t.yearly THEN coalesce(nullif(p.lead, ''), t.lead) ELSE t.lead END END = ?1 END
			AND 'point-' || a.id NOT IN (SELECT wait FROM later WHERE person = ?1 AND until > ?3)
	UNION ALL
	SELECT * FROM (SELECT 'due', p.id, p.id, ?1, p.name, p.title, 1, '', coalesce((SELECT max(day) FROM x_talks WHERE person = p.id AND yearly AND state = 'done'), '') AS was, '', '', 0
		FROM people p WHERE p.id <> ?1 AND (p.lead = ?1 OR p.lead = '' AND ?2) AND p.start <> '' AND p.start <= ?5 AND p.time_from <= ?6 AND (p.end = '' OR p.end > ?7) AND was < ?8
			AND NOT EXISTS (SELECT 1 FROM x_talks WHERE person = p.id AND yearly AND state <> 'done' AND (lead = ?1 OR p.lead = '' OR day >= ?3))
			AND NOT EXISTS (SELECT 1 FROM x_talks WHERE lead = ?1 AND yearly AND (made >= ?9 OR state = 'set' AND day <= ?3))
			AND NOT EXISTS (SELECT 1 FROM absences WHERE person = p.id AND state = 'yes' AND first <= ?3 AND (last = '' OR last >= ?3 OR last >= ?6 AND julianday(last) - julianday(first) > 41))
			AND 'talk-' || p.id NOT IN (SELECT wait FROM later WHERE person = ?1 AND until > ?3)
		ORDER BY was, p.start)`,
		d.By.ID, d.By.HR, today, today.Add(3),
		today.AddMonths(-6), today.Add(-28), today.Add(90), // never in the first months, nor right after the app came, nor before a farewell
		today.AddMonths(-12).Add(14), today.Add(-6)) // once a year, one a week, and first the one that was is written down
	if err != nil {
		return nil, err
	}
	out, due := []Wait{}, false
	for _, x := range l {
		switch {
		case x.what == "course":
			out = append(out, paperWait(x.id, x.person))
		case x.what == "talk":
			if w, ok, err := d.talkWait(Talk{ID: x.id, Person: x.person, Lead: x.lead, Name: x.name, LeadName: x.leadName, Yearly: x.yearly, State: x.state, Day: x.day, by: x.by}, x.wrote); err != nil {
				return nil, err
			} else if ok {
				out = append(out, w)
			}
		case x.what == "point":
			out = append(out, d.pointWait(x.id, x.state, x.words, x.person, x.lead, x.name, x.leadName, x.day))
		case !due && !boss(Person{Title: x.leadName}): // who runs the company has nobody above
			if s, err := d.Settings(); err != nil || !s.Talks {
				return out, err // the company has turned it off, and these rows are the last
			}
			p, err := d.person(x.id)
			if err != nil {
				return nil, err
			}
			day, err := d.quietDay(p, d.By.ID, today.Add(7), true)
			if err != nil {
				continue // the two have no day in common for now
			}
			due = true
			out = append(out, dueWait(p, x.day, day, today))
		}
	}
	return out, nil
}

func dueWait(p Person, was, day, today civil.Date) Wait {
	name, at := first(p.Name), OnDay(day)
	w := Wait{ID: "talk-" + p.ID, Kind: "talk", Person: p.ID, Name: p.Name, Later: true, Title: Text{"Zeit für ein Gespräch mit " + name, "Time for a talk with " + name},
		Why: Text{"Einmal im Jahr in Ruhe reden hilft euch beiden. " + strings.ToUpper(at.DE[:1]) + at.DE[1:] + " seid ihr beide da. " + name + " bekommt eine freundliche Mail mit drei Fragen zum Nachdenken, ohne Noten und ohne Bogen. Von selbst findet es meist nicht statt.",
			"Talking in peace once a year helps you both. You are both here " + at.EN + ". " + name + " gets a kind mail with three questions to think about, no grades and no form. By itself it mostly does not happen."},
		Do: &Act{Op: "proposeOneOnOne", Label: Text{"Tag vorschlagen", "Propose the day"}, In: map[string]any{"person": p.ID, "yearly": true, "day": day}},
		Other: []Act{{Op: "proposeOneOnOne", Label: Text{"Anderer Tag", "Another day"}, In: map[string]any{"person": p.ID, "yearly": true}, Asks: "day"},
			{Op: "putOff", Label: Text{"Jetzt nicht", "Not now"}, In: map[string]any{"wait": "talk-" + p.ID}}}}
	if !was.IsZero() {
		at := monthName(was)
		if was.Before(today.AddMonths(-12)) {
			at = Text{at.DE + was.Time().Format(" 2006"), at.EN + was.Time().Format(" 2006")}
		}
		w.Title = Text{w.Title.DE + ", das letzte war im " + at.DE, w.Title.EN + ", the last one was in " + at.EN}
	}
	return w
}

// talkWait is what a talk under way asks of the asker, if anything.
func (d *Do) talkWait(t Talk, wrote bool) (w Wait, ok bool, err error) {
	mine, today := t.by == d.By.ID, d.today()
	name, page := first(t.With(d.By.ID)), "/oneonone/"+t.ID
	w = Wait{ID: t.ID, Kind: "talk", Person: t.other(d.By.ID), Name: t.With(d.By.ID), Page: page}
	open := func(de, en string) *Act { return &Act{Label: Text{de, en}, Page: page} }
	move := Act{Op: "moveOneOnOne", Label: Text{"Anderer Tag", "Another day"}, In: map[string]any{"id": t.ID}, Asks: "day"}
	switch left := t.Day.Sub(today); {
	case t.State == "asked" && !mine:
		w.Title = Text{name + " möchte mit dir sprechen", name + " would like to talk with you"}
		p, err := d.person(t.Person)
		if err != nil {
			return w, false, err
		}
		day, err := d.quietDay(p, t.Lead, today.Add(1), false)
		if err != nil {
			w.Why, w.Do = Text{"Ein Grund steht nicht dabei, das ist in Ordnung so. Wähl bald einen ruhigen Tag.", "There is no reason with it, and that is fine. Pick a quiet day soon."}, &move
			return w, true, nil
		}
		at := OnDay(day)
		w.Why = Text{"Ein Grund steht nicht dabei, das ist in Ordnung so. " + strings.ToUpper(at.DE[:1]) + at.DE[1:] + " seid ihr beide da. Eine halbe Stunde in Ruhe genügt meist.", "There is no reason with it, and that is fine. You are both here " + at.EN + ". Half an hour in peace is mostly enough."}
		w.Do, w.Other = &Act{Op: "moveOneOnOne", Label: Text{"Tag vorschlagen", "Propose the day"}, In: map[string]any{"id": t.ID, "day": day}}, []Act{move}
	case t.State == "said" && !mine:
		w.Title = Text{name + " hat aufgeschrieben, was ihr vereinbart habt", name + " wrote down what you agreed on"}
		w.Why = Text{"Lies es kurz und ergänz, was fehlt. Es gilt erst, wenn du „Passt so“ sagst.", "Have a short look and add what is missing. It only counts once you say “Fine like this”."}
		w.Do = open("Lesen", "Read it")
	case t.State != "set" || !t.Yearly:
		return w, false, nil // it is the other one's turn, or theirs alone what comes of it
	case t.Lead == d.By.ID && left <= 0:
		w.Title = Text{"Wie war das Gespräch mit " + name + "?", "How was the talk with " + name + "?"}
		w.Why = Text{"Sag mir in ein, zwei Sätzen, was ihr vereinbart habt. Ich mache Punkte daraus, und " + name + " liest sie. Sonst weiß in einem Jahr niemand mehr, was gelten sollte.", "Tell me in a sentence or two what you agreed on. I make points of it, and " + name + " reads them. Otherwise nobody knows in a year what was to hold."}
		if left == 0 {
			w.Title = Text{"Heute sprichst du mit " + name, "Today you talk with " + name}
			w.Why = Text{"Was ihr beide wisst, liegt bereit. Danach genügen zwei Sätze dazu, was ihr vereinbart habt.", "What you both know is laid out. After it, two sentences on what you agreed are enough."}
		}
		w.Do, w.Other = open("Öffnen", "Open it"), []Act{move}
	case t.Person == d.By.ID && left >= 0 && left <= 7 && !wrote:
		at := OnDay(t.Day)
		w.Title = Text{strings.ToUpper(at.DE[:1]) + at.DE[1:] + " sprichst du mit " + name, "You talk with " + name + " " + at.EN}
		w.Why = Text{"Drei kurze Fragen helfen beim Nachdenken. Du musst nichts schreiben, und wenn doch, entscheidest du, ob " + name + " es vorher liest.", "Three short questions help to think about it. You need not write anything, and if you do, you decide whether " + name + " reads it before."}
		w.Do, w.Other, w.Later = open("Ansehen", "Have a look"), []Act{move}, true
	default:
		return w, false, nil
	}
	return w, true, nil
}

// pointWait brings back what was agreed on to whom it belongs.
func (d *Do) pointWait(id, who, words, person, leadID, name, lead string, day civil.Date) Wait {
	w := Wait{ID: "point-" + id, Kind: "talk", Person: person,
		Do:    &Act{Op: "tickAgreement", Label: Text{"Ist erledigt", "It is done"}, In: map[string]any{"id": id, "done": true}},
		Other: []Act{{Op: "putOff", Label: Text{"Später erinnern", "Remind me later"}, In: map[string]any{"wait": "point-" + id}}}}
	quote := Text{"„" + words + "“", "“" + words + "”"}
	if who == "company" {
		w.Name, w.Page = name, "/people/"+person
		w.Title = Text{first(name) + " braucht etwas von der Firma", first(name) + " needs something from the company"}
		w.Why = Text{quote.DE + " hat " + first(name) + " im Gespräch mit " + first(lead) + " vereinbart. Kümmer dich darum, oder sag den beiden, woran es hängt.", quote.EN + " is what " + first(name) + " agreed on in the talk with " + first(lead) + ". See to it, or tell them what is in the way."}
		if leadID == d.By.ID {
			w.Why = Text{quote.DE + " habt ihr im Gespräch vereinbart. Kümmer dich darum, oder sag " + first(name) + ", woran es hängt.", quote.EN + " is what you agreed on in your talk. See to it, or tell " + first(name) + " what is in the way."}
		}
		if !day.IsZero() {
			w.Why.DE, w.Why.EN = w.Why.DE+" Gedacht war es bis zum "+long(day).DE+".", w.Why.EN+" It was meant for "+long(day).EN+"."
		}
		return w
	}
	if who == "lead" && leadID != d.By.ID { // who led them before said so
		w.Name, w.Page = name, "/people/"+person
		w.Title = Text{"Für " + first(name) + " ist noch etwas offen", "Something is still open for " + first(name)}
		w.Why = Text{quote.DE + " hat " + first(lead) + " bis zum " + long(day).DE + " zugesagt. Du leitest " + first(name) + " jetzt, darum liegt es bei dir. Geht es nicht, sprecht kurz darüber.", quote.EN + " is what " + first(lead) + " promised by " + long(day).EN + ". You lead " + first(name) + " now, so it is with you. If it does not work out, have a short word about it."}
		return w
	}
	at := long(day)
	with := first(lead)
	if d.By.ID != person {
		with, w.Name = first(name), name
	}
	w.Title = Text{"Das hattest du dir bis zum " + short(day).DE + " vorgenommen", "You wanted to do this by " + short(day).EN}
	w.Why = Text{quote.DE + " hast du mit " + with + " vereinbart. Ist es bis zum " + at.DE + " nicht zu schaffen, sprecht kurz darüber.", quote.EN + " is what you agreed on with " + with + ". If it does not work out by " + at.EN + ", have a short word about it."}
	w.Page = "/people/" + person
	if d.By.ID == person {
		w.Page = "/me"
	}
	return w
}

// talks writes the mails around a talk: the day before, a reminder where one
// of the two has waited for three days, and what was agreed on when it is due.
// What somebody asked for by themselves closes two weeks after. One that will
// not be goes: one of the two has left, or it was called off four weeks ago.
func (r *round) talks() error {
	if err := r.exec(`DELETE FROM x_talks WHERE state IN ('asked', 'set') AND EXISTS (SELECT 1 FROM people WHERE id IN (person, lead) AND end <> '' AND end < ?) OR state = 'off' AND at < ?`, r.day, r.Now.UTC().AddDate(0, 0, -28).Format(time.RFC3339)); err != nil {
		return err
	}
	if err := r.exec(`UPDATE x_talks SET state = 'done' WHERE yearly = 0 AND state = 'set' AND day < ?`, r.day.Add(-14)); err != nil {
		return err
	}
	l, err := list(r.Do, scanTalk, `SELECT `+talkCols+` FROM x_talks t WHERE told = 0 AND (state = 'set' AND day = ? OR state IN ('asked', 'said') AND at < ?)`, r.day.Add(1), r.Now.UTC().Add(-72*time.Hour).Format(time.RFC3339))
	if err != nil {
		return err
	}
	tell := func(id string, l Letter) error {
		to, err := r.person(id)
		if err != nil {
			return err
		}
		if to.Reach() != "" {
			l.To, l.Between = to, true
			l.Body = Text{"Hallo " + first(to.Name) + ",\n\n" + l.Body.DE, "Hello " + first(to.Name) + ",\n\n" + l.Body.EN}
			r.out = append(r.out, l)
		}
		return nil
	}
	for _, t := range l {
		who, name := []string{t.other(t.by)}, first(t.With(t.other(t.by)))
		x := Letter{Page: "/oneonone/" + t.ID, Button: Text{"Ansehen", "Have a look"}, Subject: Text{name + " wartet auf dich", name + " is waiting for you"},
			Body: Text{name + " möchte gern mit dir sprechen und wartet auf einen Tag. Einen, der euch beiden passt, habe ich schon gefunden.", name + " would like to talk with you and is waiting for a day. I have found one already that suits you both."}}
		switch t.State {
		case "asked":
			x.Page = "/"
		case "said":
			x.Body = Text{name + " hat aufgeschrieben, was ihr vereinbart habt. Es gilt erst, wenn du es gelesen und bestätigt hast.", name + " wrote down what you agreed on. It only counts once you have read it and said yes."}
		default:
			who = []string{t.Person, t.Lead}
		}
		for _, id := range who {
			if t.State == "set" {
				with, at := first(t.With(id)), Text{"morgen", "tomorrow"}
				if t.At > 0 {
					at = Text{"morgen um " + hhmm(t.At) + " Uhr", "tomorrow at " + hhmm(t.At)}
				}
				x.Subject = Text{"Morgen: Zeit mit " + with, "Tomorrow: time with " + with}
				x.Body = Text{at.DE + " sprecht ihr miteinander, du und " + with + ". Passt es doch nicht, wähl einfach einen anderen Tag.", at.EN + " the two of you talk, you and " + with + ". If it does not suit after all, just pick another day."}
			}
			if err := tell(id, x); err != nil {
				return err
			}
		}
		if err := r.exec(`UPDATE x_talks SET told = 1 WHERE id = ?`, t.ID); err != nil {
			return err
		}
	}
	type due struct{ id, words, to, with, said string }
	p, err := list(r.Do, func(s scanner) (x due, err error) { return x, s.Scan(&x.id, &x.words, &x.to, &x.with, &x.said) },
		`SELECT id, words, who, CASE who WHEN person THEN lead ELSE person END, said FROM (SELECT a.id, a.words, t.person, CASE a.who WHEN 'person' THEN t.person ELSE t.lead END AS said, coalesce(nullif(CASE WHEN t.yearly THEN p.lead ELSE '' END, ''), t.lead) AS lead,
				CASE a.who WHEN 'person' THEN t.person ELSE coalesce(nullif(CASE WHEN t.yearly THEN p.lead ELSE '' END, ''), t.lead) END AS who
			FROM x_agreements a JOIN x_talks t ON t.id = a.talk JOIN people p ON p.id = t.person WHERE t.state = 'done' AND a.told = 0 AND a.done = '' AND a.who <> 'company' AND a.day <> '' AND a.day <= ? AND (p.end = '' OR p.end >= ?))`, r.day.Add(3), r.day)
	if err != nil {
		return err
	}
	for _, x := range p {
		with := first(r.Name(x.with))
		l := Letter{Page: "/", Button: Text{"Ansehen", "Have a look"}, Subject: Text{"Das hattest du dir vorgenommen", "You wanted to do this"},
			Body: Text{"das hast du mit " + with + " vereinbart, und jetzt ist es dran:\n\n" + x.words, "you agreed on this with " + with + ", and now it is up:\n\n" + x.words}}
		if x.said != x.to { // who led them before said so
			was := first(r.Name(x.said))
			l.Subject = Text{"Für " + with + " ist noch etwas offen", "Something is still open for " + with}
			l.Body = Text{"das hat " + was + " " + with + " zugesagt. Du leitest " + with + " jetzt, darum liegt es bei dir:\n\n" + x.words, was + " promised this to " + with + ". You lead " + with + " now, so it is with you:\n\n" + x.words}
		}
		if err := tell(x.to, l); err != nil {
			return err
		}
		if err := r.exec(`UPDATE x_agreements SET told = 1 WHERE id = ?`, x.id); err != nil {
			return err
		}
	}
	return nil
}

// ByWhen reads a day out of what somebody said: by 31.3., at the end of March,
// in two weeks, from April on. None: they named no day.
func ByWhen(s string, today civil.Date) civil.Date {
	if m := fullDay.FindStringSubmatch(s); m != nil {
		day, month, year := atoi(m[1]), atoi(m[2]), atoi(m[3])
		if year > 0 && year < 100 {
			year += 2000
		}
		if month < 1 || month > 12 || day < 1 || day > 31 {
			return civil.Date{}
		}
		if year > 0 {
			return civil.Of(year, time.Month(month), day)
		}
		return coming(func(y int) civil.Date { return civil.Of(y, time.Month(month), day) }, today)
	}
	if m := inMonth.FindStringSubmatch(s); m != nil {
		month := time.Month(slices.IndexFunc(monthsDE[:], func(x string) bool { return x == m[3] }) + 1)
		if month == 0 {
			t, _ := time.Parse("January", m[3])
			month = t.Month()
		}
		on := func(y int) civil.Date {
			at := civil.Of(y, month, 1)
			switch pre := strings.ToLower(m[1] + " " + m[2]); {
			case strings.Contains(pre, "mitte"), strings.Contains(pre, "mid"):
				return at.Add(14)
			case strings.Contains(pre, "anfang"), strings.Contains(pre, "start"), strings.Contains(pre, "beginning"):
				return at.Add(9)
			case strings.HasPrefix(pre, "ab "), strings.HasPrefix(pre, "from "):
				return at
			}
			return at.MonthEnd()
		}
		if y := atoi(m[4]); y > 0 {
			return on(y)
		}
		return coming(on, today)
	}
	if m := inTime.FindStringSubmatch(s); m != nil {
		n := slices.IndexFunc(counted, func(l []string) bool { return slices.Contains(l, strings.ToLower(m[1])) })
		if n < 0 {
			n = atoi(m[1])
		}
		switch unit := strings.ToLower(m[2]); {
		case strings.HasPrefix(unit, "w"):
			return today.Add(7 * n)
		case strings.HasPrefix(unit, "m"):
			return today.AddMonths(n)
		}
		return today.Add(n)
	}
	switch low := strings.ToLower(s); {
	case strings.Contains(low, "nächste woche"), strings.Contains(low, "nächster woche"), strings.Contains(low, "next week"):
		return today.Monday().Add(11)
	case strings.Contains(low, "nächsten monat"), strings.Contains(low, "nächstem monat"), strings.Contains(low, "next month"):
		return today.MonthEnd().Add(1).MonthEnd()
	case strings.Contains(low, "jahresende"), strings.Contains(low, "ende des jahres"), strings.Contains(low, "end of the year"):
		return civil.YearEnd(today.Year())
	}
	return civil.Date{}
}

// coming is the day this year, or next year where it is over.
func coming(on func(int) civil.Date, today civil.Date) civil.Date {
	if x := on(today.Year()); !x.Before(today) {
		return x
	}
	return on(today.Year() + 1)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

var (
	fullDay = regexp.MustCompile(`\b(\d{1,2})\.\s?(\d{1,2})\.(?:\s?(\d{4}|\d{2})\b)?`)
	inMonth = regexp.MustCompile(`(?:^|\s)((?i:bis(?: zum)?|by|until|ab|from|im|in|zum|the|early|late|of))?\s*((?i:anfang|mitte|ende|beginning of|start of|middle of|mid|end of))?\s*\b(` + strings.Join(monthsDE[:], "|") + `|January|February|March|April|May|June|July|August|September|October|November|December)\b(?:\s+(\d{4}))?`)
	inTime  = regexp.MustCompile(`(?i)\bin (\d{1,2}|einer|einem|zwei|drei|vier|fünf|sechs|a|one|two|three|four|five|six) (tag|woche|monat|day|week|month)`)
	counted = [][]string{{}, {"einer", "einem", "a", "one"}, {"zwei", "two"}, {"drei", "three"}, {"vier", "four"}, {"fünf", "five"}, {"sechs", "six"}}
)
