package hr

import (
	"fmt"
	"testing"
	"time"
)

// a clock in the bakehouse, and what its page knows.
func bakehouse(t *testing.T, o *office) (ClockPage, string) {
	t.Helper()
	c := must(o.as("lena").OpenClock("", "Backstube"))(t)
	_, token, err := o.as("lena").ClockLink(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return must(o.as("").AtClock(token))(t), token
}

func TestClockLink(t *testing.T) {
	o := newOffice(t)
	p, token := bakehouse(t, o)
	if len(p.People) != 4 || p.Name != "Backstube" || p.People[0].How != "code" {
		t.Errorf("the page: %+v", p.People)
	}
	if n := must(list(o.as("rita"), text, `SELECT clock FROM x_clocks WHERE token = ?`, token))(t); len(n) != 0 {
		t.Error("the link is kept as it is")
	}
	for user, team := range map[string]string{"lena": "Büro", "tom": "Backstube", "rita": "Nirgendwo"} {
		if _, err := o.as(user).OpenClock("x", team); code(err) != "not-your-team" && code(err) != "no-team" {
			t.Errorf("%s puts one up for %s: %v", user, team, err)
		}
	}
	if l := must(o.as("tom").Clocks())(t); len(l) != 0 {
		t.Errorf("Tom runs clocks: %+v", l)
	}
	// A new link ends the one before, closing ends both.
	_, second, err := o.as("rita").ClockLink(p.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.as("").AtClock(token); code(err) != "no-clock" {
		t.Errorf("the old link still opens it: %v", err)
	}
	must(o.as("").AtClock(second))(t)
	must(o.as("lena").CloseClock(p.id))(t)
	if _, err := o.as("").AtClock(second); code(err) != "no-clock" {
		t.Errorf("a closed clock opens: %v", err)
	}
}

// What a try may be: how often, with what, and when it is over.
func TestClockTries(t *testing.T) {
	o := newOffice(t)
	p, _ := bakehouse(t, o)
	try := func(user, do string) string {
		_, err := o.as("").Try(p, Tap{Person: o.id[user], Do: do})
		return code(err)
	}
	if c := try("tom", "pick"); c != "needs-code" {
		t.Errorf("no birthday and no code: %q", c)
	}
	must(0, o.as("rita").exec(`UPDATE people SET born = '1990-04-07' WHERE id IN (?, ?)`, o.id["tom"], o.id["ali"]))(t)
	if want := must(o.as("").Try(p, Tap{Person: o.id["ali"], Do: "pick"}))(t); want != "born:0704" || !(Tap{Do: "pick", Proof: "0704"}).Proves(want, "") || (Tap{Do: "pick", Proof: "0407"}).Proves(want, "") {
		t.Errorf("the birthday: %q", want)
	}
	for range 5 {
		_ = try("tom", "pick")
	}
	if c := try("tom", "pick"); c != "needs-code" {
		t.Errorf("a sixth birthday: %q", c)
	}
	if w := must(o.as("lena").waitPINs())(t); len(w) != 1 || w[0].Name != "tom" || len(must(o.as("ali").waitPINs())(t)) != 0 {
		t.Errorf("Lena does not hear of it: %+v", w)
	}
	// A code opens it again; the birthday no longer does.
	if _, err := o.as("ali").NewClockCode(o.id["tom"], "s"); code(err) != "not-yours" {
		t.Errorf("a colleague lets him pick: %v", err)
	}
	six := must(o.as("lena").NewClockCode(o.id["tom"], "s"))(t)
	want := must(o.as("").Try(p, Tap{Person: o.id["tom"], Do: "pick"}))(t)
	in := Tap{Person: o.id["tom"], Do: "pick", Proof: six, PIN: "2580"}
	if !in.Proves(want, "s") || in.Proves(want, "another secret") {
		t.Error("the code does not fit, or does without the secret")
	}
	for pin, no := range map[string]string{"1234": "easy-pin", "7777": "easy-pin", "0704": "easy-pin", "1990": "easy-pin", "8765": "easy-pin", "258": "pin", "25a0": "pin"} {
		if err := o.as("tom").pick(Tap{Person: o.id["tom"], PIN: pin}, "x", "s"); code(err) != no {
			t.Errorf("%s as a PIN: %v", pin, err)
		}
	}
	must(0, o.as("tom").pick(in, "x", "s"))(t)
	// An old press clears nothing but its own try, one from now clears them all.
	for _, x := range []struct {
		at   time.Time
		left int
	}{{o.at.Add(-time.Hour), 2}, {o.at.Add(time.Hour), 2}, {o.at, 0}} {
		must(0, o.as("").exec(`UPDATE x_pins SET tries = 3 WHERE person = ?`, in.Person))(t)
		in.At = x.at.Unix()
		must(0, o.as("").Right(p, in))(t)
		if n, _, _ := one(o.as(""), count, `SELECT tries FROM x_pins WHERE person = ?`, in.Person); n != x.left {
			t.Errorf("a right one from %s leaves %d tries, want %d", x.at, n, x.left)
		}
	}
	if c := try("tom", "pick"); c != "has-pin" {
		t.Errorf("a second PIN: %q", c)
	}
	// Five wrong ones and a wait, ten and an hour, fifteen and it is gone.
	at := o.at
	for _, x := range []struct {
		later time.Duration
		tries int
		then  string
	}{{0, 5, "wait"}, {5 * time.Minute, 5, "wait"}, {5 * time.Minute, 0, "wait"}, {time.Hour, 5, "needs-code"}, {24 * time.Hour, 0, "needs-code"}} {
		o.at = o.at.Add(x.later + time.Second)
		for i := range x.tries {
			if c := try("tom", "look"); c != "" {
				t.Errorf("try %d, %s later: %q", i, x.later, c)
			}
		}
		if c := try("tom", "look"); c != x.then {
			t.Errorf("after them, %s later: %q, want %q", x.later, c, x.then)
		}
	}
	// And forty an hour on a clock, over all people.
	o.at = at
	must(0, o.as("").exec(`UPDATE x_clocks SET tries = 40, hour = '2027-01-13T10'`))(t)
	if c := try("ali", "pick"); c != "clock-rests" {
		t.Errorf("forty-one on one clock: %q", c)
	}
	o.at = at.Add(time.Hour)
	if c := try("ali", "pick"); c != "" {
		t.Errorf("an hour later: %q", c)
	}
}

func TestClockDay(t *testing.T) {
	o := newOffice(t)
	p, _ := bakehouse(t, o)
	must(o.as("lena").NewClockCode(o.id["mia"], "s"))(t)
	n := 0
	// press does what someone presses at a time of day; sent is how much later it arrives.
	press := func(user, do, at string, to int, sent time.Duration) (ClockDay, error) {
		t.Helper()
		when, err := time.Parse("2006-01-02 15:04", at)
		if err != nil {
			t.Fatal(err)
		}
		o.at, n = when.Add(sent), n+1
		d := o.as(user)
		d.By.HR = false
		x, kept, err := d.Press(p, Tap{ID: fmt.Sprintf("press-%012d", n), Person: o.id[user], Do: do, At: when.Unix(), To: to, Day: day("2027-01-14")}, "s")
		if kept != (sent > 90*time.Second) && err == nil {
			t.Errorf("%s at %s: kept %v", do, at, kept)
		}
		return x, err
	}
	// A whole day: it counts as told, by the person.
	for _, x := range []struct{ do, at, state string }{{"look", "2027-01-13 05:00", "out"}, {"start", "2027-01-13 05:00", "in"}, {"break", "2027-01-13 09:00", "break"}, {"start", "2027-01-13 09:30", "in"}, {"stop", "2027-01-13 13:30", "done"}} {
		if d := must(press("tom", x.do, x.at, 0, 0))(t); d.State != x.state || d.Rest != 0 || d.Hours != nil {
			t.Errorf("%s: %+v", x.do, d)
		}
	}
	if x := must(o.as("tom").day(o.id["tom"], day("2027-01-13")))(t); x.State != "done" || x.Minutes != 480 || x.By != "" {
		t.Errorf("the day: %+v", x)
	}
	// No break pressed: it asks, and the day is open until there is an answer.
	must(press("mia", "start", "2027-01-13 05:00", 0, 0))(t)
	if d := must(press("mia", "stop", "2027-01-13 13:30", 0, 0))(t); d.State != "break" || d.Rest != 30 {
		t.Errorf("eight and a half hours without a break: %+v", d)
	}
	if d := must(press("mia", "rest", "2027-01-13 13:31", 30, 0))(t); d.State != "done" || d.Break != 30 {
		t.Errorf("she had one: %+v", d)
	}
	// Nobody ended yesterday: she is asked, and today starts anyway.
	must(press("mia", "start", "2027-01-14 05:00", 0, 0))(t)
	d := must(press("mia", "start", "2027-01-15 05:00", 0, 0))(t)
	if d.State != "in" || d.Before == nil || !d.Before.Forgot || d.Before.Work[0].To != 810 {
		t.Fatalf("yesterday: %+v", d.Before)
	}
	must(press("mia", "hours", "2027-01-15 05:01", 1, 0))(t)
	if d = must(press("mia", "end", "2027-01-15 05:02", 780, 0))(t); d.Before != nil || d.Hours == nil || *d.Hours != -30 {
		t.Errorf("until one o'clock: %+v", d)
	}

	// Without a network: with its own time, once, in order, for two days.
	if d := must(press("ali", "start", "2027-01-13 05:00", 0, 3*time.Hour))(t); d.State != "in" || d.Work[0].From != 300 {
		t.Errorf("kept on the tablet: %+v", d)
	}
	n--
	if d := must(press("ali", "start", "2027-01-13 05:00", 0, 4*time.Hour))(t); len(d.Work) != 1 {
		t.Errorf("sent twice: %+v", d)
	}
	for _, x := range []struct {
		do, at string
		sent   time.Duration
		code   string
	}{{"stop", "2027-01-13 04:00", 5 * time.Hour, "out-of-order"}, {"stop", "2027-01-13 06:00", 49 * time.Hour, "too-old"}, {"stop", "2027-01-13 10:00", -time.Hour, "ahead"}, {"look", "2027-01-13 10:00", time.Hour, "stale"}, {"start", "2027-01-13 10:00", 0, "running"}, {"fly", "2027-01-13 10:00", 0, "press"}} {
		if _, err := press("ali", x.do, x.at, 0, x.sent); code(err) != x.code {
			t.Errorf("%s at %s, %s later: %v", x.do, x.at, x.sent, err)
		}
	}
	// What the person told since stays.
	o.at = time.Date(2027, 1, 13, 15, 0, 0, 0, time.UTC)
	must(o.as("ali").TellDay(Tell{Work: nine(300)}))(t)
	if _, err := press("ali", "stop", "2027-01-13 10:00", 0, 6*time.Hour); code(err) != "out-of-order" {
		t.Errorf("over their own word: %v", err)
	}
	// A night belongs to the day it began.
	must(press("ali", "start", "2027-01-14 21:00", 0, 0))(t)
	if d := must(press("ali", "stop", "2027-01-15 05:00", 0, 0))(t); d.Rest != 30 || d.Before != nil {
		t.Errorf("a night: %+v", d)
	}
	if d := must(press("ali", "rest", "2027-01-15 05:00", 0, 0))(t); d.State != "done" || d.Work[0].From != 1260 {
		t.Errorf("a night without a break: %+v", d)
	}
	// It keeps none of this longer than it needs to.
	must(0, o.as("ali").pick(Tap{Person: o.id["ali"], PIN: "2580"}, "x", "s"))(t)
	must(0, o.as("rita").exec(`UPDATE people SET end = '2027-01-15' WHERE id = ?`, o.id["ali"]))(t)
	for _, x := range []struct{ days, presses, pins int }{{2, 1, 1}, {4, 0, 0}} {
		o.at = time.Date(2027, 1, 15+x.days, 3, 0, 0, 0, time.UTC)
		must(o.as("rita").Due())(t)
		n, _, _ := one(o.as("rita"), count, `SELECT min(count(*), 1) FROM x_presses`)
		if m, _, _ := one(o.as("rita"), count, `SELECT count(*) FROM x_pins WHERE person = ?`, o.id["ali"]); n != x.presses || m != x.pins {
			t.Errorf("%d days on: %d presses, %d PINs", x.days, n, m)
		}
	}
}
