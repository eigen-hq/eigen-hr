package ops

import (
	"cmp"
	"context"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// demoPIN is everyone's PIN at the clock of the example.
const demoPIN = "4711"

// since is how many days ago someone's record began: Lena tried the app
// first, so her account has a longer story.
func since(sub string, back int) int {
	if sub == "lena" {
		return 170
	}
	return back
}

// hours is the story behind the accounts: what people brought along, what
// was corrected and paid out, a day someone else changed and one nobody ended.
func (x *example) hours(today civil.Date) {
	due := func(sub string, day civil.Date) hr.Day {
		s := did[hr.Sheet](x)(x.as(sub, 0).Days("me", civil.Span{From: day, To: day}, nil))
		if x.err != nil {
			return hr.Day{}
		}
		return s.Days[0]
	}
	// The month before the one that is due next has gone to the payroll.
	gone := today.MonthStart().AddMonths(-1)
	if today.Day() < 15 {
		gone = gone.AddMonths(-1)
	}
	sent := gone.AddMonths(1).Add(2)
	did[hr.Extra](x)(x.as("rita", today.Sub(sent)).KeepExtra(hr.Extra{Person: x.id["lena"], Month: gone, Title: "Überstunden", Minutes: 600}))
	// This one is missing on his payslip, see demoPay.
	did[hr.Extra](x)(x.as("rita", today.Sub(sent)).KeepExtra(hr.Extra{Person: x.id["tom"], Month: gone, Title: "Prämie für die Messe", Cents: 20000}))
	did[hr.Month](x)(x.as("rita", today.Sub(sent)).HandOver(gone, "lohn@steuerbuero.example"))
	did[hr.HoursAccount](x)(x.as("rita", 33).CorrectHours(hr.Correct{Person: x.id["lena"], Day: today.Add(-36), Minutes: 210, Why: "Die Inventur am Sonntag stand nicht auf deinem Konto."}))
	// Whatever day it is, Lena is a little over the limit today.
	for sub, want := range map[string]float64{"lena": 44.5, "tom": 6.5, "yusuf": 21, "oskar": -7.5, "mia": 11} {
		did[none](x)(none{}, x.as("rita", 0).KeepBalance(hr.Balance{Person: x.id[sub], Overtime: ptr(want)}))
	}
	// Lena put a day of Tom right, and he has not looked yet.
	for ago := 2; ago < 12; ago++ {
		d := due("tom", today.Add(-ago))
		if n := len(d.Work); n > 1 && d.Confirmed != "" {
			work := append([]law.Stretch{}, d.Work...)
			work[n-1].To += 30
			did[hr.Day](x)(x.as("lena", 0).TellDay(hr.Tell{Person: x.id["tom"], Day: d.Day, Work: work, Break: d.Break}))
			break
		}
	}
	// Ali clocked in yesterday and forgot to clock out.
	if d := due("ali", today.Add(-1)); d.State == "open" {
		a := x.as("ali", 1)
		at := a.Now.In(cmp.Or(a.In, time.UTC))
		a.Now = time.Date(at.Year(), at.Month(), at.Day(), 4, 2, 0, 0, at.Location())
		did[hr.Day](x)(a.StartWork())
	}
}

// demoClock hangs the clock up in the bakehouse. Lena and Tom have their
// PIN, the others show how one gets there.
func (h *HR) demoClock(ctx context.Context) error {
	_, err := Work(ctx, h, func(d *hr.Do) (none, error) {
		x := &example{Do: d, id: map[string]string{}, now: h.Clock().UTC()}
		l := did[[]hr.Card](x)(d.People())
		for _, p := range l {
			for _, b := range bakery {
				if b.Name == p.Name {
					x.id[b.Sub] = p.ID
				}
			}
		}
		c := did[hr.Clock](x)(x.as("lena", 40).OpenClock("Backstube", "Backstube"))
		if x.err != nil {
			return none{}, x.err
		}
		_, token, err := x.as("lena", 40).ClockLink(c.ID)
		page := did[hr.ClockPage](x)(d.AtClock(token))
		for _, sub := range []string{"lena", "tom"} {
			if x.err != nil || err != nil {
				return none{}, cmp.Or(x.err, err)
			}
			tap := hr.Tap{ID: "demo-" + x.id[sub], Person: x.id[sub], PIN: demoPIN, Do: "pick", At: x.now.AddDate(0, 0, -39).Unix()}
			_, _, err = x.as(sub, 39).Press(page, tap, h.k.Config.Secret)
		}
		x.now = x.now.Add(-2 * time.Hour) // when somebody last was there
		did[string](x)(x.as("tom", 0).Try(page, hr.Tap{Person: x.id["tom"], Do: "look"}))
		return none{}, cmp.Or(err, x.err)
	})
	return err
}
