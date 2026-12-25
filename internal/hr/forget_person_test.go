package hr

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Every table about a person is a part of the file, so it goes with it.
func TestEveryTableIsPartOfAFile(t *testing.T) {
	o := newOffice(t)
	have := map[string]int{}
	for _, l := range lots {
		for _, x := range l.tables {
			have[x]++
		}
		if (l.to != nil) != (l.why.DE != "") {
			t.Errorf("%s stays without a reason, or goes at once with one", l.DE)
		}
	}
	all := must(list(o.app(), text, `SELECT m.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c ON c.name = 'person' WHERE m.type = 'table'`))(t)
	for _, x := range all {
		if have[x] != 1 && x != "applicants" { // an application has a time of its own
			t.Errorf("%s is in %d parts of a file, not in one", x, have[x])
		}
	}
}

func TestForgetPerson(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	mia := o.id["mia"]
	if _, _, err := o.as("lena").Forget(mia, nil, true); code(err) != "not-yours" {
		t.Errorf("a lead deletes a file: %v", err)
	}
	must(hr.ChangePerson(Change{ID: mia, Phone: ptr("030 1"), Street: ptr("Weg 1"), OwnMail: ptr("mia@home.test")}))(t)
	must(hr.KeepPaper(Paper{Person: mia, Kind: "contract", Title: "Vertrag", File: "1"}))(t)
	must(hr.KeepPaper(Paper{Person: mia, Kind: "other", Title: "Abmahnung", File: "2"}))(t)
	kept := must(hr.KeepPaper(Paper{Person: mia, Kind: "letter", Title: "Streit", File: "3"}))(t)
	must(o.as("mia").TellDay(Tell{Day: day("2027-01-13"), Work: []law.Stretch{{From: 480, To: 960}}}))(t)
	must(o.as("mia").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Note: "Hochzeit meiner Schwester"}))(t)
	must(0, hr.exec(`INSERT INTO payslips (id, month, run, person, guess, file, pages, sums, came, given) VALUES ('y1', '2027-03-01', '2027-03-01', ?, '', '9', 1, '[]', '', '2027-04-01')`, mia))(t)
	must(0, hr.exec(`UPDATE people SET sub = '' WHERE id = ?`, mia))(t)
	if _, _, err := hr.Forget(mia, nil, true); code(err) != "still-here" {
		t.Errorf("somebody who works here is deleted: %v", err)
	}
	must(hr.End(Leaving{Person: mia, Last: day("2027-03-31")}))(t)
	o.at = day("2027-04-12").Time().Add(9 * time.Hour)
	hr = o.as("rita")
	f, _, err := hr.Forget(mia, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if p := must(hr.person(mia))(t); p.Phone == "" || p.OwnMail == "" {
		t.Error("looking at it changed something")
	}
	if len(f.Loose) != 2 || len(f.First) == 0 || f.Mail != "mia@home.test" {
		t.Errorf("%+v", f)
	}
	until := map[string]string{}
	for _, x := range f.Stays {
		until[x.What.EN] = x.Until.String()
	}
	if len(until) != 4 || until["Name and payslips"] != "2035-12-31" || until["Working time"] != "2029-12-31" || until["Contracts, references, proofs and briefings"] != "2030-12-31" || until[payLot.EN] != "2033-12-31" {
		t.Errorf("stays: %v", until)
	}
	f, g, err := hr.Forget(mia, []string{kept.ID, "x') OR 1=1 --"}, true)
	if err != nil {
		t.Fatal(err)
	}
	o.drop(t, g)
	if !slices.Equal(g.Files, []string{"2"}) || len(g.Words) != 0 {
		t.Errorf("files %v, words %v", g.Files, g.Words)
	}
	if p := must(hr.person(mia))(t); p.Phone+p.OwnMail+p.Street+p.Lead != "" || p.Name == "" || p.Start.IsZero() {
		t.Errorf("%+v", p)
	}
	left := must(list(o.app(), text, `SELECT title FROM papers WHERE person = ? ORDER BY title`, mia))(t)
	if !slices.Equal(left, []string{"Streit", "Vertrag"}) {
		t.Errorf("papers %v", left)
	}
	for table, want := range map[string]int{"steps": 0, "days": 1, "absences": 1, "terms": 1} {
		if n, _, _ := one(o.app(), count, `SELECT count(*) FROM `+table+` WHERE person = ?`, mia); n != want {
			t.Errorf("%s: %d, not %d", table, n, want)
		}
	}
	if _, body := f.Answer("Backhaus"); !strings.Contains(body.DE, "- Arbeitszeiten, bis 31.12.2029. Zwei Jahre verlangt") || !strings.Contains(body.EN, "until 31 December 2033") || strings.Contains(body.DE, "Streit") {
		t.Errorf("%s\n%s", body.DE, body.EN)
	}
	if _, _, err := hr.Forget(mia, []string{kept.ID}, true); code(err) != "all-gone" {
		t.Errorf("a second time: %v", err)
	}
	// The rest goes by the clock, as if nobody had asked.
	there := func() (n [3]int) {
		for i, x := range []string{"terms WHERE person", "payslips WHERE person", "people WHERE id"} {
			n[i], _, _ = one(o.app(), count, `SELECT count(*) FROM `+x+` = ?`, mia)
		}
		return n
	}
	o.at = day("2034-01-02").Time().Add(9 * time.Hour)
	o.drop(t, must(o.app().Due())(t))
	if n := there(); n != [3]int{0, 1, 1} { // a payslip stays for eight years, with the name on it
		t.Errorf("terms, payslips, name after six years: %v", n)
	}
	o.at = day("2036-01-02").Time().Add(9 * time.Hour)
	g = must(o.app().Due())(t)
	o.drop(t, g)
	if n := there(); n != [3]int{} || !slices.Contains(g.Words, "mia") || !slices.Contains(g.Files, "9") {
		t.Errorf("still there: %v, words %v, files %v", n, g.Words, g.Files)
	}

	// Entered by mistake: nothing rests on it, so all of it goes.
	o.at = day("2027-04-12").Time().Add(9 * time.Hour)
	hr = o.as("rita")
	x := must(hr.Hire(Hire{Name: "Doppelt Eingetragen", Start: day("2027-04-01"), NewTerms: NewTerms{Hours: 40, Days: 5, Pay: ptr(int64(300000))}}))(t)
	f, g, err = hr.Forget(x.Person.ID, nil, true)
	if err != nil || len(f.Stays) != 0 {
		t.Fatalf("%+v, %v", f, err)
	}
	o.drop(t, g)
	if _, ok, _ := one(o.app(), scanPerson, `SELECT `+personCols+` FROM people WHERE id = ?`, x.Person.ID); ok {
		t.Error("the entry is still there")
	}

	// Who a lead wanted hired goes eight months after the last answer, with every word about them; what waits stays.
	if err := o.app().exec(`INSERT INTO proposal (kind, ref, state, decided_at, input) VALUES
		('wanted', 'wanted/a', 'gone', '2027-04-12T09:00:00Z', '{"name":"Lina Roth","ownMail":"lina@home.test"}'), ('wanted', 'wanted/a', 'no', '2027-06-12T09:00:00Z', '{"name":"Lina Roth","ownMail":"lina@home.test"}'),
		('wanted', 'wanted/b', 'no', '2027-04-12T09:00:00Z', '{"name":"Otto Ott"}'), ('wanted', 'wanted/b', 'open', '', '{"name":"Otto Ott"}')`); err != nil {
		t.Fatal(err)
	}
	if g = must(o.on("2028-02-12").app().Due())(t); len(g.Rows["proposal"]) != 0 {
		t.Errorf("too early: %v", g.Rows)
	}
	if g = must(o.on("2028-02-13").app().Due())(t); len(g.Rows["proposal"]) != 2 || !slices.Contains(g.Words, "Lina Roth") || !slices.Contains(g.Words, "lina@home.test") || slices.Contains(g.Words, "Otto Ott") {
		t.Errorf("the wish: %v, words %v", g.Rows["proposal"], g.Words)
	}
}

func TestForgetPaper(t *testing.T) {
	o := newOffice(t)
	hr := o.as("rita")
	contract := must(hr.KeepPaper(Paper{Person: o.id["mia"], Kind: "contract", Title: "Vertrag", File: "1"}))(t)
	warning := must(hr.KeepPaper(Paper{Person: o.id["mia"], Kind: "other", Title: "Abmahnung", File: "2", Seen: true}))(t)
	if _, _, err := hr.ForgetPaper(contract.ID); err == nil {
		t.Error("the contract goes while she works here")
	}
	if _, _, err := o.as("mia").ForgetPaper(warning.ID); err == nil {
		t.Error("she deletes her own warning")
	}
	_, g, err := hr.ForgetPaper(warning.ID)
	if err != nil || len(g.Rows["papers"]) != 1 || !slices.Equal(g.Files, []string{"2"}) || !slices.Contains(g.Refs, "paper/"+warning.ID) {
		t.Errorf("%+v, %v", g, err)
	}
}

func TestLooks(t *testing.T) {
	o := newOffice(t)
	hr, mia := o.as("rita"), o.id["mia"]
	for _, x := range []struct {
		who, whose string
		want       bool
	}{{"rita", mia, true}, {"rita", o.id["rita"], false}, {"lena", mia, false}, {"mia", mia, false}} {
		if got := must(o.as(x.who).NewLook(x.whose, "file"))(t); got != x.want {
			t.Errorf("%s looks at %s: %v", x.who, x.whose, got)
		}
	}
	must(0, hr.Looked(mia, "file"))(t)
	must(0, hr.Looked(mia, "paper"))(t)
	if must(hr.NewLook(mia, "file"))(t) {
		t.Error("the same day counts twice")
	}
	own, all := must(o.as("mia").Looks("me"))(t), must(hr.Looks(mia))(t)
	if len(own) != 1 || len(own[0].What) != 2 || own[0].By != "" || len(all) != 1 || all[0].By == "" {
		t.Errorf("%+v, %+v", own, all)
	}
	if _, err := o.as("lena").Looks(mia); err == nil {
		t.Error("a lead reads who looked into the file")
	}
	o.at = o.at.AddDate(1, 0, 1)
	must(o.app().Due())(t)
	if l := must(o.as("mia").Looks("me"))(t); len(l) != 0 {
		t.Errorf("after a year: %+v", l)
	}
}
