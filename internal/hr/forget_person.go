package hr

import (
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Forgetting is the answer to somebody who asks to be deleted: what goes, and what stays by which law until when.
type Forgetting struct {
	Name  string     `json:"name"`
	Goes  []Portion  `json:"goes" jsonschema:"what is deleted for good"`
	Stays []Portion  `json:"stays" jsonschema:"what has to stay for now, with the reason and the day it goes by itself"`
	Loose []LooseOne `json:"loose" jsonschema:"letters and uploaded papers that go as well, unless one of them is named in keep because it is needed for a claim: a warning, for example, has to go once somebody has left"`
	First []Text     `json:"first" jsonschema:"what is better done before"`
	Mail  string     `json:"mail,omitempty" jsonschema:"where the answer goes with tell; the address is deleted afterwards"`
}

// Portion is a part of what there is about somebody.
type Portion struct {
	What  Text       `json:"what"`
	Count int        `json:"count,omitempty"`
	Until civil.Date `json:"until,omitzero"`
	Why   *Text      `json:"why,omitempty"`
}

// LooseOne is a paper no law asks for.
type LooseOne struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Made  civil.Date `json:"made"`
}

// looseKinds are papers that no law and seldom a claim needs once somebody has left. A warning is one of them: it
// has to go then, unless a claim hangs on it (LAG Baden-Württemberg 9 Sa 73/21).
const looseKinds = `(state = 'draft' OR kind IN ('letter', 'other'))`

// Forget names everything that goes when somebody asks to be deleted (article 17 GDPR), and what stays. Papers in
// keep stay as long as contracts do. With do it also takes out of what stays all that is not needed.
func (d *Do) Forget(person string, keep []string, do bool) (Forgetting, Gone, error) {
	out, g := Forgetting{Goes: []Portion{}, Stays: []Portion{}, Loose: []LooseOne{}, First: []Text{}}, Gone{}
	if !d.By.HR {
		return out, g, errNotYours
	}
	p, err := d.person(person)
	if err != nil {
		return out, g, err
	}
	out.Name, out.Mail = p.Name, p.OwnMail
	today, n := d.today(), first(p.Name)
	if p.Sub != "" && p.Active {
		return out, g, fault(409, "account-open", Text{n + " hat noch ein offenes Konto.", n + " still has an open account."},
			Text{"Solange es offen ist, gehört die Akte dazu und käme gleich wieder.", "As long as it is open the file belongs to it and would come back at once."},
			Text{"Trag den letzten Tag ein, dann schließt sich das Konto. Danach geht es hier weiter.", "Enter the last day, then the account closes. After that this goes on."}, "endJob")
	}
	// Somebody who never came, or an entry made by mistake: nothing rests on it.
	loose, _, err := one(d, count, `SELECT (SELECT count(*) FROM papers WHERE person = ?1 AND state = 'agreed' AND kind IN ('contract', 'change')) + (SELECT count(*) FROM days WHERE person = ?1) + (SELECT count(*) FROM bookings WHERE person = ?1)
		+ (SELECT count(*) FROM absences WHERE person = ?1 AND first <= ?2) + (SELECT count(*) FROM payslips WHERE person = ?1) + (SELECT count(*) FROM extras WHERE person = ?1) + (SELECT count(*) FROM accidents WHERE person = ?1)`, p.ID, today)
	if err != nil {
		return out, g, err
	}
	all := loose == 0 && p.Sub == ""
	if !all && (p.End.IsZero() || !p.End.Before(today)) {
		if p.Stage(today) == "coming" {
			return out, g, fault(409, "agreed", Text{n + " hat schon zugesagt.", n + " has said yes already."}, Text{"Der Vertrag gilt, bis ein letzter Tag feststeht.", "The contract holds until there is a last day."},
				Text{"Trag den letzten Tag ein, danach lässt sich die Akte löschen.", "Enter the last day, after that the file can be deleted."}, "endJob")
		}
		return out, g, fault(409, "still-here", Text{n + " arbeitet noch hier.", n + " still works here."},
			Text{"Bis zum letzten Tag braucht der Betrieb die Akte, für Lohn, Urlaub und Arbeitszeit. Was zu alt ist, geht schon jetzt von selbst.", "Until the last day the company needs the file, for pay, leave and working time. What is too old goes by itself already."},
			Text{"Ein einzelnes Dokument, das nicht mehr stimmt, kannst du in der Akte löschen.", "A single paper that is no longer right you can delete in the file."}, "forgetPaper")
	}
	if err := d.goneWith(&g, p, all); err != nil {
		return out, g, err
	}
	for _, l := range lots {
		to := civil.Date{}
		if !all {
			if l, to, err = d.stays(l, p); err != nil {
				return out, g, err
			}
			if to.Before(today) {
				to = civil.Date{}
			}
		}
		if to.IsZero() {
			k := 0
			for _, t := range l.tables {
				m, err := d.goneOf(&g, t, p.ID, "")
				if err != nil {
					return out, g, err
				}
				k += m
			}
			if k > 0 {
				out.Goes = append(out.Goes, Portion{What: l.Text, Count: k})
			}
			continue
		}
		stay := 0
		for _, t := range l.tables {
			if t == "papers" {
				if out.Loose, err = d.looseOnes(p.ID); err != nil {
					return out, g, err
				}
				k, err := d.goneOf(&g, t, p.ID, " AND "+looseKinds+" AND id NOT IN (SELECT value FROM json_each(?2))", asJSON(append([]string{}, keep...)))
				if err != nil {
					return out, g, err
				}
				if k > 0 {
					out.Goes = append(out.Goes, Portion{What: Text{"Briefe, Entwürfe und abgelegte Dokumente", "Letters, drafts and filed papers"}, Count: k})
				}
				stay -= k
			}
			k, _, err := one(d, count, `SELECT count(*) FROM `+t+` WHERE `+whose(t), p.ID)
			if err != nil {
				return out, g, err
			}
			stay += k
		}
		if stay > 0 {
			if t := l.tables[0]; t == payLot.tables[0] || t == slipLot.tables[0] {
				stay = 0 // that there is a name and a pay goes without a number
			}
			if n := len(out.Stays) - 1; n >= 0 && out.Stays[n].Until == to && *out.Stays[n].Why == l.why { // one reason, one line
				x := &out.Stays[n]
				x.What, x.Count = Text{x.What.DE + ", dazu " + l.DE, x.What.EN + ", and also " + strings.ToLower(l.EN)}, x.Count+stay
				continue
			}
			out.Stays = append(out.Stays, Portion{l.Text, stay, to, &l.why})
		}
	}
	if all {
		return out, g, nil
	}
	if p != p.forPay() {
		out.Goes = slices.Insert(out.Goes, 0, Portion{What: Text{"Anschrift, Telefon und private Mail", "Address, phone and private mail"}})
	}
	if len(out.Goes) == 0 {
		return out, g, fault(409, "all-gone", Text{"Hier ist nichts mehr, was gehen kann.", "There is nothing left here that can go."},
			Text{"Was noch da ist, verlangt das Gesetz.", "What is still here the law asks for."}, Text{"Es geht von selbst, sobald die Frist um ist.", "It goes by itself once its time is up."}, "")
	}
	if out.First, err = d.beforeForgetting(p); err != nil || !do {
		return out, g, err
	}
	return out, g, d.strip(&g, p)
}

func (d *Do) looseOnes(person string) ([]LooseOne, error) {
	return list(d, func(r scanner) (x LooseOne, err error) { return x, r.Scan(&x.ID, &x.Title, &x.Made) }, `SELECT id, title, substr(made, 1, 10) FROM papers WHERE person = ? AND state <> 'draft' AND kind IN ('letter', 'other') ORDER BY made`, person)
}

// beforeForgetting is what gets harder once the address is gone.
func (d *Do) beforeForgetting(p Person) ([]Text, error) {
	out := []Text{}
	month := p.End.MonthStart()
	n, _, err := one(d, count, `SELECT (SELECT count(*) FROM payslips) > 0 AND NOT EXISTS (SELECT 1 FROM payslips WHERE person = ? AND month >= ? AND given <> '')`, p.ID, month)
	if err != nil {
		return out, err
	}
	if n > 0 && month.AddMonths(3).After(d.today()) {
		m := monthName(month)
		out = append(out, Text{"Die Abrechnung für " + m.DE + " ist noch nicht ausgeteilt. Danach geht sie nur noch auf Papier.", "The payslip for " + m.EN + " has not been handed out yet. Afterwards it can only go on paper."})
	}
	open, err := list(d, scanStep, `SELECT `+stepCols+` FROM steps WHERE person = ? AND plan = 'out' AND done = '' ORDER BY pos`, p.ID)
	if err != nil {
		return out, err
	}
	if len(open) > 0 {
		de, en := []string{}, []string{}
		for _, s := range open {
			de, en = append(de, s.Title.DE), append(en, s.Title.EN)
		}
		out = append(out, Text{"Beim Abschied ist noch offen: " + strings.Join(de, ", ") + ".", "Still open from the goodbye: " + strings.Join(en, ", ") + "."})
	}
	return out, nil
}

// Answer is what somebody hears who asked to be deleted (article 12 (3) and (4) GDPR).
func (f Forgetting) Answer(company string) (subject, body Text) {
	day := func(x civil.Date) Text { return Text{x.Time().Format("2.1.2006"), x.Time().Format("2 January 2006")} }
	var de, en strings.Builder
	n := first(f.Name)
	de.WriteString("Hallo " + n + ",\n\nwie gewünscht haben wir gelöscht, was wir über dich nicht mehr brauchen:\n")
	en.WriteString("Hello " + n + ",\n\nas you asked, we have deleted what we no longer need about you:\n")
	for _, x := range f.Goes {
		de.WriteString("- " + x.What.DE + "\n")
		en.WriteString("- " + x.What.EN + "\n")
	}
	if len(f.Stays) > 0 {
		de.WriteString("\nDas müssen wir noch eine Zeit lang behalten:\n")
		en.WriteString("\nThis we have to keep for some time:\n")
		for _, x := range f.Stays {
			to := day(x.Until)
			de.WriteString("- " + x.What.DE + ", bis " + to.DE + ". " + x.Why.DE + "\n")
			en.WriteString("- " + x.What.EN + ", until " + to.EN + ". " + x.Why.EN + "\n")
		}
		de.WriteString("\nDanach löscht es sich von selbst. In Sicherungskopien steht das Gelöschte noch, bis sie überschrieben sind. Bist du mit dieser Antwort nicht einverstanden, schreib uns, oder wende dich an die Datenschutzaufsicht deines Bundeslandes.\n")
		en.WriteString("\nAfter that it deletes itself. Backups still hold what was deleted until they are written over. If you do not agree with this answer, write to us or turn to the data protection authority of your state.\n")
	} else {
		de.WriteString("\nMehr hatten wir nicht. In Sicherungskopien steht es noch, bis sie überschrieben sind.\n")
		en.WriteString("\nThere was nothing more. Backups still hold it until they are written over.\n")
	}
	de.WriteString("\nDiese Mailadresse haben wir jetzt auch gelöscht.\n")
	en.WriteString("\nThis mail address is deleted now too.\n")
	if company != "" {
		de.WriteString("\n" + company)
		en.WriteString("\n" + company)
	}
	return Text{"Deine Daten sind gelöscht", "Your data is deleted"}, Text{de.String(), en.String()}
}

// ForgetApplicant names all there is about an application, for the person who asked to be deleted or one that
// came by mistake. No law asks for any of it.
func (d *Do) ForgetApplicant(id string) (Forgetting, Gone, error) {
	out, g := Forgetting{Goes: []Portion{}, Stays: []Portion{}, Loose: []LooseOne{}, First: []Text{}}, Gone{}
	a, err := d.Applicant(id)
	if err != nil {
		return out, g, err
	}
	out.Name, out.Mail = a.Name, a.Mail
	out.Goes = append(out.Goes, Portion{What: Text{"Bewerbung mit Namen, Adresse und Anschreiben", "Application with name, address and letter"}})
	for _, x := range []Portion{{What: Text{"Dateien", "Files"}, Count: len(a.Files)}, {What: Text{"Briefe und Notizen", "Letters and notes"}, Count: len(a.Said)}} {
		if x.Count > 0 {
			out.Goes = append(out.Goes, x)
		}
	}
	return out, g, d.goneApplicant(&g, a)
}

// ForgetPaper names what goes with one paper of a file: a warning that has had its time (BAG 2 AZR 782/11), a draft,
// one that got into the wrong file. The contract somebody works by stays.
func (d *Do) ForgetPaper(id string) (Paper, Gone, error) {
	g := Gone{}
	if !d.By.HR {
		return Paper{}, g, errNotYours
	}
	x, err := d.Paper(id)
	if err != nil {
		return x, g, err
	}
	p, err := d.person(x.Person)
	if err != nil {
		return x, g, err
	}
	if left := !p.End.IsZero() && law.FileTo(p.End).Before(d.today()); x.State != "draft" && x.State != "withdrawn" && !left && slices.Contains([]string{"contract", "change"}, x.Kind) {
		return x, g, fault(409, "needed", Text{"Dieser Vertrag wird noch gebraucht.", "This contract is still needed."},
			Text{"Darin steht, was mit " + first(p.Name) + " vereinbart ist. Er bleibt, bis drei Jahre nach dem letzten Tag niemand mehr etwas daraus verlangen kann.", "It says what was agreed with " + first(p.Name) + ". It stays until nobody can claim anything from it any more, three years after the last day."},
			Text{"Stimmt etwas nicht mehr, vereinbart ihr eine Änderung.", "If something no longer fits, agree on a change."}, "setTerms")
	}
	g.Refs = append(g.Refs, "paper/"+x.ID)
	if err := d.unasked(Paper{Person: x.Person, Kind: x.Kind}); err != nil {
		return x, g, err
	}
	if err := d.goneCards(&g, "paper/"+x.ID); err != nil {
		return x, g, err
	}
	if x.File != "" {
		g.Files = append(g.Files, x.File)
	}
	_, err = d.gone(&g, "papers", `id = ?`, x.ID)
	return x, g, err
}

// Before says what a yes to the deleting does, for whoever gives it.
func (f Forgetting) Before(keep []string, tell bool) Text {
	var x Text
	add := func(de, en string) { x.DE, x.EN = x.DE+de+"\n", x.EN+en+"\n" }
	line := func(p Portion) (n string) {
		if p.Count > 1 {
			n = " (" + strconv.Itoa(p.Count) + ")"
		}
		return n
	}
	for _, p := range f.First {
		add("Vorher besser: "+p.DE, "Better before: "+p.EN)
	}
	add("Für immer weg:", "Gone for good:")
	for _, p := range f.Goes {
		add("- "+p.What.DE+line(p), "- "+p.What.EN+line(p))
	}
	for _, l := range f.Loose {
		if !slices.Contains(keep, l.ID) {
			add("- "+l.Title, "- "+l.Title)
		}
	}
	if len(f.Stays) > 0 {
		add("Bleibt vorerst, weil ein Gesetz es verlangt:", "Stays for now, because a law asks for it:")
	}
	for _, p := range f.Stays {
		add("- "+p.What.DE+line(p)+", bis "+p.Until.Time().Format("2.1.2006"), "- "+p.What.EN+line(p)+", until "+p.Until.Time().Format("2 January 2006"))
	}
	if tell && f.Mail != "" {
		add("Danach geht eine Mail an "+f.Name+" ("+f.Mail+"), in der das so steht.", "Then a mail goes to "+f.Name+" ("+f.Mail+") that says so.")
	}
	return x
}
