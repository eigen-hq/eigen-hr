package hr

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Wish is something a person asks for and another one answers: other hours,
// or what goes beyond a right around a child or care. The right behind it
// says until when an answer is due and what silence means.
type Wish struct {
	ID        string       `json:"id"`
	Person    string       `json:"person"`
	Kind      string       `json:"kind"` // hours, parental, return, care
	Since     civil.Date   `json:"since"`
	Until     civil.Date   `json:"until,omitzero"`
	Week      *law.Pattern `json:"week,omitempty"`
	Rule      string       `json:"rule"`
	Holds     civil.Date   `json:"holds"` // the day the right gives
	AnswerBy  civil.Date   `json:"answerBy"`
	Silence   bool         `json:"silence,omitempty"` // without an answer by then it is a yes
	State     string       `json:"state"`             // asked, yes, no, off
	Note      string       `json:"note,omitempty"`
	Asked     string       `json:"asked"`
	Decided   string       `json:"decided,omitempty"`
	DecidedBy string       `json:"decidedBy,omitempty"`
	Answer    string       `json:"answer,omitempty"`
	Says      Text         `json:"says"` // the wish in words
}

const wishCols = `id, person, kind, since, until, week, rule, holds, answer_by, silence, state, note, asked, decided, decided_by, answer`

func scanWish(r scanner) (w Wish, err error) {
	err = r.Scan(&w.ID, &w.Person, &w.Kind, &w.Since, &w.Until, js[*law.Pattern]{&w.Week}, &w.Rule, &w.Holds, &w.AnswerBy, &w.Silence, &w.State, &w.Note, &w.Asked, &w.Decided, &w.DecidedBy, &w.Answer)
	w.Says = w.line()
	return w, err
}

// wish keeps one that waits for an answer.
func (d *Do) wish(w Wish) (Wish, error) {
	w.ID, w.State, w.Asked, w.Says = newID("w"), "asked", d.stamp(), w.line()
	week := ""
	if w.Week != nil {
		week = asJSON(w.Week)
	}
	return w, d.exec(`INSERT INTO wishes (`+wishCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', '')`,
		w.ID, w.Person, w.Kind, w.Since, w.Until, week, w.Rule, w.Holds, w.AnswerBy, w.Silence, w.State, w.Note, w.Asked)
}

func (d *Do) settle(w *Wish, state, by, answer string) error {
	w.State, w.Decided, w.DecidedBy, w.Answer = state, d.stamp(), by, answer
	return d.exec(`UPDATE wishes SET state = ?, decided = ?, decided_by = ?, answer = ? WHERE id = ?`, w.State, w.Decided, w.DecidedBy, w.Answer, w.ID)
}

// wishesOf are someone's wishes, the newest first. Who leads them reads those
// about hours, unless they are for the time of a parental leave.
func (d *Do) wishesOf(p Person, full bool) ([]Wish, error) {
	return list(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE person = ? AND state <> 'off' AND (? OR kind = 'hours' AND rule NOT LIKE 'beeg%') ORDER BY asked DESC, rid DESC`, p.ID, full)
}

// Hours are other working hours somebody would like.
type Hours struct {
	Person string       `json:"person,omitempty" jsonschema:"left out: the person asking"`
	Since  civil.Date   `json:"since" jsonschema:"from this day on"`
	Until  civil.Date   `json:"until,omitzero" jsonschema:"only for a time: the last day; left out: for good"`
	Hours  float64      `json:"hours,omitempty" jsonschema:"hours a week, spread evenly over the days"`
	Days   int          `json:"days,omitempty" jsonschema:"days of work a week, from Monday on"`
	Week   *law.Pattern `json:"week,omitempty" jsonschema:"minutes per weekday from Sunday to Saturday, instead of hours and days, for certain days off such as every Friday"`
	Note   string       `json:"note,omitempty" jsonschema:"a word for who decides, only if they want to say one"`
}

// HoursLook is what a wish for other hours means before it is asked.
type HoursLook struct {
	Was      law.Pattern `json:"was"`
	Week     law.Pattern `json:"week"`
	Since    civil.Date  `json:"since"`
	Until    civil.Date  `json:"until,omitzero"`
	Rule     string      `json:"rule"`
	Holds    civil.Date  `json:"holds"`
	AnswerBy civil.Date  `json:"answerBy"`
	Silence  bool        `json:"silence,omitempty"`
	// Pay a month and leave a year, before and after.
	PayWas   int64   `json:"payWas,omitempty"`
	Pay      int64   `json:"pay,omitempty"`
	LeaveWas float64 `json:"leaveWas"`
	Leave    float64 `json:"leave"`
	Says     Text    `json:"says"` // whether it is a right or a wish, and what happens now
	// Open is a wish for other hours that waits for an answer already: a new
	// one takes its place, it does not come on top.
	Open *Wish `json:"open,omitempty"`
}

// scaled is a job's week with other hours on the same days.
func scaled(j law.Job, on civil.Date, weekly int) *law.Pattern {
	t, _ := j.At(on)
	p := law.Even(weekly, max(1, t.Pattern.Days()))
	if was := t.Pattern.Weekly(); was > 0 {
		for i, m := range t.Pattern {
			p[i] = m * weekly / was
		}
	}
	return &p
}

func share(n int64, now, was int) int64 {
	if was == 0 {
		return n
	}
	return int64(math.Round(float64(n) * float64(now) / float64(was)))
}

// LookAtHours answers which right a wish for other hours has, and what it
// changes. The right may tell of a child, so it is theirs to ask.
func (d *Do) LookAtHours(k Hours) (HoursLook, error) {
	p, err := d.theirs(k.Person)
	if err != nil {
		return HoursLook{}, err
	}
	return d.lookAtHours(p, k)
}

func (d *Do) lookAtHours(p Person, k Hours) (out HoursLook, err error) {
	j, all, err := d.job(p)
	if err != nil {
		return out, err
	}
	if len(all) == 0 {
		return out, fault(409, "no-terms", Text{"Der Vertrag steht hier noch nicht.", "The contract is not in here yet."}, Text{"Ohne die Stunden von heute lässt sich nichts ändern.", "Without the hours of today there is nothing to change."}, Text{"Wer sich um Personal kümmert, trägt ihn ein.", "Who looks after people enters it."}, "setTerms")
	}
	if k.Since.Before(d.today()) || !k.Until.IsZero() && k.Until.Before(k.Since) {
		return out, bad("since", Text{"Ab wann?", "From when on?"}, Text{"Andere Stunden gehen nur für die Zeit, die vor dir liegt.", "Other hours only work for the time ahead of you."}, Text{"Nenn mir einen Tag ab heute.", "Name a day from today on."})
	}
	now := all[0]
	for _, t := range all {
		if !t.Since.After(k.Since) {
			now = t
		}
	}
	out.Was, out.Since, out.Until = now.Week, k.Since, k.Until
	switch {
	case k.Week != nil:
		out.Week = *k.Week
	case k.Days > 0 && k.Days <= 6:
		hours := k.Hours
		if hours == 0 {
			hours = float64(now.Week.Weekly()) / 60
		}
		out.Week = law.Even(int(hours*60+.5), k.Days)
	default:
		out.Week = *scaled(j, k.Since, int(k.Hours*60+.5))
	}
	was, want := now.Week.Weekly(), out.Week.Weekly()
	if want <= 0 || want > 48*60 || slices.ContainsFunc(out.Week[:], func(m int) bool { return m < 0 || m > 600 }) || out.Week.Days() > 6 {
		return out, bad("hours", Text{"So viele Stunden gehen nicht.", "That many hours do not work."}, Text{"Erlaubt sind höchstens zehn Stunden am Tag und im Schnitt 48 in der Woche.", "Ten hours a day and 48 a week on average are the most."}, Text{"Prüf die Stunden.", "Check the hours."})
	}
	if out.Week == now.Week {
		as := Text{"So arbeitest du schon.", "That is how you work already."}
		if p.ID != d.By.ID {
			as = Text{"So arbeitet " + first(p.Name) + " schon.", "That is how " + first(p.Name) + " works already."}
		}
		return out, bad("same", as, Text{"Stunden und Tage sind dieselben wie heute.", "Hours and days are the same as today."}, Text{"Ändere die Stunden oder die Tage.", "Change the hours or the days."})
	}
	out.LeaveWas = now.Leave
	out.Leave = math.Round(now.Leave/float64(max(1, now.Week.Days()))*float64(out.Week.Days())*2) / 2
	if now.PayPer == "month" {
		out.PayWas, out.Pay = now.Pay, share(now.Pay, want, was)
	}
	ask := law.Hours{Asked: d.today(), Since: k.Since, Until: k.Until, Start: p.Start, Was: was, Want: want}
	if ask.Heads, err = d.heads(false); err != nil {
		return out, err
	}
	l, err := d.parentalOf(p.ID)
	if err != nil {
		return out, err
	}
	for _, s := range l {
		if s.Has(k.Since) {
			c, _, err := d.child(p.ID)
			if err != nil {
				return out, err
			}
			ask.Child = c.day()
			if ask.Until.IsZero() || ask.Until.After(s.To) {
				ask.Until, out.Until = s.To, s.To
			}
		}
	}
	before, _, err := one(d, text, `SELECT coalesce(max(decided), '') FROM wishes WHERE person = ? AND kind = 'hours' AND state IN ('yes', 'no') AND rule LIKE 'tzbfg-%' AND rule <> 'tzbfg-7'`, p.ID)
	if err != nil {
		return out, err
	}
	if before != "" {
		ask.Before = d.date(before)
	}
	r := ask.Right()
	out.Rule, out.Holds, out.AnswerBy, out.Silence = r.Rule, r.From, r.AnswerBy, r.Silence
	who := Text{"Die Firma", "The company"}
	if n, err := d.answersName(p); err != nil {
		return out, err
	} else if n != "" {
		who = Text{first(n), first(n)}
	}
	name := ""
	if p.ID != d.By.ID {
		name = first(p.Name)
	}
	out.Says = hoursSay(r, ask, who, name)
	w, open, err := d.openHours(p)
	if open {
		of := Text{"Dein Wunsch", "Your wish"}
		if name != "" {
			of = Text{"Der Wunsch von " + name, "The wish of " + name}
		}
		out.Open = &w
		out.Says.DE = of.DE + " (" + w.Says.DE + ") wartet noch auf eine Antwort, bis zum " + long(w.AnswerBy).DE + ". Einen neuen gibt es erst, wenn der zurückgenommen ist. " + out.Says.DE
		out.Says.EN = of.EN + " (" + w.Says.EN + ") still waits for an answer, until " + long(w.AnswerBy).EN + ". A new one is only possible once that is taken back. " + out.Says.EN
	}
	return out, err
}

// openHours is the wish for other hours that waits for an answer.
func (d *Do) openHours(p Person) (Wish, bool, error) {
	return one(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE person = ? AND kind = 'hours' AND state = 'asked'`, p.ID)
}

// noRight says why a wish is not a right, where a person can know it by a
// number: sections 8 (7) and 9a (1) TzBfG, section 15 (7) BEEG.
func noRight(h law.Hours) Text {
	switch {
	case !h.Child.IsZero() && h.Heads <= 15:
		return Text{" Ein Recht auf Teilzeit in der Elternzeit gibt es erst mit mehr als 15 Leuten in der Firma.", " There is a right to part-time in parental leave only with more than 15 people in the company."}
	case !h.Child.IsZero() || h.Want >= h.Was:
		return Text{}
	case h.Until.IsZero() && h.Heads <= 15:
		return Text{" Ein Recht auf weniger Stunden gibt es erst mit mehr als 15 Leuten in der Firma.", " There is a right to fewer hours only with more than 15 people in the company."}
	case !h.Until.IsZero() && h.Heads <= 45:
		return Text{" Ein Recht auf weniger Stunden für eine Zeit gibt es erst mit mehr als 45 Leuten in der Firma.", " There is a right to fewer hours for a time only with more than 45 people in the company."}
	case !h.Before.IsZero() && h.Asked.Before(h.Before.AddMonths(24)):
		return Text{" Über so einen Wunsch wurde in den letzten zwei Jahren schon entschieden.", " A wish like this was decided on within the last two years."}
	}
	return Text{}
}

// hoursSay says it to the person, or about them by name.
func hoursSay(r law.HoursRight, h law.Hours, who Text, name string) Text {
	by, from := long(r.AnswerBy), long(r.From)
	pick := func(you, they string) string {
		if name == "" {
			return you
		}
		return they
	}
	var t Text
	switch r.Rule {
	case law.HoursGood, law.HoursTime, law.HoursParental:
		t = Text{pick("Darauf hast du ein Recht. ", "Darauf hat "+name+" ein Recht. ") + who.DE + " antwortet bis zum " + by.DE + ". Kommt bis dahin nichts, gilt es als Ja.", pick("You have", name+" has") + " a right to this. " + who.EN + " answers by " + by.EN + ". If nothing comes by then, it counts as a yes."}
		if r.From.After(h.Since) {
			t.DE += " Sicher ist es ab dem " + from.DE + ", früher nur mit einem Ja."
			t.EN += " It is certain from " + from.EN + " on, sooner only with a yes."
		}
		if r.Rule == law.HoursTime {
			t.DE += pick(" Danach arbeitest du wieder wie vorher.", " Danach arbeitet "+name+" wieder wie vorher.")
			t.EN += pick(" After that you work as before again.", " After that "+name+" works as before again.")
		}
		return t
	case law.HoursNew:
		return Text{"Das ist ein Wunsch, kein Recht. Ein Recht darauf gibt es erst nach einem halben Jahr. Fragen geht jetzt schon, " + who.DE + " antwortet bis zum " + by.DE + ".", "This is a wish, not a right. There is a right to it only after half a year. Asking is fine already, " + who.EN + " answers by " + by.EN + "."}
	}
	no := noRight(h)
	t = Text{"Das ist ein Wunsch, kein Recht." + no.DE + " " + who.DE + " entscheidet und antwortet bis zum " + by.DE + ", mit einem Grund, falls es nicht geht.", "This is a wish, not a right." + no.EN + " " + who.EN + " decides and answers by " + by.EN + ", with a reason if it does not work."}
	if h.Want > h.Was {
		t.DE += pick(" Wird eine passende Stelle frei, kommst du zuerst dran.", " Wird eine passende Stelle frei, kommt "+name+" zuerst dran.")
		t.EN += pick(" If a fitting job opens up, you come first.", " If a fitting job opens up, "+name+" comes first.")
	}
	return t
}

// AskHours asks for other hours.
func (d *Do) AskHours(k Hours) (Wish, error) {
	p, err := d.theirs(k.Person)
	if err != nil {
		return Wish{}, err
	}
	l, err := d.lookAtHours(p, k)
	if err != nil {
		return Wish{}, err
	}
	if w := l.Open; w != nil {
		return Wish{}, fault(409, "asked", Text{"Ein Wunsch wartet schon auf eine Antwort.", "A wish is waiting for an answer already."},
			Text{"Gefragt ist: " + w.Says.DE + ". Die Antwort kommt bis zum " + long(w.AnswerBy).DE + ".", "Asked for: " + w.Says.EN + ". The answer comes by " + long(w.AnswerBy).EN + "."},
			Text{"Warte sie ab, oder nimm den Wunsch zurück und stell den neuen.", "Wait for it, or take the wish back and ask anew."}, "takeWishBack")
	}
	return d.wish(Wish{Person: p.ID, Kind: "hours", Since: k.Since, Until: l.Until, Week: &l.Week, Rule: l.Rule, Holds: l.Holds, AnswerBy: l.AnswerBy, Silence: l.Silence, Note: k.Note})
}

// MoveReturn asks to come back from parental leave sooner, or to stay longer.
// Both need a yes (section 16 (3) BEEG).
func (d *Do) MoveReturn(person string, back civil.Date) (Wish, error) {
	p, err := d.theirs(person)
	if err != nil {
		return Wish{}, err
	}
	s, ok, err := d.stretch(p.ID)
	if err != nil {
		return Wish{}, err
	}
	l, err := d.parentalOf(p.ID)
	if err != nil {
		return Wish{}, err
	}
	i := slices.IndexFunc(l, func(x civil.Span) bool { return ok && s.Has(x.From) })
	if i < 0 {
		return Wish{}, bad("no-parental", Text{"Hier steht noch keine Elternzeit.", "There is no parental leave in here yet."}, Text{"Ohne sie geht es nach dem Mutterschutz von selbst wieder los.", "Without it work begins again by itself after the protection."}, Text{"Möchtest du länger zu Hause bleiben, nimm Elternzeit.", "If you would like to stay at home longer, take parental leave."})
	}
	if !back.After(l[i].From) || back == s.To.Add(1) || back.Before(d.today()) {
		return Wish{}, bad("back", Text{"Wann möchtest du wieder arbeiten?", "When would you like to work again?"}, Text{"Der Tag muss vor dir liegen und nach dem Beginn deiner Elternzeit.", "The day has to lie ahead and after the beginning of your parental leave."}, Text{"Nenn mir den ersten Arbeitstag.", "Name the first day of work."})
	}
	if err := d.exec(`UPDATE wishes SET state = 'off' WHERE person = ? AND kind = 'return' AND state = 'asked'`, p.ID); err != nil {
		return Wish{}, err
	}
	return d.wish(Wish{Person: p.ID, Kind: "return", Since: back, Rule: "beeg-16", Holds: back, AnswerBy: d.today().Add(28)})
}

// Decision is the answer to a wish with what came of it.
type Decision struct {
	Wish
	Paper string `json:"paper,omitempty"` // the change of the contract, drafted
}

// mayAnswer says whether the asker decides on a wish. What tells of a child
// or of care is for who looks after people alone.
func (d *Do) mayAnswer(p Person, w Wish) (bool, error) {
	ok, err := d.decider(p)
	return ok && (d.By.HR || w.Kind == "hours" && !strings.HasPrefix(w.Rule, "beeg")), err
}

// DecideWish says yes or no. A yes carries out what follows from it; a no has
// a reason, and the person gets it in writing (sections 7 (3) and 8 (5)
// TzBfG, section 15 (7) BEEG).
func (d *Do) DecideWish(id string, yes bool, answer string) (Decision, error) {
	w, ok, err := one(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE id = ?`, id)
	if err != nil {
		return Decision{}, err
	}
	if !ok {
		return Decision{}, notFound("Diesen Wunsch", "This wish")
	}
	p, err := d.person(w.Person)
	if err != nil {
		return Decision{}, err
	}
	if ok, err := d.mayAnswer(p, w); err != nil || !ok {
		if err == nil {
			err = errNotYours
		}
		return Decision{}, err
	}
	if w.State != "asked" {
		return Decision{Wish: w}, fault(409, "decided", Text{"Das ist schon entschieden.", "This is decided already."}, Text{"Jemand war schneller, oder der Wunsch wurde zurückgenommen.", "Someone was faster, or the wish was taken back."}, Text{"Lade die Seite neu.", "Load the page again."}, "")
	}
	if yes && !w.Until.IsZero() && w.Until.Before(d.today()) {
		return Decision{Wish: w}, fault(409, "past", Text{"Die Zeit ist schon vorbei.", "The time is over already."}, Text{"Der Wunsch ging bis zum " + long(w.Until).DE + ".", "The wish went to " + long(w.Until).EN + "."}, Text{"Sag, warum es nicht ging. Einen neuen Wunsch kann " + first(p.Name) + " jederzeit stellen.", "Say why it did not work. " + first(p.Name) + " can ask anew at any time."}, "")
	}
	if yes {
		out, err := d.grant(p, w, civil.Max(w.Since, d.today()), d.By.ID, answer)
		if !d.By.HR {
			out.Paper = "" // it says what they earn
		}
		return out, err
	}
	if w.Silence && d.today().After(w.AnswerBy) {
		return Decision{Wish: w}, fault(409, "too-late", Text{"Dafür ist es zu spät.", "It is too late for that."}, Text{"Bis zum " + long(w.AnswerBy).DE + " kam keine Antwort, damit gilt der Wunsch als angenommen.", "No answer came by " + long(w.AnswerBy).EN + ", so the wish counts as granted."}, Text{"Sag Ja, dann stelle ich alles um. Über etwas anderes könnt ihr trotzdem reden.", "Say yes and I change everything. You can still talk about something else."}, "decideWish")
	}
	if strings.TrimSpace(answer) == "" {
		return Decision{Wish: w}, bad("why", Text{"Warum nicht?", "Why not?"}, Text{first(p.Name) + " hat ein Recht auf einen Grund.", first(p.Name) + " has a right to a reason."}, Text{"Schreib einen Satz dazu, am besten mit einem anderen Vorschlag.", "Add a sentence, best with another suggestion."})
	}
	if err := d.settle(&w, "no", d.By.ID, answer); err != nil {
		return Decision{Wish: w}, err
	}
	words := fmt.Sprintf("# %s\n\nHallo %s,\n\ndu hast am %s gefragt: %s.\n\nDas geht leider nicht. Der Grund:\n\n%s\n\nWenn sich daran etwas ändert, oder wenn dir ein anderer Vorschlag hilft, sprich uns gern an.\n\n%s\n\n%s\n",
		answerTitle, first(p.Name), german(d.date(w.Asked)), w.Says.DE, answer, d.By.Name, german(d.today()))
	return Decision{Wish: w}, d.savePaper(Paper{ID: newID("d"), Person: p.ID, Kind: "letter", Title: answerTitle, Words: words, State: "sent", Made: d.stamp(), Sent: d.stamp(), Seen: true})
}

const answerTitle = "Antwort auf deinen Wunsch"

// date is the day of a stamp where the company is: just after midnight there, the stamp (UTC) is still at the day before.
func (d *Do) date(stamp string) civil.Date {
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil { // a day alone
		day, _ := civil.Parse(stamp[:min(len(stamp), 10)])
		return day
	}
	if d.In != nil {
		at = at.In(d.In)
	}
	return civil.On(at)
}

// grant carries out a yes from a day on.
func (d *Do) grant(p Person, w Wish, from civil.Date, by, answer string) (out Decision, err error) {
	if err := d.settle(&w, "yes", by, answer); err != nil {
		return Decision{Wish: w}, err
	}
	out.Wish = w
	span := civil.Span{From: w.Since, To: w.Until}
	switch {
	case w.Week != nil:
		out.Paper, err = d.newHours(p, w, from)
		return out, err
	case w.Kind == "care":
		c, err := d.calendar(p)
		if err != nil {
			return out, err
		}
		a, err := d.atHome(p, c, "care", span)
		if err == nil && a.First == w.Since { // from the wish on nobody may be sent away, and what was planned is not paid
			err = d.exec(`UPDATE absences SET asked = ? WHERE id = ?`, w.Asked, a.ID)
		}
		return out, err
	case w.Kind == "return":
		s, _, err := d.stretch(p.ID)
		if err != nil {
			return out, err
		}
		if s.Has(w.Since) {
			err = d.makeRoom(p.ID, civil.Span{From: w.Since, To: s.To}, w.ID, "parental")
		} else if err = d.makeRoom(p.ID, civil.Span{From: s.To.Add(1), To: w.Since.Add(-1)}, w.ID, timeOff...); err == nil {
			err = d.exec(`UPDATE absences SET last = ? WHERE person = ? AND kind = 'parental' AND state = 'yes' AND last = ?`, w.Since.Add(-1), p.ID, s.To)
		}
		if err != nil {
			return out, err
		}
	default: // parental leave sooner than the notice allows, or a fourth section
		a, err := d.ruled(newID("a"), p.ID, "parental", span)
		if err == nil {
			err = d.makeRoom(p.ID, span, a.ID, timeOff...)
		}
		if err != nil {
			return out, err
		}
	}
	return out, d.parentalChanged(p)
}

// newHours writes the terms of a wish that was granted and drafts the change
// of the contract. Pay and leave follow the hours and days; for a time only,
// the old terms come back by themselves.
func (d *Do) newHours(p Person, w Wish, from civil.Date) (string, error) {
	x := *d
	x.By.HR = true // the yes covers the terms that follow from it
	all, err := x.terms(p.ID)
	if err != nil {
		return "", err
	}
	was := all[0]
	for _, t := range all {
		if !t.Since.After(from) {
			was = t
		}
	}
	pay, leave := was.Pay, math.Round(was.Leave/float64(max(1, was.Week.Days()))*float64(w.Week.Days())*2)/2
	if was.PayPer == "month" {
		pay = share(was.Pay, w.Week.Weekly(), was.Week.Weekly())
	}
	leave = max(leave, float64(4*w.Week.Days()))
	if _, err := x.SetTerms(NewTerms{Person: p.ID, Since: from, Week: w.Week, Pay: &pay, Leave: &leave, Why: "Auf eigenen Wunsch"}); err != nil {
		return "", err
	}
	if strings.HasPrefix(w.Rule, "beeg") { // they work these hours instead of being away
		if err := d.makeRoom(p.ID, civil.Span{From: from, To: w.Until}, w.ID, "parental"); err != nil {
			return "", err
		}
	}
	if err := d.planReturn(p); err != nil {
		return "", err
	}
	c, _, err := x.Contract(p.ID, "change")
	if err != nil || w.Until.IsZero() {
		return c.ID, err
	}
	c.Words = strings.Replace(c.Words, "Ab dem "+german(from)+" gilt", "Vom "+german(from)+" bis zum "+german(w.Until)+" gilt", 1)
	c.Words = strings.Replace(c.Words, "Alles andere bleibt, wie es vereinbart ist.", "Alles andere bleibt, wie es vereinbart ist, und danach gelten wieder die Bedingungen von vorher.", 1)
	if err := x.savePaper(c); err != nil {
		return c.ID, err
	}
	_, err = x.SetTerms(NewTerms{Person: p.ID, Since: w.Until.Add(1), Week: &was.Week, Pay: &was.Pay, Leave: &was.Leave, Why: "Wieder wie vorher"})
	return c.ID, err
}

// TakeWishBack takes one's own wish back while nobody has answered.
func (d *Do) TakeWishBack(id string) (Wish, error) {
	w, ok, err := one(d, scanWish, `SELECT `+wishCols+` FROM wishes WHERE id = ?`, id)
	if err != nil {
		return w, err
	}
	if !ok || w.Person != d.By.ID && !d.By.HR {
		return Wish{}, notFound("Diesen Wunsch", "This wish")
	}
	if w.State != "asked" {
		return w, fault(409, "decided", Text{"Darauf gibt es schon eine Antwort.", "There is an answer to it already."}, Text{"Was vereinbart ist, ändert ihr gemeinsam.", "What is agreed on you change together."}, Text{"Sprich darüber, oder stell einen neuen Wunsch.", "Talk about it, or ask anew."}, "")
	}
	return w, d.settle(&w, "off", d.By.ID, "")
}

// mayCancel keeps from being taken back what holds for both sides or goes
// another way.
func (d *Do) mayCancel(a Absence) error {
	if d.By.HR {
		return nil
	}
	switch a.Kind {
	case "parental":
		return fault(409, "parental-binds", Text{"Elternzeit gilt für beide Seiten.", "Parental leave holds for both sides."}, Text{"Die Firma hat für diese Zeit geplant, deshalb braucht es ihr Ja.", "The company has planned for this time, so it needs its yes."}, Text{"Sag mir, wann du wieder arbeiten möchtest, dann frage ich.", "Tell me when you would like to work again and I ask."}, "moveReturn")
	case "maternity":
		return fault(409, "protection", Text{"Der Mutterschutz bleibt stehen.", "The protection around the birth stays."}, Text{"Vor der Geburt darfst du auf eigenen Wunsch weiterarbeiten, danach nicht.", "Before the birth you may work on if you want to, after it you may not."}, Text{"Sag mir, bis wann du arbeiten möchtest.", "Tell me until when you would like to work."}, "tellChild")
	case "rest":
		return fault(409, "rest", Text{"Die Zeit gehört dir.", "This time is yours."}, Text{"Du kannst sie jederzeit beenden, niemand erwartet es.", "You can end it at any time, nobody expects it."}, Text{"Sag mir einfach, dass du wieder arbeiten möchtest.", "Just tell me that you would like to work again."}, "childLost")
	}
	return nil
}
