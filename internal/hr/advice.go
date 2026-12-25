package hr

import (
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-hr/internal/roster"
)

// Advice is what the law makes of terms: what does not hold like this or gets
// dearer, and the one change that mends it. It is no wall, because a company
// can know a reason the app does not.
type Advice struct {
	Code  string `json:"code"` // before, too-long, too-often, changed, trial, minijob, trainee-pay, trainee-year
	Title Text   `json:"title"`
	Why   Text   `json:"why"`
	Do    Act    `json:"do" jsonschema:"the call that mends it, ready to go"`
	Other *Act   `json:"other,omitempty"`
	by    civil.Date
}

// TermsLook answers what new terms would be before they hold.
type TermsLook struct {
	Terms    Terms    `json:"terms" jsonschema:"the terms as they would be entered, with what the app fills in, such as the trial period"`
	LeastPay int64    `json:"leastPay,omitempty" jsonschema:"the least the law lets them earn on these terms, in cents for the hour or the month"`
	Says     Text     `json:"says,omitzero" jsonschema:"what changes about pay, hours and leave, and whether it takes their yes; for somebody new what is missing and what to look out for. Say it before anything is entered"`
	Advice   []Advice `json:"advice"`
}

// LookAtTerms works out what new terms would be and what the law says to them.
// It changes nothing.
// Without a person they are for somebody new.
func (d *Do) LookAtTerms(n NewTerms, name string, born civil.Date) (TermsLook, error) {
	if !d.By.HR {
		return TermsLook{}, errNotYours
	}
	return d.lookAtTerms(n, Person{Name: name, Born: born})
}

func (d *Do) lookAtTerms(n NewTerms, p Person) (TermsLook, error) {
	if n.Person != "" {
		var err error
		if p, err = d.person(n.Person); err != nil {
			return TermsLook{}, err
		}
	}
	p, t, all, err := d.newTerms(p, n)
	if err != nil {
		return TermsLook{}, err
	}
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id <> ?`, p.ID)
	if err != nil {
		return TermsLook{}, err
	}
	past, err := d.allTerms()
	if err != nil {
		return TermsLook{}, err
	}
	l := []Terms{}
	for _, x := range all {
		if x.Since.Before(t.Since) {
			l = append(l, x)
		}
	}
	out := TermsLook{Terms: t, Advice: advise(p, append(l, t), d.By.HR && wasHere(p, people, past), civil.Max(t.Since, d.today())), Says: d.moved(p, all, t)}
	if j := (law.Job{Birth: p.Born}); t.Kind == "trainee" {
		out.LeastPay = law.LeastTrainee(training(append(l, t)), t.Since)
	} else if t.Kind != "intern" && !j.MinorOn(t.Since) {
		out.LeastPay = law.LeastPay(t.Since, t.Week.Weekly(), t.PayPer == "hour", t.Kind == "mini")
	}
	if p.ID == "" || t.Since == p.Start && p.Start.After(d.today()) {
		more, err := d.heed(p, t)
		if err != nil {
			return out, err
		}
		var lacks []string
		if t.Pay == 0 {
			lacks = append(lacks, "pay")
		}
		if t.Kind == "trainee" && t.Until.IsZero() {
			lacks = append(lacks, "until")
		}
		out.Says = also(also(out.Says, lacking(lacks)), more)
	}
	return out, nil
}

// allTerms are everyone's terms by person, the oldest first.
func (d *Do) allTerms() (map[string][]Terms, error) {
	l, err := list(d, scanTerms, `SELECT `+termsCols+` FROM terms ORDER BY person, since`)
	out := map[string][]Terms{}
	for _, t := range l {
		out[t.Person] = append(out[t.Person], t)
	}
	return out, err
}

// learns says that somebody is here to learn. That is no earlier job in the
// sense of section 14 (2) TzBfG (BAG 7 AZR 375/10).
func learns(t Terms) bool { return t.Kind == "trainee" || t.Kind == "intern" }

// wasHere finds an earlier job in this company in another file: the same name
// and the same birthday or private address.
func wasHere(p Person, people []Person, past map[string][]Terms) bool {
	return slices.ContainsFunc(people, func(x Person) bool {
		same := !p.Born.IsZero() && x.Born == p.Born || p.OwnMail != "" && strings.EqualFold(x.OwnMail, p.OwnMail)
		return same && x.ID != p.ID && !x.Start.IsZero() && x.Start.Before(p.Start) && roster.Fold(x.Name) == roster.Fold(p.Name) &&
			slices.ContainsFunc(past[x.ID], func(t Terms) bool { return !learns(t) })
	})
}

// run is a row of fixed terms without a reason that belong together.
type run struct {
	from            civil.Date // the first day of the first one
	times           int        // how often it was extended
	changed, before bool       // the last extension changed more than the end; there was another job here before
}

func fixedRun(l []Terms) run {
	i := len(l) - 1
	r := run{from: l[i].Since}
	for ; i > 0; i-- {
		was, is := l[i-1], l[i]
		if learns(was) {
			break
		}
		if was.Until.IsZero() || was.Reason != "" || is.Since.After(was.Until.Add(1)) {
			r.before = true
			break
		}
		if is.Until != was.Until {
			r.changed = r.changed || r.times == 0 && (was.Week != is.Week || was.Pay != is.Pay || was.PayPer != is.PayPer || was.Leave != is.Leave || was.Kind != is.Kind || was.Notice != is.Notice)
			r.times++
		}
		r.from = was.Since
	}
	return r
}

// training is the first day of the apprenticeship that the last terms belong to.
func training(l []Terms) civil.Date {
	i := len(l) - 1
	for i > 0 && l[i-1].Kind == "trainee" {
		i--
	}
	return l[i].Since
}

// advise holds the last of someone's terms against the law, as of a day.
func advise(p Person, l []Terms, here bool, on civil.Date) []Advice {
	t := l[len(l)-1]
	who, whoEN := First(p.Name), First(p.Name)
	if p.Name == "" {
		who, whoEN = "Die neue Person", "The new person"
	}
	out := []Advice{}
	set := func(since civil.Date, label Text, in map[string]any) Act {
		if p.ID == "" {
			in["start"] = since
			return Act{Op: "hirePerson", Label: label, In: in}
		}
		in["person"], in["since"] = p.ID, since
		return Act{Op: "setTerms", Label: label, In: in}
	}
	open := func() Act {
		return set(t.Since, Text{"Unbefristet machen", "Make it open ended"}, map[string]any{"kind": "open"})
	}
	add := func(code string, title, why Text, do Act, other ...Act) {
		a := Advice{Code: code, Title: title, Why: why, Do: do}
		if len(other) > 0 {
			a.Other = &other[0]
		}
		out = append(out, a)
	}

	if !t.Until.IsZero() && !learns(t) && t.Reason == "" {
		r := fixedRun(l)
		most := r.from.AddMonths(24).Add(-1)
		reason := Text{"Ohne einen Grund, etwa eine Vertretung, ", "Without a reason, such as standing in for somebody, "}
		for _, x := range law.CheckFixed(r.from, t.Until, r.times, r.before || here, r.changed) {
			switch x {
			case law.FixedBefore:
				add("before", Text{who + " hat hier schon gearbeitet", whoEN + " has worked here before"},
					Text{reason.DE + "hält eine Befristung dann nicht. Der Vertrag gilt als unbefristet.", reason.EN + "a fixed term does not hold then. The job counts as open ended."}, open())
			case law.FixedTooLong:
				do := open()
				if r.times == 0 || most.Sub(l[len(l)-2].Until) > 0 {
					do = set(t.Since, Text{"Bis " + german(most) + " befristen", "End it on " + dayEN(most)}, map[string]any{"until": most})
				}
				add("too-long", Text{"Das sind mehr als zwei Jahre", "That is more than two years"},
					Text{reason.DE + "hält eine Befristung höchstens zwei Jahre. Ist sie länger, gilt der Vertrag als unbefristet.", reason.EN + "a fixed term holds for two years at most. A longer one counts as open ended."}, do)
			case law.FixedTooOften:
				add("too-often", Text{"Das ist eine Verlängerung zu viel", "That is one extension too many"},
					Text{reason.DE + "darf man dreimal verlängern. Danach gilt der Vertrag als unbefristet.", reason.EN + "a term can be extended three times. After that the job counts as open ended."}, open())
			case law.FixedChanged:
				was := l[len(l)-2]
				add("changed", Text{"Hier ändert sich mehr als das Ende", "More changes here than the end"},
					Text{"Beim Verlängern muss alles andere gleich bleiben, sonst gilt der Vertrag als unbefristet. Mehr Lohn oder andere Stunden vereinbart ihr am besten ein paar Tage danach.", "Everything else has to stay the same in an extension, or the job counts as open ended. Best agree on more pay or other hours a few days later."},
					set(t.Since, Text{"Nur verlängern", "Only extend it"}, map[string]any{"until": t.Until, "week": was.Week, "leave": was.Leave, "pay": was.Pay, "payPer": was.PayPer, "kind": was.Kind, "notice": was.Notice}))
			}
		}
	}
	// A third of the term is where courts start to ask; no number is fixed.
	if s := (civil.Span{From: t.Since, To: t.Until}); !t.Until.IsZero() && !learns(t) && !t.TrialTo.Before(t.Since) && 3*(t.TrialTo.Sub(t.Since)+1) > s.Days()+15 {
		fits := law.Trial(t.Since, t.Until, false)
		do := set(t.Since, Text{"Bis " + german(fits) + " verkürzen", "Shorten it to " + dayEN(fits)}, map[string]any{"trialTo": fits})
		if fits.IsZero() {
			do = set(t.Since, Text{"Probezeit weglassen", "Leave the trial period out"}, map[string]any{"trialTo": civil.Date{}})
		}
		add("trial", Text{"Die Probezeit ist zu lang für diesen Vertrag", "The trial period is too long for this contract"},
			Text{"Sie muss zur Länge passen. Sonst gilt die kurze Kündigungsfrist von zwei Wochen nicht.", "It has to fit the length. Otherwise the short notice of two weeks does not hold."}, do)
	}
	if t.Kind == "mini" {
		if month, most, fits, over := law.OverMinijob(on, t.Pay, t.Week.Weekly(), t.PayPer == "hour"); over {
			in := map[string]any{"week": shorten(t.Week, t.Week.Weekly()-fits)}
			if t.PayPer != "hour" {
				in["pay"] = t.Pay * int64(fits) / int64(t.Week.Weekly())
			}
			add("minijob", Text{"Das ist mehr als ein Minijob", "That is more than a mini job"},
				Text{fmt.Sprintf("%s kommt so auf %s im Monat. Erlaubt sind %s. Darüber werden Beiträge zur Sozialversicherung fällig.", who, euro(month), euro(most)), fmt.Sprintf("%s gets %s a month like this. The limit is %s. Above it, social security has to be paid.", whoEN, pounds(month), pounds(most))},
				set(on, Text{"Auf " + hours(fits).DE + " in der Woche gehen", "Go down to " + hours(fits).EN + " a week"}, in),
				set(on, Text{"Kein Minijob mehr", "No mini job any more"}, map[string]any{"kind": "open"}))
		}
	}
	if t.Kind == "trainee" && t.Pay > 0 && t.PayPer != "hour" {
		from := training(l)
		if least := law.LeastTrainee(from, t.Since); t.Pay < least {
			add("trainee-pay", Text{"Das ist zu wenig für eine Ausbildung", "That is too little for an apprenticeship"},
				Text{"Ohne Tarifvertrag sind es in diesem Jahr der Ausbildung mindestens " + euro(least) + " im Monat.", "Without a collective agreement this year of the apprenticeship pays at least " + pounds(least) + " a month."},
				set(on, Text{"Auf " + euro(least) + " anheben", "Raise to " + pounds(least)}, map[string]any{"pay": least}))
		}
	}
	return out
}

func dayEN(d civil.Date) string { return d.Time().Format("2 January 2006") }

func hours(minutes int) Text {
	h := float64(minutes) / 60
	if minutes == 60 {
		return Text{"eine Stunde", "one hour"}
	}
	return Text{decimal(h) + " Stunden", point(h) + " hours"}
}

// shorten takes minutes off a week, from its longest day first, so the days
// somebody comes stay as they are.
func shorten(w law.Pattern, off int) law.Pattern {
	for ; off > 0; off -= min(off, 15) {
		long := 0
		for i := range w {
			if w[i] > w[long] {
				long = i
			}
		}
		w[long] -= min(off, 15)
	}
	return w
}

// waitTerms says to who looks after people what does not hold about terms that
// are in force or on their way, before it costs something.
func (d *Do) waitTerms() ([]Wait, error) {
	out := []Wait{}
	if !d.By.HR || d.By.App {
		return out, nil
	}
	today := d.today()
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	past, err := d.allTerms()
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		l := past[p.ID]
		if len(l) == 0 || p.Start.IsZero() || !p.End.IsZero() && p.End.Before(today) {
			continue
		}
		found := advise(p, l, wasHere(p, people, past), civil.Max(today, l[len(l)-1].Since))
		if len(found) == 0 {
			if found, err = d.adviseYear(p, l); err != nil {
				return nil, err
			}
		}
		if len(found) == 0 {
			continue
		}
		a, page := found[0], "/people/"+p.ID+"/terms"
		w := Wait{ID: "terms-" + p.ID + "-" + a.Code, Kind: "term", Person: p.ID, Name: p.Name, Due: a.by, Title: a.Title, Why: a.Why, Do: &a.Do, Page: page}
		if !strings.Contains(a.Title.DE, First(p.Name)) {
			w.Title = Text{p.Name + ": " + a.Title.DE, p.Name + ": " + a.Title.EN}
		}
		if a.Other != nil {
			w.Other = append(w.Other, *a.Other)
		} else {
			label := Text{"Selbst festlegen", "Set it myself"}
			if a.Code == "before" || a.Code == "too-long" || a.Code == "too-often" {
				label = Text{"Es gibt einen Grund", "There is a reason"}
			}
			w.Other = append(w.Other, Act{Label: label, Page: page})
		}
		out = append(out, w)
	}
	return out, nil
}

// adviseYear looks ahead: a Minijob that the hours of this year carry over the
// limit, and an apprentice whose next year begins.
func (d *Do) adviseYear(p Person, l []Terms) ([]Advice, error) {
	t, today := l[len(l)-1], d.today()
	set := func(label Text, since civil.Date, in map[string]any) Act {
		in["person"], in["since"] = p.ID, since
		return Act{Op: "setTerms", Label: label, In: in}
	}
	switch {
	case t.Kind == "trainee" && t.Pay > 0 && t.PayPer != "hour":
		from := training(l)
		for y := 1; y <= 3; y++ {
			day := from.AddMonths(12 * y)
			if day.Sub(today) > 42 || day.Before(today.Add(-60)) || !t.Since.Before(day) || !p.End.IsZero() && p.End.Before(day) {
				continue
			}
			least, pay := law.LeastTrainee(from, day), payOfYear(t.Pay, from, day.Add(-1), day)
			n := [...]Text{{"zweite", "second"}, {"dritte", "third"}, {"vierte", "fourth"}}[y-1]
			title := Text{"Am " + short(day).DE + " beginnt für " + p.Name + " das " + n.DE + " Ausbildungsjahr", "On " + short(day).EN + " the " + n.EN + " year of " + p.Name + "'s apprenticeship begins"}
			if !day.After(today) {
				title = Text{p.Name + " ist im " + n.DE + "n Ausbildungsjahr", p.Name + " is in the " + n.EN + " year of the apprenticeship"}
			}
			return []Advice{{Code: "trainee-year", by: day, Title: title,
				Why: Text{fmt.Sprintf("Die Vergütung muss jedes Jahr steigen. Bisher sind es %s, mindestens nötig sind dann %s.", euro(t.Pay), euro(least)), fmt.Sprintf("The pay has to rise every year. It is %s so far, at least %s is needed then.", pounds(t.Pay), pounds(least))},
				Do:  set(Text{"Auf " + euro(pay) + " anheben", "Raise to " + pounds(pay)}, day, map[string]any{"pay": pay})}}, nil
		}
	case t.Kind == "mini" && t.Pay > 0 && !t.Since.After(today):
		return d.miniYear(p, l)
	}
	return nil, nil
}

// miniYear adds up what a Minijob brings in this year: what was worked and
// paid so far, and the hours of the contract for the rest.
func (d *Do) miniYear(p Person, l []Terms) ([]Advice, error) {
	t, today := l[len(l)-1], d.today()
	i := len(l) - 1
	for i > 0 && l[i-1].Kind == "mini" {
		i--
	}
	year := civil.Span{From: civil.Max(civil.YearStart(today.Year()), l[i].Since), To: civil.YearEnd(today.Year())}
	if !p.End.IsZero() {
		year.To = civil.Min(year.To, p.End)
	}
	rest := civil.Span{From: civil.Max(today, year.From), To: year.To}
	if rest.Days() < 14 {
		return nil, nil // too late to change anything about it
	}
	extra, _, err := one(d, func(r scanner) (n int64, err error) { return n, r.Scan(&n) }, `SELECT coalesce(sum(cents), 0) FROM extras WHERE person = ? AND month >= ?`, p.ID, year.From.MonthStart())
	if err != nil {
		return nil, err
	}
	// The limit counts by the month, and so does a job that begins or ends in
	// one.
	months := func(s civil.Span) float64 { return float64(s.Days()) * 12 / 365 }
	n, _ := law.In(today)
	most := float64(n.Minijob()) * months(year)
	sum, week := float64(extra), float64(t.Pay)
	if t.PayPer == "hour" {
		sheet, err := d.Days(p.ID, civil.Span{From: year.From, To: today.Add(-1)}, nil)
		if err != nil && today.After(year.From) {
			return nil, err
		}
		for _, x := range sheet.Days {
			m := x.Minutes
			if x.State != "done" && x.Away != "unpaid" && x.Away != "parental" && x.Away != "maternity" {
				m = t.Week.On(x.Day)
			}
			sum += float64(t.Pay) * float64(m) / 60
		}
		week = float64(t.Pay) * float64(t.Week.Weekly()) / 60
		sum += week * float64(rest.Days()) / 7
	} else {
		sum += week * months(year)
	}
	// A few euros are the rounding of months and weeks.
	if sum <= most*1.01 {
		return nil, nil
	}
	set := func(label Text, in map[string]any) Act {
		in["person"], in["since"] = p.ID, civil.Max(today, t.Since)
		return Act{Op: "setTerms", Label: label, In: in}
	}
	a := Advice{Code: "minijob", Title: Text{First(p.Name) + " kommt dieses Jahr über die Grenze für Minijobs", First(p.Name) + " goes over the limit for mini jobs this year"},
		Why: Text{fmt.Sprintf("Geht es so weiter, sind es %s. Erlaubt sind %s. Darüber werden Beiträge zur Sozialversicherung fällig.", euro(int64(sum)/100*100), euro(int64(most)/100*100)), fmt.Sprintf("If it goes on like this it will be %s. The limit is %s. Above it, social security has to be paid.", pounds(int64(sum)/100*100), pounds(int64(most)/100*100))},
		Do:  set(Text{"Kein Minijob mehr", "No mini job any more"}, map[string]any{"kind": "open"})}
	// Fewer hours for the rest of the year, if enough of them are left.
	if t.PayPer == "hour" {
		off := (sum - most) / (float64(rest.Days()) / 7) / float64(t.Pay) * 60
		if fits := int(float64(t.Week.Weekly())-off) / 15 * 15; fits*2 >= t.Week.Weekly() {
			other := a.Do
			a.Do, a.Other = set(Text{"Auf " + hours(fits).DE + " in der Woche gehen", "Go down to " + hours(fits).EN + " a week"}, map[string]any{"week": shorten(t.Week, t.Week.Weekly()-fits)}), &other
		}
	}
	return []Advice{a}, nil
}
