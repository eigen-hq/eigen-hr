package ops

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// no is what a refusal says.
func no(b []byte) (s fault.Said) { _ = json.Unmarshal(b, &s); return s }

// Wrong terms whose contract is out: the undo names the paper and the way, the paper is taken back with a mail,
// and nobody agrees to it any more. What nobody can undo is said at once, and no card is left.
func TestAPaperIsTakenBack(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	ben, ai := z.id["ben"], z.Assistant("hanna")
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-04-01", "pay": 999900}, nil)
	raise := z.last("setTerms")
	var d hr.Paper
	z.hanna.Must("keepRules", m{"company": "Firm", "street": "Main 1", "town": "10115 Berlin"}, nil)
	z.hanna.Must("draftContract", m{"person": ben, "kind": "change"}, &d)
	z.hanna.Must("sendPaper", m{"id": d.ID}, nil)

	n, b := ai.Call("undo", m{"act": raise})
	if f := no(b); n == 200 || f.Op != "withdrawPaper" || !strings.Contains(f.Error, "Ben") || !strings.Contains(f.Error, d.Title) || !strings.Contains(f.Raw, d.ID) {
		t.Errorf("undo of terms whose contract is out: %d %s", n, b)
	}
	n, b = ai.Call("undo", m{"act": z.last("sendPaper")})
	if f := no(b); n == 200 || f.Code != "lasting" || f.Op != "withdrawPaper" || len(z.cards()) != 0 {
		t.Errorf("undo of a mail: %d %s, %d cards", n, b, len(z.cards()))
	}
	var log struct{ Acts []store.Entry }
	z.hanna.Must("listLog", m{"ref": "person/" + ben}, &log)
	if a := log.Acts[0]; a.Op != "sendPaper" || !strings.Contains(a.Note, "Ben Berg (") || strings.Contains(a.Note, d.Title) {
		t.Errorf("his log does not say that a paper went out: %+v", a)
	}

	ai.Must("withdrawPaper", m{"id": d.ID}, nil)
	c := z.cards()
	if len(c) != 1 || !strings.Contains(c[0].Title, d.Title) {
		t.Fatal(inJSON(c))
	}
	var card struct{ Text string }
	z.hanna.Must("readCard", m{"id": c[0].ID}, &card)
	if !strings.Contains(card.Text, "An offer binds you until Ben could answer.") || !strings.Contains(card.Text, "Zurückgezogen: "+d.Title) {
		t.Errorf("what she says yes to: %s", card.Text)
	}
	z.hanna.Must("acceptProposal", m{"id": c[0].ID}, nil)
	if l := z.sent("ben@firm.test"); len(l) != 3 || l[2].Subject != "Zurückgezogen: "+d.Title {
		t.Errorf("Ben is not told: %s", inJSON(l))
	}
	var p hr.Paper
	z.ben.Must("getPaper", m{"id": d.ID}, &p)
	n, b = z.ben.Call("agreePaper", m{"id": p.ID})
	if p.State != "withdrawn" || n != 409 || no(b).Code != "withdrawn" {
		t.Errorf("%s, and he agrees: %d %s", p.State, n, b)
	}
	if n, b := z.hanna.Call("sendPaper", m{"id": p.ID}); n != 409 {
		t.Errorf("it goes out again: %d %s", n, b)
	}
	z.hanna.Must("undo", m{"act": raise}, nil)
	if f := z.file("ben"); f.Terms[len(f.Terms)-1].Pay != 312345 {
		t.Errorf("%+v", f.Terms)
	}

	// What both agreed to is changed by both.
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-05-01", "pay": 320000}, nil)
	z.hanna.Must("draftContract", m{"person": ben, "kind": "change"}, &d)
	z.hanna.Must("sendPaper", m{"id": d.ID}, nil)
	z.ben.Must("agreePaper", m{"id": d.ID}, nil)
	for op, in := range map[string]m{"undo": {"act": z.last("setTerms")}, "withdrawPaper": {"id": d.ID}} {
		if n, b := z.hanna.Call(op, in); n != 409 || no(b).Op != "setTerms" {
			t.Errorf("%s of what holds for both: %d %s", op, n, b)
		}
	}

	// Terms that are taken back take their draft along, and the card for it. Those that say something else again leave
	// it, and it does not go out as it was.
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-06-01", "pay": 330000}, nil)
	z.hanna.Must("draftContract", m{"person": ben, "kind": "change"}, &d)
	ai.Must("sendPaper", m{"id": d.ID}, nil)
	z.hanna.Must("undo", m{"act": z.last("setTerms")}, nil)
	if n, b := z.hanna.Call("getPaper", m{"id": d.ID}); n != 404 || len(z.cards()) != 0 {
		t.Errorf("the draft of terms that were taken back: %d %s, %d cards", n, b, len(z.cards()))
	}
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-06-01", "pay": 330000}, nil)
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-06-01", "pay": 340000}, nil)
	z.hanna.Must("draftContract", m{"person": ben, "kind": "change"}, &d)
	z.hanna.Must("undo", m{"act": z.last("setTerms")}, nil)
	n, b = z.hanna.Call("sendPaper", m{"id": d.ID})
	z.hanna.Must("getPaper", m{"id": d.ID}, &d)
	if f := no(b); n != 409 || f.Code != "outdated" || f.Op != "draftContract" || !strings.Contains(d.Words, "3.400,00") || !strings.Contains(d.Says.In("en"), "out of date") {
		t.Errorf("a draft with a pay nobody agreed on: %d %s, read as %q", n, b, d.Says.In("en"))
	}
	z.hanna.Must("draftContract", m{"person": ben, "kind": "change"}, &d)
	z.hanna.Must("sendPaper", m{"id": d.ID}, nil)
	if !strings.Contains(d.Words, "3.300,00") {
		t.Errorf("written anew it says %s", d.Words)
	}

	// A reference goes out only once somebody wrote what he did, and the card says that a mail is not enough.
	z.hanna.Must("draftReference", m{"person": ben}, &d)
	if n, b := ai.Call("sendPaper", m{"id": d.ID}); n == 200 || no(b).Code != "gaps" || no(b).Op != "draftReference" || len(z.cards()) != 0 {
		t.Errorf("a reference with nothing in it: %d %s", n, b)
	}
	// Who leads him is asked, answers, and the one who asked hears of it.
	lea, hanna := len(z.sent("lea@firm.test")), len(z.sent("hanna@firm.test"))
	ai.Must("draftReference", m{"person": ben, "ask": true}, &d)
	if !strings.HasSuffix(d.Page, "/papers/"+d.ID) || !strings.HasPrefix(d.PDF, "http") || !strings.HasSuffix(d.PDF, d.ID+".pdf") {
		t.Errorf("no address to read and print it: %q %q", d.Page, d.PDF)
	}
	var today hr.Today
	z.lea.Must("getToday", nil, &today)
	for _, w := range today.Waits {
		if w.Do != nil && w.Do.Asks == "said" {
			z.lea.Must("tickStep", m{"id": w.ID, "said": "He baked well."}, nil)
		}
	}
	z.hanna.Must("getPaper", m{"id": d.ID}, &d)
	if a, b := len(z.sent("lea@firm.test"))-lea, len(z.sent("hanna@firm.test"))-hanna; a != 1 || b != 1 || strings.Count(d.Words, "He baked well.") != 2 {
		t.Errorf("%d mails to Lea, %d to Hanna, the draft says %s", a, b, d.Words)
	}
	z.hanna.Must("keepPaper", m{"id": d.ID, "words": "He baked well."}, nil)
	ai.Must("sendPaper", m{"id": d.ID}, nil)
	z.hanna.Must("readCard", m{"id": z.cards()[0].ID}, &card)
	if !strings.Contains(card.Text, "print it and sign it by hand") || !strings.Contains(card.Text, "He baked well.") {
		t.Errorf("the card for a reference: %s", card.Text)
	}
}

// Whatever somebody's assistant asks for or does, no whole account, tax or social security number comes back.
func TestNoWholeNumberForAnAssistant(t *testing.T) {
	z := fullHouse(t)
	ai := z.Assistant("hanna")
	var f hr.File
	ai.Must("endJob", m{"person": z.id["ben"], "last": "2026-04-30"}, &f)
	if f.PayFacts == nil || f.PayFacts.IBAN != "…3000" || f.PayFacts.TaxID != "…8901" || f.PayFacts.SocialNo != "…W001" {
		t.Errorf("endJob answers %+v", f.PayFacts)
	}
	for _, o := range z.Kit.R.All() {
		in := z.in[o.Name]
		if in == nil {
			in = m{}
		}
		_, b := ai.Call(o.Name, in)
		for _, x := range secrets[:3] {
			if strings.Contains(string(b), x.mark) {
				t.Errorf("%s gives an assistant the whole %s: %.200s", o.Name, x.name, b)
			}
		}
	}
}

// A yes is for what the card said. Once the address on it is another one, a new card has its place, an undo included,
// and with no address left there is nothing to say yes to.
func TestACardNamesWhereItGoes(t *testing.T) {
	z := newHouse(t).withJob()
	z.post(t)
	ai, ben := z.Assistant("hanna"), z.id["ben"]
	titles := func() string {
		l := []string{}
		for _, c := range z.cards() {
			l = append(l, c.Title)
		}
		slices.Sort(l)
		return strings.Join(l, " | ")
	}
	z.hanna.Must("namePayroll", m{"mail": "pay@office.test"}, nil)
	ai.Must("handOverMonth", m{"month": "2026-02"}, nil)
	ai.Must("tellPayroll", m{"person": ben}, nil)
	old := z.cards()
	z.hanna.Must("namePayroll", m{"mail": "new@office.test"}, nil)
	if got := titles(); got != "Hand over the month February 2026 to new@office.test | Write to the payroll office about Ben Berg, at new@office.test" || !strings.Contains(z.cards()[0].Why, "it was pay@office.test") {
		t.Errorf("the cards say %s", got)
	}
	for _, c := range old {
		if n, b := z.hanna.Call("acceptProposal", m{"id": c.ID}); n != 409 || no(b).Code != "newer" || !strings.Contains(string(b), "new@office.test") {
			t.Errorf("a yes to the old address: %d %s", n, b)
		}
	}
	z.hanna.Must("undo", m{"act": z.last("namePayroll")}, nil)
	if got := titles(); got != "Hand over the month February 2026 to pay@office.test | Write to the payroll office about Ben Berg, at pay@office.test" {
		t.Errorf("after an undo they say %s", got)
	}
	z.hanna.Must("namePayroll", m{"mail": ""}, nil)
	ai.Must("handOverMonth", m{"month": "2026-02"}, nil)
	if got := titles(); got != "Close the month February 2026" {
		t.Errorf("with nobody to send it to: %s", got)
	}
	z.hanna.Must("namePayroll", m{"mail": "pay@office.test"}, nil)
	if got := titles(); got != "" || len(z.sent("pay@office.test"))+len(z.sent("new@office.test")) != 0 {
		t.Errorf("a yes to closing it would mail all pay now: %s", got)
	}

	nora := z.hire("Nora New", "nora@home.test")
	ai.Must("openAccount", m{"person": nora}, nil)
	var d hr.Paper
	z.hanna.Must("keepRules", m{"company": "Firm", "street": "Main 1", "town": "10115 Berlin"}, nil)
	z.hanna.Must("changePerson", m{"id": nora, "street": "Way 1", "town": "10115 Berlin", "title": "Baker"}, nil)
	z.hanna.Must("draftContract", m{"person": nora}, &d)
	ai.Must("sendPaper", m{"id": d.ID}, nil)
	ai.Must("mailApplicant", m{"id": z.applicant, "subject": "Hello", "words": "Come by."}, nil)
	z.hanna.Must("changePerson", m{"id": nora, "ownMail": "nora@new.test"}, nil)
	if got := titles(); strings.Contains(got, "nora@home.test") || strings.Count(got, "nora@new.test") != 2 {
		t.Errorf("Nora has another address, the cards say %s", got)
	}
}

// A new first day takes everything along that hangs on it, and the answer says who still has the old one.
func TestAFirstDayMoves(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	z.hanna.Must("keepRules", m{"company": "Firm", "street": "Main 1", "town": "10115 Berlin", "adviser": "pay@office.test"}, nil)
	ai := z.Assistant("hanna")
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": "Samira Said", "title": "Baker", "start": "2026-04-01", "hours": 38, "days": 5, "pay": 315000, "kind": "fixed", "until": "2027-12-31", "street": "Way 1", "town": "10115 Berlin", "ownMail": "samira@home.test"}, &f)
	id := f.Person.ID
	if f.Leave.Says.In("en") == "" || !strings.Contains(inJSON(f.Leave), "9 of 12 months") {
		t.Errorf("%v days in the first year and not why: %s", f.Leave.Days, inJSON(f.Leave))
	}
	if f.Terms[0].TrialTo != date("2026-08-31") {
		t.Fatalf("the trial runs to %s", f.Terms[0].TrialTo)
	}
	z.hanna.Must("setTerms", m{"person": id, "since": "2026-04-01", "trialTo": "2026-06-30"}, nil)
	var d hr.Paper
	z.hanna.Must("draftContract", m{"person": id}, &d)
	z.hanna.Must("tellPayroll", m{"person": id}, nil)
	if l := z.sent("pay@office.test"); len(l) != 1 || !strings.Contains(l[0].Subject, "Anmeldung: Samira") || !strings.Contains(l[0].Text, "Es fehlt noch: der Geburtstag, die Bankverbindung") {
		t.Errorf("a fixed term is registered with %+v", l)
	}
	ai.Must("sendPaper", m{"id": d.ID}, nil)

	step := func(key string) hr.Step {
		z.hanna.Must("getPerson", m{"person": id}, &f)
		for _, s := range f.Steps {
			if s.Key == key {
				return s
			}
		}
		return hr.Step{}
	}
	var x struct{ Says string }
	ai.Must("changePerson", m{"id": id, "start": "2026-04-15"}, &x)
	for _, w := range []string{"now 15 April 2026", "trial period now runs to 14 July 2026", "the plan", "payroll office still knows it the old way", "the contract anew"} {
		if !strings.Contains(x.Says, w) {
			t.Errorf("%q is not in %q", w, x.Says)
		}
	}
	if s := step("trial"); s.Due != date("2026-06-14") || f.Terms[0].Since != date("2026-04-15") {
		t.Errorf("the talk before the end of the trial is on %s", s.Due)
	}
	if s := step("payroll"); s.Done != "" || s.Due != date(houseDay) {
		t.Errorf("the payroll office is not to be told again: %+v", s)
	}
	words := func() string { z.hanna.Must("getPaper", m{"id": d.ID}, &d); return d.Words }
	if w := words(); !strings.Contains(w, "beginnt am 15.04.2026") || !strings.Contains(w, "14.07.2026") || len(z.cards()) != 0 {
		t.Errorf("the draft keeps the old day, or a yes to it still waits (%d): %.600s", len(z.cards()), w)
	}
	z.hanna.Must("tellPayroll", m{"person": id}, nil)
	if l := z.sent("pay@office.test"); len(l) == 0 || !strings.Contains(l[len(l)-1].Subject, "neuer Stand") || !strings.Contains(l[len(l)-1].Text, "15.04.2026") {
		t.Errorf("the payroll office reads %+v", l)
	}
	// Other hours before the first day do the same. What somebody wrote by hand stays.
	z.hanna.Must("keepPaper", m{"id": d.ID, "words": words() + "\n\nHAND"}, nil)
	x.Says = ""
	ai.Must("setTerms", m{"person": id, "since": "2026-04-15", "hours": 32}, &x)
	if w := words(); !strings.Contains(w, "HAND") || !strings.Contains(x.Says, "by hand") || step("payroll").Done != "" {
		t.Errorf("%q, %.200s", x.Says, w)
	}
	x.Says = ""
	ai.Must("changePerson", m{"id": id, "phone": "030 1"}, &x)
	if x.Says != "" {
		t.Errorf("a phone number says %q", x.Says)
	}

	// The same with a last day.
	ben := z.id["ben"]
	z.hanna.Must("endJob", m{"person": ben, "last": "2026-04-30"}, nil)
	z.hanna.Must("tellPayroll", m{"person": ben}, nil)
	ai.Must("endJob", m{"person": ben, "last": "2026-05-31"}, &x)
	if !strings.Contains(x.Says, "payroll office") {
		t.Errorf("the payroll office has the old last day, and the answer says %q", x.Says)
	}
}
