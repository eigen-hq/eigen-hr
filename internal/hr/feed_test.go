package hr

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func said(f Feed) (out []string) {
	for _, e := range f.Events {
		at := e.First.String() + " " + e.Last.String()
		if !e.From.IsZero() {
			at = e.From.UTC().Format("2006-01-02T15:04") + " " + e.To.UTC().Format("15:04")
		}
		out = append(out, at+" "+e.Title.DE)
	}
	return out
}

// The address tells when somebody works and is off, never why, and it is
// silent about everything that is private, also for a lead.
func TestFeed(t *testing.T) {
	o := newOffice(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	o.bakes(t)
	lena, tom, mia, rita := o.as("lena"), o.as("tom"), o.as("mia"), o.as("rita")
	must(lena.KeepNeed("", must(lena.Need(""))(t).Needs))(t)
	token := must(tom.CalendarLink(false))(t)
	nobody := o.as("")
	nobody.By, nobody.In = Actor{}, berlin
	if f := must(nobody.Feed(token))(t); len(f.Events) != 0 {
		t.Errorf("a plan nobody was sent: %v", said(f))
	}
	if _, _, err := lena.PublishPlan("", day("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	must(rita.AskLeave(Ask{Person: o.id["tom"], Kind: "special", First: day("2027-02-01"), Last: day("2027-02-02"), Note: "WEDDING"}))(t)
	must(rita.AskLeave(Ask{Person: o.id["tom"], Kind: "leave", First: day("2027-03-01"), Half: true, Part: "morning"}))(t)
	f := must(nobody.Feed(token))(t)
	want := []string{"2027-01-18T03:00 11:30 Schicht Backstube", "2027-01-19T03:00 11:30 Schicht Backstube", "2027-01-20T03:00 11:30 Schicht Backstube", "2027-01-21T03:00 11:30 Schicht Backstube", "2027-01-22T03:00 11:30 Schicht Backstube",
		"2027-02-01 2027-02-02 Frei", "2027-03-01 2027-03-01 Vormittag frei"}
	if !slices.Equal(said(f), want) {
		t.Errorf("Tom's phone: %q", said(f))
	}
	for _, e := range f.Events {
		if strings.Contains(e.Title.DE+e.More.DE, "WEDDING") || e.More.DE != "" && e.More.DE != "30 Minuten Pause" {
			t.Errorf("says why: %+v", e)
		}
	}
	// Ill: the shifts are gone and nothing stands in their place.
	must(tom.SaySick(Sick{First: day("2027-01-13"), Last: day("2027-01-19")}))(t)
	if f = must(nobody.Feed(token))(t); !slices.Equal(said(f), want[2:]) {
		t.Errorf("while ill: %q", said(f))
	}

	// The lead's own calendar with the team: first names and agreed days only.
	boss := must(lena.CalendarLink(true))(t)
	must(mia.AskLeave(Ask{Kind: "leave", First: day("2027-02-08"), Last: day("2027-02-12")}))(t)
	must(mia.TellChild(TellChild{Role: "mother", Due: day("2027-03-26")}))(t)
	lead := func() (l []string) {
		for _, e := range must(nobody.Feed(boss))(t).Events {
			if strings.HasPrefix(e.ID, "team-") {
				l = append(l, e.First.String()+" "+e.Last.String()+" "+e.Title.DE)
			}
		}
		return l
	}
	if l := lead(); !slices.Equal(l, []string{"2027-02-01 2027-02-02 tom: Frei", "2027-02-08 2027-02-12 mia: Frei", "2027-03-01 2027-03-01 tom: Vormittag frei"}) {
		t.Errorf("Lena's team: %q", l)
	}
	if c := must(tom.KeepCalendar(false, ptr(true)))(t); c.Leads || !c.Team {
		t.Errorf("Tom leads nobody: %+v", c)
	}
	if f = must(nobody.Feed(token))(t); len(f.Events) != len(want)-2 {
		t.Errorf("Tom gets the team: %q", said(f))
	}
	must(lena.KeepCalendar(false, ptr(false)))(t)
	if l := lead(); len(l) != 0 {
		t.Errorf("without the team: %q", l)
	}

	// A new address, switching it off, a closed account and the last day end it.
	next := must(tom.CalendarLink(false))(t)
	if _, err := nobody.Feed(token); code(err) != "no-calendar" {
		t.Errorf("the old address: %v", err)
	}
	must(tom.KeepCalendar(true, nil))(t)
	if _, err := nobody.Feed(next); code(err) != "no-calendar" {
		t.Errorf("switched off: %v", err)
	}
	next = must(tom.CalendarLink(false))(t)
	must(rita.KeepAccount(Account{Sub: "s-tom", Username: "tom", Name: "tom", Mail: "tom@krume.test"}))(t)
	if _, err := nobody.Feed(next); code(err) != "no-calendar" {
		t.Errorf("without an account: %v", err)
	}
	must(rita.KeepAccount(Account{Sub: "s-tom", Username: "tom", Name: "tom", Mail: "tom@krume.test", Active: true}))(t)
	must(0, nobody.exec(`UPDATE people SET end = '2027-01-14' WHERE id = ?`, o.id["tom"]))(t)
	must(nobody.Feed(next))(t)
	o.at = o.at.AddDate(0, 0, 2)
	if _, err := o.as("").Feed(next); code(err) != "no-calendar" {
		t.Errorf("after the last day: %v", err)
	}
	must(o.as("").Due())(t)
	if n, _, _ := one(o.as(""), count, `SELECT count(*) FROM x_feeds WHERE person = ?`, o.id["tom"]); n != 0 {
		t.Error("the address of who left is still kept")
	}
}
