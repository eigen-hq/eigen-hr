package ops

import (
	"encoding/json"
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
	z.hanna.Must("draftContract", m{"person": ben}, &d)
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
	z.hanna.Must("draftContract", m{"person": ben}, &d)
	z.hanna.Must("sendPaper", m{"id": d.ID}, nil)
	z.ben.Must("agreePaper", m{"id": d.ID}, nil)
	for op, in := range map[string]m{"undo": {"act": z.last("setTerms")}, "withdrawPaper": {"id": d.ID}} {
		if n, b := z.hanna.Call(op, in); n != 409 || no(b).Op != "setTerms" {
			t.Errorf("%s of what holds for both: %d %s", op, n, b)
		}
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
