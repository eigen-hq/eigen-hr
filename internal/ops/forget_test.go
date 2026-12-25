package ops

import (
	"context"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// Somebody who left asks to be deleted: what nobody needs is gone from everywhere, also from the talks and the
// history, what the law asks for stays, and they hear both.
func TestForgottenOnRequest(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": "Zora Zenith", "ownMail": "zora.zenith@home.test", "start": "2026-03-12", "hours": 40, "days": 5, "pay": 300000}, &f)
	id := f.Person.ID
	z.hanna.Must("changePerson", m{"id": id, "street": "Zenithway 9", "town": "10115 Berlin", "phone": "030 987654"}, nil)
	file := z.hanna.Upload("warning.txt", []byte("ZENITH-WARNING"))
	z.hanna.Must("keepPaper", m{"person": id, "kind": "other", "title": "Zenith warning", "file": file}, nil)
	contract := z.hanna.Upload("contract.txt", []byte("ZENITH-CONTRACT"))
	z.hanna.Must("keepPaper", m{"person": id, "kind": "contract", "title": "Contract", "file": contract}, nil)
	z.hanna.Must("saySick", m{"person": id, "first": "2026-03-12", "last": "2026-03-13"}, nil)
	if n, b := z.hanna.Call("forgetPerson", m{"person": id}); n != 409 {
		t.Fatalf("somebody who works here: %d %s", n, b)
	}
	z.hanna.Must("endJob", m{"person": id, "last": "2026-04-30"}, nil)
	z.h.Clock = at("2026-05-02")
	for _, c := range []string{"lookAtForgetting", "forgetPerson"} {
		if n, _ := z.lea.Call(c, m{"person": id}); n != 403 {
			t.Errorf("a lead calls %s: %d", c, n)
		}
	}
	// Her assistant says what would go; the deed waits for a yes.
	ai := z.Assistant("hanna")
	type part struct{ What, Why, Until string }
	var look, out struct {
		Goes, Stays []part
		Loose       []hr.LooseOne
		Mail        string
	}
	ai.Must("lookAtForgetting", m{"person": id}, &look)
	if len(look.Loose) != 1 || len(look.Stays) != 2 || look.Mail != "zora.zenith@home.test" {
		t.Errorf("%+v", look)
	}
	ai.Must("forgetPerson", m{"person": id, "tell": true}, nil)
	if len(z.found("ZENITH-WARNING")) == 0 {
		t.Fatal("an assistant deleted it without a yes")
	}
	z.hanna.Must("forgetPerson", m{"person": id, "tell": true}, &out)
	for _, x := range append(out.Goes, out.Stays...) {
		if x.What == "" || (x.Why == "") != (x.Until == "") || strings.Contains(x.What+x.Why, "\x00") {
			t.Errorf("%+v", x)
		}
	}
	told := z.sent("zora.zenith@home.test")
	if len(told) == 0 || !strings.Contains(told[len(told)-1].Text, "§ 41 EStG") && !strings.Contains(told[len(told)-1].Text, "section 41 EStG") {
		t.Errorf("she hears nothing of it: %+v", told)
	}
	if _, _, err := z.Kit.DB.Exec(context.Background(), `DELETE FROM kit_job WHERE kind='mail'`); err != nil { // it is out
		t.Fatal(err)
	}
	for _, mark := range []string{"zora.zenith@home.test", "Zenithway 9", "030 987654", "ZENITH-WARNING", "Zenith warning"} {
		if l := z.found(mark); len(l) > 0 {
			t.Errorf("%s is still in %s", mark, strings.Join(l, ", "))
		}
	}
	if len(z.found("ZENITH-CONTRACT")) == 0 || z.count(`SELECT count(*) FROM terms WHERE person=? AND pay>0`, id) == 0 {
		t.Error("what the law asks for is gone too")
	}
}

// Pay, papers and sickness leave a trace when who looks after people opens them, and the person reads it.
func TestLooksAreWrittenDown(t *testing.T) {
	z := newHouse(t)
	ben := z.id["ben"]
	file := z.hanna.Upload("w.txt", []byte("warning"))
	var p hr.Paper
	z.hanna.Must("keepPaper", m{"person": ben, "kind": "other", "title": "Warning", "file": file}, &p)
	z.Assistant("hanna").Must("getPerson", m{"person": ben}, nil)
	z.hanna.Get("/api/files/" + p.File)
	z.lea.Must("getPerson", m{"person": ben}, nil)
	z.ben.Must("getPerson", m{}, nil)
	var own, all struct {
		Looks []struct {
			By   string
			What []string
		}
	}
	z.ben.Must("listLooks", m{}, &own)
	z.hanna.Must("listLooks", m{"person": ben}, &all)
	if len(own.Looks) != 1 || len(own.Looks[0].What) != 2 || own.Looks[0].By != "" || len(all.Looks) != 1 || !strings.Contains(all.Looks[0].By, "Hanna") {
		t.Errorf("%+v, %+v", own, all)
	}
	if n, _ := z.lea.Call("listLooks", m{"person": ben}); n != 403 {
		t.Errorf("a lead reads who looked: %d", n)
	}
}

// The agent reads out what it is handed: only what whoever talks to it may open.
func TestTheAgentReadsNoFileOfOthers(t *testing.T) {
	z := newHouse(t).withJob()
	id := z.hanna.Upload("warning-ben.txt", []byte("BENS-SECOND-WARNING"))
	z.hanna.Must("keepPaper", m{"person": z.id["ben"], "kind": "other", "title": "Warning", "file": id, "hidden": true}, nil)
	fresh := z.hanna.Upload("draft.txt", []byte("NOT-FILED-YET"))
	for _, f := range []int64{id, z.cv, fresh} {
		if n, _ := z.eve.Call("say", m{"text": "What does it say?", "files": []int64{f}}); n != 404 {
			t.Errorf("Eve hands the agent file %d of others: %d", f, n)
		}
		if n, _ := z.eve.Call("sayLater", m{"text": "What does it say?", "files": []int64{f}}); n != 404 {
			t.Errorf("Eve hands it over later: %d", n)
		}
		if n, _ := z.jo.Call("addApplicant", m{"job": z.job, "name": "Nobody", "files": []m{{"id": f, "name": "x"}}}); f != z.cv && n == 200 {
			t.Errorf("Jo puts file %d into an application", f)
		}
	}
	mine := z.eve.Upload("mine.txt", []byte("EVES-OWN"))
	z.eve.Must("say", m{"text": "What does it say?", "files": []int64{mine}}, nil)
}

// The password of a new account shows on the page only, never to an AI, and is kept nowhere.
func TestFirstPasswordStaysOnThePage(t *testing.T) {
	z := newHouse(t)
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": "Nora New", "start": "2026-04-01", "hours": 40, "days": 5}, &f)
	z.h.platform = func(_ context.Context, _, _ string, _, out any) error {
		if x, ok := out.(*invited); ok {
			*x = invited{Password: "ONE-TIME-PW"}
		}
		return nil
	}
	ai := z.Assistant("hanna")
	ai.Must("openAccount", m{"person": f.Person.ID}, nil)
	card := z.cards()[0]
	if n, b := ai.Call("acceptProposal", m{"id": card.ID, "title": card.Title}); n != 200 || strings.Contains(string(b), "ONE-TIME-PW") {
		t.Errorf("an assistant reads the first password, or cannot pass on the yes: %d %s", n, b)
	}
	if l := z.found("ONE-TIME-PW"); len(l) > 0 {
		t.Errorf("it is kept in %v", l)
	}
	var on opened
	z.hanna.Must("openAccount", m{"person": f.Person.ID}, &on)
	if on.Password != "ONE-TIME-PW" {
		t.Errorf("Hanna cannot hand it over: %+v", on)
	}
}
