package hr

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Who works from home. It is a place, not an absence: hours, leave and pay stay
// as they are, and nobody has to agree to it here. Whether somebody may is
// between them and the company; no law gives a right to it, the employer says
// where the work is done as far as the contract leaves that open (section 106
// GewO). Where someone was is over with the day: only what is ahead is kept
// and shown.

// HomeDay is one day that is at home, or at work after all.
type HomeDay struct {
	Day  civil.Date `json:"day"`
	Home bool       `json:"home"`
}

// HomeDays is what somebody said about working from home.
type HomeDays struct {
	Person   string    `json:"person"`
	Name     string    `json:"name"`
	Weekdays []int     `json:"weekdays"` // every week, 0 is Sunday
	Days     []HomeDay `json:"days"`     // single days that are different, from today on
	Rule     string    `json:"rule,omitempty" jsonschema:"what a house rule says about working from home, word for word. Nobody counts it: when what was said goes past it, say so"`

	who Person
}

// on says whether they work from home on a day; free is one nobody works on.
func (h HomeDays) on(day civil.Date, free bool) bool {
	if !(civil.Span{From: h.who.Start, To: h.who.End}).Has(day) {
		return false
	}
	for _, x := range h.Days {
		if x.Day == day {
			return x.Home
		}
	}
	return !free && slices.Contains(h.Weekdays, int(day.Weekday()))
}

// SayHome is somebody saying where they work.
type SayHome struct {
	Person   string       `json:"person,omitempty" jsonschema:"left out: the person asking"`
	Weekdays *[]int       `json:"weekdays,omitempty" jsonschema:"the weekdays they work from home every week, all of them: 1 is Monday, 5 Friday, 6 Saturday, 0 Sunday. Replaces what held; an empty list ends it; left out, it stays"`
	Home     []civil.Date `json:"home,omitempty" jsonschema:"single days they work from home"`
	Here     []civil.Date `json:"here,omitempty" jsonschema:"single days they are at work after all, although they usually work from home then"`
}

// homes reads what people said, everyone's when no person is named.
func (d *Do) homes(person string) ([]HomeDays, error) {
	type row struct {
		HomeDays
		day  string
		here bool
	}
	l, err := list(d, func(r scanner) (x row, err error) {
		return x, r.Scan(&x.Person, &x.Name, &x.who.Region, &x.who.Start, &x.who.End, &x.day, &x.here)
	}, `SELECT p.id, p.name, p.region, p.start, p.end, h.day, h.here FROM homes h JOIN people p ON p.id = h.person WHERE p.start <> '' AND (p.id = ?1 OR ?1 = '') ORDER BY p.name COLLATE NOCASE, p.id, h.day`, person)
	out := []HomeDays{}
	for _, x := range l {
		if len(out) == 0 || out[len(out)-1].Person != x.Person {
			x.Weekdays, x.Days = []int{}, []HomeDay{}
			out = append(out, x.HomeDays)
		}
		h := &out[len(out)-1]
		if n, err := strconv.Atoi(x.day); err == nil {
			h.Weekdays = append(h.Weekdays, n)
		} else if day, err := civil.Parse(x.day); err == nil && !day.Before(d.today()) {
			h.Days = append(h.Days, HomeDay{day, !x.here})
		}
	}
	return out, err
}

// HomeDays is what somebody said about working from home.
func (d *Do) HomeDays(person string) (HomeDays, error) {
	p, err := d.may(person)
	if err != nil {
		return HomeDays{}, err
	}
	h := HomeDays{Person: p.ID, Name: p.Name, Weekdays: []int{}, Days: []HomeDay{}}
	l, err := d.homes(p.ID)
	if err != nil {
		return h, err
	}
	if len(l) > 0 {
		h = l[0]
	}
	rules, err := d.HouseRules()
	for _, r := range rules {
		if atHome.MatchString(r.Question + "\n" + r.Answer) {
			h.Rule = strings.TrimSpace(h.Rule + "\n\n" + r.Answer)
		}
	}
	return h, err
}

var atHome = regexp.MustCompile(`(?i)home.?office|(von|zu) ?hause .{0,40}arbeit|arbeit.{0,40} (von|zu) ?hause|remote|mobile\w* arbeit|work.{0,40} (from|at) home`)

var noContract = bad("not-here", Text{"An dem Tag gibt es keinen Vertrag.", "There is no contract on that day."}, Text{"Der erste und der letzte Tag stehen in der Akte.", "The first and the last day are in the file."}, Text{"Prüf das Datum.", "Check the date."})

// WorkFromHome keeps the days somebody works from home.
func (d *Do) WorkFromHome(s SayHome) (HomeDays, error) {
	h, err := d.HomeDays(s.Person)
	if err != nil {
		return h, err
	}
	p, err := d.person(h.Person)
	if err != nil {
		return h, err
	}
	works := civil.Span{From: p.Start, To: p.End}
	if p.Start.IsZero() {
		return h, noContract
	}
	if err := d.leftBy(p, d.today(), Text{}, ""); err != nil {
		return h, err
	}
	if s.Weekdays != nil {
		h.Weekdays = []int{}
		for _, n := range *s.Weekdays {
			if n < 0 || n > 6 {
				return h, bad("weekday", Text{"Diesen Wochentag gibt es nicht.", "There is no such weekday."}, Text{"Die Woche geht von 0 für Sonntag bis 6 für Samstag.", "The week goes from 0 for Sunday to 6 for Saturday."}, Text{"Nenn die Tage noch einmal.", "Name the days once more."})
			}
			if !slices.Contains(h.Weekdays, n) {
				h.Weekdays = append(h.Weekdays, n)
			}
		}
	}
	say := func(days []civil.Date, home bool) error {
		for _, day := range days {
			if day.Before(d.today()) || day.After(d.today().Add(366)) {
				return bad("home-day", Text{"Das geht für heute und die Tage danach.", "This works for today and the days after."}, Text{"Wo jemand gearbeitet hat, halte ich nicht fest. Weiter als ein Jahr plane ich nicht.", "Where somebody worked is not kept, and a year is as far as I plan."}, Text{"Nenn einen Tag, der noch kommt.", "Name a day that is still to come."})
			}
			if !works.Has(day) {
				return noContract
			}
			h.Days = append(slices.DeleteFunc(h.Days, func(x HomeDay) bool { return x.Day == day }), HomeDay{day, home})
		}
		return nil
	}
	if err := say(s.Home, true); err != nil {
		return h, err
	}
	if err := say(s.Here, false); err != nil {
		return h, err
	}
	// Only a day that differs from the week is kept.
	h.Days = slices.DeleteFunc(h.Days, func(x HomeDay) bool { return x.Home == slices.Contains(h.Weekdays, int(x.Day.Weekday())) })
	if err := d.exec(`DELETE FROM homes WHERE person = ?`, p.ID); err != nil {
		return h, err
	}
	// Once said, it stays on their page and their team's until they end it, also
	// between two days at home.
	if s.Weekdays == nil || len(h.Weekdays)+len(h.Days) > 0 {
		if err := d.exec(`INSERT INTO homes (person, day) VALUES (?, '')`, p.ID); err != nil {
			return h, err
		}
	}
	for _, n := range h.Weekdays {
		if err := d.exec(`INSERT INTO homes (person, day) VALUES (?, ?)`, p.ID, strconv.Itoa(n)); err != nil {
			return h, err
		}
	}
	for _, x := range h.Days {
		if err := d.exec(`INSERT INTO homes (person, day, here) VALUES (?, ?, ?)`, p.ID, x.Day, !x.Home); err != nil {
			return h, err
		}
	}
	return d.HomeDays(p.ID)
}

// HomeWork is somebody and the days they work from home.
type HomeWork struct {
	Person string       `json:"person"`
	Name   string       `json:"name"`
	Days   []civil.Date `json:"days"`
}

// homeAhead is how far the calendar shows them: a habit says little about next year.
const homeAhead = 70

// Homes is who works from home between two days, from today on. away is who is
// not there then as far as the asker may know: a birth ahead that nobody was
// told of must not show as days that are missing here.
func (d *Do) Homes(span civil.Span, away []Bar, r Rules) ([]HomeWork, error) {
	span, ok := span.Cut(civil.Span{From: d.today(), To: d.today().Add(homeAhead)})
	if !ok {
		return nil, nil
	}
	l, err := d.homes("")
	var out []HomeWork
	for _, h := range l {
		x := HomeWork{Person: h.Person, Name: h.Name}
		for day := range span.Each {
			free := civil.Holiday(h.who.state(r.Settings), day) != "" || slices.ContainsFunc(r.Free, func(f FreeDay) bool { return f.Day == day && f.Share >= 1 })
			gone := slices.ContainsFunc(away, func(b Bar) bool {
				return b.Person == h.Person && b.State == "yes" && !b.Half && !day.Before(b.First) && !day.After(b.Last)
			})
			if h.on(day, free) && !gone {
				x.Days = append(x.Days, day)
			}
		}
		if len(x.Days) > 0 {
			out = append(out, x)
		}
	}
	return out, err
}

// HomeToday is the same for the start page. It is there only for who has
// something to do with it: somebody in their team or among those they look
// after works from home now and then, or they do.
type HomeToday struct {
	Now   bool   `json:"now"`   // the asker works from home today
	Mates []Mate `json:"mates"` // the others who do
}

func (d *Do) homeToday(cards []Card, free bool) (*HomeToday, error) {
	l, err := d.homes("")
	if err != nil || len(l) == 0 || d.By.ID == "" {
		return nil, err
	}
	who := map[string]Card{}
	for _, c := range cards {
		who[c.ID] = c
	}
	mine := false
	out := &HomeToday{Mates: []Mate{}}
	for _, h := range l {
		c, ok := who[h.Person]
		if !ok || c.Stage != "here" {
			continue
		}
		mine = mine || c.Mine || c.Team == who[d.By.ID].Team
		switch on := h.on(d.today(), free); {
		case c.ID == d.By.ID:
			out.Now = on
		case on && c.Away.IsZero():
			out.Mates = append(out.Mates, Mate{ID: c.ID, Name: c.Name, Title: c.Title})
		}
	}
	if !mine {
		return nil, nil
	}
	return out, nil
}

// asHome writes a row of homes for the archive.
func asHome(k *Taker, v any) string {
	s := asIs(k, v)
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n < 7 {
		return weekdays[n].In(k.lang)
	}
	if s == "" {
		return Text{"ab und zu", "now and then"}.In(k.lang)
	}
	return asDay(k, v)
}
