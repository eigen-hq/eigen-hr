package hr

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
)

// Payslip is one month's pay on paper, made by the payroll office.
type Payslip struct {
	ID     string     `json:"id"`
	Month  civil.Date `json:"month"`
	Run    civil.Date `json:"run"` // the payroll it came with
	Person string     `json:"person,omitempty"`
	Name   string     `json:"name,omitempty"`
	Guess  string     `json:"guess,omitempty"` // nobody is sure whose it is, but it may be theirs
	File   string     `json:"file"`
	Pages  int        `json:"pages"`
	Given  string     `json:"given,omitempty"`
	By     string     `json:"by,omitempty"` // who handed it out
	// Again: one for this month was handed out before, so this one corrects it.
	Again bool `json:"again,omitempty"`
	// Print: they have no account here, so they get it on paper.
	Print  bool    `json:"print,omitempty"`
	Doubts []Doubt `json:"doubts,omitempty"`
	Hint   *Text   `json:"hint,omitempty"`
	// Ask is the question to the payroll office, ready to send; Asked when it was sent.
	Ask   *Text  `json:"ask,omitempty"`
	Asked string `json:"asked,omitempty"`
	// What getPayslip reads out of the paper, by rule and word for word.
	URL     string     `json:"url,omitempty" jsonschema:"where the person reads the paper itself, signed in"`
	Lines   []SlipLine `json:"lines,omitempty" jsonschema:"what stands on it with an amount, in its own words"`
	Before  civil.Date `json:"before,omitzero" jsonschema:"the month of the payslip it is compared with"`
	Changed []SlipLine `json:"changed,omitempty" jsonschema:"what is different from that one"`
	Says    Text       `json:"says,omitzero"`

	sums   []int64
	opened string
}

// Doubt is something on a payslip that does not fit what is known here.
type Doubt struct {
	Kind  string `json:"kind"` // whose, twice, pay, extra
	Words Text   `json:"words"`
}

// Payslips is what came back for a month.
type Payslips struct {
	Month civil.Date `json:"month"`
	Slips []Payslip  `json:"slips"`
	// Ready are the ids that fit and wait to be handed out.
	Ready []string `json:"ready"`
	// Lack is who worked in the month and has none.
	Lack []Lacking `json:"lack"`
}

// Lacking is someone whose payslip is not there.
type Lacking struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	Ask    Text   `json:"ask"`
	Asked  string `json:"asked,omitempty"`
}

const slipCols = `s.id, s.month, s.run, coalesce(s.person, ''), coalesce(p.name, ''), s.guess, s.file, s.pages, s.sums, s.given, coalesce(g.name, ''), s.opened, coalesce(p.sub, '') = '',
	EXISTS (SELECT 1 FROM payslips o WHERE o.person = s.person AND o.month = s.month AND o.given <> '' AND o.rid < s.rid)`

const slipFrom = ` FROM payslips s LEFT JOIN people p ON p.id = s.person LEFT JOIN people g ON g.id = s.given_by `

func scanSlip(r scanner) (s Payslip, err error) {
	return s, r.Scan(&s.ID, &s.Month, &s.Run, &s.Person, &s.Name, &s.Guess, &s.File, &s.Pages, js[[]int64]{&s.sums}, &s.Given, &s.By, &s.opened, &s.Print, &s.Again)
}

// Payslips checks what came back for a month against what is known here.
func (d *Do) Payslips(month civil.Date) (Payslips, error) {
	out := Payslips{Month: month.MonthStart(), Slips: []Payslip{}, Ready: []string{}, Lack: []Lacking{}}
	if !d.By.HR {
		return out, errNotYours
	}
	var err error
	if out.Slips, err = list(d, scanSlip, `SELECT `+slipCols+slipFrom+`WHERE s.run = ? ORDER BY p.name IS NOT NULL, p.name COLLATE NOCASE, s.month`, out.Month); err != nil || len(out.Slips) == 0 {
		return out, err
	}
	in := civil.Span{From: out.Month, To: out.Month.MonthEnd()}
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start <= ? ORDER BY name COLLATE NOCASE`, in.To)
	if err != nil {
		return out, err
	}
	extras, err := list(d, scanExtra, `SELECT `+extraCols+` FROM extras WHERE month = ? AND cents <> 0 ORDER BY title`, out.Month)
	if err != nil {
		return out, err
	}
	terms, err := list(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE since <= ? ORDER BY since`, in.To)
	if err != nil {
		return out, err
	}
	asked := map[string]string{}
	notes, err := list(d, scanNote, `SELECT key, person, about, kind, at, words FROM notes WHERE kind = 'payslip-asked' AND key LIKE ? ORDER BY at`, askedKey(out.Month, "%"))
	if err != nil {
		return out, err
	}
	for _, n := range notes {
		asked[n.About] = n.At
	}
	for i := range out.Slips {
		s := &out.Slips[i]
		s.Asked = asked[s.Person]
		if s.Given != "" {
			continue
		}
		if s.Person == "" {
			s.Doubts = []Doubt{{"whose", Text{"Ich kann nicht sicher sagen, wem sie gehört.", "I cannot tell for sure whose it is."}}}
			continue
		}
		var p Person // nobody who works here by then: only the name on it counts
		if k := slices.IndexFunc(people, func(p Person) bool { return p.ID == s.Person }); k >= 0 {
			p = people[k]
		}
		switch {
		case slices.ContainsFunc(out.Slips, func(o Payslip) bool {
			return o.ID != s.ID && o.Given == "" && o.Person == s.Person && o.Month == s.Month
		}):
			s.Doubts = []Doubt{{"twice", Text{"Sie ist zweimal dabei. Nimm eine heraus.", "It is here twice. Take one out."}}}
		case s.Month.Before(out.Month):
			s.Hint = &Text{"Eine Korrektur für " + monthName(s.Month).DE + ".", "A correction for " + monthName(s.Month).EN + "."}
		default:
			if s.Doubts, err = d.compare(p, *s, terms, extras, in); err != nil {
				return out, err
			}
		}
		if !p.End.IsZero() && p.End.Before(in.From) {
			s.Hint = &Text{first(p.Name) + " ist seit " + short(p.End).DE + " nicht mehr hier, eine letzte Abrechnung ist normal.", first(p.Name) + " left on " + short(p.End).EN + ", a last payslip is normal."}
		}
		if len(s.Doubts) == 0 {
			out.Ready = append(out.Ready, s.ID)
		} else if s.Doubts[0].Kind != "twice" {
			s.Ask = question(p, out.Month, s.Doubts)
		}
	}
	for _, p := range people {
		if !p.End.IsZero() && p.End.Before(in.From) || slices.ContainsFunc(out.Slips, func(s Payslip) bool { return s.Person == p.ID && s.Month == out.Month }) {
			continue
		}
		t, ok := termsOn(terms, p.ID, in.To)
		if !ok || t.Pay == 0 {
			continue
		}
		less, err := d.unpaid(p, in)
		if err != nil {
			return out, err
		}
		if !less {
			out.Lack = append(out.Lack, Lacking{p.ID, p.Name, *question(p, out.Month, nil), asked[p.ID]})
		}
	}
	return out, nil
}

// termsOn are the terms someone works on that day.
func termsOn(all []Terms, person string, day civil.Date) (t Terms, ok bool) {
	for _, x := range all {
		if x.Person == person && !x.Since.After(day) {
			t, ok = x, true
		}
	}
	return t, ok
}

// compare looks for what has to stand on a payslip: the agreed pay of a whole
// month, or the rate of an hour, and every one-off that was handed over. It
// works nothing out, so it stays silent where only the payroll office can
// know the sum: a month begun or ended in between, or one with unpaid days.
func (d *Do) compare(p Person, s Payslip, terms []Terms, extras []Extra, in civil.Span) ([]Doubt, error) {
	var out []Doubt
	says := func(cents int64) bool { return slices.Contains(s.sums, cents) }
	t, ok := termsOn(terms, p.ID, in.From)
	last, _ := termsOn(terms, p.ID, in.To)
	whole := ok && t.ID == last.ID && (p.End.IsZero() || !p.End.Before(in.To))
	if whole && t.Pay > 0 && !says(t.Pay) {
		less, err := d.unpaid(p, in)
		if err != nil {
			return nil, err
		}
		m := roundMoney(t.Pay)
		switch {
		case t.PayPer == "hour":
			out = append(out, Doubt{"pay", Text{"Der Stundenlohn von " + m.DE + " steht nicht darauf.", "The pay of " + m.EN + " an hour is not on it."}})
		case !less:
			out = append(out, Doubt{"pay", Text{"Das Gehalt von " + m.DE + " steht nicht darauf.", "The pay of " + m.EN + " is not on it."}})
		}
	}
	for _, e := range extras {
		if e.Person == p.ID && !says(max(e.Cents, -e.Cents)) {
			m := roundMoney(e.Cents)
			out = append(out, Doubt{"extra", Text{e.Title + " von " + m.DE + " fehlt.", e.Title + " of " + m.EN + " is missing."}})
		}
	}
	return out, nil
}

// roundMoney is money without cents where there are none.
func roundMoney(cents int64) Text {
	m := Money(cents)
	return Text{strings.Replace(m.DE, ",00 ", " ", 1), strings.TrimSuffix(m.EN, ".00")}
}

// unpaid says whether someone had days in a month that bring less pay or none.
func (d *Do) unpaid(p Person, in civil.Span) (bool, error) {
	row, _, _, err := d.monthOf(p, in)
	return slices.ContainsFunc(row.Away, func(a payroll.Away) bool { return a.Kind != "leave" && a.Kind != "sick" && a.Kind != "cure" }), err
}

// Known are the people a payslip of a month can be for: here in it, or gone
// not longer than a year.
func (d *Do) Known(month civil.Date) ([]Known, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	return list(d, func(r scanner) (k Known, err error) { return k, r.Scan(&k.ID, &k.Name, &k.Number, &k.SocialNo) },
		`SELECT p.id, p.name, p.number, coalesce(f.social_no, '') FROM people p LEFT JOIN payfacts f ON f.person = p.id WHERE p.start <> '' AND p.start <= ? AND (p.end = '' OR p.end >= ?) ORDER BY p.name`, month.MonthEnd(), month.AddMonths(-12))
}

// Cut is a payslip that was cut out of a paper and lies among the files.
type Cut struct {
	Slip
	File string
}

// RunOf is the payroll a paper is from: the month most of its slips name, or
// the one it was given for.
func RunOf(slips []Slip, given civil.Date) civil.Date {
	n := map[civil.Date]int{}
	best := civil.Date{}
	for _, s := range slips {
		if !s.Month.IsZero() {
			if n[s.Month]++; n[s.Month] > n[best] {
				best = s.Month
			}
		}
	}
	if best.IsZero() {
		return given.MonthStart()
	}
	return best
}

// KeepPayslips takes in what came for a payroll. One that waits is replaced
// by a newer one; one that was handed out already and says the same is left
// out. It answers the files nobody needs any more.
func (d *Do) KeepPayslips(run civil.Date, cuts []Cut) (drop []string, err error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	if run.After(d.today()) {
		return nil, bad("future", Text{"Diese Abrechnungen sind für " + monthName(run).DE + ".", "These payslips are for " + monthName(run).EN + "."}, Text{"Der Monat hat noch nicht angefangen.", "That month has not begun."}, Text{"Prüf, ob es die richtige Datei ist.", "Check whether it is the right file."})
	}
	was, err := list(d, scanSlip, `SELECT `+slipCols+slipFrom+`WHERE s.run = ? OR s.given <> '' AND s.month >= ?`, run, run.AddMonths(-24))
	if err != nil {
		return nil, err
	}
	for _, c := range cuts {
		if c.Month.IsZero() || c.Month.After(run) {
			c.Month = run
		}
		same := func(o Payslip) bool { return c.Person != "" && o.Person == c.Person && o.Month == c.Month }
		if slices.ContainsFunc(was, func(o Payslip) bool {
			return same(o) && o.Given != "" && o.Pages == len(c.Pages) && slices.Equal(o.sums, c.Sums)
		}) {
			drop = append(drop, c.File)
			continue
		}
		for _, o := range was {
			if same(o) && o.Given == "" {
				drop = append(drop, o.File)
				if err := d.exec(`DELETE FROM payslips WHERE id = ?`, o.ID); err != nil {
					return nil, err
				}
			}
		}
		if err := d.exec(`INSERT INTO payslips (id, month, run, person, guess, file, pages, sums, came) VALUES (?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?)`,
			newID("y"), c.Month, run, c.Person, c.Guess, c.File, len(c.Pages), asJSON(append([]int64{}, c.Sums...)), d.stamp()); err != nil {
			return nil, err
		}
	}
	return drop, nil
}

func (d *Do) slip(id string) (Payslip, error) {
	s, ok, err := one(d, scanSlip, `SELECT `+slipCols+slipFrom+`WHERE s.id = ?`, id)
	if err == nil && !ok {
		err = notFound("Diese Abrechnung", "This payslip")
	}
	return s, err
}

// Payslip is one of them, for who it is for and who looks after people.
func (d *Do) Payslip(id string) (Payslip, error) {
	s, err := d.slip(id)
	if err == nil && !d.By.HR && (s.Person != d.By.ID || d.By.ID == "" || s.Given == "") {
		err = notFound("Diese Abrechnung", "This payslip")
	}
	return s, err
}

// SlipBefore is the payslip someone had before this one, to compare: of the
// month before, or the one this corrects.
func (d *Do) SlipBefore(s Payslip) (Payslip, error) {
	if s.Person == "" {
		return Payslip{}, nil
	}
	l, err := d.PayslipsOf(s.Person)
	i := slices.IndexFunc(l, func(o Payslip) bool {
		return o.ID != s.ID && (o.Month.Before(s.Month) || o.Month == s.Month && (s.Given == "" || o.Given < s.Given))
	})
	if err != nil || i < 0 {
		return Payslip{}, err
	}
	return l[i], nil
}

// OpenPayslip notes that the person has read theirs. It says whether that
// was new.
func (d *Do) OpenPayslip(id string) error {
	return d.exec(`UPDATE payslips SET opened = ? WHERE id = ? AND person = ? AND opened = ''`, d.stamp(), id, d.By.ID)
}

// NewToMe says whether the asker opens their own for the first time.
func (d *Do) NewToMe(s Payslip) bool { return s.Person != "" && s.Person == d.By.ID && s.opened == "" }

// PayslipsOf are the payslips someone was given, newest first. Only they and
// who looks after people see them; not who leads them.
func (d *Do) PayslipsOf(person string) ([]Payslip, error) {
	if person == "" || person == "me" {
		person = d.By.ID
	}
	if !d.By.HR && person != d.By.ID || person == "" {
		return nil, errNotYours
	}
	return list(d, scanSlip, `SELECT `+slipCols+slipFrom+`WHERE s.person = ? AND s.given <> '' ORDER BY s.month DESC, s.given DESC`, person)
}

// SlipLacks says that the newest of somebody's payslips is older than the last
// month they worked here, and whom to ask. Nobody takes October for November.
func (d *Do) SlipLacks(l []Payslip) (Text, error) {
	last := d.today().AddMonths(-1).MonthStart()
	if len(l) == 0 || !l[0].Month.Before(last) {
		return Text{}, nil
	}
	p, err := d.person(l[0].Person)
	if err != nil || !p.End.IsZero() && p.End.Before(last) {
		return Text{}, err
	}
	had, now := monthName(l[0].Month), monthName(last)
	if y := itoa(l[0].Month.Year()); l[0].Month.Before(last.AddMonths(-10)) {
		had = Text{had.DE + " " + y, had.EN + " " + y}
	}
	out := Text{"Die neueste ist vom " + had.DE + ". Für " + now.DE + " hast du noch keine.", "The newest is of " + had.EN + ". You have none for " + now.EN + " yet."}
	if p.ID != d.By.ID {
		out = Text{"Die neueste ist vom " + had.DE + ". Für " + now.DE + " hat " + first(p.Name) + " noch keine.", "The newest is of " + had.EN + ". " + first(p.Name) + " has none for " + now.EN + " yet."}
	}
	if !d.By.HR {
		return also(out, d.askThem()), nil
	}
	here, _, err := one(d, count, `SELECT count(*) FROM payslips WHERE person = ? AND month = ? AND given = ''`, p.ID, last)
	if here > 0 {
		return also(out, Text{"Sie ist da, aber noch nicht ausgeteilt.", "It is here, but not handed out yet."}), err
	}
	return also(out, Text{"Frag beim Lohnbüro nach.", "Ask the payroll office."}), err
}

// PlacePayslip says whose a payslip is.
func (d *Do) PlacePayslip(id, person string) (Payslip, error) {
	s, err := d.waiting(id)
	if err != nil {
		return s, err
	}
	if _, err := d.person(person); err != nil {
		return s, err
	}
	if err := d.exec(`UPDATE payslips SET person = ?, guess = '' WHERE id = ?`, person, id); err != nil {
		return s, err
	}
	return d.slip(id)
}

// DropPayslip takes one out that was not handed out: a letter that lay on
// top, or one that came twice.
func (d *Do) DropPayslip(id string) (Payslip, error) {
	s, err := d.waiting(id)
	if err != nil {
		return s, err
	}
	return s, d.exec(`DELETE FROM payslips WHERE id = ?`, id)
}

func (d *Do) waiting(id string) (Payslip, error) {
	if !d.By.HR {
		return Payslip{}, errNotYours
	}
	s, err := d.slip(id)
	if err == nil && s.Given != "" {
		err = fault(409, "given", Text{s.Name + " hat diese Abrechnung schon.", s.Name + " has this payslip already."}, Text{"Sie wurde am " + dayOf(s.Given).DE + " ausgeteilt.", "It was handed out on " + dayOf(s.Given).EN + "."}, Text{"Kommt eine berichtigte, teil sie zusätzlich aus.", "When a corrected one comes, hand it out as well."}, "")
	}
	return s, err
}

func dayOf(stamp string) Text {
	d, err := civil.Parse(stamp[:min(10, len(stamp))])
	if err != nil {
		return Text{}
	}
	return short(d)
}

// HandOut gives payslips to the people they are for: those named, or all
// that fit. One nobody can place yet stays.
func (d *Do) HandOut(run civil.Date, ids []string) ([]Payslip, error) {
	all, err := d.Payslips(run)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		ids = all.Ready
	}
	out := []Payslip{}
	for _, s := range all.Slips {
		if s.Given != "" || !slices.Contains(ids, s.ID) {
			continue
		}
		if s.Person == "" {
			return nil, fault(409, "whose", Text{"Bei einer Abrechnung fehlt noch der Name.", "One payslip has no name yet."}, Text{"Ohne ihn weiß ich nicht, wer sie bekommt.", "Without it I do not know who gets it."}, Text{"Sag mir, wem sie gehört.", "Tell me whose it is."}, "placePayslip")
		}
		if err := d.exec(`UPDATE payslips SET given = ?, given_by = ? WHERE id = ?`, d.stamp(), d.By.ID, s.ID); err != nil {
			return nil, err
		}
		s.Given = d.stamp()
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fault(409, "none-ready", Text{"Hier ist nichts auszuteilen.", "There is nothing to hand out."}, Text{"Alle Abrechnungen sind verteilt, oder es ist noch etwas zu klären.", "All payslips are out, or something is still open."}, Text{"Sieh dir den Monat an.", "Have a look at the month."}, "getPayslips")
	}
	return out, nil
}

func askedKey(run civil.Date, person string) string {
	return "payslip-asked-" + run.String()[:7] + "-" + person
}

// slipsLate is after how many days without payslips the payroll office is asked.
const slipsLate = 10

// question is what to ask the payroll office about someone's payslip: what
// does not fit on it, or where it is.
func question(p Person, month civil.Date, doubts []Doubt) *Text {
	m := monthName(month)
	who := Text{fmt.Sprintf("%s (Personalnummer %s)", p.Name, p.Number), fmt.Sprintf("%s (staff number %s)", p.Name, p.Number)}
	if len(doubts) == 0 {
		return &Text{fmt.Sprintf("bei den Abrechnungen für %s fehlt die für %s. Können Sie sie mir bitte noch schicken?", m.DE, who.DE),
			fmt.Sprintf("the payslips for %s came without the one for %s. Could you please send it to me?", m.EN, who.EN)}
	}
	de, en := fmt.Sprintf("bei der Abrechnung für %s passt im %s etwas nicht:", who.DE, m.DE), fmt.Sprintf("something does not fit on the payslip of %s for %s:", who.EN, m.EN)
	for _, x := range doubts {
		de, en = de+"\n- "+x.Words.DE, en+"\n- "+x.Words.EN
	}
	return &Text{de + "\n\nKönnen Sie das bitte prüfen und mir eine neue schicken?", en + "\n\nCould you please check this and send me a new one?"}
}

// Question is what to ask the payroll office about one person's payslip, or
// about all of them.
func (d *Do) Question(run civil.Date, person string) (Text, error) {
	all, err := d.Payslips(run)
	if err != nil {
		return Text{}, err
	}
	for _, s := range all.Slips {
		if person != "" && s.Person == person && s.Ask != nil {
			return *s.Ask, nil
		}
	}
	for _, l := range all.Lack {
		if l.Person == person {
			return l.Ask, nil
		}
	}
	if m := monthName(all.Month); person == "" && len(all.Slips) == 0 {
		return Text{"die Abrechnungen für " + m.DE + " sind noch nicht bei uns. Können Sie sie bitte schicken, sobald sie fertig sind?", "the payslips for " + m.EN + " have not reached us yet. Could you please send them as soon as they are ready?"}, nil
	}
	return Text{}, fault(409, "no-question", Text{"Hier gibt es nichts nachzufragen.", "There is nothing to ask here."}, Text{"Die Abrechnung ist da und passt.", "The payslip is here and fits."}, Text{"Sag mir, was du wissen willst, dann schreibe ich es.", "Tell me what you want to know and I write it."}, "")
}

// Asked notes that the payroll office is asked, which only who looks after
// people does.
func (d *Do) Asked(run civil.Date, person string) error {
	if !d.By.HR {
		return errNotYours
	}
	m := monthName(run)
	words := Text{"Beim Lohnbüro nach den Abrechnungen für " + m.DE + " gefragt", "Asked the payroll office for the payslips for " + m.EN}
	if person != "" {
		name := d.Name(person)
		words = Text{"Beim Lohnbüro nach der Abrechnung von " + name + " gefragt", "Asked the payroll office about the payslip of " + name}
	}
	return d.exec(`INSERT INTO notes (key, person, about, kind, at, words) VALUES (?, '', ?, 'payslip-asked', ?, ?) ON CONFLICT (key) DO UPDATE SET at = excluded.at`,
		askedKey(run.MonthStart(), person), person, d.stamp(), asJSON(words))
}

// waitPayslips lays out what came back from the payroll office, and tells
// everyone else that theirs is there.
func (d *Do) waitPayslips() ([]Wait, error) {
	out := []Wait{}
	mine, err := list(d, scanSlip, `SELECT `+slipCols+slipFrom+`WHERE s.person = ? AND s.person <> '' AND s.given <> '' AND s.opened = '' AND s.given >= ? ORDER BY s.month DESC`, d.By.ID, d.today().AddMonths(-2))
	if err != nil {
		return nil, err
	}
	for _, s := range mine {
		m := monthName(s.Month)
		w := Wait{ID: s.ID, Kind: "payslip", Person: s.Person, Title: Text{"Deine Abrechnung für " + m.DE + " ist da", "Your payslip for " + m.EN + " is here"},
			Why: Text{"Du kannst sie hier lesen und behalten. Sie bleibt in deiner Akte.", "Read and keep it here. It stays in your file."}, Page: "/payslips/" + s.ID}
		if s.Again {
			w.Title = Text{"Deine Abrechnung für " + m.DE + " wurde berichtigt", "Your payslip for " + m.EN + " was corrected"}
			w.Why = Text{"Die neue liegt neben der alten in deiner Akte.", "The new one is next to the old one in your file."}
		}
		w.Do = &Act{Label: Text{"Ansehen", "Have a look"}, Page: w.Page}
		out = append(out, w)
	}
	if !d.By.HR {
		return out, nil
	}
	date := func(r scanner) (m civil.Date, err error) { return m, r.Scan(&m) }
	runs, err := list(d, date, `SELECT DISTINCT run FROM payslips WHERE given = '' ORDER BY run DESC LIMIT 3`)
	if err != nil {
		return nil, err
	}
	// Who gets payslips this way misses them when they do not come.
	late, ok, err := one(d, date, `SELECT month FROM months WHERE sent < ? AND sent_to <> '' AND month > (SELECT max(run) FROM payslips) AND NOT EXISTS (SELECT 1 FROM notes WHERE key = 'payslip-asked-' || substr(month, 1, 7) || '-') ORDER BY month DESC LIMIT 1`, d.today().Add(-slipsLate))
	if err != nil {
		return nil, err
	}
	if ok {
		m, page := monthName(late), "/payroll/"+late.String()[:7]
		out = append(out, Wait{ID: "payslips-late-" + late.String()[:7], Kind: "payslips", Title: Text{"Die Abrechnungen für " + m.DE + " fehlen noch", "The payslips for " + m.EN + " are not here yet"},
			Why: Text{"Der Monat ist seit über einer Woche beim Lohnbüro. Ich schicke eine kurze Frage und den Link zum Hochladen noch einmal.", "The payroll office has had the month for over a week. I send a short question and the link to upload them once more."},
			Do:  &Act{Op: "askPayrollOffice", In: map[string]any{"month": late.String()[:7]}, Label: Text{"Nachfragen", "Ask them"}}, Other: []Act{{Label: Text{"Datei ablegen", "Drop the file"}, Page: page}}})
	}
	for _, run := range runs {
		all, err := d.Payslips(run)
		if err != nil {
			return nil, err
		}
		if w, ok := adviseSlips(all); ok {
			out = append(out, w)
		}
	}
	return out, nil
}

// adviseSlips recommends what to do with a month's payslips. Nothing waits
// where the payroll office was asked and has not answered.
func adviseSlips(all Payslips) (Wait, bool) {
	at, m := all.Month.String()[:7], monthName(all.Month)
	page := "/payroll/" + at
	w := Wait{ID: "payslips-" + at, Kind: "payslips", Other: []Act{}}
	var open, whose []Payslip
	total, given := 0, 0
	for _, s := range all.Slips {
		total++
		switch {
		case s.Given != "":
			given++
		case s.Person == "":
			whose = append(whose, s)
		case len(s.Doubts) > 0 && s.Asked == "":
			open = append(open, s)
		}
	}
	var de, en []string
	for i, s := range open {
		if i == 2 {
			de, en = append(de, fmt.Sprintf("Bei %d weiteren passt auch etwas nicht.", len(open)-2)), append(en, fmt.Sprintf("Something is off on %d more.", len(open)-2))
			break
		}
		de, en = append(de, s.Name+": "+s.Doubts[0].Words.DE), append(en, s.Name+": "+s.Doubts[0].Words.EN)
	}
	if n := len(whose); n > 0 {
		de = append(de, plural(n, "Bei einer weiß ich nicht, wem sie gehört.", "Bei %d weiß ich nicht, wem sie gehören."))
		en = append(en, plural(n, "I cannot tell whose one of them is.", "I cannot tell whose %d of them are."))
	}
	n := len(all.Ready)
	ready := &Act{Op: "handOutPayslips", In: map[string]any{"month": at}, Label: Text{fmt.Sprintf("%d austeilen", n), fmt.Sprintf("Hand out %d", n)}}
	look := Act{Label: Text{"Ansehen", "Have a look"}, Page: page}
	switch {
	case n > 0 && n+given == total:
		w.Title = Text{"Die Abrechnungen für " + m.DE + " sind da und passen alle", "The payslips for " + m.EN + " are here and all fit"}
		w.Why = Text{"Name, Gehalt und Einmalzahlungen habe ich verglichen. Mit deinem Ja bekommt jeder seine.", "I compared names, pay and one-offs. With your yes everyone gets theirs."}
		if n == 1 {
			s := all.Slips[slices.IndexFunc(all.Slips, func(s Payslip) bool { return s.ID == all.Ready[0] })]
			w.Person, w.Name = s.Person, s.Name
			w.Title = Text{"Die Abrechnung von " + s.Name + " für " + monthName(s.Month).DE + " ist da und passt", "The payslip of " + s.Name + " for " + monthName(s.Month).EN + " is here and fits"}
			w.Why = Text{"Mit deinem Ja bekommt " + first(s.Name) + " sie.", "With your yes " + first(s.Name) + " gets it."}
			ready.Label = Text{"Austeilen", "Hand it out"}
		} else if given == 0 {
			ready.Label = Text{fmt.Sprintf("Alle %d austeilen", n), fmt.Sprintf("Hand out all %d", n)}
		}
		w.Do, w.Other = ready, []Act{look}
	case n > 0:
		w.Title = Text{fmt.Sprintf("%d von %d Abrechnungen für %s passen", n+given, total, m.DE), fmt.Sprintf("%d of %d payslips for %s fit", n+given, total, m.EN)}
		w.Why = Text{strings.Join(append(de, "Die anderen können schon raus."), " "), strings.Join(append(en, "The others can go out now."), " ")}
		w.Do, w.Other = ready, []Act{look}
	case len(open) == 1 && len(whose) == 0:
		s := open[0]
		w.ID, w.Person, w.Name = s.ID, s.Person, s.Name
		w.Title = Text{"Die Abrechnung von " + s.Name + " wartet noch", "The payslip of " + s.Name + " still waits"}
		w.Why = Text{s.Doubts[0].Words.DE + " Frag am besten beim Lohnbüro nach, der Text steht schon.", s.Doubts[0].Words.EN + " Best ask the payroll office, the text is ready."}
		if s.Doubts[0].Kind == "twice" {
			w.Why = s.Doubts[0].Words
			w.Do = &look
			break
		}
		w.Do, w.Other = &Act{Op: "askPayrollOffice", In: map[string]any{"month": at, "person": s.Person}, Label: Text{"Nachfragen", "Ask them"}}, []Act{look}
	case len(open)+len(whose) > 0:
		w.Title = Text{"Bei den Abrechnungen für " + m.DE + " ist noch etwas offen", "Something is still open on the payslips for " + m.EN}
		w.Why = Text{strings.Join(de, " "), strings.Join(en, " ")}
		w.Do = &look
	default:
		return w, false
	}
	return w, true
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

// Loose are the files that belong to nothing any more: a paper that was cut
// up, a payslip that a newer one replaced.
func (d *Do) Loose(files []string) ([]string, error) {
	return list(d, text, `SELECT value FROM json_each(?) WHERE value NOT IN (SELECT file FROM payslips) AND value NOT IN (SELECT file FROM papers) AND value NOT IN (SELECT coalesce(f.value ->> 'id', '') FROM applicants a, json_each(a.files) f)`, asJSON(files))
}

// MayPayslip says whether a file is a payslip the asker was given.
func (d *Do) MayPayslip(file string) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM payslips WHERE file = ? AND person = ? AND given <> ''`, file, d.By.ID)
	return n > 0, err
}

// inletFiles and inletBytes are the most a link takes: everyone's payslip of
// a large company, twice.
const (
	inletFiles = 320
	inletBytes = 200 << 20
	inletDays  = 60
)

// Inlet makes a link the payroll office can send this month's payslips in
// by. Nobody can guess it, and it opens nothing else.
func (d *Do) Inlet(run civil.Date) (token string, until civil.Date, err error) {
	b := make([]byte, 32)
	rand.Read(b)
	token, until = base64.RawURLEncoding.EncodeToString(b), d.today().Add(inletDays)
	if err := d.exec(`DELETE FROM x_inlets WHERE until < ?`, d.today()); err != nil {
		return "", until, err
	}
	return token, until, d.exec(`INSERT INTO x_inlets (hash, run, until) VALUES (?, ?, ?)`, hashed(token), run.MonthStart(), until)
}

func hashed(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// InletRun is the month a link is for.
func (d *Do) InletRun(token string) (civil.Date, error) {
	run, ok, err := one(d, func(r scanner) (m civil.Date, err error) { return m, r.Scan(&m) }, `SELECT run FROM x_inlets WHERE hash = ? AND until >= ?`, hashed(token), d.today())
	if err == nil && !ok {
		err = fault(404, "no-link", Text{"Dieser Link gilt nicht oder nicht mehr.", "This link does not work, or no longer."}, Text{"Er ist nur für einen Monat und einige Wochen da.", "It is there for one month and some weeks."}, Text{"Bitten Sie in einer Antwort auf die Mail um einen neuen.", "Answer the mail and ask for a new one."}, "")
	}
	return run, err
}

// CountInlet counts what comes in by a link and closes it when it is too much.
func (d *Do) CountInlet(token string, files int, bytes int64) error {
	ok, err := d.touched(`UPDATE x_inlets SET files = files + ?1, bytes = bytes + ?2 WHERE hash = ?3 AND files + ?1 <= ?4 AND bytes + ?2 <= ?5`, files, bytes, hashed(token), inletFiles, inletBytes)
	if err == nil && !ok {
		err = fault(429, "inlet-full", Text{"Über diesen Link kam schon sehr viel.", "A lot came in by this link already."}, Text{"Zum Schutz nimmt er nichts mehr an.", "To be safe it takes nothing more."}, Text{"Antworten Sie auf die Mail, dann kommt ein neuer.", "Answer the mail and a new one comes."}, "")
	}
	return err
}

// oldPapers go when their time is up: payslips when the law no longer asks for them.
func (d *Do) oldPapers(g *Gone) error {
	if err := d.gonePayslips(g, `month < ?`, law.PayslipFrom(d.today())); err != nil {
		return err
	}
	// What was asked for and answered has done its work after a year; the paper itself stays in the file.
	year := d.today().AddMonths(-12)
	if _, err := d.gone(g, "confirmations", `closed <> '' AND closed < ?`, year); err != nil {
		return err
	}
	_, err := d.gone(g, "questions", `person IS NOT NULL AND answered <> '' AND answered < ?`, year)
	return err
}

func (d *Do) gonePayslips(g *Gone, where string, args ...any) error {
	files, err := list(d, text, `SELECT file FROM payslips WHERE `+where, args...)
	if err != nil {
		return err
	}
	g.Files = append(g.Files, files...)
	_, err = d.gone(g, "payslips", where, args...)
	return err
}

// WaitPayslips is what there is to do about a month's payslips.
func (d *Do) WaitPayslips(run civil.Date) (Wait, error) {
	all, err := d.Payslips(run)
	if err != nil {
		return Wait{}, err
	}
	w, _ := adviseSlips(all)
	return w, nil
}

// MonthName is a month in words, without its year.
func MonthName(month civil.Date) Text { return monthName(month) }
