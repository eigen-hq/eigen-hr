package hr

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestAWholeList(t *testing.T) {
	o := newOffice(t) // 13 January 2027
	hr := o.as("rita")
	must(hr.KeepAccount(Account{Sub: "s-nele", Username: "nele", Name: "Nele Friedrich", Mail: "nele@krume.test", Active: true}))(t)
	in := []Entry{
		{Hire: Hire{Name: "nele friedrich", Start: day("2018-04-01"), Team: "Laden", NewTerms: NewTerms{Hours: 20, Days: 3, Pay: ptr(int64(150000))}}, Left: ptr(7.5), Overtime: ptr(-3.5), LeadName: "Björn Übel", Number: "77", IBAN: "DE02 1203 0000 0000 2020 51", Insurer: "AOK"},
		{Hire: Hire{Name: "Björn Übel", Start: day("2015-02-01"), OwnMail: "b@post.test"}, LeadName: "Nele Friedrich", End: day("2027-06-30"), IBAN: "DE99 1"},
		{Hire: Hire{Name: "Tom", Start: day("2000-01-01")}},
		{Hire: Hire{Name: "Old Hand", Start: day("2000-01-01")}, End: day("2020-01-01")},
		{Hire: Hire{Name: "Kim Klein", NewTerms: NewTerms{Hours: 10, Leave: ptr(3.0)}}},
	}
	notes := func(l []Entered) string {
		var b strings.Builder
		for _, x := range l {
			b.WriteString(x.Entry.Name + "[" + x.Skip)
			for _, n := range x.Notes {
				b.WriteString(" " + n.Field)
				if n.Stops {
					b.WriteString("!")
				}
			}
			b.WriteString("] ")
		}
		return b.String()
	}
	l := must(hr.LookAtEntries(in))(t)
	if got := notes(l); got != "nele friedrich[] Björn Übel[ hours iban] Tom[here] Old Hand[gone] Kim Klein[ start! days leave!] " {
		t.Fatal(got)
	}
	if !l[0].Account || l[1].Account || l[0].Entry.Person == "" {
		t.Fatalf("%+v", l[0])
	}
	if _, err := hr.Enter(in); err == nil {
		t.Fatal("a line without a first day went in")
	}
	got := must(hr.Enter(in[:4]))(t)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	nele := must(hr.File(got[0].ID))(t)
	if nele.Leave.Left != 7.5 || nele.Leave.Unsure || nele.Person.Number != "77" || nele.PayFacts.Insurer != "AOK" || nele.Person.Name != "nele friedrich" || nele.Person.Sub != "s-nele" {
		t.Errorf("%+v, %+v", nele.Leave, nele.Person)
	}
	bjoern := must(hr.File(got[1].ID))(t)
	if y := must(hr.LeaveOf(got[0].ID, 2026))(t); !y.Unsure || !strings.Contains(y.Says.DE, "steht hier nicht") {
		t.Errorf("the year before the app: %+v", y)
	}
	// Each leads the other in the list: one of the two stays open.
	if (nele.Person.Lead == bjoern.Person.ID) == (bjoern.Person.Lead == nele.Person.ID) {
		t.Errorf("leads: %q and %q", nele.Person.Lead, bjoern.Person.Lead)
	}
	if !bjoern.Leave.Unsure || bjoern.Person.End != day("2027-06-30") {
		t.Errorf("%+v", bjoern)
	}
	if s := must(hr.Days(nele.Person.ID, civil.Span{From: day("2027-01-13"), To: day("2027-01-13")}, nil))(t); s.Balance != -210 {
		t.Errorf("%d minutes on the account", s.Balance)
	}
	if u := must(hr.Unsure())(t); len(u) != 1 || u[0].Name != "Björn Übel" {
		t.Errorf("%+v", u)
	}
	// Nothing is made up: what nobody knows does not come along into the next year.
	o.at = time.Date(2028, 2, 1, 9, 0, 0, 0, time.UTC)
	if y := must(o.as("rita").leaveOf(must(o.as("rita").person(got[0].ID))(t), 2028))(t); y.Carried != 7.5 {
		t.Errorf("%+v", y)
	}
	if _, err := o.as("tom").Enter(in[:1]); err == nil {
		t.Error("Tom entered people")
	}
}

// The IT's account and the tax adviser's have no file, and nobody is asked for one twice.
func TestAnAccountFromOutside(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	it := must(hr.KeepAccount(Account{Sub: "s-it", Username: "admin", Name: "Admin", Active: true}))(t)
	o.id["admin"] = it.ID
	asked := func() *Act {
		for _, w := range must(hr.Today())(t).Waits {
			if w.ID == "setup-people" {
				return &w.Other[0]
			}
		}
		return nil
	}
	if a := asked(); a == nil || a.Op != "keepAside" || a.In["person"] != it.ID {
		t.Fatalf("not asked about: %+v", a)
	}
	seen := func(who string) string {
		for _, c := range must(o.as(who).People())(t) {
			if c.ID == it.ID {
				return c.Stage
			}
		}
		return ""
	}
	if seen("mia") != "new" {
		t.Error("nobody sees who is new")
	}
	must(hr.KeepAside(it.ID, true))(t)
	if a := asked(); a != nil {
		t.Errorf("asked again: %+v", a)
	}
	if a, b := seen("rita"), seen("mia"); a != "aside" || b != "" {
		t.Errorf("HR sees %q, a colleague %q", a, b)
	}
	// The account's news from the platform change nothing about it.
	must(hr.KeepAccount(Account{Sub: "s-it", Username: "admin", Name: "Admin", Mail: "it@krume.test", Active: true}))(t)
	if a := asked(); a != nil {
		t.Error("asked again after news from the platform")
	}
	if v := must(o.as("admin").Today())(t); v.New || !v.Aside || len(v.Waits) != 0 {
		t.Errorf("%+v", v)
	}
	if _, err := o.as("admin").AskLeave(Ask{Kind: "leave", First: day("2027-03-01")}); err == nil || !strings.Contains(err.Error(), "There is no file for you here.") {
		t.Errorf("leave without a job: %v", err)
	}
	if _, err := o.as("mia").KeepAside(it.ID, false); err == nil {
		t.Error("anybody decides who works here")
	}
	if _, err := hr.KeepAside(o.id["mia"], true); err == nil {
		t.Error("somebody with a file set aside")
	}
	// They work here after all.
	must(hr.Hire(Hire{Name: "Ada Admin", Start: day("2026-01-01"), NewTerms: NewTerms{Person: it.ID, Hours: 40, Days: 5}}))(t)
	if seen("mia") != "here" {
		t.Error("one of the people is not seen")
	}
}
