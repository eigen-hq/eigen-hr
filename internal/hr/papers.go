package hr

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Paper is a document in someone's file: written here, or brought in.
type Paper struct {
	ID      string     `json:"id"`
	Person  string     `json:"person"`
	Kind    string     `json:"kind"` // contract, change, raise, certificate, reference, letter, office (to an authority), other
	Title   string     `json:"title"`
	Words   string     `json:"words,omitempty"`
	File    string     `json:"file,omitempty"`
	State   string     `json:"state"` // draft, sent, agreed, withdrawn: sent, and taken back before anybody agreed
	Terms   string     `json:"terms,omitempty"`
	OnPaper bool       `json:"onPaper,omitempty"` // both have to sign it by hand
	Made    string     `json:"made"`
	Sent    string     `json:"sent,omitempty"`
	Agreed  string     `json:"agreed,omitempty"`
	Seen    bool       `json:"seen"` // the person may read it
	Proof   *Agreement `json:"proof,omitempty"`
	Says    Text       `json:"says,omitzero" jsonschema:"what else has to happen, such as that it counts only signed by hand"`
	Page    string     `json:"page,omitempty" jsonschema:"where one reads and changes it: give them this address"`
	PDF     string     `json:"pdf,omitempty" jsonschema:"where one opens it to print"`
	basis   string     // the sum of what the app had written, see holds
}

// Settled is one thing a contract settles.
type Settled struct {
	What Text `json:"what"`
	Is   Text `json:"is"`
}

// Facts is a contract at a glance, so that nobody has to read three pages to
// see whether the numbers are right. Only as long as the words are the app's
// own: what somebody changed by hand may say something else.
func (d *Do) Facts(x Paper) ([]Settled, error) {
	if x.Terms == "" || x.basis == "" || x.sum() != x.basis {
		return nil, nil
	}
	t, ok, err := one(d, scanTerms, `SELECT `+termsCols+` FROM terms WHERE id = ?`, x.Terms)
	if err != nil || !ok {
		return nil, err
	}
	p, err := d.person(x.Person)
	if err != nil {
		return nil, err
	}
	out := []Settled{}
	add := func(what, is Text) {
		if is.DE != "" {
			out = append(out, Settled{what, is})
		}
	}
	if x.Kind == "contract" {
		add(Text{"Name", "Name"}, Text{p.Name, p.Name})
		add(Text{"Aufgabe", "Job"}, Text{p.Title, p.Title})
		add(Text{"Erster Tag", "First day"}, long(p.Start))
	} else {
		add(Text{"Ab", "From"}, long(t.Since))
	}
	kind := jobKinds[t.Kind]
	if !t.Until.IsZero() {
		kind = Text{kind.DE + " bis " + long(t.Until).DE, kind.EN + " until " + long(t.Until).EN}
	}
	add(Text{"Vertrag", "Contract"}, kind)
	if n, w := t.Week.Days(), t.Week.Weekly(); w > 0 {
		on := Text{fmt.Sprintf(" an %d Tagen in der Woche", n), fmt.Sprintf(" on %d days a week", n)}
		if n == 1 {
			on = Text{" an einem Tag in der Woche", " on one day a week"}
		}
		add(Text{"Arbeitszeit", "Hours"}, Text{inHours(w).DE + on.DE, inHours(w).EN + on.EN})
	}
	if pay := Money(t.Pay); t.Pay > 0 {
		per := Text{" brutto im Monat", " gross a month"}
		if t.PayPer == "hour" {
			per = Text{" brutto je Stunde", " gross an hour"}
		}
		add(Text{"Gehalt", "Pay"}, Text{pay.DE + per.DE, pay.EN + per.EN})
	}
	if t.Leave > 0 {
		add(Text{"Urlaub", "Leave"}, Text{daysText(t.Leave).DE + " im Jahr", daysText(t.Leave).EN + " a year"})
	}
	if x.Kind == "contract" && p.Street != "" && p.Town != "" {
		add(Text{"Anschrift", "Address"}, Text{p.Street + ", " + p.Town, p.Street + ", " + p.Town})
	}
	return out, nil
}

// Agreement is what the company can show later: which words went where, and how
// the yes came.
type Agreement struct {
	Sent []SentTo `json:"sent,omitempty"`
	Way  string   `json:"way,omitempty" jsonschema:"how the yes came: account (signed in), link (over the link in the mail) or paper (signed by hand, noted by who looks after people)"`
	By   string   `json:"by,omitempty" jsonschema:"the account, or the address the link had gone to"`
	Sum  string   `json:"sum,omitempty" jsonschema:"SHA-256 of the words that were agreed to"`
	Back string   `json:"back,omitempty" jsonschema:"when the company took it back"`
}

// SentTo is an address a paper went to.
type SentTo struct {
	To  string `json:"to"`
	At  string `json:"at"`
	Sum string `json:"sum"`
}

// on is the day a paper was written.
func (p Paper) on() civil.Date { x, _ := civil.Parse(p.Made[:min(10, len(p.Made))]); return x }

// sentOn is the day it went out.
func (p Paper) sentOn() civil.Date { x, _ := civil.Parse(p.Sent[:min(10, len(p.Sent))]); return x }

// sum is the fingerprint of a paper's words.
func (p Paper) sum() string {
	x := sha256.Sum256([]byte(p.Title + "\n" + p.Words + "\n" + p.File))
	return hex.EncodeToString(x[:])
}

const paperCols = `id, person, kind, title, words, file, state, terms, on_paper, made, sent, agreed, seen, proof, basis`

func scanPaper(r scanner) (p Paper, err error) {
	return p, r.Scan(&p.ID, &p.Person, &p.Kind, &p.Title, &p.Words, &p.File, &p.State, &p.Terms, &p.OnPaper, &p.Made, &p.Sent, &p.Agreed, &p.Seen, js[*Agreement]{&p.Proof}, &p.basis)
}

func (d *Do) papersOf(p Person, full bool) ([]Paper, error) {
	if !full {
		return []Paper{}, nil // who leads someone does not read their papers
	}
	l, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND (? OR seen = 1 AND state <> 'draft') ORDER BY made DESC`, p.ID, d.By.HR)
	for i := range l {
		l[i].Words = ""
	}
	return l, err
}

// Paper opens one, for the person it is about once it was sent, and for who
// looks after people.
func (d *Do) Paper(id string) (Paper, error) {
	p, ok, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE id = ?`, id)
	if err != nil {
		return p, err
	}
	if !ok || !d.By.HR && (p.Person != d.By.ID || p.State == "draft" || !p.Seen) {
		return Paper{}, notFound("Dieses Dokument", "This document")
	}
	return p, nil
}

func (d *Do) savePaper(p Paper) error {
	proof := ""
	if p.Proof != nil {
		proof = asJSON(p.Proof)
	}
	return d.exec(`INSERT INTO papers (`+paperCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, title = excluded.title, words = excluded.words, file = excluded.file, state = excluded.state, terms = excluded.terms, on_paper = excluded.on_paper, sent = excluded.sent, agreed = excluded.agreed, seen = excluded.seen, proof = excluded.proof, basis = excluded.basis`,
		p.ID, p.Person, p.Kind, p.Title, p.Words, p.File, p.State, p.Terms, p.OnPaper, p.Made, p.Sent, p.Agreed, p.Seen, proof, p.basis)
}

// KeepPaper adds a paper to a file or changes a draft. What was sent stays as
// it was: a correction is a new paper.
func (d *Do) KeepPaper(p Paper) (Paper, error) {
	if !d.By.HR {
		return p, errNotYours
	}
	if p.ID != "" {
		was, err := d.Paper(p.ID)
		if err != nil {
			return p, err
		}
		if was.State != "draft" {
			return was, fault(409, "sent", Text{"Das Dokument ist schon raus.", "The document has gone out."}, Text{"Was jemand bekommen hat, ändert sich nicht mehr nachträglich.", "What someone received does not change afterwards."}, Text{"Schreib ein neues, das dieses ersetzt.", "Write a new one that replaces it."}, "")
		}
		if p.Title != "" {
			was.Title = p.Title
		}
		if p.Words != "" {
			was.Words = p.Words
		}
		if was.basis != "" { // whoever writes in it has read it as it stands today
			_, now, err := d.drafted(was.ID)
			if err != nil {
				return was, err
			}
			was.basis = now.basis
		}
		return was, errors.Join(d.savePaper(was), d.unasked(was))
	}
	if _, err := d.person(p.Person); err != nil {
		return p, err
	}
	if p.Title == "" {
		return p, bad("no-title", Text{"Wie heißt das Dokument?", "What is the document called?"}, Text{"Unter dem Namen findet man es wieder.", "It is found by its name."}, Text{"Gib ihm einen Titel.", "Give it a title."})
	}
	if p.Kind == "" {
		p.Kind = "other"
	}
	p.ID, p.Made, p.State = newID("d"), d.stamp(), "draft"
	if p.File != "" {
		p.State = "agreed" // it exists already, there is nothing to agree to
	}
	if p.File != "" && p.Kind == "notice" {
		if err := d.stepDone(p.Person, "notice", d.By.ID, ""); err != nil {
			return p, err
		}
	}
	return p, d.savePaper(p)
}

// Contract drafts what somebody works on: the whole contract with the law's list of what has to be in it (section 2
// NachwG), or the change to their latest terms. Without a kind it is the whole one as long as the file holds none.
// Somebody may have been here before the app was, with a paper it knows nothing of or with none at all.
func (d *Do) Contract(person, kind string) (Paper, []string, error) {
	if !d.By.HR {
		return Paper{}, nil, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return Paper{}, nil, err
	}
	t, err := d.terms(p.ID)
	if err != nil {
		return Paper{}, nil, err
	}
	if err := d.leftBy(p, d.today(), Text{}, ""); err != nil {
		return Paper{}, nil, err
	}
	if len(t) == 0 {
		return Paper{}, nil, fault(409, "no-terms", Text{"Worauf habt ihr euch geeinigt?", "What did you agree on?"}, Text{"Ohne Stunden, Gehalt und Urlaub gibt es keinen Vertrag.", "There is no contract without hours, pay and leave."}, Text{"Trag die Bedingungen ein.", "Enter the terms."}, "setTerms")
	}
	_, held, err := one(d, text, `SELECT id FROM papers WHERE person = ? AND (kind = 'contract' AND state IN ('sent', 'agreed') OR kind = 'change' AND state = 'draft')`, p.ID)
	if err != nil {
		return Paper{}, nil, err
	}
	i, whole := len(t)-1, kind == "contract" || kind == "" && !held
	if whole { // it says what holds, a change to come is a paper of its own
		for i > 0 && t[i].Since.After(d.today()) {
			i--
		}
	}
	c, lacks, err := d.written(p, t, i, whole, Paper{Made: d.stamp()}.on())
	if err != nil {
		return Paper{}, nil, err
	}
	// One draft per kind: the new one takes the old one's place.
	if old, ok, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE person = ? AND kind = ? AND state = 'draft'`, p.ID, c.Kind); err != nil {
		return c, lacks, err
	} else if ok {
		c.ID = old.ID
	}
	if err := d.savePaper(c); err != nil {
		return c, lacks, err
	}
	if name := first(p.Name); c.Kind == "contract" && p.Start.Before(d.today()) {
		if len(t) > 1 && kind == "" {
			c.Says = Text{"In der Akte liegt kein Vertrag, darum ist das ein ganzer mit dem, was heute gilt. Gibt es einen auf Papier, reicht die Änderung.", "The file holds no contract, so this is a whole one with what holds today. If there is one on paper, the change is enough."}
		}
		// Whoever came before August 2022 gets it on asking (section 5 NachwG), everybody since then unasked, all of it
		// within a month of the first day (section 2 (1) sentence 4).
		if p.Start.Before(civil.Must("2022-08-01")) {
			c.Says = also(c.Says, Text{"Fragt " + name + " danach, muss das Wichtigste innerhalb von sieben Tagen da sein und der Rest in einem Monat.", "If " + name + " asks for it, what matters most has to be there within seven days and the rest in a month."})
		} else if p.Start.AddMonths(1).Before(d.today()) {
			c.Says = also(c.Says, Text{name + " hätte das spätestens einen Monat nach dem ersten Tag haben müssen. Schick es bald.", name + " should have had it a month after the first day at the latest. Send it soon."})
		}
		if !t[i].Until.IsZero() && !learns(t[i]) {
			c.Says = also(c.Says, Text{"Das Ende gilt nur, wenn ihr es beide vor dem ersten Tag auf Papier unterschrieben habt.", "The end only holds if you both signed it on paper before the first day."})
		}
	}
	if len(lacks) > 0 {
		m := Missing(lacks)
		c.Says = also(c.Says, Text{"Es fehlt noch: " + m.DE + ".", "Still missing: " + m.EN + "."})
	}
	return c, lacks, nil
}

// written is the contract, or the change to it, for the terms at i as of a day, and what it lacks.
func (d *Do) written(p Person, t []Terms, i int, whole bool, on civil.Date) (Paper, []string, error) {
	s, err := d.Settings()
	if err != nil {
		return Paper{}, nil, err
	}
	now, lacks := t[i], []string{}
	need := func(v, what string) {
		if v == "" {
			lacks = append(lacks, what)
		}
	}
	whole = whole || i == 0
	need(s.Company, "company")
	if whole { // a change names the two and what is new
		need(map[bool]string{true: "there"}[s.Street != "" && s.Town != ""], "companyAddress")
		need(map[bool]string{true: "there"}[p.Street != "" && p.Town != ""], "address")
		need(p.Title, "title")
	}
	if now.Pay == 0 {
		lacks = append(lacks, "pay")
	}
	if now.Kind == "trainee" && now.Until.IsZero() {
		lacks = append(lacks, "until")
	}
	begun, signed := civil.Date{}, now
	if whole && p.Start.Before(on) {
		if begun, signed.Since = p.Start, on; now.Kind == "trainee" {
			begun = training(t[:i+1])
		} else if now.TrialTo.Before(on) {
			now.TrialTo = civil.Date{}
		}
	}
	c := Paper{ID: newID("d"), Person: p.ID, Kind: "contract", Title: "Arbeitsvertrag", State: "draft", Terms: now.ID, Made: d.stamp(), Seen: true, OnPaper: onPaper(p, signed, s.AtOnce)}
	switch now.Kind {
	case "trainee":
		c.Title = "Ausbildungsvertrag"
	case "intern":
		c.Title = "Praktikumsvertrag"
	}
	if !whole {
		c.Kind, c.Title = "change", "Änderung des Vertrags ab "+german(now.Since)
		c.Words = amendment(s, p, t[i-1], now)
	} else {
		c.Words = contract(s, p, now, begun) + signatures(p, signed, s.AtOnce, false, !begun.IsZero())
	}
	c.basis = c.sum()
	return c, lacks, nil
}

// drafted is an open draft of a contract as it stands and as it would be written today, which is empty once the terms
// it was for are gone.
func (d *Do) drafted(id string) (was, now Paper, err error) {
	was, _, err = one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE id = ?`, id)
	if err != nil {
		return was, now, err
	}
	p, err := d.person(was.Person)
	if err != nil {
		return was, now, err
	}
	t, err := d.terms(p.ID)
	if err != nil {
		return was, now, err
	}
	i := slices.IndexFunc(t, func(t Terms) bool { return t.ID == was.Terms })
	if i < 0 {
		return was, now, nil
	}
	now, _, err = d.written(p, t, i, was.Kind == "contract", was.on())
	now.ID, now.Made = was.ID, was.Made
	return was, now, err
}

// holds refuses a draft of a contract that says something else than what is agreed now: an undo changes the terms and
// writes nothing anew.
func (d *Do) holds(p Paper) error {
	if p.State != "draft" || p.basis == "" {
		return nil
	}
	_, now, err := d.drafted(p.ID)
	if err != nil || now.basis == p.basis {
		return err
	}
	next, op := Text{"Lass ihn neu schreiben, und lies ihn dann noch einmal.", "Have it written anew, then read it once more."}, "draftContract"
	if p.sum() != p.basis {
		next, op = Text{"Jemand hat ihn von Hand geändert. Trag darin ein, was jetzt gilt, oder lass ihn neu schreiben.", "Somebody changed it by hand. Enter in it what holds now, or have it written anew."}, "keepPaper"
	}
	return fault(409, "outdated", Text{"Der Entwurf „" + p.Title + "“ stimmt nicht mehr.", "The draft “" + p.Title + "” is out of date."}, Text{"Seit er geschrieben wurde, hat sich in der Akte etwas geändert, was darin steht.", "Something it names has changed in the file since it was written."}, next, op)
}

// Outdated is what holds would say of a draft, for whoever reads it before they send it.
func (d *Do) Outdated(p Paper) Text {
	f := (*kf.Fault)(nil)
	if !d.By.HR || !errors.As(d.holds(p), &f) {
		return Text{}
	}
	de, en := f.Say("de"), f.Say("en")
	return Text{de.Error + " " + de.Detail + " " + de.Next, en.Error + " " + en.Detail + " " + en.Next}
}

// Keeping runs a change to what contracts are written from: a first day, an address, the pay. A draft that stands as
// the app wrote it is written anew then and answered, what somebody changed by hand is theirs.
func (d *Do) Keeping(change func() error) (anew []string, err error) {
	all, err := list(d, text, `SELECT id FROM papers WHERE state = 'draft' AND kind IN ('contract', 'change') AND terms <> ''`)
	if err != nil {
		return nil, err
	}
	before := map[string]string{}
	for _, id := range all {
		_, now, err := d.drafted(id)
		if err != nil {
			return nil, err
		}
		before[id] = now.Words
	}
	if err := change(); err != nil {
		return nil, err
	}
	for _, id := range all {
		was, now, err := d.drafted(id)
		if err != nil {
			return anew, err
		}
		if now.Words == "" || now.Words == before[id] || now.Kind != was.Kind {
			continue
		}
		if was.Words != before[id] {
			if d.By.HR {
				d.tell(Text{"Den Entwurf „" + was.Title + "“ hat jemand von Hand geändert, darin steht noch der alte Stand.", "Somebody changed the draft “" + was.Title + "” by hand, it still says what held before."})
			}
			continue
		}
		if err := d.savePaper(now); err != nil {
			return anew, err
		}
		anew = append(anew, id)
	}
	if len(anew) > 0 && d.By.HR {
		d.tell(Text{"Den Entwurf des Vertrags habe ich neu geschrieben.", "I wrote the draft of the contract anew."})
	}
	return anew, nil
}

// outdated says it when the contract for terms that change now is with the person already.
func (d *Do) outdated(p Person, terms string) error {
	x, ok, err := one(d, scanPaper, `SELECT `+paperCols+` FROM papers WHERE terms = ? AND kind IN ('contract', 'change') AND state IN ('sent', 'agreed') ORDER BY state = 'agreed' DESC, sent DESC LIMIT 1`, terms)
	if err != nil || !ok {
		return err
	}
	if x.State == "agreed" {
		d.tell(Text{first(p.Name) + " hat dem Vertrag mit dem alten Stand schon zugestimmt. Schick einen neuen.", first(p.Name) + " has already agreed to the contract with what held before. Send a new one."})
		return nil
	}
	d.tell(Text{"Der Vertrag, der bei " + first(p.Name) + " liegt, nennt noch den alten Stand. Zieh ihn zurück und schick einen neuen.", "The contract " + first(p.Name) + " has still says what held before. Take it back and send a new one."})
	return nil
}

func german(d civil.Date) string { return d.Time().Format("02.01.2006") }

func euro(cents int64) string {
	s := fmt.Sprintf("%d,%02d", cents/100, cents%100)
	for i := len(s) - 6; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s + " Euro"
}

func decimal(v float64) string {
	return strings.Replace(strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", v), "0"), ".0"), ".", ",", 1)
}

var kindNames = map[string]string{"mini": "eine geringfügige Beschäftigung (Minijob)", "student": "eine Beschäftigung als Werkstudent", "intern": "ein Praktikum"}

// payWords is what somebody gets, before tax.
func payWords(t Terms) string {
	pay, per := blank(""), "im Monat"
	if t.Pay > 0 {
		pay = euro(t.Pay)
	}
	if t.PayPer == "hour" {
		per = "je Stunde"
	}
	return pay + " brutto " + per
}

// leaveWords are the days of leave, and which of them are the law's.
func leaveWords(p Person, t Terms) []string {
	age := -1
	if !p.Born.IsZero() {
		age = law.Age(p.Born, civil.YearStart(t.Since.Year()))
	}
	out := []string{fmt.Sprintf("(1) Du hast %s Arbeitstage Urlaub im Kalenderjahr.", decimal(t.Leave))}
	if least := law.LeastLeave(t.Week.Days(), age); t.Leave > least {
		out = append(out, fmt.Sprintf("(2) Davon sind %s Tage der gesetzliche Mindesturlaub. Für die übrigen Tage gilt: Im Jahr des Beginns und des Endes gibt es sie anteilig, und sie verfallen am 31. März des folgenden Jahres, auch wenn du sie wegen Krankheit nicht nehmen konntest.", decimal(least)))
	}
	return out
}

// amendment is the change of a contract: what is new and nothing else (section 3 NachwG), so more pay is one sentence
// and brings no clause along that nobody spoke about.
func amendment(s Settings, p Person, was, now Terms) string {
	type part struct{ title, words string }
	var l []part
	add := func(title, words string) { l = append(l, part{title, words}) }
	if k := kindNames[now.Kind]; k != "" && now.Kind != was.Kind {
		add("Art der Beschäftigung", "Es handelt sich um "+k+".")
	}
	switch {
	case now.Until == was.Until:
	case now.Until.IsZero():
		add("Ende", "Das Arbeitsverhältnis ist nicht mehr befristet.")
	case now.Kind == "trainee":
		add("Ende", "Die Ausbildung endet am "+german(now.Until)+".")
	default:
		add("Ende", limit(now))
	}
	if now.Week != was.Week {
		add("Arbeitszeit", fmt.Sprintf("Die Arbeitszeit beträgt %s Stunden in der Woche, verteilt auf %d Tage: %s.", decimal(float64(now.Week.Weekly())/60), now.Week.Days(), weekWords(now.Week)))
	}
	if now.Pay != was.Pay || now.PayPer != was.PayPer || len(l) == 0 && now.Leave == was.Leave && now.Notice == was.Notice {
		before := ""
		if was.Pay > 0 && (now.Pay != was.Pay || now.PayPer != was.PayPer) {
			before = " Bisher waren es " + strings.Replace(payWords(was), " brutto", "", 1) + "."
		}
		add("Vergütung", "Du bekommst "+payWords(now)+"."+before)
	}
	if now.Leave != was.Leave {
		add("Urlaub", strings.Join(leaveWords(p, now), "\n\n"))
	}
	if now.Notice != was.Notice {
		add("Kündigung", noticeWords(now.Notice))
	}
	b := &writing{}
	fmt.Fprintf(b, "# Änderung des Arbeitsvertrags\n\nzwischen **%s** (Arbeitgeber) und **%s**\n\n", blank(s.Company), p.Name)
	if len(l) == 1 {
		fmt.Fprintf(b, "Ab dem %s gilt: %s\n\nAlles andere bleibt, wie es vereinbart ist.\n", german(now.Since), l[0].words)
	} else {
		fmt.Fprintf(b, "Ab dem %s gilt für das Arbeitsverhältnis, das am %s begonnen hat, Folgendes. Alles andere bleibt, wie es vereinbart ist.\n", german(now.Since), german(p.Start))
		for _, x := range l {
			b.sec(x.title, x.words)
		}
	}
	return b.String() + signatures(p, now, s.AtOnce, true, false)
}

// limit is the end of a fixed term, with its reason.
func limit(t Terms) string {
	why := ""
	if t.Reason != "" {
		why = " Der Grund für die Befristung: " + strings.TrimSuffix(t.Reason, ".") + "."
	}
	return fmt.Sprintf("Das Arbeitsverhältnis ist befristet und endet am %s, ohne dass es gekündigt werden muss.%s Vorher können es beide Seiten mit den vereinbarten Fristen kündigen.", german(t.Until), why)
}

func noticeWords(months int) string {
	if months == 0 {
		return "Es gelten die gesetzlichen Kündigungsfristen, zurzeit vier Wochen zum 15. oder zum Ende eines Monats."
	}
	return fmt.Sprintf("Nach der Probezeit beträgt die Kündigungsfrist %d %s zum Ende eines Monats.", months, map[bool]string{true: "Monat", false: "Monate"}[months == 1])
}

// contract is the whole contract. begun is the first day of a job that goes on already: then it writes down what holds.
func contract(s Settings, p Person, t Terms, begun civil.Date) string {
	if t.Kind == "trainee" {
		return apprenticeship(s, p, t, begun)
	}
	begins, by := "beginnt am "+german(p.Start), "Mündliche Absprachen daneben gibt es nicht. "
	if !begun.IsZero() {
		begins, by = "besteht seit dem "+german(begun)+". Dieser Vertrag hält fest, was heute gilt", ""
	}
	b := &writing{}
	sec := b.sec
	fmt.Fprintf(b, "# Arbeitsvertrag\n\nzwischen **%s**, %s, %s (Arbeitgeber) und **%s**, %s, %s (im Folgenden „du“)\n",
		blank(s.Company), blank(s.Street), blank(s.Town), p.Name, blank(p.Street), blank(p.Town))
	if k := kindNames[t.Kind]; k != "" {
		fmt.Fprintf(b, "\nEs handelt sich um %s.\n", k)
	}
	sec("Beginn, Tätigkeit und Arbeitsort",
		fmt.Sprintf("(1) Das Arbeitsverhältnis %s.", begins),
		fmt.Sprintf("(2) Du arbeitest als %s.", blank(p.Title)),
		fmt.Sprintf("(3) Arbeitsort ist %s.", blank(s.Town)))
	if t.Kind == "intern" {
		// Section 2 (1a) NachwG asks for what somebody is to learn.
		sec("Ziele des Praktikums", fmt.Sprintf("Du lernst die Arbeit als %s kennen: Du siehst, wie ein Tag abläuft, hilfst unter Anleitung mit und probierst einzelne Aufgaben selbst aus.", blank(p.Title)))
	}
	if !t.Until.IsZero() {
		sec("Befristung", limit(t))
	}
	if !t.TrialTo.IsZero() {
		sec("Probezeit", fmt.Sprintf("Bis zum %s gilt eine Probezeit. In dieser Zeit können beide Seiten mit einer Frist von zwei Wochen kündigen.", german(t.TrialTo)))
	}
	days := t.Week.Days()
	sec("Arbeitszeit",
		fmt.Sprintf("(1) Die Arbeitszeit beträgt %s Stunden in der Woche, verteilt auf %d Tage: %s.", decimal(float64(t.Week.Weekly())/60), days, weekWords(t.Week)),
		"(2) Pausen und Ruhezeiten richten sich nach dem Gesetz: bei mehr als sechs Stunden Arbeit mindestens 30 Minuten Pause, bei mehr als neun Stunden 45 Minuten, und zwischen zwei Arbeitstagen mindestens elf Stunden Ruhe.",
		"(3) Beginn, Ende und Dauer der Arbeitszeit werden erfasst.",
		"(4) Wenn es betrieblich nötig ist, können Überstunden angeordnet werden, soweit das Gesetz es erlaubt und sie dir zumutbar sind. Sie werden durch freie Zeit ausgeglichen oder bezahlt.")
	due := "Das Gehalt wird am Ende des Monats auf dein Konto überwiesen."
	if t.PayPer == "hour" {
		due = "Der Lohn wird monatlich abgerechnet und spätestens am 15. des folgenden Monats auf dein Konto überwiesen."
	}
	sec("Vergütung", "(1) Du bekommst "+payWords(t)+".", "(2) "+due)
	sec("Urlaub", leaveWords(p, t)...)
	if s.AtOnce { // section 2a (2) SchwarzArbG: told in writing, before the first work
		sec("Ausweis", "Bei der Arbeit hast du immer deinen Personalausweis, Pass, Passersatz oder Ausweisersatz dabei und zeigst ihn dem Zoll auf Verlangen. Dazu bist du nach § 2a des Schwarzarbeitsbekämpfungsgesetzes verpflichtet.")
	}
	sec("Krankheit",
		"(1) Wenn du nicht arbeiten kannst, sag am selben Tag Bescheid, möglichst vor Arbeitsbeginn, und wie lange es voraussichtlich dauert.",
		doctorWords(s.DoctorOn),
		"(3) Bei Krankheit wird die Vergütung nach dem Gesetz bis zu sechs Wochen weitergezahlt.",
		careWords(s.CarePaid, t.Kind))
	sec("Verschwiegenheit", "Über vertrauliche Angelegenheiten der Firma und ihrer Kunden bewahrst du Stillschweigen, auch nach dem Ende des Arbeitsverhältnisses. Über deine eigenen Arbeitsbedingungen darfst du sprechen.")
	sec("Ende des Arbeitsverhältnisses",
		"(1) Eine Kündigung muss schriftlich auf Papier und mit eigenhändiger Unterschrift erfolgen.",
		"(2) "+noticeWords(t.Notice)+" Verlängert sich die Frist für den Arbeitgeber nach dem Gesetz, gilt sie auch für dich.",
		"(3) Wer sich gegen eine Kündigung wehren will, muss innerhalb von drei Wochen, nachdem sie zugegangen ist, Klage beim Arbeitsgericht erheben.",
		"(4) Das Arbeitsverhältnis endet spätestens mit dem Ende des Monats, in dem du die Regelaltersgrenze erreichst.")
	sec("Weitere Angaben",
		"(1) Einen Anspruch auf eine vom Arbeitgeber bezahlte Fortbildung gibt es nur, wenn sie eigens vereinbart ist.",
		"(2) Eine betriebliche Altersversorgung ist nicht vereinbart. Du kannst verlangen, dass ein Teil deines Entgelts dafür verwendet wird.",
		"(3) Auf das Arbeitsverhältnis sind keine Tarifverträge und keine Betriebsvereinbarungen anzuwenden.")
	sec("Schluss", by+"Ist ein Teil dieses Vertrags unwirksam, bleibt der Rest gültig.")
	return b.String()
}

func doctorWords(on int) string {
	if on == 4 {
		return "(2) Dauert die Krankheit länger als drei Kalendertage, lässt du sie ärztlich feststellen, spätestens am darauffolgenden Arbeitstag. Bist du gesetzlich versichert, ruft der Arbeitgeber die Bescheinigung bei der Krankenkasse ab, sonst legst du sie vor."
	}
	return fmt.Sprintf("(2) Vom %d. Kalendertag an lässt du die Krankheit ärztlich feststellen. Bist du gesetzlich versichert, ruft der Arbeitgeber die Bescheinigung bei der Krankenkasse ab, sonst legst du sie vor.", on)
}

// signatures is what is signed by hand: a fixed term (section 14 (4) TzBfG),
// an internship (section 2 (1a) NachwG) and what somebody under 18 agrees on,
// for whom the parents sign too. Some trades want every contract on paper
// (section 2 (1) sentence 6 NachwG).
func signatures(p Person, t Terms, trade, change, late bool) string {
	if !onPaper(p, t, trade) {
		return ""
	}
	why := "Weil der Vertrag befristet ist, müssen beide ihn vor dem ersten Arbeitstag von Hand auf Papier unterschreiben. Sonst gilt er als unbefristet."
	parents := ""
	switch {
	case young(p, t):
		why = fmt.Sprintf("Weil %s noch keine 18 ist, unterschreiben auch die Eltern oder wer sonst das Sorgerecht hat. Alle bekommen ein Exemplar.", First(p.Name))
		parents = "\n\nGesetzliche Vertreter mit Name, Anschrift und Unterschrift: ________________\n\n________________"
	case t.Kind == "intern":
		why = "Ein Praktikum muss vor dem ersten Tag auf Papier vereinbart und unterschrieben sein."
	case late:
		why = "Beide unterschreiben von Hand auf Papier, und jeder bekommt ein Exemplar."
	case t.Until.IsZero() && change:
		why = "In dieser Branche will das Gesetz auch Änderungen auf Papier. Beide unterschreiben sie von Hand, spätestens an dem Tag, ab dem sie gelten."
	case t.Until.IsZero():
		why = "In dieser Branche will das Gesetz den Vertrag auf Papier. Beide unterschreiben ihn von Hand, spätestens am ersten Arbeitstag."
	case change:
		why = "Weil der Vertrag befristet ist, müssen beide das von Hand auf Papier unterschreiben, bevor er ausläuft. Sonst gilt er als unbefristet."
	}
	return "\n---\n\n*" + why + "*\n\nOrt, Datum: ________________\n\nFür den Arbeitgeber: ________________\n\n" + p.Name + ": ________________" + parents + "\n"
}

func young(p Person, t Terms) bool { return !p.Born.IsZero() && law.Age(p.Born, t.Since) < 18 }

// onPaper says whether a yes in the app would not count. An apprenticeship
// has an end by law and needs no paper for it (section 11 BBiG).
func onPaper(p Person, t Terms, trade bool) bool {
	return t.Kind == "intern" || young(p, t) || (trade || !t.Until.IsZero()) && t.Kind != "trainee"
}

func weekWords(w law.Pattern) string {
	var parts []string
	for i := 1; i <= 7; {
		m := w[i%7]
		j := i
		for j+1 <= 7 && w[(j+1)%7] == m {
			j++
		}
		if m > 0 {
			days := daysDE[i%7]
			if j > i {
				days += " bis " + daysDE[j%7]
			}
			parts = append(parts, days+" je "+decimal(float64(m)/60)+" Stunden")
		}
		i = j + 1
	}
	out := strings.Join(parts, ", ")
	if !strings.Contains(out, " bis ") {
		return strings.ReplaceAll(out, " je ", " ")
	}
	return out
}

// Drafts are the contracts drawn up for someone that have not gone out.
func (d *Do) Drafts(person string) ([]string, error) {
	return list(d, text, `SELECT id FROM papers WHERE person = ? AND state = 'draft' AND kind IN ('contract', 'change')`, person)
}

// SendPaper hands a draft to the person. One that needs signatures by hand is
// there to read and print; agreeing to it here would not count.
func (d *Do) SendPaper(id string) (Paper, error) {
	p, err := d.Paper(id)
	if err != nil {
		return p, err
	}
	if !d.By.HR {
		return p, errNotYours
	}
	if err := errors.Join(d.holds(p), d.gaps(p)); err != nil {
		return p, err
	}
	switch p.State {
	case "draft":
		p.State, p.Sent, p.Seen = "sent", d.stamp(), p.Kind != "office" // one to an office is not for the person
	case "withdrawn":
		return p, fault(409, "withdrawn", Text{"Dieses Dokument ist zurückgezogen.", "This document was taken back."}, Text{d.Name(p.Person) + " weiß, dass es nicht mehr gilt.", d.Name(p.Person) + " knows that it no longer holds."}, Text{"Schreib ein neues, das dieses ersetzt.", "Write a new one that replaces it."}, "")
	}
	to, err := d.person(p.Person)
	if err != nil {
		return p, err
	}
	if p.Proof == nil {
		p.Proof = &Agreement{}
	}
	p.Proof.Sent = append(p.Proof.Sent, SentTo{To: to.Reach(), At: d.stamp(), Sum: p.sum()})
	if err := d.savePaper(p); err != nil {
		return p, err
	}
	p.Says = d.InInk(p)
	return p, d.paperOut(p)
}

// Lacks names what a draft of a contract leaves room for, and says whether there are gaps in it at all: somebody may
// have written them in by hand.
func (d *Do) Lacks(p Paper) (lacks []string, open bool, err error) {
	body, _, _ := strings.Cut(p.Words, "\n---\n") // below it they sign
	if p.State != "draft" || !strings.Contains(p.Words, blank("")+", ") && (p.Kind != "contract" && p.Kind != "change" || !strings.Contains(body, blank(""))) {
		return nil, false, nil
	}
	t, err := d.terms(p.Person)
	if err != nil {
		return nil, true, err
	}
	who, err := d.person(p.Person)
	if err != nil {
		return nil, true, err
	}
	if i := slices.IndexFunc(t, func(t Terms) bool { return t.ID == p.Terms }); i >= 0 && p.Terms != "" {
		_, lacks, err = d.written(who, t, i, p.Kind == "contract", p.on())
	}
	return lacks, true, err
}

// gaps refuses to send what is not written to its end, and names what it lacks and where that is entered.
func (d *Do) gaps(p Paper) error {
	if p.Kind == "reference" {
		l := p.lacks()
		if len(l) == 0 {
			return nil
		}
		m := Missing(l)
		return fault(409, "gaps", Text{"Im Zeugnis fehlt noch etwas: " + m.DE + ".", "The reference still lacks something: " + m.EN + "."}, Text{"Das weiß, wer mit " + first(d.Name(p.Person)) + " gearbeitet hat. Erfinden will ich es nicht.", "Whoever worked with " + first(d.Name(p.Person)) + " knows. I do not want to make it up."}, Text{"Schreib es in den Entwurf, oder lass die Leitung fragen.", "Write it into the draft, or have who leads them asked."}, "draftReference")
	}
	lacks, open, err := d.Lacks(p)
	if err != nil || !open {
		return err
	}
	if len(lacks) > 0 {
		to := map[string]string{"pay": "setTerms", "until": "setTerms", "company": "keepRules", "companyAddress": "keepRules"}[lacks[0]]
		m := Missing(lacks)
		return fault(409, "gaps", Text{"Im Vertrag fehlt noch etwas: " + m.DE + ".", "The contract still lacks something: " + m.EN + "."}, Text{"Dafür ist im Entwurf Platz gelassen.", "The draft leaves room for it."}, Text{"Trag es ein. Der Entwurf füllt sich dann von selbst.", "Enter it. The draft then fills in by itself."}, cmp.Or(to, "changePerson"))
	}
	return fault(409, "gaps", Text{"In „" + p.Title + "“ sind noch Lücken.", "“" + p.Title + "” still has gaps."}, Text{"Wo Striche stehen, fehlt eine Angabe.", "Where there are lines, something is missing."}, Text{"Schreib sie in den Entwurf, dann kann er hinaus.", "Write it into the draft, then it can go."}, "keepPaper")
}

// InInk says of a paper that a mail alone does not make it count: a contract both sign by hand, or a reference, which
// the law wants on paper (section 109 (1) and (3) GewO).
func (d *Do) InInk(p Paper) Text {
	name := first(d.Name(p.Person))
	switch {
	case p.Kind == "reference":
		return Text{"So bekommt " + name + " das Zeugnis nur vorab zum Lesen. Das Original gehört auf Papier: Druck es aus und unterschreib es von Hand.", "This way " + name + " only gets the reference to read ahead. The original belongs on paper: print it and sign it by hand."}
	case p.OnPaper:
		why := d.HandWhy(p, false)
		return Text{"So bekommt " + name + " den Vertrag nur vorab zum Lesen. " + why.DE + " Druck ihn für jeden einmal aus.", "This way " + name + " only gets the contract to read ahead. " + why.EN + " Print one for each of you."}
	}
	return Text{}
}

// binds are the papers that offer something. Whoever offers a contract is bound to it until the other could
// answer (sections 145 and 147 BGB), and a promise of more pay asks for no answer at all (section 151 BGB).
var binds = []string{"contract", "change", "raise"}

// WithdrawPaper takes back a paper that is out and that nobody has agreed to.
func (d *Do) WithdrawPaper(id string) (Paper, error) {
	p, err := d.Paper(id)
	if err != nil {
		return p, err
	}
	if !d.By.HR {
		return p, errNotYours
	}
	name := first(d.Name(p.Person))
	switch {
	case p.State == "draft":
		return p, fault(409, "draft", Text{"Das ist erst ein Entwurf.", "This is only a draft."}, Text{name + " hat ihn nie bekommen.", name + " never got it."}, Text{"Ändere ihn, oder lösch ihn.", "Change it, or delete it."}, "keepPaper")
	case p.State == "withdrawn":
		return p, fault(409, "withdrawn", Text{"Dieses Dokument ist schon zurückgezogen.", "This document is taken back already."}, Text{name + " weiß es.", name + " knows."}, Text{}, "")
	case p.State == "agreed" && slices.Contains(binds, p.Kind):
		return p, fault(409, "agreed", Text{name + " hat schon zugestimmt.", name + " has agreed already."}, Text{"Damit gilt es für beide, und einer allein nimmt es nicht zurück.", "So it holds for both, and one alone cannot take it back."}, Text{"Sprecht miteinander und vereinbart etwas Neues, ab einem Tag, der für beide passt.", "Talk to each other and agree on something new, from a day that suits both."}, "setTerms")
	case p.State != "sent" || p.Kind == "office":
		return p, fault(409, "not-sent", Text{"Das lässt sich nicht zurückziehen.", "This cannot be taken back."}, Text{"Hier steht keine Antwort mehr aus.", "No answer is awaited here."}, Text{"Stimmt etwas nicht, leg ein neues Dokument dazu.", "If something is wrong, add a new paper."}, "keepPaper")
	}
	p.State = "withdrawn"
	if p.Proof == nil {
		p.Proof = &Agreement{}
	}
	p.Proof.Back = d.stamp()
	return p, d.savePaper(p)
}

// Withdrawn is a paper that was taken back, and what is left of it.
type Withdrawn struct {
	Paper
	Says Text  `json:"says"`
	Undo int64 `json:"undo,omitempty" jsonschema:"the act that entered the terms this paper was about: they still stand in the file, and undo takes them back"`
}

// Leaves says what of a paper that was taken back still stands in the file: the terms it was about, unless they are
// the person's only ones.
func (d *Do) Leaves(p Paper) (Withdrawn, error) {
	name := first(d.Name(p.Person))
	out := Withdrawn{Paper: p, Says: Text{name + " kann nicht mehr zustimmen und bekommt eine kurze Mail.", name + " can no longer agree to it and gets a short mail."}}
	type entered struct {
		since civil.Date
		act   int64
		n     int
	}
	e, ok, err := one(d, func(r scanner) (e entered, err error) { return e, r.Scan(&e.since, &e.act, &e.n) }, `SELECT t.since, c.act, (SELECT count(DISTINCT rid) FROM kit_change WHERE act = c.act AND tbl = 'terms')
		FROM terms t JOIN kit_change c ON c.tbl = 'terms' AND c.rid = t.rid AND c.kind = 'i' WHERE t.id = ? AND EXISTS (SELECT 1 FROM terms o WHERE o.person = t.person AND o.since < t.since) ORDER BY c.id DESC LIMIT 1`, p.Terms)
	if err != nil || !ok {
		return out, err
	}
	since := full(e.since)
	out.Says = Text{out.Says.DE + " Was ab dem " + since.DE + " gelten sollte, steht noch in der Akte.", out.Says.EN + " What was to hold from " + since.EN + " still stands in the file."}
	if e.n > 1 { // it was entered with that of others, whose papers may be right
		out.Says = Text{out.Says.DE + " Trag dort ein, was stimmt.", out.Says.EN + " Enter there what is right."}
		return out, nil
	}
	out.Undo = e.act
	out.Says = Text{out.Says.DE + " Soll das auch weg, nimm es im Verlauf zurück.", out.Says.EN + " If that is to go too, take it back in the history."}
	return out, nil
}

// BindsStill says what taking a paper back cannot do, for whoever is about to.
func (p Paper) BindsStill(name string) Text {
	switch name = first(name); {
	case p.Kind == "raise":
		return Text{"Mehr Gehalt, das schriftlich zugesagt ist, muss " + name + " nicht wieder hergeben. Sprich am besten noch heute selbst mit " + name + ".", name + " does not have to give up more pay that was promised in writing. Best talk to " + name + " yourself today."}
	case slices.Contains(binds, p.Kind):
		return Text{"Ein Angebot bindet euch, bis " + name + " antworten konnte. Sprich am besten noch heute selbst mit " + name + ".", "An offer binds you until " + name + " could answer. Best talk to " + name + " yourself today."}
	}
	return Text{}
}

// MayTakeBack says why an act of the log cannot simply be undone: somebody holds a paper that rests on the terms it
// entered. It names the paper and the way that is left.
func (d *Do) MayTakeBack(act int64) error {
	l, err := list(d, scanPaper, `SELECT `+paperCols+` FROM papers p WHERE state IN ('sent', 'agreed')
		AND terms IN (SELECT t.id FROM terms t JOIN kit_change c ON c.tbl = 'terms' AND c.rid = t.rid WHERE c.act = ?1)
		AND EXISTS (SELECT 1 FROM kit_change k WHERE k.tbl = 'papers' AND k.rid = p.rid AND k.act > ?1 AND k.after ->> 'state' = 'sent') ORDER BY state, sent`, act)
	if err != nil || len(l) == 0 {
		return err
	}
	x, raw := l[0], []string{}
	for _, p := range l {
		raw = append(raw, p.State+" "+p.ID+" "+p.Title)
	}
	name, on := first(d.Name(x.Person)), dayOf(x.Sent)
	what, op := Text{name + " hat dazu schon Post: " + x.Title + ".", name + " has a paper about it already: " + x.Title + "."}, "withdrawPaper"
	why := Text{"Es ging am " + on.DE + " raus. Nimmst du nur die Bedingungen zurück, steht in dem Dokument weiter das Alte.", "It went out on " + on.EN + ". Taking back only the terms leaves the paper as it is."}
	next := Text{"Zieh das Dokument zuerst zurück, dann geht auch das.", "Take the paper back first, then this works too."}
	if n := len(l); n > 1 {
		what = Text{fmt.Sprintf("%s und %d weitere haben dazu schon Post.", name, n-1), fmt.Sprintf("%s and %d more have a paper about it already.", name, n-1)}
		why = Text{"Nimmst du nur die Bedingungen zurück, steht in ihren Dokumenten weiter das Alte.", "Taking back only the terms leaves their papers as they are."}
		next = Text{"Zieh die Dokumente zuerst zurück, dann geht auch das. Geht es nur um einen Menschen, trag nur dort ein, was stimmt.", "Take the papers back first, then this works too. If it is about one person, enter with them what is right."}
	}
	if x.State == "agreed" {
		on = dayOf(x.Agreed)
		what = Text{name + " hat dem schon zugestimmt: " + x.Title + ".", name + " has agreed to it already: " + x.Title + "."}
		why = Text{"Seit dem " + on.DE + " gilt es für beide, und einer allein nimmt es nicht zurück.", "Since " + on.EN + " it holds for both, and one alone cannot take it back."}
		next, op = Text{"Vereinbart etwas Neues, und trag es ab dem Tag ein, ab dem es gilt.", "Agree on something new, and enter it from the day it holds."}, "setTerms"
	}
	return kf.Of(fault(409, "paper-out", what, why, next, op)).With(errors.New(strings.Join(raw, "; ")))
}

// PaperWord is what kind of paper it is, for the log: a title may say more than belongs there.
func PaperWord(kind string) Text {
	if t, ok := map[string]Text{"contract": {"Vertrag", "contract"}, "change": {"Änderung des Vertrags", "change of the contract"}, "raise": {"Brief zum Gehalt", "letter on pay"}, "certificate": {"Bescheinigung", "certificate"}, "reference": {"Zeugnis", "reference"}, "notice": {"Kündigung", "notice"}, "letter": {"Brief", "letter"}, "office": {"Brief an die Behörde", "letter to the authority"}}[kind]; ok {
		return t
	}
	return Text{"Dokument", "paper"}
}

// AgreePaper is the person's yes to a paper, or, for one that both signed by
// hand, the word of who looks after people that it is signed. For a contract
// it is the receipt the law asks for as well.
func (d *Do) AgreePaper(id string) (Paper, error) {
	p, err := d.Paper(id)
	if err != nil {
		return p, err
	}
	if p.State == "agreed" {
		return p, nil
	}
	if p.State == "withdrawn" {
		return p, fault(409, "withdrawn", Text{"Dieses Dokument gilt nicht mehr.", "This document no longer holds."}, Text{"Es ist zurückgezogen.", "It was taken back."}, Text{"Du musst nichts tun. Kommt ein neues, bekommst du eine Mail.", "There is nothing to do. If a new one comes, you get a mail."}, "")
	}
	if p.State == "draft" {
		return p, fault(409, "draft", Text{"Das ist erst ein Entwurf.", "This is only a draft."}, Text{"Zustimmen kann man erst, wenn er verschickt ist.", "It can be agreed to once it was sent."}, Text{"Schick ihn zuerst.", "Send it first."}, "sendPaper")
	}
	if p.OnPaper && !d.By.HR && p.Kind != "reference" { // who has their reference in hand may say so
		return p, fault(409, "by-hand", Text{"Dieser Vertrag braucht deine Unterschrift auf Papier.", "This contract needs your signature on paper."}, d.HandWhy(p, d.By.ID == p.Person), Text{"Druck ihn aus, unterschreib und gib ihn ab.", "Print it, sign it and hand it in."}, "")
	}
	if !p.OnPaper && p.Person != d.By.ID {
		return p, fault(403, "theirs", Text{"Das kann nur der Mensch selbst.", "Only the person can do this."}, Text{"Mit dem Ja bestätigt er, dass er das Dokument bekommen hat und einverstanden ist.", "The yes confirms that they have the document and agree."}, Text{"Bitte ihn, es sich anzusehen.", "Ask them to look at it."}, "")
	}
	p.State, p.Agreed = "agreed", d.stamp()
	if p.Proof == nil {
		p.Proof = &Agreement{}
	}
	p.Proof.Sum = p.sum()
	switch {
	case p.OnPaper && p.Person != d.By.ID:
		p.Proof.Way, p.Proof.By = "paper", d.By.Name
	case d.By.Link != "":
		p.Proof.Way, p.Proof.By = "link", d.By.Link
	default:
		p.Proof.Way, p.Proof.By = "account", d.By.Username
	}
	if err := d.savePaper(p); err != nil {
		return p, err
	}
	if p.Kind == "contract" {
		return p, d.stepDone(p.Person, "contract", d.By.ID, "")
	}
	return p, nil
}
