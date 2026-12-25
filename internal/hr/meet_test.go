package hr

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The rule for good times, on the days somebody is there.
func TestFindTimes(t *testing.T) {
	week := func(from, to int) (l []free) {
		for i := range 5 {
			l = append(l, free{day("2027-01-18").Add(i), from * 60, to * 60})
		}
		return l
	}
	never := func(slot) bool { return false }
	for _, c := range []struct {
		name    string
		days    []free
		minutes int
		part    string
		hit     func(slot) bool
		want    string
		more    int
	}{
		{"morning and afternoon in turn, each on its own day and at its own hour", week(9, 17), 60, "", never, "18 10:00, 19 14:00, 20 9:00, 21 15:00", 8},
		{"who begins at four has mornings only", week(8, 12), 60, "", never, "18 10:00, 19 9:00, 20 11:00, 21 9:30", 5},
		{"as the applicant asked", week(9, 17), 60, "afternoon", never, "18 14:00, 19 15:00, 20 16:00, 21 14:30", 5},
		{"two days have to do", week(9, 17)[:2], 60, "", never, "18 10:00, 18 15:00, 19 9:00, 19 14:00", 4},
		{"a trial day takes the morning", week(8, 17), 240, "", never, "18 8:00, 19 13:00, 20 8:30, 21 12:00", 4},
		{"around what is there already", week(9, 17), 60, "", func(s slot) bool { return s.day == day("2027-01-18") || s.from == 14*60 }, "19 10:00, 20 15:00, 21 9:00, 22 16:00", 8},
		{"longer than anyone is there", week(9, 12), 240, "", never, "", 0},
	} {
		out, more := findTimes(c.days, c.minutes, offers, c.part, c.hit)
		got := []string{}
		for i, s := range out {
			got = append(got, fmt.Sprint(s.day.Day(), " ", hhmm(s.from)))
			if s.from < 8*60 || s.from+c.minutes > c.days[0].to || c.hit(s) || i > 0 && s.day == out[i-1].day && s.from < out[i-1].from+c.minutes {
				t.Errorf("%s: %v does not fit", c.name, s)
			}
		}
		if g := strings.Join(got, ", "); g != c.want || len(more) != c.more {
			t.Errorf("%s: %s and %d more, not %s and %d", c.name, g, len(more), c.want, c.more)
		}
	}
}

func (o *office) apply(job, name string) string {
	o.t.Helper()
	return must(o.as("rita").Apply(Application{Job: job, Name: name, Mail: strings.ToLower(name) + "@post.test"}, false))(o.t).ID
}

// guest comes over the link in the mail.
func (o *office) guest(name string) *Do {
	d := o.as("")
	d.By = Actor{Name: name, Link: strings.ToLower(name) + "@post.test"}
	return d
}

func (o *office) wait(user, id string) (w Wait) {
	o.t.Helper()
	for _, w := range must(o.as(user).Waits())(o.t) {
		if w.Kind == "meet" && strings.HasPrefix(w.ID, id) {
			return w
		}
	}
	return w
}

func TestMeet(t *testing.T) {
	o := newOffice(t) // Wednesday, 13 January 2027, at ten
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	as := func(user string) *Do { d := o.as(user); d.In = berlin; return d }
	guest := func(name string) *Do { d := o.guest(name); d.In = berlin; return d }
	s := must(as("rita").Settings())(t)
	s.Street, s.Town = "Beispielweg 12", "10999 Berlin"
	must(as("rita").KeepSettings(s))(t)
	job := must(as("rita").KeepJob(Job{Title: "Bäcker (m/w/d)", Words: "x", Lead: o.id["lena"], Needs: []string{"Früh aufstehen"}}))(t).ID
	kim, ina := o.apply(job, "Kim"), o.apply(job, "Ina")

	// Lena is away on Friday, wants Monday off, and the company gives Tuesday.
	must(as("lena").AskLeave(Ask{Kind: "leave", First: day("2027-01-15")}))(t)
	must(0, o.as("lena").exec(`UPDATE absences SET state = 'yes'`))(t)
	must(as("lena").AskLeave(Ask{Kind: "leave", First: day("2027-01-18")}))(t)
	must(0, o.as("lena").exec(`UPDATE absences SET state = 'asked' WHERE first = '2027-01-18'`))(t)
	must(0, as("rita").KeepFreeDay(FreeDay{Day: day("2027-01-19"), Name: "Fest", Share: 1}))(t)
	look := must(as("lena").LookMeet(MeetAsk{ID: kim}))(t)
	if want := "2027-01-14T10:00:00Z 2027-01-20T13:00:00Z 2027-01-21T09:00:00Z 2027-01-22T14:00:00Z"; strings.Join(look.Times, " ") != want || look.Place != "Beispielweg 12, 10999 Berlin" || look.Minutes != 60 {
		t.Fatalf("%+v, not %s", look, want)
	}
	if _, err := as("tom").LookMeet(MeetAsk{ID: kim}); code(err) != "not-yours" {
		t.Errorf("Tom looks for times: %v", err)
	}
	if _, err := as("lena").LookMeet(MeetAsk{ID: kim, With: o.id["tom"]}); code(err) != "who-meets" {
		t.Errorf("for Tom: %v", err)
	}
	if x := must(as("rita").LookMeet(MeetAsk{ID: kim, Kind: "trial", With: o.id["rita"]}))(t); x.Note == nil || x.Minutes != 240 || x.With != o.id["rita"] {
		t.Errorf("a trial day with Rita: %+v", x)
	}

	offer := func(id string, times ...string) error {
		_, _, err := as("lena").OfferMeet(Offer{MeetAsk: MeetAsk{ID: id}, Times: times})
		return err
	}
	for _, c := range []struct{ code, at string }{
		{"too-soon", "2027-01-13T15:00:00Z"}, {"away", "2027-01-15T09:00:00Z"}, {"when", "Montag"}, {"too-late", "2028-01-13T09:00:00Z"},
	} {
		if err := offer(kim, c.at); code(err) != c.code {
			t.Errorf("%s: %v", c.at, err)
		}
	}
	if err := offer(kim); err != nil {
		t.Fatal(err)
	}
	// Ina is offered other times as long as there are some; the same ones when Lena says so.
	if x := must(as("lena").LookMeet(MeetAsk{ID: ina}))(t); strings.Contains(strings.Join(x.Times, " "), "T09:00") {
		t.Errorf("offered twice: %v", x.Times)
	}
	one, two := look.Times[2], look.Times[3]
	if err := offer(ina, one, two); err != nil {
		t.Fatal(err)
	}

	// Nobody but who has the link picks, and only what was offered.
	if _, _, err := guest("Ina").PickMeet(kim, one, ""); code(err) != "no-link" {
		t.Errorf("Ina picks for Kim: %v", err)
	}
	if _, _, err := guest("Kim").PickMeet(kim, "2027-01-25T09:00:00Z", ""); code(err) != "taken" {
		t.Errorf("a time nobody offered: %v", err)
	}
	g, how, err := guest("Kim").PickMeet(kim, one, "")
	if err != nil || how != "set" || g.Meet.State != "set" {
		t.Fatalf("Kim picks: %+v %v", g.Meet, err)
	}
	if _, _, err := guest("Ina").PickMeet(ina, one, ""); code(err) != "taken" {
		t.Errorf("two at once: %v", err)
	}
	if g := must(guest("Ina").Guest(ina))(t); len(g.Meet.Still) != 1 || g.Meet.Still[0] != two {
		t.Errorf("what is left for Ina: %v", g.Meet.Still)
	}
	if err := o.as("").exec(`UPDATE meets SET state = 'set', at = ? WHERE applicant = ?`, one, ina); err == nil {
		t.Error("the table takes two at once")
	}
	if a := must(as("lena").Applicant(kim))(t); a.Stage != "talk" || a.TalkAt != one || a.Meet.Name != "lena" {
		t.Errorf("Kim's application: %+v", a)
	}
	if n := must(as("lena").did())(t); len(n) == 0 || n[0].Words.DE != "Kim kommt am 21.1. um 10:00" {
		t.Errorf("Lena hears of it: %+v", n)
	}
	if _, err := as("lena").MoveApplicant(Move{ID: kim, Stage: "no"}); code(err) != "meet-set" {
		t.Errorf("a no, and Kim comes all the same: %v", err)
	}

	// The day before it waits for Lena, in the morning she gets a mail.
	o.at = o.at.AddDate(0, 0, 7)
	if w := o.wait("lena", "meet-set"); w.Title.DE != "Morgen um 9:00 lernst du Kim kennen" { // the test's own days are UTC
		t.Errorf("the day before: %+v", w)
	}
	if w := o.wait("rita", "meet-set"); w.ID != "" {
		t.Errorf("it is Lena's: %+v", w)
	}
	o.at = o.at.AddDate(0, 0, 1).Add(-4 * time.Hour)
	r := &round{Do: as("rita"), day: as("rita").today()}
	must(0, r.meets())(t)
	must(0, r.meets())(t)
	if len(r.out) != 1 || r.out[0].To.ID != o.id["lena"] || r.out[0].Subject.DE != "Heute um 10:00: Gespräch mit Kim" {
		t.Errorf("the morning: %+v", r.out)
	}
	// Two hours before the start it is too late to move, and to call off it with a click.
	o.at = o.at.Add(90 * time.Minute)
	if _, _, err := guest("Kim").CallOff(kim, ""); code(err) != "too-short" {
		t.Errorf("too late: %v", err)
	}
	// Lena falls ill: who looks after people sees that Kim comes all the same.
	o.at = o.at.AddDate(0, 0, -1)
	must(as("lena").SaySick(Sick{First: day("2027-01-20"), Last: day("2027-01-21")}))(t)
	if w := o.wait("rita", "meet-away"); !strings.HasSuffix(w.Title.DE, "kommt Kim, lena ist aber nicht da") {
		t.Errorf("Lena is ill: %+v", w)
	}
	// None fits: it comes back with what would, and the rule goes by that.
	if _, was, err := guest("Kim").NoneFits(kim, Fits{Part: "evening", From: day("2027-02-01"), Words: "Ich arbeite bis vier."}); err != nil || was == nil || was.At != one {
		t.Fatalf("none fits: %v %v", was, err)
	}
	if w := o.wait("lena", "meet-none"); !strings.Contains(w.Why.DE, "„Ich arbeite bis vier.“ Gut wäre: abends nach 17 Uhr, ab Montag, 1.2.") {
		t.Errorf("what would fit: %+v", w)
	}
	if x := must(as("lena").LookMeet(MeetAsk{ID: kim}))(t); !x.Late || x.Times[0] != "2027-02-01T16:30:00Z" {
		t.Errorf("evenings from February on: %+v", x)
	}
	// Ina is asked once more, once.
	if w := o.wait("lena", "meet-open"); w.Do == nil || w.Do.Op != "remindInterview" {
		t.Errorf("Ina is silent: %+v", w)
	}
	must(as("lena").RemindMeet(ina))(t)
	if _, err := as("lena").RemindMeet(ina); code(err) != "reminded" {
		t.Errorf("twice: %v", err)
	}
	// A date from a call holds at once, also at short notice. Then the times pass.
	if a, was, err := as("lena").OfferMeet(Offer{MeetAsk: MeetAsk{ID: ina, Kind: "phone"}, Times: []string{"2027-02-02T09:00:00Z"}, Agreed: true}); err != nil || was != nil || a.TalkAt == "" || a.Meet.Minutes != 30 {
		t.Errorf("agreed by phone: %+v %v", a.Meet, err)
	}
	o.at = o.at.AddDate(0, 0, 15)
	if w := o.wait("lena", "meet-over"); w.Title.DE != "Wie war es mit Ina?" {
		t.Errorf("after the talk: %+v", w)
	}

	// With a decision the link ends, and with the application all of it goes.
	must(as("lena").MoveApplicant(Move{ID: kim, Stage: "no"}))(t)
	if _, err := guest("Kim").Guest(kim); code(err) != "no-link" {
		t.Errorf("the link after a no: %v", err)
	}
	_, gone, err := as("rita").ForgetApplicant(ina)
	if err != nil {
		t.Fatal(err)
	}
	if len(gone.Rows["meets"]) != 1 || len(gone.Rows["notes"]) != 0 && len(gone.Rows["remarks"]) != 0 {
		t.Errorf("what goes with Ina: %+v", gone.Rows)
	}
}

// Ten o'clock stays ten when the clocks change.
func TestMeetAcrossTheClockChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	d := &Do{In: berlin}
	for in, want := range map[string]string{"2027-03-26": "2027-03-26T09:00:00Z", "2027-03-29": "2027-03-29T08:00:00Z", "2027-11-01": "2027-11-01T09:00:00Z"} {
		at := d.at(slot{day(in), 600}).Format(time.RFC3339)
		if on, from := d.Local(moment(at)); at != want || on != day(in) || from != 600 || !strings.HasSuffix(d.Moment(at).DE, ", 10:00 Uhr") {
			t.Errorf("%s: %s, %s", in, at, d.Moment(at).DE)
		}
	}
}
