package hr

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// TradeIn is the answer to the one question: what do you do?
type TradeIn struct {
	Trades   []string `json:"trades,omitempty" jsonschema:"what the company does, one or more: food, hospitality, shop, craft, building, care, logistics, cleaning, beauty, security, events, office, other"`
	AtOnce   *bool    `json:"atOnce,omitempty" jsonschema:"left out: as the trade says. True where new people have to be registered with social security before their first hour (section 28a (4) SGB IV)"`
	Without  []string `json:"without,omitempty" jsonschema:"keys of recommendations the company does not want"`
	NoFood   []string `json:"noFood,omitempty" jsonschema:"teams that do not work with open food; left out: the ones that look like an office"`
	Contact  string   `json:"contact,omitempty" jsonschema:"id of who takes complaints and questions; left out: who asks"`
	NotToday bool     `json:"notToday,omitempty" jsonschema:"the company wants none of it; it is not asked again"`
}

// TradeAdvice is one thing the app recommends to look after.
type TradeAdvice struct {
	Key   string `json:"key"`
	Sort  string `json:"sort" jsonschema:"proof, read or held"`
	Title Text   `json:"title"`
	Why   Text   `json:"why"`
	On    bool   `json:"on" jsonschema:"looked after already"`
	Words string `json:"words,omitempty" jsonschema:"the text people get, filled in"`
}

// TradeKind is one to choose.
type TradeKind struct {
	Key   string `json:"key"`
	Title Text   `json:"title"`
}

// TeamFood says whether a team works with open food.
type TeamFood struct {
	Team string `json:"team"`
	Food bool   `json:"food"`
}

// TradeLook is what follows from what the company does.
type TradeLook struct {
	Watch  Watch         `json:"watch"`
	Kinds  []TradeKind   `json:"kinds" jsonschema:"everything one can choose"`
	AtOnce bool          `json:"atOnce" jsonschema:"new people are registered before the first hour, contracts are on paper, everyone's hours are noted within seven days"`
	Advice []TradeAdvice `json:"advice"`
	Teams  []TeamFood    `json:"teams,omitempty" jsonschema:"only where the company works with food"`
}

// atDesk is what teams without flour on their hands are called.
func atDesk(team string) bool {
	t := strings.ToLower(team)
	return slices.ContainsFunc([]string{"büro", "buero", "office", "verwaltung", "buchhaltung", "personal", "marketing", "admin"}, func(x string) bool { return strings.Contains(t, x) })
}

// LookAtTrade says what the app would look after, and changes nothing.
func (d *Do) LookAtTrade(in TradeIn) (TradeLook, error) {
	out := TradeLook{Kinds: []TradeKind{}, Advice: []TradeAdvice{}}
	if !d.By.HR {
		return out, errNotYours
	}
	s, err := d.shelf("")
	if err != nil {
		return out, err
	}
	rules, err := d.Settings()
	if err != nil {
		return out, err
	}
	out.Watch = s.watch
	trades := in.Trades
	if trades == nil {
		trades = s.watch.Trades
	}
	food, proofs := false, []string{}
	for _, t := range law.Trades {
		out.Kinds = append(out.Kinds, TradeKind{t.Key, tradeText[t.Key]})
		if !slices.Contains(trades, t.Key) {
			continue
		}
		out.AtOnce, food = out.AtOnce || t.AtOnce, food || t.Food
		for _, k := range t.Proofs {
			if !slices.Contains(proofs, k) {
				proofs = append(proofs, k)
			}
		}
	}
	if len(trades) == 0 {
		return out, nil
	}
	if set := !s.watch.Since.IsZero() && slices.Equal(trades, s.watch.Trades); set {
		out.AtOnce = rules.AtOnce
	}
	if in.AtOnce != nil {
		out.AtOnce = *in.AtOnce
	}
	briefs := []string{"safety"}
	if food {
		briefs = append(briefs, "hygiene")
		teams := []string{}
		for _, p := range s.people {
			if p.Team != "" && !slices.Contains(teams, p.Team) {
				teams = append(teams, p.Team)
			}
		}
		slices.Sort(teams)
		for _, t := range teams {
			no := atDesk(t)
			if in.NoFood != nil {
				no = slices.Contains(in.NoFood, t)
			} else if !s.watch.Since.IsZero() {
				no = slices.Contains(s.watch.NoFood, t)
			}
			out.Teams = append(out.Teams, TeamFood{t, !no})
		}
	}
	briefs = append(briefs, "privacy", "equal")
	if out.AtOnce {
		briefs = append(briefs, "idcard")
	}
	for _, k := range append(proofs, "firstaid", "right", "youth") {
		x := proofText[k]
		out.Advice = append(out.Advice, TradeAdvice{Key: k, Sort: "proof", Title: x.Name, Why: x.Why, On: slices.Contains(s.watch.Proofs, k)})
	}
	for _, k := range briefs {
		x := draftText[k]
		w := s.watch
		w.Trades = trades
		contact := in.Contact
		if contact == "" {
			contact = d.By.ID
		}
		who := Person{}
		if contact != "" {
			if who, err = d.person(contact); err != nil {
				return out, err
			}
		}
		a := TradeAdvice{Key: "text-" + k, Sort: "read", Title: Text{x.Name.In(rules.Lang), x.Name.In(rules.Lang)}, Why: x.Why, Words: draftWords(k, rules, w, who).In(rules.Lang),
			On: slices.ContainsFunc(s.briefs, func(b Briefing) bool { return b.Key == k })}
		if x.Held {
			a.Sort = "held"
		}
		out.Advice = append(out.Advice, a)
	}
	return out, nil
}

// KeepTrade says yes to it: the app looks after the proofs from here on, and
// everyone gets the texts. What was switched off ends.
func (d *Do) KeepTrade(in TradeIn) (TradeLook, error) {
	was, err := d.watch()
	if err != nil {
		return TradeLook{}, err
	}
	look, err := d.LookAtTrade(in)
	if err != nil {
		return look, err
	}
	w := Watch{Trades: []string{}, Proofs: []string{}, NoFood: []string{}, Since: was.Since, Seen: was.Seen}
	if w.Since.IsZero() {
		w.Since = d.today()
	}
	if in.NotToday {
		w.Trades = was.Trades
		return look, d.keepWatch(w)
	}
	if len(in.Trades) == 0 {
		return look, bad("no-trade", Text{"In welcher Branche seid ihr?", "What trade are you in?"}, Text{"Davon hängt ab, welche Nachweise ihr braucht.", "It decides which proofs you need."}, Text{"Wähle aus, was zu euch passt. Mehreres geht auch.", "Pick what fits. More than one is fine."})
	}
	w.Trades = in.Trades
	for _, t := range look.Teams {
		if !t.Food {
			w.NoFood = append(w.NoFood, t.Team)
		}
	}
	briefs, err := list(d, scanBriefing, `SELECT `+briefingCols+` FROM briefings WHERE ended = '' AND key <> ''`)
	if err != nil {
		return look, err
	}
	for _, b := range briefs { // what only the old trade asked for
		if (b.Key == "hygiene" || b.Key == "idcard") && !slices.ContainsFunc(look.Advice, func(a TradeAdvice) bool { return a.Key == "text-"+b.Key }) {
			if _, err := d.EndBriefing(b.ID); err != nil {
				return look, err
			}
		}
	}
	for i := range look.Advice {
		a := &look.Advice[i]
		a.On = !slices.Contains(in.Without, a.Key)
		if a.Sort == "proof" {
			if a.On {
				w.Proofs = append(w.Proofs, a.Key)
			}
			continue
		}
		key := strings.TrimPrefix(a.Key, "text-")
		at := slices.IndexFunc(briefs, func(b Briefing) bool { return b.Key == key })
		x := draftText[key]
		aim := Aim{}
		if key == "hygiene" {
			aim.NotTeams = w.NoFood
		}
		switch {
		case a.On && at < 0:
			_, err = d.KeepBriefing(Give{Key: key, Title: a.Title.DE, Words: a.Words, Held: &x.Held, Every: &x.Every, Aim: &aim})
		case a.On && key == "hygiene":
			_, err = d.KeepBriefing(Give{ID: briefs[at].ID, Aim: &aim})
		case a.On && key == "safety":
			// Other work, other points, unless someone wrote their own.
			var old Draft
			var now BriefText
			if old, err = d.Draft(key, in.Contact); err == nil {
				now, err = d.withWords(briefs[at], nil)
			}
			if err == nil && now.Words == old.Words {
				_, err = d.KeepBriefing(Give{ID: briefs[at].ID, Words: a.Words})
			}
		case !a.On && at >= 0:
			_, err = d.EndBriefing(briefs[at].ID)
		}
		if err != nil {
			return look, err
		}
	}
	look.Watch = w
	rules, err := d.Settings()
	if err != nil {
		return look, err
	}
	if rules.AtOnce != look.AtOnce {
		rules.AtOnce = look.AtOnce
		if _, err := d.KeepSettings(rules); err != nil {
			return look, err
		}
	}
	return look, d.keepWatch(w)
}

// lineText is the calm word about a headcount: what begins there, and what to
// do about it.
var lineText = map[string]struct{ Ahead, Over, Why Text }{
	"dismissal": {Text{"Bald gilt bei euch der Kündigungsschutz", "Protection against dismissal will soon hold for you"}, Text{"Bei euch gilt jetzt der Kündigungsschutz", "Protection against dismissal holds for you now"},
		Text{"Er beginnt mit mehr als zehn Leuten, Teilzeit zählt anteilig. Wer länger als sechs Monate da ist, kann dann nur noch aus einem guten Grund gekündigt werden. Musst du dich von jemandem trennen, hol dir vorher Rat.", "It begins with more than ten people, part time counts in part. Whoever has been here for more than six months can then only be dismissed for a good reason. If you have to part with someone, get advice first."}},
	"parttime": {Text{"Bald können alle bei euch weniger Stunden verlangen", "Soon everyone here can ask for fewer hours"}, Text{"Alle können bei euch jetzt weniger Stunden verlangen", "Everyone here can now ask for fewer hours"},
		Text{"Das gilt mit mehr als fünfzehn Leuten, auch in der Elternzeit. Antworte auf so einen Wunsch spätestens einen Monat, bevor er beginnen soll, und schriftlich. Sonst gilt er als zugesagt.", "It holds with more than fifteen people, in parental leave too. Answer such a wish in writing at least a month before it is to begin. Otherwise it counts as agreed."}},
	"disabled": {Text{"Bald gehört ein Platz einem Menschen mit schwerer Behinderung", "Soon one place belongs to someone with a severe disability"}, Text{"Ein Platz bei euch gehört jetzt einem Menschen mit schwerer Behinderung", "One place here now belongs to someone with a severe disability"},
		Text{"Das gilt ab zwanzig Arbeitsplätzen im Jahresschnitt. Bleibt der Platz leer, kostet das eine Abgabe. Gemeldet wird es einmal im Jahr bis Ende März, daran erinnere ich dich im Februar.", "It holds from twenty jobs on average over the year. If the place stays empty, there is a levy. It is reported once a year by the end of March, and I remind you in February."}},
	"bridge": {Text{"Bald können alle bei euch für eine Zeit kürzertreten", "Soon everyone here can work less for a while"}, Text{"Alle können bei euch jetzt für eine Zeit kürzertreten", "Everyone here can now work less for a while"},
		Text{"Mit mehr als fünfundvierzig Leuten darf man ein bis fünf Jahre weniger arbeiten und danach zur alten Stundenzahl zurück. Antworte auf so einen Wunsch spätestens einen Monat vorher schriftlich.", "With more than forty-five people one may work less for one to five years and then return to the old hours. Answer such a wish in writing at least a month before."}},
	"report": {Text{"Ab fünfzig Leuten braucht ihr zwei neue Aufgaben", "From fifty people on you need two new roles"}, Text{"Mit fünfzig Leuten braucht ihr zwei neue Aufgaben", "With fifty people you need two new roles"},
		Text{"Jemand nimmt vertraulich Hinweise auf Verstöße entgegen, und jemand achtet als Sicherheitsbeauftragter mit auf die Arbeitssicherheit. Den Text, der allen sagt, an wen sie sich wenden, habe ich entworfen.", "Someone takes reports of wrongdoing in confidence, and someone helps look after safety at work as safety officer. I drafted the text that tells everyone who to turn to."}},
}

// staff counts who works here now or starts within two weeks, without who
// runs the company.
func (d *Do) staff(s *shelf) ([]law.Head, error) {
	type row struct {
		person, kind string
		week         law.Pattern
	}
	l, err := list(d, func(r scanner) (x row, err error) { return x, r.Scan(&x.person, &x.kind, js[law.Pattern]{&x.week}) }, `SELECT person, kind, week FROM terms WHERE since <= ? ORDER BY since`, s.day.Add(14))
	if err != nil {
		return nil, err
	}
	now := map[string]row{}
	for _, x := range l {
		now[x.person] = x
	}
	out := []law.Head{}
	for _, p := range s.people {
		if !boss(p) {
			out = append(out, law.Head{Weekly: now[p.ID].week.Weekly(), Trainee: now[p.ID].kind == "trainee"})
		}
	}
	return out, nil
}

// waitLines is the word about a headcount the company nears, once, and the
// yearly report that follows from the one at twenty.
func (d *Do) waitLines(s *shelf) ([]Wait, error) {
	staff, err := d.staff(s)
	if err != nil {
		return nil, err
	}
	out := []Wait{}
	for _, l := range law.Lines(staff) {
		if l.Near() && !slices.Contains(s.watch.Seen, l.Key) && len(out) == 0 {
			x := lineText[l.Key]
			w := Wait{ID: "line-" + l.Key, Kind: "line", Later: true, Title: x.Ahead, Why: x.Why, Do: &Act{Op: "seenLine", Label: Text{"Gut zu wissen", "Good to know"}, In: map[string]any{"line": l.Key}}}
			if l.Over() {
				w.Title = x.Over
			}
			if l.Key == "report" {
				w.Do, w.Other = &Act{Label: Text{"Text ansehen", "See the text"}, Page: "/proofs?new=report"}, []Act{*w.Do}
			}
			out = append(out, w)
		}
		year := itoa(s.day.Year() - 1)
		if l.Key == "disabled" && l.Over() && (s.day.Month() == time.February || s.day.Month() == time.March) && !slices.Contains(s.watch.Seen, "levy-"+year) {
			out = append(out, Wait{ID: "levy", Kind: "line", Due: civil.Of(s.day.Year(), time.March, 31), Title: Text{"Bis Ende März der Arbeitsagentur die Zahlen für " + year + " melden", "Report the figures for " + year + " to the employment agency by the end of March"},
				Why: Text{"Mit zwanzig Arbeitsplätzen oder mehr meldet ihr einmal im Jahr, wie viele Menschen mit schwerer Behinderung bei euch arbeiten. Das geht kostenlos mit dem Programm IW-Elan. Oft macht es das Lohnbüro, frag kurz nach.", "With twenty jobs or more you report once a year how many people with a severe disability work here. The free program IW-Elan does it. Often the payroll office takes care of it, so ask them."},
				Do:  &Act{Op: "seenLine", Label: Text{"Ist gemeldet", "It is reported"}, In: map[string]any{"line": "levy-" + year}}})
		}
	}
	return out, nil
}

// SeenLine takes the word about a headcount off the start page.
func (d *Do) SeenLine(key string) error {
	if !d.By.HR {
		return errNotYours
	}
	w, err := d.watch()
	if err != nil || slices.Contains(w.Seen, key) {
		return err
	}
	w.Seen = append(w.Seen, brief(key, 40))
	return d.keepWatch(w)
}

// noters are who has to note hours by law within a week: everyone in a trade
// that registers at once, and every minijob anywhere (section 17 (1) MiLoG).
func (d *Do) noters(s *shelf) ([]Person, error) {
	rules, err := d.Settings()
	if err != nil {
		return nil, err
	}
	minis, err := list(d, text, `SELECT person FROM terms t WHERE kind = 'mini' AND since = (SELECT max(since) FROM terms WHERE person = t.person AND since <= ?)`, s.day)
	out := []Person{}
	for _, p := range s.people {
		if p.Stage(s.day) == "here" && !s.away[p.ID] && !boss(p) && (rules.AtOnce || slices.Contains(minis, p.ID)) {
			out = append(out, p)
		}
	}
	return out, err
}

// untold are someone's days up to so many days back that nobody has told, the
// oldest first. No day is ever filled in for them.
func (d *Do) untold(p Person, back int) ([]civil.Date, error) {
	s, err := d.Days(p.ID, civil.Span{From: d.today().Add(-back), To: d.today().Add(-1)}, nil)
	out := []civil.Date{}
	for _, x := range s.Days {
		if x.State == "open" {
			out = append(out, x.Day)
		}
	}
	return out, err
}

// HandWhy is why a contract is signed by hand, see onPaper: said to who it is
// for, or about them.
func (d *Do) HandWhy(x Paper, you bool) Text {
	p, err := d.person(x.Person)
	t, ok, err2 := one(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE id = ?`, x.Terms)
	switch {
	case err != nil || err2 != nil || !ok:
	case young(p, t) && you:
		return Text{"Du bist noch keine 18. Deshalb unterschreiben auch deine Eltern, von Hand und vor dem ersten Arbeitstag.", "You are not 18 yet. So your parents sign too, by hand and before the first day of work."}
	case young(p, t):
		return Text{first(p.Name) + " ist noch keine 18. Deshalb unterschreiben auch die Eltern, von Hand und vor dem ersten Arbeitstag.", first(p.Name) + " is not 18 yet. So the parents sign too, by hand and before the first day of work."}
	case t.Kind == "intern":
		return Text{"Ein Praktikum muss vor dem ersten Tag auf Papier vereinbart und von Hand unterschrieben sein.", "An internship has to be agreed on paper and signed by hand before the first day."}
	case t.Until.IsZero():
		return Text{"In dieser Branche will das Gesetz den Vertrag auf Papier, von Hand unterschrieben, und zwar am ersten Arbeitstag.", "In this trade the law wants the contract on paper, signed by hand, on the first day of work."}
	}
	return Text{"Er ist befristet. Ohne die Unterschriften von beiden auf Papier, vor dem ersten Arbeitstag, gilt er als unbefristet.", "It is for a fixed term. Without both signatures on paper before the first day of work it counts as open ended."}
}

// names are people in a sentence after von or mit: three of them, or two and
// how many more.
func names(l []string) Text {
	n := len(l)
	switch {
	case n == 0:
		return Text{}
	case n == 1:
		return Text{l[0], l[0]}
	case n <= 3:
		return Text{join(l[:n-1]) + " und " + l[n-1], join(l[:n-1]) + " and " + l[n-1]}
	}
	return Text{fmt.Sprintf("%s und %d weiteren", join(l[:2]), n-2), fmt.Sprintf("%s and %d more", join(l[:2]), n-2)}
}
