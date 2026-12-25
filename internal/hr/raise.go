package hr

import (
	"fmt"
	"math"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// A pay round: what everyone has, since when, what it would be with a raise, and one yes that
// writes the terms and drafts the letters. The program counts and a person decides; how someone
// works is not asked and not shown.

const (
	raiseWhy = "Gehaltsrunde" // as it stands with the terms
	wageWhy  = "Mindestlohn"
)

// RaiseFor is what a round gives. With nothing in it, it shows what everyone has.
type RaiseFor struct {
	Since   civil.Date `json:"since,omitzero" jsonschema:"the first day of the new pay; left out: the next month, from October on the new year"`
	Percent float64    `json:"percent,omitempty" jsonschema:"for everyone, such as 3.5"`
	Cents   int64      `json:"cents,omitempty" jsonschema:"so much more a month for full time, in cents, instead of percent or on top of it; part time gets its share, who is paid by the hour the same for each hour"`
	Own     []OwnPay   `json:"own,omitempty" jsonschema:"who gets something else than the others"`
}

type OwnPay struct {
	Person string `json:"person"`
	Pay    int64  `json:"pay" jsonschema:"the new gross pay in cents, by the month or the hour as today; the pay of today for no raise"`
}

// Raise is one person in a round.
type Raise struct {
	Person  string     `json:"person"`
	Name    string     `json:"name"`
	Title   string     `json:"title,omitempty"`
	Pay     int64      `json:"pay" jsonschema:"before the round, gross in cents"`
	New     int64      `json:"new"`
	Per     string     `json:"per" jsonschema:"month or hour"`
	Hour    int64      `json:"hour,omitempty" jsonschema:"pay for one hour of work, in cents, also of who is paid by the month: only this compares people with other hours"`
	NewHour int64      `json:"newHour,omitempty" jsonschema:"and new for one hour"`
	Weekly  int        `json:"weekly" jsonschema:"minutes a week"`
	From    civil.Date `json:"from" jsonschema:"since when they have had this pay for their hours"`
	Why     string     `json:"why,omitempty" jsonschema:"own: set for them alone; wage: lifted to the minimum wage; trainee: apprentices and interns have pay of their own and stay out unless set; later: another pay is agreed already from the day in later, and new is what holds on the day of the round; unknown: nobody entered their pay; told: they have their letter"`
	Later   civil.Date `json:"later,omitzero"`
	Paper   string     `json:"paper,omitempty" jsonschema:"their letter, once the round is written"`

	now, at *Terms
}

// monthly is what someone gets in a month, hours turned into months: 52 weeks over 12 months.
func (r Raise) monthly(pay int64) int64 {
	if r.Per == "hour" {
		return pay * int64(r.Weekly) * 52 / (60 * 12)
	}
	return pay
}

func (r Raise) fixed() bool { return r.Why == "later" || r.Why == "unknown" || r.Why == "told" }

// PayRound is a round before and after the yes.
type PayRound struct {
	Since  civil.Date `json:"since"`
	People []Raise    `json:"people"`
	Now    int64      `json:"now" jsonschema:"what all of them get in a month today, gross in cents, without what the company pays into social security"`
	New    int64      `json:"new" jsonschema:"and from since on: with the raise, and with what is agreed already"`
	Says   Text       `json:"says"`
	Last   *LastRound `json:"last,omitempty" jsonschema:"the round before this one: a good place to start"`
	Drafts int        `json:"drafts,omitempty" jsonschema:"letters that are written and not handed out yet"`
}

type LastRound struct {
	Since   civil.Date `json:"since"`
	Percent float64    `json:"percent"`
}

// PayRound works out a round without writing anything.
func (d *Do) PayRound(in RaiseFor) (PayRound, error) {
	out := PayRound{Since: in.Since, People: []Raise{}}
	if !d.By.HR {
		return out, errNotYours
	}
	if in.Percent < 0 || in.Percent > 25 || in.Cents < 0 || in.Cents > 100000 {
		return out, bad("raise-size", Text{"So viel auf einmal?", "That much at once?"}, Text{"Für alle zusammen gehen hier bis zu 25 Prozent oder 1.000 Euro im Monat.", "For everyone together up to 25 percent or 1,000 euros a month work here."}, Text{"Sieh nach, ob ein Komma fehlt. Mehr für einzelne trägst du bei ihnen ein.", "See whether a decimal point is missing. Enter more for single people with them."})
	}
	letters, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE kind = 'raise' AND terms <> '' AND state <> 'withdrawn'`)
	if err != nil {
		return out, err
	}
	letter := map[string]Paper{}
	for _, p := range letters {
		letter[p.Terms] = p
	}
	all, err := list(d, scanTerms, `SELECT `+termsCols+` FROM terms ORDER BY person, since`)
	if err != nil {
		return out, err
	}
	terms := map[string][]Terms{}
	for _, t := range all {
		terms[t.Person] = append(terms[t.Person], t)
		if out.Since.IsZero() && letter[t.ID].State == "draft" {
			out.Since = t.Since // the round that is under way
		}
	}
	today := d.today()
	if out.Since.IsZero() {
		if out.Since = today.MonthStart().AddMonths(1); today.Month() >= 10 {
			out.Since = civil.YearStart(today.Year() + 1)
		}
	}
	if out.Since.Before(today.MonthStart()) {
		return out, bad("raise-past", Text{"Rückwirkend geht das hier nicht.", "This does not work for the past."}, Text{"Die Monate davor sind schon abgerechnet.", "The months before are paid already."}, Text{"Nimm den nächsten Monat. Was nachzuzahlen ist, kommt beim Lohn unter „Einmal dazu“.", "Take the next month. What is to be paid afterwards goes under “One-offs” with the payroll."})
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND start < ?1 AND (end = '' OR end >= ?1) ORDER BY name COLLATE NOCASE`, out.Since)
	if err != nil {
		return out, err
	}
	own := map[string]int64{}
	for _, o := range in.Own {
		own[o.Person] = o.Pay
	}
	asked := in.Percent > 0 || in.Cents > 0 || len(own) > 0
	last := map[civil.Date][2]int64{}
	for _, p := range people {
		r := Raise{Person: p.ID, Name: p.Name, Title: p.Title}
		for i, t := range terms[p.ID] {
			switch {
			case t.Since.Before(out.Since):
				if r.now == nil || !sameRate(*r.now, t) {
					r.From = t.Since
				}
				if i > 0 && t.Why == raiseWhy {
					x := last[t.Since]
					last[t.Since] = [2]int64{x[0] + r.monthly(r.now.Pay), x[1] + r.monthly(t.Pay)}
				}
				r.now = &t
				r.Pay, r.Per, r.Weekly = t.Pay, t.PayPer, t.Week.Weekly()
			case t.Since == out.Since:
				r.at = &t
			case r.Later.IsZero():
				r.Later = t.Since
			}
		}
		if r.now == nil {
			continue
		}
		ours := r.at != nil && (r.at.Why == raiseWhy || r.at.Why == wageWhy)
		if r.Later.IsZero() && r.at != nil && !ours && r.at.Pay != r.Pay {
			r.Later = r.at.Since
		}
		alone, set := own[p.ID]
		delete(own, p.ID)
		trainee := r.now.Kind == "trainee" || r.now.Kind == "intern"
		r.New = r.Pay
		var l Paper
		if r.at != nil {
			l = letter[r.at.ID]
			r.Paper = l.ID
		}
		switch {
		case l.State == "sent" || l.State == "agreed":
			r.New, r.Why = r.at.Pay, "told"
		case !r.Later.IsZero():
			if r.Why = "later"; r.at != nil { // it holds on that day already
				if r.New = r.at.Pay; r.Per != r.at.PayPer { // from the month to the hour, or back: both by the new one
					if r.Pay = r.monthly(r.Pay); r.at.PayPer == "hour" {
						r.Pay = r.Pay * 60 * 12 / int64(max(1, r.Weekly)*52)
					}
					r.Per = r.at.PayPer
				}
			}
		case r.Pay == 0:
			r.Why = "unknown"
		case set:
			r.New, r.Why = alone, "own"
		case !asked && ours:
			r.New = r.at.Pay
		case trainee:
			r.Why = "trainee"
		default:
			r.New = r.raised(in, s.Weekly)
		}
		if set && r.fixed() && alone != r.New {
			return out, bad("raise-fixed", Text{"Bei " + p.Name + " geht das hier nicht.", "This does not work here for " + p.Name + "."}, map[string]Text{
				"told":  {"Der Brief ist schon ausgeteilt.", "The letter is handed out already."},
				"later": {"Ab " + short(r.Later).DE + " ist schon etwas anderes vereinbart.", "Something else is agreed already from " + short(r.Later).EN + "."}, "unknown": {"Es ist noch kein Gehalt eingetragen.", "No pay is entered yet."}}[r.Why],
				Text{"Ändere es in der Akte, unter dem, was vereinbart ist.", "Change it in the file, with what is agreed."})
		}
		if r.New < r.Pay && r.Why != "later" {
			return out, bad("raise-less", Text{first(p.Name) + " bekäme weniger als heute.", first(p.Name) + " would get less than today."}, Text{"Weniger Gehalt geht nur, wenn beide es unterschreiben.", "Less pay only works when both agree to it."}, Text{"Trag mindestens das Gehalt von heute ein.", "Enter at least the pay of today."})
		}
		// Whoever would still fall below the minimum wage gets it (section 1 MiLoG), but for those who
		// have rules of their own (section 22 MiLoG).
		if least := law.LeastPay(out.Since, r.Weekly, r.Per == "hour", r.now != nil && r.now.Kind == "mini"); !r.fixed() && !trainee && r.New < least && !(law.Job{Birth: p.Born}).MinorOn(out.Since) {
			r.New, r.Why = least, "wage"
		}
		out.Now += r.monthly(r.Pay)
		then := r
		if r.at != nil {
			then.Per, then.Weekly = r.at.PayPer, r.at.Week.Weekly()
		}
		out.New += then.monthly(r.New)
		r.Hour, r.NewHour = perHour(r.Pay, r.Per, r.Weekly), perHour(r.New, then.Per, then.Weekly)
		if l.State == "draft" {
			out.Drafts++
		}
		out.People = append(out.People, r)
	}
	for id := range own {
		return out, bad("raise-out", Text{d.Name(id) + " ist nicht dabei.", d.Name(id) + " is not part of this."}, Text{"Wer an dem Tag erst anfängt oder schon weg ist, gehört nicht zur Runde.", "Whoever only starts on that day or is gone by then is no part of the round."}, Text{"Lass den Eintrag weg.", "Leave the entry out."})
	}
	for since, x := range last {
		if x[0] > 0 && (out.Last == nil || since.After(out.Last.Since)) {
			out.Last = &LastRound{since, math.Round(float64(x[1]-x[0])/float64(x[0])*1000) / 10}
		}
	}
	out.Says = out.sum()
	return out, nil
}

// sum says what the two sums are and what they are not. The company pays about half of what goes to the health, care,
// pension and unemployment insurance (section 249 SGB V, section 58 SGB XI, section 168 SGB VI, section 346 SGB III);
// how much that is hangs on the insurer, the ceilings and the kind of job, so nothing is worked out here.
func (r PayRound) sum() Text {
	none := []string{}
	for _, x := range r.People {
		if x.Why == "unknown" {
			none = append(none, x.Name)
		}
	}
	out := Text{"Heute sind es zusammen " + Money(r.Now).DE + " brutto im Monat", "Today it is " + Money(r.Now).EN + " a month in all, before tax"}
	if r.New != r.Now {
		out = Text{out.DE + ", ab " + long(r.Since).DE + " " + Money(r.New).DE, out.EN + ", and " + Money(r.New).EN + " from " + long(r.Since).EN}
	}
	out = Text{out.DE + ". Dazu kommt, was die Firma an die Sozialversicherung zahlt, meist etwa ein Fünftel davon. Genau weiß es das Lohnbüro.", out.EN + ". What the company pays into social security comes on top, mostly about a fifth of it. The payroll office knows it exactly."}
	if len(none) > 0 {
		out = Text{out.DE + " Nicht dabei, weil kein Gehalt eingetragen ist: " + and(none, "und") + ".", out.EN + " Not in it, because no pay is entered: " + and(none, "and") + "."}
	}
	return out
}

// raised is the pay with what everyone gets. Months are rounded up to whole euros and hours to
// whole cents, so nobody gets less than was said. Part time gets its share, never less (section 4
// (1) TzBfG).
func (r Raise) raised(in RaiseFor, full int) int64 {
	points := int64(math.Round(in.Percent * 100))
	if points == 0 && in.Cents == 0 {
		return r.Pay
	}
	up := func(a, b int64) int64 { return (a + b - 1) / b }
	pay := r.Pay + up(r.Pay*points, 10000)
	if r.Per == "hour" {
		return pay + up(in.Cents*12*60, int64(full)*52)
	}
	return up(pay+up(in.Cents*int64(min(r.Weekly, full)), int64(full)), 100) * 100
}

// sameRate says whether two entries pay the same for an hour of work: fewer hours for less money
// are no change of pay.
func sameRate(a, b Terms) bool {
	x, y := float64(a.Pay), float64(b.Pay)
	if a.PayPer != b.PayPer {
		return false
	}
	if a.PayPer != "hour" {
		x, y = x*float64(b.Week.Weekly()), y*float64(a.Week.Weekly())
	}
	return math.Abs(x-y) <= x*0.002
}

// RaisePay writes the terms of a round and drafts everyone's letter; nobody has heard of it yet. Done
// again with other numbers it takes the place of what was written before.
func (d *Do) RaisePay(in RaiseFor, note string) (PayRound, error) {
	out, err := d.PayRound(in)
	if err != nil {
		return out, err
	}
	s, err := d.Settings()
	if err != nil {
		return out, err
	}
	me, err := d.person(d.By.ID)
	if err != nil {
		return out, err
	}
	n := 0
	for i := range out.People {
		r := &out.People[i]
		if r.fixed() {
			continue
		}
		if r.Paper != "" { // a letter from before, not handed out
			if err := d.exec(`DELETE FROM papers WHERE id = ?`, r.Paper); err != nil {
				return out, err
			}
			r.Paper = ""
		}
		if r.New == r.Pay {
			if r.at != nil && r.at.Pay != r.Pay {
				if err := d.unraise(*r.now, *r.at); err != nil {
					return out, err
				}
			}
			continue
		}
		t, err := d.SetTerms(NewTerms{Person: r.Person, Since: out.Since, Pay: &r.New, Why: raiseWhy})
		if err != nil {
			return out, err
		}
		p := Paper{ID: newID("d"), Person: r.Person, Kind: "raise", Title: Text{"Dein Gehalt ab " + full(out.Since).DE, "Your pay from " + full(out.Since).EN}.In(s.Lang), State: "draft", Terms: t.ID, Made: d.stamp(),
			Words: r.letter(out.Since, note).In(s.Lang) + signed(s, me, d.today(), s.Lang)}
		if err := d.savePaper(p); err != nil {
			return out, err
		}
		r.Paper = p.ID
		n++
	}
	if out.Drafts = n; n == 0 {
		return out, bad("no-raise", Text{"So bekommt niemand mehr.", "Nobody gets more this way."}, Text{"Es fehlt noch, um wie viel das Gehalt steigt.", "How much the pay goes up is still missing."}, Text{"Sag, wie viel Prozent oder Euro alle bekommen, oder trag es bei einzelnen ein.", "Say how many percent or euros everyone gets, or enter it with single people."})
	}
	return out, nil
}

// unraise takes a raise back that nobody was told of. An entry that says nothing else goes with it.
func (d *Do) unraise(now, at Terms) error {
	bare := at
	bare.ID, bare.Since, bare.Pay, bare.Why = now.ID, now.Since, now.Pay, now.Why
	if bare == now {
		return d.exec(`DELETE FROM terms WHERE id = ?`, at.ID)
	}
	_, err := d.SetTerms(NewTerms{Person: at.Person, Since: at.Since, Pay: &now.Pay})
	return err
}

// letter tells someone their new pay: the change has to be with them in writing on the day it
// begins at the latest (section 3 (1) NachwG).
func (r Raise) letter(since civil.Date, note string) Text {
	per := Text{"im Monat", "a month"}
	if r.Per == "hour" {
		per = Text{"in der Stunde", "an hour"}
	}
	thanks := Text{"Danke, dass du bei uns bist.", "Thank you for being with us."}
	if note = strings.TrimSpace(note); note != "" { // their own words, instead of ours
		thanks = Text{note, note}
	}
	pay, more := roundMoney(r.New), roundMoney(r.New-r.Pay)
	return Text{
		fmt.Sprintf("Hallo %s,\n\nab dem %s bekommst du **%s** brutto %s. Das sind %s mehr als bisher. Alles andere bleibt, wie es vereinbart ist.\n\n%s", first(r.Name), full(since).DE, pay.DE, per.DE, more.DE, thanks.DE),
		fmt.Sprintf("Hello %s,\n\nfrom %s you get **%s** %s before tax. That is %s more than before. Everything else stays as agreed.\n\n%s", first(r.Name), full(since).EN, pay.EN, per.EN, more.EN, thanks.EN)}
}

// HandOutRaises gives everyone the letter that was drafted for them.
func (d *Do) HandOutRaises() ([]Paper, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	l, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE kind = 'raise' AND state = 'draft' ORDER BY rid`)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, bad("no-letters", Text{"Es liegt kein Brief bereit.", "No letter is ready."}, Text{"Entweder sind alle ausgeteilt, oder die Gehälter sind noch nicht angehoben.", "Either all are handed out, or the pay is not raised yet."}, Text{"Sieh in der Gehaltsrunde nach.", "Have a look at the pay round."})
	}
	for i := range l {
		if l[i], err = d.SendPaper(l[i].ID); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// waitRaise reminds of letters that are written and not handed out.
func (d *Do) waitRaise() ([]Wait, error) {
	if !d.By.HR || d.By.App {
		return nil, nil
	}
	type open struct {
		n     int
		since civil.Date
	}
	x, _, err := one(d, func(r scanner) (o open, err error) { return o, r.Scan(&o.n, &o.since) },
		`SELECT count(*), coalesce(min(t.since), '') FROM papers p JOIN terms t ON t.id = p.terms WHERE p.kind = 'raise' AND p.state = 'draft'`)
	if err != nil || x.n == 0 {
		return nil, err
	}
	w := Wait{ID: "raise-" + x.since.String(), Kind: "month", Due: x.since, law: true, Title: Text{fmt.Sprintf("%d Briefe zum neuen Gehalt liegen bereit", x.n), fmt.Sprintf("%d letters about the new pay are ready", x.n)},
		Why: Text{"Es gilt ab " + short(x.since).DE + " Bis dahin soll es jeder schriftlich haben.", "It holds from " + short(x.since).EN + ". Everyone should have it in writing by then."},
		Do:  &Act{Op: "handOutRaises", Label: Text{"Alle austeilen", "Hand them all out"}}, Page: "/payroll/raise"}
	if x.n == 1 {
		w.Title = Text{"Ein Brief zum neuen Gehalt liegt bereit", "A letter about the new pay is ready"}
	}
	return []Wait{w}, nil
}

// untold leaves out the pay nobody has been told of yet: the letter says it first.
const untold = `NOT EXISTS (SELECT 1 FROM papers WHERE papers.terms = terms.id AND papers.kind = 'raise' AND papers.state = 'draft')`
