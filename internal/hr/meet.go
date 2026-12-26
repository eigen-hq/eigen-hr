package hr

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Meet is a date for an interview: the times somebody offers an applicant,
// the one they picked, and what they said when none fits.
type Meet struct {
	ID        string   `json:"-"`
	Applicant string   `json:"-"`
	Who       string   `json:"who"` // who meets them
	Name      string   `json:"name"`
	Kind      string   `json:"kind" jsonschema:"here, phone, video, or trial: a trial day"`
	Place     string   `json:"place,omitempty" jsonschema:"the address, or the link of a video call"`
	Minutes   int      `json:"minutes"`
	Times     []string `json:"times" jsonschema:"when each time that was offered begins"`
	Still     []string `json:"still" jsonschema:"the ones the applicant can still pick"`
	State     string   `json:"state" jsonschema:"open: they have not picked yet; set: at is the date; none: no time fits, wants says what would; off: they called it off"`
	At        string   `json:"at,omitempty"`
	Over      bool     `json:"over,omitempty"` // the talk is behind them
	Away      bool     `json:"away,omitempty" jsonschema:"who meets them is not there on that day: another date is needed"`
	Wants     Fits     `json:"wants,omitzero"`
	Sent      string   `json:"sent"`
	Reminded  string   `json:"reminded,omitempty"`
	Zone      string   `json:"zone"` // the company's, which these times are shown in
	Seq       int      `json:"-"`
	// there: who meets them has an account and is here today.
	there bool
}

// Fits is what an applicant says would fit.
type Fits struct {
	Part  string     `json:"part,omitempty" jsonschema:"morning, afternoon or evening; left out: any"`
	From  civil.Date `json:"from,omitzero" jsonschema:"not before this day"`
	Words string     `json:"words,omitempty"`
}

const meetCols = `id, applicant, who, coalesce((SELECT name FROM people WHERE id = m.who), ''), kind, place, minutes, times, state, at, wants, sent, reminded, seq`

func scanMeet(r scanner) (m Meet, err error) {
	return m, r.Scan(m.cols()...)
}

func (m *Meet) cols() []any {
	return []any{&m.ID, &m.Applicant, &m.Who, &m.Name, &m.Kind, &m.Place, &m.Minutes, js[[]string]{&m.Times}, &m.State, &m.At, js[Fits]{&m.Wants}, &m.Sent, &m.Reminded, &m.Seq}
}

func (d *Do) saveMeet(m Meet) error {
	return d.exec(`INSERT INTO meets (id, applicant, who, kind, place, minutes, times, state, at, wants, sent, reminded, seq) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (applicant) DO UPDATE SET id = excluded.id, who = excluded.who, kind = excluded.kind, place = excluded.place, minutes = excluded.minutes, times = excluded.times, state = excluded.state, at = excluded.at, wants = excluded.wants, sent = excluded.sent, reminded = excluded.reminded, seq = excluded.seq`,
		m.ID, m.Applicant, m.Who, m.Kind, m.Place, m.Minutes, asJSON(m.Times), m.State, m.At, asJSON(m.Wants), m.Sent, m.Reminded, m.Seq)
}

func (m Meet) begins() time.Time { return moment(m.At) }
func (m Meet) ends() time.Time   { return m.begins().Add(time.Duration(m.Minutes) * time.Minute) }

// meets puts the dates to the applications they belong to.
func (d *Do) meets(l []Applicant) error {
	if len(l) == 0 {
		return nil
	}
	where, arg := `a.job = ?`, l[0].Job
	if len(l) == 1 {
		where, arg = `a.id = ?`, l[0].ID
	}
	today := d.today()
	all, err := list(d, func(r scanner) (m Meet, err error) { return m, r.Scan(append(m.cols(), &m.there)...) },
		`SELECT m.id, m.applicant`+strings.TrimPrefix(meetCols, `id, applicant`)+`, EXISTS (SELECT 1 FROM people p WHERE p.id = m.who AND p.sub <> '' AND p.active = 1
			AND NOT EXISTS (SELECT 1 FROM absences x WHERE x.person = p.id AND x.state = 'yes' AND x.half = 0 AND x.first <= ? AND (x.last = '' OR x.last >= ?)))
		FROM meets m JOIN applicants a ON a.id = m.applicant WHERE `+where, today, today, arg)
	if err != nil || len(all) == 0 {
		return err
	}
	x, err := d.diary("")
	if err != nil {
		return err
	}
	for _, m := range all {
		m.Over = m.State == "set" && !m.ends().After(d.Now)
		m.Away = m.State == "set" && !m.Over && x.gone(m.Who, m.begins(), m.Minutes, false)
		m.Still, m.Zone = x.still(m), d.zone()
		if i := slices.IndexFunc(l, func(a Applicant) bool { return a.ID == m.Applicant }); i >= 0 {
			l[i].Meet = &m
		}
	}
	return nil
}

// still are the times of those offered that can be picked: ahead of now, not
// taken by somebody else, and who meets them is there.
func (x diary) still(m Meet) []string {
	return slices.DeleteFunc(slices.Clone(m.Times), func(s string) bool {
		at := moment(s)
		return s == m.At || at.Before(x.d.Now.Add(pickAhead)) || x.meets(m.Who, m.Applicant, at, m.Minutes) || x.gone(m.Who, at, m.Minutes, false)
	})
}

// Moment is a date and a time in words, as the company's clock shows it.
func (d *Do) Moment(s string) Text {
	day, at := d.Local(moment(s))
	return Text{fmt.Sprintf("%s, %d. %s, %s Uhr", daysDE[day.Weekday()], day.Day(), monthsDE[day.Month()-1], hhmm(at)), day.Time().Format("Monday, 2 January") + ", " + hhmm(at)}
}

// when is the same in a sentence, near days by their name.
func (d *Do) when(s string) Text {
	day, at := d.Local(moment(s))
	switch n := day.Sub(d.today()); {
	case n == 0:
		return Text{"heute um " + hhmm(at), "today at " + hhmm(at)}
	case n == 1:
		return Text{"morgen um " + hhmm(at), "tomorrow at " + hhmm(at)}
	case n > 1 && n < 7:
		return Text{"am " + daysDE[day.Weekday()] + " um " + hhmm(at), "on " + day.Weekday().String() + " at " + hhmm(at)}
	}
	return Text{"am " + short(day).DE + " um " + hhmm(at), "on " + short(day).EN + " at " + hhmm(at)}
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Lasts is how long a talk takes, in words.
func Lasts(minutes int) Text {
	switch {
	case minutes == 60:
		return Text{"eine Stunde", "an hour"}
	case minutes > 60 && minutes%60 == 0:
		return Text{itoa(minutes/60) + " Stunden", itoa(minutes/60) + " hours"}
	case minutes > 60:
		return Text{fmt.Sprintf("%d:%02d Stunden", minutes/60, minutes%60), fmt.Sprintf("%d:%02d hours", minutes/60, minutes%60)}
	}
	return Text{itoa(minutes) + " Minuten", itoa(minutes) + " minutes"}
}

var meetKinds = map[string]int{"here": 60, "phone": 30, "video": 45, "trial": 240}

// trialWord is what the law thinks of a trial day. Without orders and a duty
// to work it is getting to know each other, and nothing is owed (LAG
// Rheinland-Pfalz 2 Sa 87/07). Whoever is told what to do and when works, and
// is paid (sections 611a and 612 BGB). Who lends a hand is insured against
// accidents either way (section 2 paragraph 2 SGB VII, BSG B 2 U 1/18 R).
var trialWord = Text{"Zuschauen und freiwillig mit anfassen geht für ein paar Stunden ohne Lohn. Sobald ihr einteilt, was zu tun ist, ist es Arbeit und wird bezahlt. Unfallversichert ist, wer mit anpackt, in beiden Fällen.",
	"Watching and lending a hand of their own accord is fine without pay for a few hours. Once you tell them what to do, it is work and is paid. Whoever lends a hand is insured against accidents either way."}

// MeetAsk is what somebody wants an interview to be like. What they leave
// out comes from the last one, or is what is usual.
type MeetAsk struct {
	ID      string     `json:"id" jsonschema:"the application"`
	Kind    string     `json:"kind,omitempty" jsonschema:"here, phone, video, or trial: a trial day; left out: here"`
	Minutes int        `json:"minutes,omitempty" jsonschema:"how long; left out: what is usual for the kind"`
	With    string     `json:"with,omitempty" jsonschema:"who meets them, by their id: who leads the job, or the person asking; left out: who leads the job"`
	Part    string     `json:"part,omitempty" jsonschema:"morning, afternoon or evening; left out: what the applicant said would fit, else any"`
	From    civil.Date `json:"from,omitzero" jsonschema:"not before this day"`
}

// MeetLook is a proposal for an interview, ready to send.
type MeetLook struct {
	With    string   `json:"with"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Place   string   `json:"place"`
	Minutes int      `json:"minutes"`
	Times   []string `json:"times" jsonschema:"the recommended ones"`
	More    []string `json:"more" jsonschema:"others that would work"`
	Zone    string   `json:"zone" jsonschema:"the company's time zone, to show these times in"`
	Late    bool     `json:"late,omitempty" jsonschema:"these lie outside the working hours of who meets them, because the applicant asked for such a time"`
	Note    *Text    `json:"note,omitempty" jsonschema:"what the law thinks of a trial day; tell the person"`
	Subject string   `json:"subject"`
	Words   string   `json:"words" jsonschema:"how the mail begins; the times, the link and the goodbye follow by themselves"`
}

// mayMeet opens an application somebody can still be met for.
func (d *Do) mayMeet(id string) (Applicant, Job, error) {
	a, err := d.Applicant(id)
	if err != nil {
		return a, Job{}, err
	}
	if a.Stage == "hired" || a.Stage == "no" {
		return a, Job{}, fault(409, "decided", Text{"Über diese Bewerbung ist schon entschieden.", "This application is decided."}, Text{"Zu einem Gespräch lädt man vorher ein.", "An interview comes before that."}, Text{"Setz sie zurück auf neu, wenn ihr euch doch noch kennenlernen wollt.", "Set it back to new if you want to meet after all."}, "moveApplicant")
	}
	j, err := d.job1(a.Job)
	return a, j, err
}

// meeter is who meets the applicant: who was named, who did last, who leads
// the job, or the asker. Only the last two can be named.
func (d *Do) meeter(a Applicant, j Job, with string) (Person, error) {
	if with != "" && with != j.Lead && with != d.By.ID && (a.Meet == nil || with != a.Meet.Who) {
		return Person{}, bad("who-meets", Text{"Für jemand anderen kann ich keine Zeiten anbieten.", "I cannot offer times for somebody else."}, Text{"Das Gespräch führt, wer die Stelle leitet, oder du selbst.", "The interview is held by who leads the job, or by you."}, Text{"Wähle eines von beiden.", "Pick one of the two."})
	}
	last := ""
	if a.Meet != nil {
		last = a.Meet.Who
	}
	for _, id := range []string{with, last, j.Lead, d.By.ID} {
		p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ? AND (end = '' OR end >= ?)`, id, d.today())
		if err != nil || ok {
			return p, err
		}
	}
	return Person{}, bad("nobody-meets", Text{"Ich weiß nicht, wer das Gespräch führt.", "I do not know who holds the interview."}, Text{"Die Stelle hat niemanden, der auswählt.", "Nobody chooses for this job."}, Text{"Trag bei der Stelle ein, wer sie leitet.", "Say at the job who leads it."})
}

// LookMeet finds good times for an interview.
func (d *Do) LookMeet(in MeetAsk) (MeetLook, error) {
	out := MeetLook{Times: []string{}, More: []string{}, Zone: d.zone()}
	a, j, err := d.mayMeet(in.ID)
	if err != nil {
		return out, err
	}
	p, err := d.meeter(a, j, in.With)
	if err != nil {
		return out, err
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	if m := a.Meet; m != nil && !m.Over {
		if in.Kind == "" || in.Kind == m.Kind {
			in.Kind, in.Minutes, out.Place = m.Kind, cmp.Or(in.Minutes, m.Minutes), m.Place
		}
		in.Part, in.From = cmp.Or(in.Part, m.Wants.Part), civil.Max(in.From, m.Wants.From)
	}
	in.Kind = cmp.Or(in.Kind, "here")
	usual, ok := meetKinds[in.Kind]
	if !ok {
		return out, errMeetKind
	}
	out.With, out.Name, out.Kind, out.Minutes = p.ID, p.Name, in.Kind, min(max(cmp.Or(in.Minutes, usual), 10), 600)
	if at := j.at(s); out.Place == "" && (in.Kind == "here" || in.Kind == "trial") {
		out.Place = strings.Trim(at.Street+", "+at.Town, ", ")
	}
	if in.Kind == "trial" {
		out.Note = &trialWord
	}
	if in.Part != "" && !slices.Contains([]string{"morning", "afternoon", "evening"}, in.Part) {
		in.Part = ""
	}
	x, err := d.diary(p.ID)
	if err != nil {
		return out, err
	}
	hit := func(offered bool) func(slot) bool {
		return func(s slot) bool {
			at := d.at(s)
			return at.Before(d.Now.Add(offerAhead)) || x.meets(p.ID, "", at, out.Minutes) || x.gone(p.ID, at, out.Minutes, true) || offered && x.offered(p.ID, a.ID, at, out.Minutes)
		}
	}
	var times, more []slot
	for _, late := range []bool{in.Part == "evening", true} { // a wish may lie outside their day
		if len(times) > 0 || late && in.Part == "" {
			break
		}
		days, err := d.meetDays(p, out.Minutes, in.Part, in.From, late)
		if err != nil {
			return out, err
		}
		out.Late = late
		// Better a time two may pick than none or a late one: the first gets it.
		times, more = findTimes(days, out.Minutes, offers, in.Part, hit(false))
		if own, rest := findTimes(days, out.Minutes, offers, in.Part, hit(true)); len(own) == len(times) && len(own) > 0 && own[0].day.Sub(times[0].day) <= 2 {
			times, more = own, rest
		}
	}
	for _, s := range times {
		out.Times = append(out.Times, d.at(s).Format(time.RFC3339))
	}
	for _, s := range more {
		out.More = append(out.More, d.at(s).Format(time.RFC3339))
	}
	return out, nil
}

var errMeetKind = bad("meet-kind", Text{"Was für ein Gespräch soll es sein?", "What kind of interview should it be?"}, Text{"Möglich sind bei euch, am Telefon, per Video und ein Probetag.", "It can be at your place, by phone, by video or a trial day."}, Text{"Wähle eines davon.", "Pick one of them."})

// Offer is what goes to the applicant.
type Offer struct {
	MeetAsk
	Place string   `json:"place,omitempty" jsonschema:"where: an address, or for a video call its https link; left out: at the company"`
	Times []string `json:"times,omitempty" jsonschema:"when each begins, RFC 3339, six at most; left out: those findInterviewTimes recommends"`
	// Agreed: they settled on it by word of mouth.
	Agreed bool `json:"agreed,omitempty" jsonschema:"they said yes to this one time already, on the phone for example: the date holds at once"`
}

// OfferMeet keeps the times that go to an applicant. was is the date that
// held before, for their calendar.
func (d *Do) OfferMeet(o Offer) (a Applicant, was *Meet, err error) {
	look, err := d.LookMeet(o.MeetAsk)
	if err != nil {
		return a, nil, err
	}
	if a, _, err = d.mayMeet(o.ID); err != nil {
		return a, nil, err
	}
	m := Meet{ID: newID("m"), Applicant: a.ID, Who: look.With, Name: look.Name, Kind: look.Kind, Minutes: look.Minutes, Place: cmp.Or(strings.TrimSpace(o.Place), look.Place), State: "open", Sent: d.stamp(), Zone: d.zone(), Still: []string{}}
	switch m.Kind {
	case "phone":
		m.Place = ""
	case "video":
		if u, err := url.Parse(m.Place); err != nil || u.Scheme != "https" || u.Host == "" {
			return a, nil, bad("no-link", Text{"Für das Videogespräch fehlt der Link.", "The video call lacks its link."}, Text{"Ohne ihn findet " + first(a.Name) + " nicht hinein.", first(a.Name) + " cannot join without it."}, Text{"Füg den Link ein, er beginnt mit https.", "Paste the link, it begins with https."})
		}
	default:
		if m.Place == "" {
			return a, nil, bad("no-place", Text{"Wo trefft ihr euch?", "Where do you meet?"}, Text{"Eure Adresse steht noch nicht in den Einstellungen.", "Your address is not in the settings yet."}, Text{"Schreib sie dazu.", "Add it."})
		}
	}
	if len(o.Times) == 0 {
		o.Times = look.Times
	}
	if m.Times, err = d.checkTimes(m, o); err != nil {
		return a, nil, err
	}
	if o.Agreed {
		m.State, m.At = "set", m.Times[0]
	}
	if a.Meet != nil && a.Meet.State == "set" && !a.Meet.Over {
		if was = a.Meet; o.Agreed { // the entry both have moves along
			m.ID, m.Seq = was.ID, was.Seq+1
		}
	}
	a.Stage, a.Moved, a.By, a.Wrote, a.TalkAt = "talk", d.stamp(), d.By.ID, "", m.At
	if err := d.saveApplicant(a); err != nil {
		return a, was, err
	}
	if was != nil {
		if err := d.unsay(a.ID); err != nil {
			return a, was, err
		}
	}
	a.Meet = &m
	return a, was, d.saveMeet(m)
}

// checkTimes reads the times somebody wants to offer.
func (d *Do) checkTimes(m Meet, o Offer) ([]string, error) {
	x, err := d.diary(m.Who)
	if err != nil {
		return nil, err
	}
	out, name, soon := []string{}, first(m.Name), d.Now.Add(pickAhead)
	if o.Agreed {
		soon = d.Now
	}
	for _, s := range o.Times {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, bad("when", Text{"Diese Zeit verstehe ich nicht.", "I do not understand this time."}, Text{"Tag oder Uhrzeit fehlen.", "The day or the hour is missing."}, Text{"Wähle beides aus.", "Pick both."})
		}
		at = at.UTC().Truncate(time.Minute)
		s = at.Format(time.RFC3339)
		w := Text{upper(d.when(s).DE), upper(d.when(s).EN)}
		switch {
		case at.Before(soon):
			return nil, bad("too-soon", Text{w.DE + " ist zu knapp.", w.EN + " is too soon."}, Text{"Die Mail muss erst gelesen werden, das braucht mindestens einen halben Tag.", "The mail has to be read first, that takes half a day at least."}, Text{"Nimm eine spätere Zeit. Habt ihr schon am Telefon etwas ausgemacht, trag es als ausgemacht ein.", "Take a later time. If you agreed on it by phone, enter it as agreed."})
		case at.After(d.Now.AddDate(0, 6, 0)):
			return nil, bad("too-late", Text{w.DE + " ist in über einem halben Jahr.", w.EN + " is more than half a year away."}, Text{"So lange wartet niemand.", "Nobody waits that long."}, Text{"Prüfe das Datum.", "Check the date."})
		case x.meets(m.Who, m.Applicant, at, m.Minutes):
			return nil, fault(409, "taken", Text{w.DE + " ist schon ein anderes Gespräch.", w.EN + " there is another interview."}, Text{name + " kann nicht zwei Leute zugleich treffen.", name + " cannot meet two people at once."}, Text{"Nimm eine andere Zeit.", "Take another time."}, "findInterviewTimes")
		case x.gone(m.Who, at, m.Minutes, false):
			return nil, fault(409, "away", Text{w.DE + " ist " + name + " nicht da.", name + " is away then: " + d.when(s).EN + "."}, Text{"Das steht im Kalender.", "The calendar says so."}, Text{"Nimm einen anderen Tag.", "Take another day."}, "findInterviewTimes")
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	switch {
	case len(out) == 0:
		return nil, bad("no-times", Text{"Es ist noch keine Zeit dabei.", "There is no time in it yet."}, Text{"In den nächsten Wochen fand ich keine freie.", "I found no free one in the next weeks."}, Text{"Such selbst eine aus, oder nimm ein kürzeres Gespräch.", "Pick one yourself, or make it a shorter talk."})
	case len(out) > 6:
		return nil, bad("many-times", Text{"Das sind zu viele Zeiten.", "These are too many times."}, Text{"Bis zu sechs lassen sich leicht vergleichen.", "Up to six are easy to compare."}, Text{"Lass ein paar weg.", "Leave some out."})
	case o.Agreed && len(out) > 1:
		return nil, bad("one-time", Text{"Ausgemacht ist nur eine Zeit.", "Only one time is agreed."}, Text{"Hier stehen mehrere.", "There are several here."}, Text{"Lass die eine stehen.", "Leave the one."})
	}
	return out, nil
}

// RemindMeet notes that an applicant is asked once more to pick a time.
func (d *Do) RemindMeet(id string) (Applicant, error) {
	a, _, err := d.mayMeet(id)
	if err != nil {
		return a, err
	}
	switch m := a.Meet; {
	case m == nil || m.State != "open":
		return a, fault(409, "nothing-open", Text{first(a.Name) + " muss gerade keine Zeit aussuchen.", first(a.Name) + " has no time to pick right now."}, Text{"Es sind keine Zeiten offen.", "No times are open."}, Text{"Schick neue Zeiten.", "Send new times."}, "offerInterview")
	case len(m.Still) == 0:
		return a, fault(409, "times-gone", Text{"Von den Zeiten ist keine mehr frei.", "None of the times is free any more."}, Text{"Sie sind vorbei oder vergeben.", "They have passed or are taken."}, Text{"Schick neue Zeiten statt einer Erinnerung.", "Send new times instead of a reminder."}, "offerInterview")
	case m.Reminded != "":
		return a, fault(409, "reminded", Text{"Erinnert habt ihr schon einmal.", "You have reminded them once."}, Text{"Zweimal nachhaken wirkt schnell wie Druck.", "Asking twice soon feels like pressure."}, Text{"Ruf lieber kurz an, oder schick neue Zeiten.", "Better give them a call, or send new times."}, "offerInterview")
	}
	a.Meet.Reminded = d.stamp()
	return a, d.saveMeet(*a.Meet)
}

// CancelMeet takes back a date, or times nobody picked. was is what held.
func (d *Do) CancelMeet(id string) (a Applicant, was Meet, err error) {
	if a, err = d.Applicant(id); err != nil {
		return a, was, err
	}
	if a.Meet == nil || a.Meet.Over {
		return a, was, fault(409, "no-meet", Text{"Da ist kein Termin, den du absagen kannst.", "There is no date to call off."}, Text{"Er ist vorbei oder war nie ausgemacht.", "It is over or was never set."}, Text{"Schreib " + first(a.Name) + " einfach eine Mail.", "Just write " + first(a.Name) + " a mail."}, "mailApplicant")
	}
	was = *a.Meet
	return a, was, d.endMeet(&a)
}

// endMeet forgets a date: once it is called off, and with a decision on the
// application. One that took place stays.
func (d *Do) endMeet(a *Applicant) error {
	if a.Meet == nil || a.Meet.Over {
		return nil
	}
	a.Meet, a.TalkAt = nil, ""
	if err := cmp.Or(d.exec(`UPDATE applicants SET talk_at = '' WHERE id = ?`, a.ID), d.unsay(a.ID)); err != nil {
		return err
	}
	return d.exec(`DELETE FROM meets WHERE applicant = ?`, a.ID)
}

// Reached is what a link holds for: the address it went to, or the application
// itself where there is none and a person handed it over.
func (a Applicant) Reached() string { return cmp.Or(a.Mail, a.ID) }

// Guest is what an applicant sees over the link in their mail.
type Guest struct {
	Applicant Applicant
	Job       string
	Meet      *Meet // nil: nothing is open right now
	Move      bool  // there is still time to take another
}

// Linked reads an application for the link that opens its page. Whoever
// calls it has to check the link.
func (d *Do) Linked(id string) (Applicant, bool, error) {
	return one(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE id = ?`, id)
}

// Guest opens an applicant's own page: for who came over the link that went
// to their address, until the application is decided or a week after the talk.
func (d *Do) Guest(id string) (g Guest, err error) {
	a, ok, err := d.Linked(id)
	if err != nil {
		return g, err
	}
	if !ok || !strings.EqualFold(a.Reached(), d.By.Link) || a.Stage == "hired" || a.Stage == "no" {
		return g, errNoGuest
	}
	l := []Applicant{a}
	if err := d.meets(l); err != nil {
		return g, err
	}
	g.Applicant, g.Meet = l[0], l[0].Meet
	if m := g.Meet; m != nil {
		if m.Over && d.Now.After(m.ends().AddDate(0, 0, 7)) || moment(m.Sent).AddDate(0, 2, 0).Before(d.Now) && m.State != "set" {
			return g, errNoGuest
		}
		g.Move = m.State != "set" || d.Now.Before(m.begins().Add(-moveAhead))
	}
	g.Job, err = d.JobTitle(a.Job)
	return g, err
}

var errNoGuest = fault(404, "no-link", Text{"Dieser Link öffnet nichts mehr.", "This link opens nothing any more."}, Text{"Er gilt, solange über deine Bewerbung noch nicht entschieden ist. Oder am Ende fehlt ein Stück.", "It works until your application is decided. Or its end is missing."}, Text{"Öffne ihn noch einmal aus unserer letzten Nachricht, oder antworte einfach darauf.", "Open it once more from our last message, or just answer that one."}, "")

func (d *Do) guestMeet(id string) (Guest, error) {
	g, err := d.Guest(id)
	if err == nil && g.Meet == nil {
		err = fault(409, "no-times", Text{"Gerade ist keine Zeit offen.", "No time is open right now."}, Text{"Der Termin wurde zurückgenommen.", "The date was taken back."}, Text{"Wir melden uns bei dir.", "We will be in touch."}, "")
	}
	if err == nil && (!g.Move || g.Meet.Over) {
		err = fault(409, "too-short", Text{"Jetzt ist es zu knapp, um noch etwas zu ändern.", "It is too late to change it here."}, Text{"Das Gespräch beginnt gleich oder ist vorbei.", "The interview begins soon or is over."}, Text{"Ruf uns bitte an, oder antworte auf unsere letzte Nachricht.", "Please call us, or answer our last message."}, "")
	}
	return g, err
}

// PickMeet takes a time for good: from then on nobody else can have it. how is
// set or moved, and empty when they pressed twice.
func (d *Do) PickMeet(id, at, phone string) (g Guest, how string, err error) {
	if g, err = d.guestMeet(id); err != nil {
		return g, "", err
	}
	m, a := g.Meet, &g.Applicant
	if m.State == "set" && m.At == at {
		return g, "", nil
	}
	if !slices.Contains(m.Still, at) {
		return g, "", fault(409, "taken", Text{"Diese Zeit ist gerade weg.", "This time has just gone."}, Text{"Jemand war schneller, oder bei uns kam etwas dazwischen.", "Somebody was faster, or something came up here."}, Text{"Nimm eine der anderen, oder sag uns, was dir passt.", "Take one of the others, or tell us what fits you."}, "")
	}
	if m.Seq >= 5 {
		return g, "", fault(409, "often", Text{"Der Termin ist schon oft umgezogen.", "The date has moved often already."}, Text{"Damit es klappt, sprechen wir lieber kurz.", "To make it work we had better talk."}, Text{"Ruf uns an, oder antworte auf unsere letzte Nachricht.", "Call us, or answer our last message."}, "")
	}
	if m.Kind == "phone" {
		n := 0
		for _, r := range phone {
			if r >= '0' && r <= '9' {
				n++
			}
		}
		switch {
		case n >= 5:
			a.Phone = strings.TrimSpace(phone)
		case a.Phone == "" || n > 0:
			return g, "", bad("no-phone", Text{"Unter welcher Nummer erreichen wir dich?", "Which number do we call?"}, Text{"Wir rufen dich zur ausgesuchten Zeit an.", "We call you at the time you pick."}, Text{"Trag deine Telefonnummer ein.", "Enter your phone number."})
		}
	}
	if how = "set"; m.At != "" {
		how = "moved"
	}
	if how == "moved" || m.Seq > 0 {
		m.Seq++
	}
	m.State, m.At, m.Wants = "set", at, Fits{}
	m.Still = slices.DeleteFunc(m.Still, func(s string) bool { return s == at })
	a.TalkAt = at
	if err := d.exec(`UPDATE applicants SET stage = CASE stage WHEN 'new' THEN 'talk' ELSE stage END, talk_at = ?, phone = ? WHERE id = ?`, at, a.Phone, a.ID); err != nil {
		return g, how, err
	}
	if err := d.saveMeet(*m); err != nil {
		return g, how, err
	}
	w := d.when(at)
	t := Text{a.Name + " kommt " + w.DE, a.Name + " comes " + w.EN}
	if m.Kind == "phone" || m.Kind == "video" {
		t = Text{"Du sprichst " + w.DE + " mit " + a.Name, "You talk to " + a.Name + " " + w.EN}
	}
	if err := d.unsay(a.ID); err != nil {
		return g, how, err
	}
	return g, how, d.note(Note{Key: "meet-set-" + m.ID + "-" + itoa(m.Seq), Person: m.Who, About: m.Applicant, Kind: "meet", Words: t})
}

// unsay takes back what the start page told of a date that no longer holds.
func (d *Do) unsay(applicant string) error {
	return d.exec(`DELETE FROM notes WHERE about = ? AND kind = 'meet'`, applicant)
}

// NoneFits keeps what would fit instead, for who meets them. was is the date
// that held before.
func (d *Do) NoneFits(id string, f Fits) (Guest, *Meet, error) {
	if !slices.Contains([]string{"morning", "afternoon", "evening"}, f.Part) {
		f.Part = ""
	}
	if f.From.Before(d.today()) || f.From.After(d.today().Add(180)) {
		f.From = civil.Date{}
	}
	f.Words = strings.TrimSpace(f.Words)
	l := d.Lang()
	said := []string{Text{"Keine der Zeiten passt.", "None of the times fits."}.In(l)}
	if s := f.said(); s.DE != "" {
		said = append(said, Text{"Gut wäre: ", "This would work: "}.In(l)+s.In(l)+".")
	}
	return d.loosen(id, "none", f, strings.Join(append(said, f.Words), " "))
}

// CallOff is an applicant who does not come after all.
func (d *Do) CallOff(id, words string) (Guest, *Meet, error) {
	words = strings.TrimSpace(words)
	return d.loosen(id, "off", Fits{Words: words}, Text{"Hat das Gespräch abgesagt. ", "Called the interview off. "}.In(d.Lang())+words)
}

func (d *Do) loosen(id, state string, f Fits, said string) (Guest, *Meet, error) {
	g, err := d.guestMeet(id)
	if err != nil {
		return g, nil, err
	}
	var was *Meet
	m := g.Meet
	if m.State == "set" {
		old := *m
		was, m.Seq = &old, m.Seq+1 // the calendar hears that it is off
	}
	m.State, m.At, m.Wants = state, "", f
	g.Applicant.TalkAt = ""
	if err := cmp.Or(d.exec(`UPDATE applicants SET talk_at = '' WHERE id = ?`, id), d.unsay(id)); err != nil {
		return g, was, err
	}
	if err := d.exec(`INSERT INTO remarks (id, applicant, by, at, mail, words) VALUES (?, ?, 'applicant', ?, 0, ?)`, newID("r"), id, d.stamp(), strings.TrimSpace(said)); err != nil {
		return g, was, err
	}
	return g, was, d.saveMeet(*m)
}

// said is what would fit, in words.
func (f Fits) said() Text {
	de, en := []string{}, []string{}
	if p, ok := map[string]Text{"morning": {"vormittags", "in the morning"}, "afternoon": {"nachmittags", "in the afternoon"}, "evening": {"abends nach 17 Uhr", "in the evening after 5"}}[f.Part]; ok {
		de, en = append(de, p.DE), append(en, p.EN)
	}
	if !f.From.IsZero() {
		de, en = append(de, "ab "+dayText(f.From).DE), append(en, "from "+dayText(f.From).EN)
	}
	return Text{join(de), join(en)}
}

// Awaited says whether a date still holds, for the mail the evening before.
func (d *Do) Awaited(applicant, at string) (Applicant, bool, error) {
	a, ok, err := d.Linked(applicant)
	if err != nil || !ok || a.Stage == "no" || a.Stage == "hired" {
		return a, false, err
	}
	l := []Applicant{a}
	err = d.meets(l)
	return l[0], err == nil && l[0].Meet != nil && l[0].Meet.State == "set" && l[0].Meet.At == at && l[0].Meet.begins().After(d.Now), err
}

// openNeeds are the needs an application does not say they meet: what to ask.
func openNeeds(a Applicant) (out []string) {
	for _, r := range a.Read {
		if r.Quote == "" || r.Other {
			out = append(out, r.Need)
		}
	}
	return out
}

// ToAsk is what an application leaves open, for the talk.
func ToAsk(a Applicant) (t Text) {
	if l := openNeeds(a); len(l) > 0 {
		t = Text{"Das bleibt in der Bewerbung offen, frag danach: " + strings.Join(l, "; ") + ".", "The application leaves this open, so ask: " + strings.Join(l, "; ") + "."}
	}
	return t
}

// waitMeet is what an interview needs from the asker. busy says that the
// application waits for a date and not for a first word.
func (d *Do) waitMeet(j Job, a Applicant) (out []Wait, busy bool) {
	m := a.Meet
	if m == nil || a.Stage != "talk" {
		return nil, false
	}
	// Whoever leads the job hears of it, whoever meets them too. Who looks after
	// people steps in where nobody else can.
	mine := m.Who == d.By.ID || j.Lead == d.By.ID || d.By.HR && !m.there
	busy = !(m.Over && d.Now.After(m.ends().AddDate(0, 0, 7)))
	if !mine || !busy {
		return nil, busy
	}
	page, name := "/applicants/"+a.ID, first(a.Name)
	w := Wait{ID: "meet-" + m.State + "-" + m.ID, Kind: "meet", Name: a.Name, Page: page, Do: &Act{Label: Text{"Neue Zeiten ansehen", "See new times"}, Page: page + "?meet=1"}}
	switch {
	case m.Over:
		w.ID = "meet-over-" + m.ID
		w.Title = Text{"Wie war es mit " + a.Name + "?", "How was it with " + a.Name + "?"}
		w.Why = Text{"Das Gespräch ist vorbei, und " + name + " wartet jetzt auf ein Wort. Je schneller, desto besser: Gute Leute sagen bald woanders zu.", "The interview is over, and " + name + " now waits for a word. The sooner the better: good people soon say yes elsewhere."}
		w.Do = &Act{Label: Text{"Wie geht es weiter?", "Decide what comes next"}, Page: page}
	case m.Away:
		w.ID = "meet-away-" + m.ID
		w.Title = Text{upper(d.when(m.At).DE) + " bist du nicht da, " + name + " aber schon", name + " comes " + d.when(m.At).EN + ", and you are away"}
		if m.Who != d.By.ID {
			w.Title = Text{upper(d.when(m.At).DE) + " kommt " + name + ", " + first(m.Name) + " ist aber nicht da", name + " comes " + d.when(m.At).EN + ", and " + first(m.Name) + " is away"}
		}
		w.Why = Text{"Der Termin steht, " + name + " verlässt sich darauf. Biete neue Zeiten an, der alte fällt damit aus. Ich habe schon welche herausgesucht.", "The date is set, and " + name + " counts on it. Offer new times, that takes the old one back. I looked for some already."}
	case m.State == "set":
		day, _ := d.Local(m.begins())
		if day.After(d.nextWorkday()) {
			return nil, true
		}
		at := d.when(m.At)
		w.Title = Text{upper(at.DE) + " lernst du " + a.Name + " kennen", upper(at.EN) + " you meet " + a.Name}
		if m.Who != d.By.ID {
			w.Title = Text{upper(at.DE) + " trifft " + m.Name + " " + a.Name, upper(at.EN) + " " + m.Name + " meets " + a.Name}
		}
		where := m.Where(a)
		w.Why = Text{upper(where.DE) + ", " + Lasts(m.Minutes).DE + ". ", upper(where.EN) + ", " + Lasts(m.Minutes).EN + ". "}
		if ask := ToAsk(a); ask.DE != "" {
			w.Why.DE, w.Why.EN = w.Why.DE+ask.DE, w.Why.EN+ask.EN
		} else {
			w.Why.DE, w.Why.EN = w.Why.DE+"Zu allem, was die Stelle braucht, steht etwas in der Bewerbung.", w.Why.EN+"The application says something about all the job needs."
		}
		w.Do = &Act{Label: Text{"Vorbereiten", "Get ready"}, Page: page}
	case m.State == "none":
		w.Title = Text{a.Name + " passt keine der Zeiten", "None of the times fits " + a.Name}
		w.Why = Text{"Ich habe neue herausgesucht, schau kurz drüber.", "I looked for new ones, have a quick look."}
		if s := m.Wants.said(); s.DE != "" {
			w.Why = Text{"Gut wäre: " + s.DE + ". Danach habe ich neue Zeiten herausgesucht.", "This would work: " + s.EN + ". I looked for new times by that."}
		}
		if m.Wants.Words != "" {
			w.Why.DE, w.Why.EN = "„"+brief(m.Wants.Words, 160)+"“ "+w.Why.DE, "“"+brief(m.Wants.Words, 160)+"” "+w.Why.EN
		}
	case m.State == "off":
		w.Title = Text{a.Name + " hat das Gespräch abgesagt", a.Name + " called the interview off"}
		w.Why = Text{"Ein Grund steht nicht dabei, das ist in Ordnung.", "There is no reason with it, and that is fine."}
		if m.Wants.Words != "" {
			w.Why = Text{"„" + brief(m.Wants.Words, 160) + "“", "“" + brief(m.Wants.Words, 160) + "”"}
		}
		w.Do = &Act{Op: "moveApplicant", Label: Text{"Bewerbung abschließen", "Close the application"}, In: map[string]any{"id": a.ID, "stage": "no"}}
		w.Other = []Act{{Label: Text{"Ansehen", "Look at it"}, Page: page}}
	case len(m.Still) == 0:
		w.ID = "meet-gone-" + m.ID
		w.Title = Text{"Für " + a.Name + " ist keine Zeit mehr frei", "No time is left for " + a.Name}
		w.Why = Text{"Was ihr angeboten habt, ist vorbei oder vergeben. " + name + " hat nichts ausgesucht. Ich habe neue Zeiten herausgesucht.", "What you offered has passed or is taken. " + name + " picked none. I looked for new times."}
	case m.Reminded == "" && moment(m.Sent).AddDate(0, 0, 3).Before(d.Now):
		n := d.today().Sub(civil.On(moment(m.Sent)))
		w.Title = Text{a.Name + " hat noch keine Zeit ausgesucht", a.Name + " has not picked a time yet"}
		w.Why = Text{fmt.Sprintf("Die Mail ging vor %d Tagen raus. Oft ist sie nur untergegangen, ein freundlicher Satz genügt.", n), fmt.Sprintf("The mail went out %d days ago. Often it just got lost among others, one friendly line is enough.", n)}
		w.Later = true
		w.Do = &Act{Op: "remindInterview", Label: Text{"Freundlich erinnern", "Send a friendly reminder"}, In: map[string]any{"id": a.ID}}
		w.Other = []Act{{Label: Text{"Ansehen", "Look at it"}, Page: page}}
		if a.Mail == "" { // the link went another way, and so does the reminder
			w.Why = Text{fmt.Sprintf("Den Link gibt es seit %d Tagen. Vielleicht ist er nur untergegangen, schick ihn einfach noch einmal.", n), fmt.Sprintf("The link has been there for %d days. Perhaps it just got lost among others, simply send it once more.", n)}
			w.Do, w.Other = &Act{Label: Text{"Link kopieren", "Copy the link"}, Page: page}, nil
		}
	default:
		return nil, true
	}
	return []Wait{w}, true
}

// nextWorkday is the next day the company works: an interview on Monday is
// spoken of on Friday.
func (d *Do) nextWorkday() civil.Date {
	s, err := d.Settings()
	day := d.today().Add(1)
	for err == nil && (day.Weekday() == time.Saturday || day.Weekday() == time.Sunday || civil.Holiday(s.State(), day) != "") {
		day = day.Add(1)
	}
	return day
}

// Where is where a talk takes place, in a sentence.
func (m Meet) Where(a Applicant) Text {
	switch m.Kind {
	case "phone":
		if a.Phone != "" {
			return Text{"am Telefon unter " + a.Phone, "by phone at " + a.Phone}
		}
		return Text{"am Telefon", "by phone"}
	case "video":
		return Text{"per Video", "by video"}
	case "trial":
		return Text{"Probearbeiten bei euch", "a trial day at your place"}
	}
	return Text{"bei euch", "at your place"}
}

// meets reminds who meets an applicant on the morning of the day.
func (r *round) meets() error {
	from := r.at(slot{r.day, 0}).Format(time.RFC3339)
	to := r.at(slot{r.day.Add(1), 0}).Format(time.RFC3339)
	l, err := list(r.Do, scanMeet, `SELECT `+meetCols+` FROM meets m WHERE state = 'set' AND at >= ? AND at < ? ORDER BY at`, from, to)
	if err != nil {
		return err
	}
	for _, m := range l {
		a, ok, err := r.Linked(m.Applicant)
		if err != nil {
			return err
		} else if !ok || a.Stage == "no" || a.Stage == "hired" {
			continue
		}
		p, ok, err := one(r.Do, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ? AND sub <> ''`, m.Who)
		if err != nil {
			return err
		} else if !ok {
			continue
		}
		_, at := r.Local(m.begins())
		where, ask := m.Where(a), ToAsk(a)
		body := Text{"Hallo " + first(p.Name) + ",\n\nheute um " + hhmm(at) + " lernst du " + a.Name + " kennen, " + where.DE + ", " + Lasts(m.Minutes).DE + ".", "Hello " + first(p.Name) + ",\n\ntoday at " + hhmm(at) + " you meet " + a.Name + ", " + where.EN + ", " + Lasts(m.Minutes).EN + "."}
		if ask.DE != "" {
			body = Text{body.DE + "\n\n" + ask.DE, body.EN + "\n\n" + ask.EN}
		}
		if err := r.once(Note{Key: "meet-day-" + m.ID + "-" + m.At, Person: p.ID, About: a.ID, Kind: "meet-day"}, &Letter{To: p, Page: "/applicants/" + a.ID, Button: Text{"Zur Bewerbung", "To the application"},
			Subject: Text{"Heute um " + hhmm(at) + ": Gespräch mit " + a.Name, "Today at " + hhmm(at) + ": interview with " + a.Name}, Body: body}); err != nil {
			return err
		}
	}
	return nil
}

// JobTitle is what a job is called, without who it is for.
func (d *Do) JobTitle(id string) (string, error) {
	j, err := d.job1(id)
	return strings.TrimSpace(strings.Split(j.Title, "(")[0]), err
}

// Evening is when an applicant is reminded of the next day.
func (d *Do) Evening(day civil.Date) time.Time { return d.at(slot{day, 17 * 60}) }

// Clocked is a minute of the day as a clock shows it.
func Clocked(minute int) string { return hhmm(minute) }
