package hr

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// One's own shifts and days off in the calendar of the phone, which comes for
// them at a private address and cannot sign in. So this is what somebody finds
// who gets hold of one:
//
//   - The address. 192 random bits, kept as a hash and shown once. A new one
//     ends the one before, switching it off ends it, and so does the last day
//     of work or a closed account.
//   - What it tells. When somebody works, in which team, and when they are off:
//     the word is the same for every kind of day off. Sickness, a child, a birth
//     and care are left out, not even shown as time away. No colleague's name.
//   - A lead's team, only when they want it. First names and agreed days off, for
//     the people who report to them. Who is ill is not in it.
//   - The past. Four weeks, so a phone keeps its last days, and no more.

// MyCalendar says how somebody's own calendar stands. The address itself is
// known to nobody any more.
type MyCalendar struct {
	On    bool   `json:"on"`
	Made  string `json:"made,omitempty"`
	Used  string `json:"used,omitempty"` // when a calendar last came for it
	Team  bool   `json:"team"`           // who of the team has a day off is in it
	Leads bool   `json:"leads"`          // they lead somebody, so they can choose that
	Plan  bool   `json:"plan"`           // their team works by a plan, so there are shifts in it
	Page  string `json:"page"`           // where they switch it on
}

func scanFeed(r scanner) (c MyCalendar, err error) {
	return c, r.Scan(&c.Made, &c.Used, &c.Team)
}

// MyCalendar is the asker's own; nobody sees another's.
func (d *Do) MyCalendar() (MyCalendar, error) {
	p, err := d.may("")
	if err != nil {
		return MyCalendar{}, err
	}
	c, on, err := one(d, scanFeed, `SELECT made, used, team FROM x_feeds WHERE person = ?`, p.ID)
	if err != nil {
		return c, err
	}
	n, _, err := one(d, count, `SELECT count(*) FROM people WHERE lead = ? AND start <> '' AND (end = '' OR end >= ?)`, p.ID, d.today())
	if err != nil {
		return c, err
	}
	c.On, c.Leads, c.Page = on, n > 0, "/leave?calendar=1"
	_, c.Plan, err = one(d, text, `SELECT team FROM plans WHERE team = ? AND monday >= ? LIMIT 1`, p.Team, d.today().Add(-28))
	return c, err
}

// CalendarLink makes the secret of the asker's address. The one before stops.
func (d *Do) CalendarLink(team bool) (string, error) {
	p, err := d.may("")
	if err != nil {
		return "", err
	}
	if p.Stage(d.today()) == "left" {
		return "", noFeed
	}
	b := make([]byte, 24)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	return token, d.exec(`INSERT INTO x_feeds (person, token, made, team) VALUES (?, ?, ?, ?)
		ON CONFLICT (person) DO UPDATE SET token = excluded.token, made = excluded.made, used = '', team = excluded.team`, p.ID, feedHash(token), d.stamp(), team)
}

// KeepCalendar switches the asker's calendar off, or says what is in it.
func (d *Do) KeepCalendar(off bool, team *bool) (MyCalendar, error) {
	p, err := d.may("")
	if err != nil {
		return MyCalendar{}, err
	}
	if off {
		err = d.exec(`DELETE FROM x_feeds WHERE person = ?`, p.ID)
	} else if team != nil {
		err = d.exec(`UPDATE x_feeds SET team = ? WHERE person = ?`, *team, p.ID)
	}
	if err != nil {
		return MyCalendar{}, err
	}
	return d.MyCalendar()
}

func feedHash(token string) string {
	h := sha256.Sum256([]byte("calendar/" + token))
	return base64.RawStdEncoding.EncodeToString(h[:])
}

var noFeed = fault(404, "no-calendar", Text{"Diesen Kalender gibt es nicht mehr.", "This calendar is gone."},
	Text{"Er wurde ausgeschaltet, oder er hat eine neue Adresse.", "It was switched off, or it has a new address."}, Text{"In der App holst du dir unter „In deinen Kalender“ eine neue.", "Get a new one in the app under “Into your calendar”."}, "")

// Event is one entry: a time, or whole days when From is not set.
type Event struct {
	ID          string
	From, To    time.Time
	First, Last civil.Date
	Title, More Text
	Page        string
}

// Feed is all that an address gives away.
type Feed struct {
	Person  string
	Company string
	Lang    string
	Used    string
	Tag     string
	Changed string
	Events  []Event
}

// feedKinds are the days off one says out loud. The others are about health
// and family and stay out, so that nobody can tell them from a gap either.
const feedKinds = `kind IN ('leave', 'special', 'unpaid', 'comp', 'training') AND last >= ? AND first <= ?`

// Feed is what stands behind an address.
func (d *Do) Feed(token string) (Feed, error) {
	var f Feed
	var team bool
	p, ok, err := one(d, func(r scanner) (p Person, err error) {
		return p, r.Scan(&p.ID, &p.Start, &p.End, &p.Active, &f.Used, &team, &f.Tag, &f.Changed)
	}, `SELECT p.id, p.start, p.end, p.active, x.used, x.team, x.tag, x.changed FROM x_feeds x JOIN people p ON p.id = x.person WHERE x.token = ?`, feedHash(token))
	if err == nil && (!ok || !p.Active || p.Stage(d.today()) == "left") {
		err = noFeed
	}
	if err != nil {
		return f, err
	}
	s, err := d.Settings()
	if err != nil {
		return f, err
	}
	f.Person, f.Company, f.Lang = p.ID, s.Company, s.Lang
	from, to := d.today().Add(-28), d.today().Add(400)
	shifts, err := list(d, scanShift, `SELECT `+shiftCols+` FROM shifts WHERE person = ? AND NOT gone AND day BETWEEN ? AND ? AND `+isOut+` ORDER BY day, begins`, p.ID, from, to)
	if err != nil {
		return f, err
	}
	in := d.In
	if in == nil {
		in = time.UTC
	}
	for _, x := range shifts {
		at := func(min int) time.Time {
			return time.Date(x.Day.Year(), x.Day.Month(), x.Day.Day(), 0, min, 0, 0, in)
		}
		e := Event{ID: "shift-" + x.ID, From: at(x.From), To: at(x.To), Title: Text{"Schicht " + x.Team, "Shift " + x.Team}, Page: "/plan?week=" + x.Day.Monday().String()}
		if x.Break > 0 {
			e.More = Text{fmt.Sprintf("%d Minuten Pause", x.Break), fmt.Sprintf("%d minutes of break", x.Break)}
		}
		f.Events = append(f.Events, e)
	}
	off, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE person = ? AND state = 'yes' AND `+feedKinds+` ORDER BY first, id`, p.ID, from, to)
	if err != nil {
		return f, err
	}
	for _, a := range off {
		f.Events = append(f.Events, Event{ID: "off-" + a.ID, First: a.First, Last: a.Last, Title: offWord(a), Page: "/leave"})
	}
	if !team {
		return f, nil
	}
	mates, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE lead = ? AND start <> '' AND (end = '' OR end >= ?) ORDER BY name COLLATE NOCASE`, p.ID, d.today())
	if err != nil {
		return f, err
	}
	// Closing days are everyone's and stand there once already, as their own.
	theirs, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE closing = '' AND (state = 'yes' OR state = 'off' AND cut_by <> '') AND person IN (SELECT id FROM people WHERE lead = ?) AND `+feedKinds+` ORDER BY first, id`, p.ID, from, to)
	if err != nil {
		return f, err
	}
	lead := *d
	lead.By = Actor{ID: p.ID}
	for _, a := range theirs {
		i := slices.IndexFunc(mates, func(m Person) bool { return m.ID == a.Person })
		if i < 0 {
			continue
		}
		if a.CutBy != "" { // a birth nobody was told of leaves the leave as it was
			l, err := lead.veil(mates[i], []Absence{a})
			if err != nil {
				return f, err
			}
			if len(l) == 0 || l[0].State != "yes" {
				continue
			}
		}
		name := first(mates[i].Name)
		if slices.ContainsFunc(mates, func(m Person) bool { return m.ID != a.Person && first(m.Name) == name }) {
			name = mates[i].Name
		}
		w := offWord(a)
		f.Events = append(f.Events, Event{ID: "team-" + a.ID, First: a.First, Last: a.Last, Title: Text{name + ": " + w.DE, name + ": " + w.EN}, Page: "/team"})
	}
	return f, nil
}

// offWord is the same for every kind of day off.
func offWord(a Absence) Text {
	switch {
	case a.Part == "morning":
		return Text{"Vormittag frei", "Morning off"}
	case a.Part == "afternoon":
		return Text{"Nachmittag frei", "Afternoon off"}
	case a.Half:
		return Text{"Halber Tag frei", "Half a day off"}
	}
	return Text{"Frei", "Off"}
}

// Fetched notes that a calendar came for somebody's entries, what they say,
// hashed, and since when.
func (d *Do) Fetched(person, tag string, since time.Time) error {
	return d.exec(`UPDATE x_feeds SET used = ?, tag = ?, changed = ? WHERE person = ?`, d.stamp(), tag, since.UTC().Format(time.RFC3339), person)
}

// forgetFeeds ends the addresses of who left.
func (d *Do) forgetFeeds() error {
	return d.exec(`DELETE FROM x_feeds WHERE person IN (SELECT id FROM people WHERE end <> '' AND end < ?)`, d.today())
}
