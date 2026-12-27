package ops

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
)

// The example: a made-up bakery in Berlin with a bakehouse and two shops. All
// people in it are invented.
var bakery = []who.Person{
	{Sub: "rita", Username: "rita.sommer", Name: "Rita Sommer", Email: "rita@krume.example", Admin: true},
	{Sub: "jonas", Username: "jonas.reuter", Name: "Jonas Reuter", Email: "jonas@krume.example"},
	{Sub: "lena", Username: "lena.vogt", Name: "Lena Vogt", Email: "lena@krume.example"},
	{Sub: "tom", Username: "tom.brandt", Name: "Tom Brandt", Email: "tom@krume.example"},
	{Sub: "ali", Username: "ali.demir", Name: "Ali Demir", Email: "ali@krume.example"},
	{Sub: "mia", Username: "mia.novak", Name: "Mia Novak", Email: "mia@krume.example"},
	{Sub: "oskar", Username: "oskar.lind", Name: "Oskar Lind", Email: "oskar@krume.example"},
	{Sub: "sofia", Username: "sofia.marino", Name: "Sofia Marino", Email: "sofia@krume.example"},
	{Sub: "paul", Username: "paul.winter", Name: "Paul Winter", Email: "paul@krume.example"},
	{Sub: "hana", Username: "hana.sato", Name: "Hana Sato", Email: "hana@krume.example"},
	{Sub: "yusuf", Username: "yusuf.arslan", Name: "Yusuf Arslan", Email: "yusuf@krume.example"},
	{Sub: "klara", Username: "klara.busch", Name: "Klara Busch", Email: "klara@krume.example"},
	{Sub: "ben", Username: "ben.krueger", Name: "Ben Krüger", Email: "ben@krume.example"},
	{Sub: "carla", Username: "carla.weiss", Name: "Carla Weiß", Email: "carla@krume.example"},
}

// guests have an account with the bakery and do not work there.
var guests = []who.Person{
	{Sub: "pia", Username: "pia.roth", Name: "Pia Roth", Email: "pia@it.example"},
	{Sub: "sabine", Username: "sabine.kern", Name: "Sabine Kern", Email: "kern@steuerbuero.example"},
}

type staff struct {
	sub, title, team, lead, start string
	kind                          string
	hours                         float64
	days                          int
	pay                           int64
	per                           string
	begin                         int // of a usual day, in minutes from midnight
}

var crew = []staff{
	{"jonas", "Geschäftsführer", "Büro", "", "2012-05-01", "open", 40, 5, 620000, "month", 480},
	{"rita", "Personal und Buchhaltung", "Büro", "jonas", "2016-02-01", "open", 35, 5, 385000, "month", 480},
	{"carla", "Catering", "Büro", "jonas", "2021-09-01", "open", 40, 5, 360000, "month", 540},
	{"lena", "Backstubenleitung", "Backstube", "jonas", "2014-03-01", "open", 40, 5, 410000, "month", 240},
	{"tom", "Bäcker", "Backstube", "lena", "2019-08-01", "open", 40, 5, 315000, "month", 240},
	{"ali", "Bäcker", "Backstube", "lena", "2020-10-01", "open", 40, 5, 312000, "month", 240},
	{"mia", "Konditorin", "Backstube", "lena", "2022-01-10", "open", 32, 4, 268000, "month", 300},
	{"oskar", "Bäcker", "Backstube", "lena", "2018-06-01", "open", 40, 5, 318000, "month", 240},
	{"sofia", "Filialleitung", "Laden Kreuzberg", "jonas", "2017-04-01", "open", 40, 5, 345000, "month", 390},
	{"paul", "Verkäufer", "Laden Kreuzberg", "sofia", "2023-05-01", "open", 30, 5, 215000, "month", 390},
	{"hana", "Verkäuferin", "Laden Kreuzberg", "sofia", "2025-03-01", "mini", 9, 2, 1480, "hour", 540},
	{"yusuf", "Filialleitung", "Laden Neukölln", "jonas", "2019-01-01", "open", 40, 5, 342000, "month", 390},
	{"klara", "Verkäuferin", "Laden Neukölln", "yusuf", "2024-02-01", "open", 38, 5, 262000, "month", 390},
	{"ben", "Verkäufer", "Laden Neukölln", "yusuf", "2025-10-01", "student", 15, 3, 1550, "hour", 600},
}

// demo fills the empty app with the bakery.
func (h *HR) demo(ctx context.Context, _ *app.Kit) error {
	_, err := Work(ctx, h, func(d *hr.Do) (struct{}, error) {
		return struct{}{}, (&example{Do: d, id: map[string]string{}, now: h.Clock().UTC()}).fill()
	})
	if err == nil && h.k.Demo {
		err = h.demoClock(ctx)
	}
	if err == nil {
		err = h.demoPay(ctx)
	}
	if err == nil {
		err = h.demoGrowth(ctx)
	}
	if err != nil {
		return err
	}
	// What came in is read as it would be on a cell.
	l, err := Look(ctx, h, func(d *hr.Do) ([]hr.Job, error) { return d.Jobs() })
	for _, j := range l {
		as, e := Look(ctx, h, func(d *hr.Do) ([]hr.Applicant, error) { return d.Applicants(j.ID) })
		for _, a := range as {
			if e == nil && len(a.Read) == 0 {
				e = h.read(ctx, a.ID)
			}
			if e == nil && a.Wrote != "" {
				e = h.demoAnswer(ctx, a)
			}
		}
		if err == nil {
			err = e
		}
	}
	return err
}

type example struct {
	*hr.Do
	id  map[string]string
	now time.Time
	err error
}

// as works for someone, some days ago.
func (x *example) as(sub string, daysAgo int) *hr.Do {
	d := *x.Do
	d.Now = x.now.AddDate(0, 0, -daysAgo)
	d.By = hr.Actor{HR: true, App: true, Name: "Eigen HR"}
	for _, p := range bakery {
		if p.Sub == sub {
			d.By = hr.Actor{ID: x.id[sub], Username: p.Username, Name: p.Name, HR: sub == "rita", Admin: p.Admin}
		}
	}
	return &d
}

func did[T any](x *example) func(T, error) T {
	return func(v T, err error) T {
		if x.err == nil {
			x.err = err
		}
		return v
	}
}

func ptr[T any](v T) *T { return &v }

func (x *example) fill() error {
	const back = 47
	today := x.Day()
	s := did[hr.Settings](x)(x.Settings())
	s.Company, s.Street, s.Town, s.Region, s.Leave = "Bäckerei Krume GmbH", "Beispielweg 12", "10999 Berlin", "BE", 28
	s.Adviser = "lohn@steuerbuero.example"
	did[hr.Settings](x)(x.as("", back).KeepSettings(s))
	for _, p := range bakery {
		a := did[hr.Person](x)(x.as("", back).KeepAccount(hr.Account{ID: "p_" + p.Sub, Sub: p.Sub, Username: p.Username, Name: p.Name, Mail: p.Email, Active: true}))
		x.id[p.Sub] = a.ID
	}
	for _, p := range guests {
		a := did[hr.Person](x)(x.as("", back).KeepAccount(hr.Account{ID: "p_" + p.Sub, Sub: p.Sub, Username: p.Username, Name: p.Name, Mail: p.Email, Active: true}))
		did[hr.Person](x)(x.as("", back).KeepAside(a.ID, true))
	}
	born := []string{"1979-04-12", "1985-11-02", "1991-07-23", "1983-01-30", "1990-05-17", "1994-09-08", "1997-02-26", "1976-12-05", "1982-08-19", "1999-03-14", "2001-10-27", "1980-06-06", "1996-04-21", "2003-07-11"}
	for i, c := range crew {
		start := civil.Must(c.start)
		if c.kind == "mini" { // enough today, too little once the minimum wage rises
			wage, _ := law.MinWage(today)
			c.pay = wage + 30
		}
		lead := x.id[c.lead]
		name := ""
		for _, p := range bakery {
			if p.Sub == c.sub {
				name = p.Name
			}
		}
		f := did[hr.File](x)(x.as("", since(c.sub, back)).Hire(hr.Hire{NewTerms: hr.NewTerms{Person: x.id[c.sub], Kind: c.kind, Hours: c.hours, Days: c.days, Pay: ptr(c.pay), PayPer: c.per}, Name: name, Title: c.title, Team: c.team, Lead: lead, Start: start,
			Born: civil.Must(born[i]), Street: "Musterstraße " + string(rune('1'+i%9)), Town: "10997 Berlin"}))
		did[none](x)(none{}, x.as("", back).KeepBalance(hr.Balance{Person: x.id[c.sub], Left: &f.Leave.Left}))
		did[hr.Person](x)(x.as("", 120).ChangePerson(hr.Change{ID: x.id[c.sub], IBAN: ptr("DE02 1203 0000 0000 2020 51"), TaxID: ptr("00000000000"), SocialNo: ptr("00000000A000"), Insurer: ptr("Beispielkasse")}))
	}
	did[hr.Person](x)(x.as("", back).ChangePerson(hr.Change{ID: x.id["ben"], IBAN: ptr("")}))
	s.HR = []string{x.id["rita"]}
	did[hr.Settings](x)(x.as("", back).KeepSettings(s))
	x.projects(back)
	x.proofs(today)
	x.comings(today)
	x.goodbye(today)
	x.absences(today)
	x.law(today)
	x.family(today)
	x.shifts(today)
	x.days(today, back)
	x.accidents(today)
	x.hours(today)
	x.calendar(today)
	x.hiring()
	x.meets()
	x.post()
	if x.err == nil {
		_, x.err = x.as("", 0).Round()
	}
	return x.err
}

func (x *example) projects(back int) {
	for _, p := range []hr.Project{
		{Source: "erp", External: "2041", Number: "P-2041", Name: "Hochzeit Arslan und Keller", Customer: "Familie Keller", Billable: true, Open: true, Managers: []string{"carla.weiss"}, Activities: []hr.Activity{{ID: "plan", Name: "Planung"}, {ID: "bake", Name: "Backen"}, {ID: "bring", Name: "Lieferung und Aufbau"}}},
		{Source: "erp", External: "2043", Number: "P-2043", Name: "Frühstück für die Messe", Customer: "Nordlicht Events", Billable: true, Open: true, Managers: []string{"carla.weiss"}, Activities: []hr.Activity{{ID: "plan", Name: "Planung"}, {ID: "bake", Name: "Backen"}, {ID: "bring", Name: "Lieferung und Aufbau"}}},
		{Name: "Neue Rezepte", Open: true, Managers: []string{"lena.vogt"}},
	} {
		did[hr.Project](x)(x.as("", back).KeepProject(p))
	}
}

func (x *example) absences(today civil.Date) {
	free := func(sub string, ago int, kind string, first, last civil.Date, note string) {
		did[hr.Absence](x)(x.as(sub, ago).AskLeave(hr.Ask{Kind: kind, First: first, Last: last, Note: note}))
	}
	mon := today.Monday()
	// The year behind them, as it was entered when they began here: nobody is
	// away at the same time as the rest of the team.
	for i, c := range crew {
		for _, w := range []struct{ ago, days int }{{37, 5}, {26, 12}, {12, 5}} {
			first := mon.Add(-7 * (w.ago - i%5*(1+w.days/10)))
			if first.Before(civil.Must(c.start)) || first.Year() != today.Year() {
				continue
			}
			by := "rita"
			if c.sub == by {
				by = c.lead
			}
			did[hr.Absence](x)(x.as(by, 47).AskLeave(hr.Ask{Person: x.id[c.sub], Kind: "leave", First: first, Last: first.Add(w.days - 1)}))
		}
	}
	free("sofia", 40, "leave", mon.Add(-28), mon.Add(-24), "")
	free("jonas", 30, "leave", mon.Add(-14), mon.Add(-12), "")
	free("klara", 20, "leave", mon.Add(-1), mon.Add(5), "")
	did[hr.SickState](x)(x.as("oskar", 40).SaySick(hr.Sick{First: today.Add(-40), Last: today.Add(-12), DoctorTo: today.Add(-12)}))
	// In six weeks half the bakehouse wants the same week.
	then := mon.Add(42)
	free("ali", 12, "leave", then, then.Add(4), "")
	free("mia", 9, "leave", then, then.Add(3), "")
	free("oskar", 8, "leave", then, then.Add(4), "")
	free("tom", 1, "leave", then, then.Add(4), "Mein Bruder heiratet am Wochenende davor in Porto.")
	free("carla", 25, "leave", mon.Add(7), mon.Add(9), "")
	free("yusuf", 8, "leave", mon.Add(16), mon.Add(18), "")
	free("lena", 5, "leave", mon.Add(70), mon.Add(81), "")
	free("paul", 3, "leave", mon.Add(21), mon.Add(22), "")
}

func (x *example) days(today civil.Date, back int) {
	r := rand.New(rand.NewPCG(7, 24)) //nolint:gosec // made-up hours
	// How many of the days they last worked still wait for their yes, on a Monday after Christmas too.
	open := map[string]int{"rita": 1, "mia": 2, "paul": 3, "ben": 1, "tom": 1, "ali": 1}
	projects := did[[]hr.Project](x)(x.Projects(false))
	at := map[string]string{}
	for _, p := range projects {
		at[p.Number] = p.ID
	}
	for _, c := range crew {
		from := since(c.sub, back)
		sheet := did[hr.Sheet](x)(x.as(c.sub, 0).Days("me", civil.Span{From: today.Add(-from), To: today}, nil))
		if x.err != nil {
			return
		}
		var worked []int // so many days ago
		for ago := from; ago > 0; ago-- {
			if d := sheet.Days[from-ago]; d.Due > 0 && (d.Away == "" || d.HalfAway) && d.Holiday == "" {
				worked = append(worked, ago)
			}
		}
		for _, ago := range worked[:max(0, len(worked)-open[c.sub])] {
			if x.err != nil {
				return
			}
			day, d := today.Add(-ago), sheet.Days[from-ago]
			begin := c.begin + 5*r.IntN(4) - 5
			if d.Shift != nil {
				begin += d.Shift.From - c.begin
			}
			long := d.Due + 5*r.IntN(5) - 5
			if c.sub == "lena" { // first in, last out
				long += 15
			}
			work := []law.Stretch{{From: begin, To: begin + long}}
			if long > 360 {
				pause := begin + 240 + 15*r.IntN(3)
				work = []law.Stretch{{From: begin, To: pause}, {From: pause + 30, To: begin + long + 30}}
			}
			tell := hr.Tell{Day: day, Work: work}
			switch {
			case c.sub == "carla" && ago%3 != 0:
				tell.Lines = []hr.TellLine{{Project: at["P-2041"], Activity: "plan", Minutes: 60 + 15*r.IntN(8), Note: "Abstimmung mit dem Paar"}, {Project: at["P-2043"], Activity: "plan", Minutes: 45 + 15*r.IntN(6), Note: "Mengen und Lieferzeiten"}}
			case c.sub == "mia" && ago%4 == 1:
				tell.Lines = []hr.TellLine{{Project: at["P-2041"], Activity: "bake", Minutes: 90 + 15*r.IntN(6), Note: "Probe für die Torte"}}
			case c.sub == "lena" && ago%5 == 2:
				tell.Lines = []hr.TellLine{{Project: at[""], Minutes: 60, Note: "Sauerteig mit Dinkel"}}
			}
			did[hr.Day](x)(x.as(c.sub, max(0, ago-1)).TellDay(tell))
		}
	}
}

func (x *example) comings(today civil.Date) {
	next := today.Add(12).Monday()
	f := did[hr.File](x)(x.as("rita", 6).Hire(hr.Hire{NewTerms: hr.NewTerms{Hours: 38, Days: 5, Pay: ptr(int64(289000))}, Name: "Nele Friedrich", OwnMail: "nele@post.example", Title: "Konditorin", Team: "Backstube", Lead: x.id["lena"], Start: next, Street: "Probeweg 4", Town: "12047 Berlin", Born: civil.Must("1998-05-09")}))
	did[hr.File](x)(x.as("rita", 3).End(hr.Leaving{Person: x.id["paul"], By: law.Person, Arrives: today.Add(-3)}))
	if x.err == nil {
		_, _, x.err = x.as("rita", 4).Contract(f.Person.ID, "")
	}
	did[hr.Paper](x)(x.as("rita", 200).KeepPaper(hr.Paper{Person: x.id["rita"], Kind: "certificate", Title: "Ersthelferin im Betrieb", Words: "Rita Sommer hat am Lehrgang für Ersthelfer im Betrieb teilgenommen (9 Stunden). Die Auffrischung ist nach zwei Jahren fällig.", Seen: true}))
}

// goodbye is somebody who left in the summer: some of what there is about them may go, some has to stay.
func (x *example) goodbye(today civil.Date) {
	last, start := today.AddMonths(-4).MonthEnd(), today.AddMonths(-76).MonthStart()
	ago := func(d civil.Date) int { return today.Sub(d) }
	f := did[hr.File](x)(x.as("rita", ago(last)+60).Hire(hr.Hire{NewTerms: hr.NewTerms{Hours: 40, Days: 5, Pay: ptr(int64(312000))}, Name: "Uwe Lorenz", OwnMail: "uwe@post.example", Title: "Bäcker", Team: "Backstube", Lead: x.id["lena"], Start: start, Street: "Alte Gasse 2", Town: "12043 Berlin", Born: civil.Must("1963-02-11")}))
	id := f.Person.ID
	did[hr.Person](x)(x.as("", ago(last)+55).ChangePerson(hr.Change{ID: id, IBAN: ptr("DE02 1203 0000 0000 2020 51"), TaxID: ptr("00000000000"), SocialNo: ptr("00000000A000"), Insurer: ptr("Beispielkasse")}))
	for _, p := range []hr.Paper{
		{Kind: "contract", Title: "Arbeitsvertrag", Words: "Arbeitsvertrag mit Uwe Lorenz, geschlossen auf Papier.", OnPaper: true},
		{Kind: "letter", Title: "Glückwunsch zu fünf Jahren", Words: "Lieber Uwe,\n\nfünf Jahre stehst du jetzt mit uns in der Backstube. Danke dafür!", Seen: true},
		{Kind: "letter", Title: "Abmahnung wegen Verspätung", Words: "Lieber Uwe,\n\nam Montag hast du ohne Bescheid zwei Stunden später angefangen. Das darf nicht noch einmal vorkommen.", Seen: true},
	} {
		p.Person = id
		d := x.as("rita", ago(last)+50)
		k := did[hr.Paper](x)(d.KeepPaper(p))
		if x.err == nil && p.Kind == "contract" {
			did[hr.Paper](x)(d.SendPaper(k.ID))
			did[hr.Paper](x)(d.AgreePaper(k.ID))
		} else if x.err == nil {
			did[hr.Paper](x)(d.SendPaper(k.ID))
		}
	}
	sick := last.AddMonths(-2).Monday()
	did[hr.SickState](x)(x.as("rita", ago(sick)).SaySick(hr.Sick{Person: id, First: sick, Last: sick.Add(3), DoctorTo: sick.Add(3)}))
	left := did[hr.File](x)(x.as("rita", ago(last)+40).End(hr.Leaving{Person: id, Last: last}))
	for _, s := range left.Steps {
		if s.Plan == "out" && s.Done == "" {
			did[hr.Step](x)(x.as("rita", ago(last)).TickStep(s.ID, "", false))
		}
	}
}

func (x *example) hiring() {
	j := did[hr.Job](x)(x.as("rita", 21).KeepJob(hr.Job{Title: "Bäcker (m/w/d)", Team: "Backstube", Lead: x.id["lena"], Place: "Berlin Kreuzberg", Hours: "38 bis 40 Stunden, Frühschicht", Pay: "3.000 bis 3.300 Euro im Monat",
		Words: "Um vier Uhr morgens riecht es bei uns am besten. Wir sind fünf Leute in der Backstube und backen alles selbst, vom Sauerteig bis zur Zimtschnecke.\n\n## Das erwartet dich\n\n- Teige führen, aufarbeiten und backen, jeden Tag ein anderes Brot im Mittelpunkt\n- Feierabend um halb eins und ein freier Sonntag\n- 28 Tage Urlaub, Zuschläge für die Nachtstunden, Brot für zu Hause\n\n## So geht es weiter\n\nDu schreibst uns ein paar Sätze. Lena ruft dich an, und wenn es passt, backst du einen Vormittag mit uns, natürlich bezahlt.",
		Needs: []string{"Ausbildung als Bäcker oder mehrere Jahre in einer Backstube", "Erfahrung mit Sauerteig", "Kann regelmäßig um vier Uhr anfangen"}}))
	did[hr.Job](x)(x.as("rita", 20).OpenJob(j.ID))
	for _, a := range []struct {
		ago  int
		x    hr.Application
		read []hr.NeedMet
		to   string
	}{
		{9, hr.Application{Name: "Jan Petersen", Mail: "jan@post.example", Phone: "030 0000001", Words: "Hallo zusammen,\n\nich habe 2017 meine Gesellenprüfung als Bäcker gemacht und arbeite seitdem in einer Biobäckerei in Pankow. Dort führe ich seit drei Jahren den Roggensauerteig. Frühes Aufstehen gehört für mich dazu, im Moment fange ich um drei an.\n\nMich reizt, dass ihr klein seid und alles selbst macht.\n\nViele Grüße\nJan"},
			[]hr.NeedMet{{Need: j.Needs[0], Quote: "2017 meine Gesellenprüfung als Bäcker gemacht"}, {Need: j.Needs[1], Quote: "Dort führe ich seit drei Jahren den Roggensauerteig"}, {Need: j.Needs[2], Quote: "im Moment fange ich um drei an"}}, "talk"},
		{4, hr.Application{Name: "Amira Haddad", Mail: "amira@post.example", Words: "Guten Tag,\n\nich backe seit sechs Jahren in der Backstube meiner Familie, eine Ausbildung habe ich nicht. Fladenbrot, Hefegebäck und seit letztem Jahr auch Brot mit Sauerteig. Um vier Uhr anzufangen kenne ich von zu Hause.\n\nGern komme ich zur Probe.\n\nAmira Haddad", Keep: true},
			[]hr.NeedMet{{Need: j.Needs[0], Quote: "ich backe seit sechs Jahren in der Backstube meiner Familie"}, {Need: j.Needs[1], Quote: "seit letztem Jahr auch Brot mit Sauerteig"}, {Need: j.Needs[2], Quote: "Um vier Uhr anzufangen kenne ich von zu Hause"}}, ""},
		{1, hr.Application{Name: "Leon Fischer", Mail: "leon@post.example", Words: "Hi,\n\nich bin gelernter Koch und möchte in die Bäckerei wechseln. Teige haben mich schon in der Küche am meisten interessiert, zu Hause backe ich viel. Ich lerne schnell und bin zuverlässig.\n\nLeon"}, nil, ""},
	} {
		v := did[hr.Applicant](x)(func() (hr.Applicant, error) {
			a.x.Job = j.ID
			return x.as("rita", a.ago).Apply(a.x, true)
		}())
		if x.err != nil {
			return
		}
		if a.read != nil {
			did[hr.Applicant](x)(x.as("rita", a.ago).KeepReading(v.ID, a.read))
		}
		if a.to != "" {
			did[hr.Applicant](x)(x.as("lena", a.ago-2).MoveApplicant(hr.Move{ID: v.ID, Stage: a.to}))
			did[hr.Remark](x)(x.as("lena", a.ago-2).Remark(v.ID, "Am Telefon sehr nett und fachlich klar. Kommt an einem Vormittag zum Probebacken.", false))
		}
	}
	did[hr.Job](x)(x.as("rita", 2).KeepJob(hr.Job{Title: "Verkäufer (m/w/d)", Team: "Laden Kreuzberg", Lead: x.id["sofia"], Place: "Berlin Kreuzberg", Hours: "30 Stunden", Words: "Paul zieht im Frühjahr weiter, und wir suchen jemanden, der morgens schon gute Laune hat.", Needs: []string{"Freude am Umgang mit Gästen", "Zwei Samstage im Monat"}}))
}

// post is a mailbox for applications, read a moment ago: an answer to a talk,
// and two mails that were taken for no application.
func (x *example) post() {
	const address = "jobs@krume.example"
	d := x.as("rita", 0)
	did[none](x)(none{}, d.KeepMailboxes([]string{address}))
	did[none](x)(none{}, d.ReadTo(hr.MailIn{Address: address, Valid: 1, Next: 40}))
	for i, p := range []hr.Post{
		{ID: "jan@demo", Name: "Jan Petersen", Mail: "jan@post.example", Subject: "Re: Lernen wir uns kennen? Bäcker"},
		{ID: "praktikum@demo", Name: "Tim Krause", Mail: "tim@post.example", Subject: "Schülerpraktikum im März?"},
		{ID: "agentur@demo", Name: "Personal Nord GmbH", Mail: "profile@nord.example", Subject: "Drei Profile für Ihre Backstube"},
	} {
		p.Address, p.Kind, p.Valid, p.UID, p.At = address, "other", 1, uint32(30+i), x.now.AddDate(0, 0, -1-i).Format(time.RFC3339)
		if i == 0 {
			p.Kind = "answer"
		}
		did[none](x)(none{}, d.KeepPost(p))
	}
	jan, _, err := d.Writes("jan@post.example", nil)
	did[none](x)(none{}, err)
	if x.err != nil {
		return
	}
	did[hr.Applicant](x)(d.Wrote(jan.ID, "Hallo Lena,\n\nder Termin passt mir gut. Soll ich eigene Arbeitskleidung mitbringen, und wo komme ich morgens am besten hinein?\n\nViele Grüße\nJan", address, "jan@demo", nil, ""))
}

// demoAnswer is what a model would have drafted.
func (h *HR) demoAnswer(ctx context.Context, a hr.Applicant) error {
	p, err := Look(ctx, h, func(d *hr.Do) (hr.Person, error) { return d.Answers(a) })
	if err != nil {
		return err
	}
	return h.offer(ctx, a, p, "Re: Lernen wir uns kennen? Bäcker", "Soll ich eigene Arbeitskleidung mitbringen, und wo komme ich morgens am besten hinein?", drafted{Needed: true,
		Words:  "Hallo Jan,\n\nschön, dass es klappt!\n\nZur Arbeitskleidung: " + gapFrom + " mitbringen oder von uns " + gapTo + "\nMorgens kommst du so herein: " + gapFrom + " Hof oder Laden " + gapTo + "\n\nWir freuen uns auf dich.\n\nViele Grüße\nLena",
		Unsure: []string{"ob Jan Arbeitskleidung mitbringt", "welcher Eingang morgens offen ist"}})
}

// demoMail stands in for the mailbox in the example.
func demoMail(p hr.Post) mail.Mail {
	return mail.Mail{ID: p.ID, From: mail.Who{Name: p.Name, Address: p.Mail}, Subject: p.Subject,
		Text: "Hallo,\n\nich bin 15 und gehe in die neunte Klasse. Im März haben wir drei Wochen Praktikum, und ich würde es gern bei euch in der Backstube machen. Früh aufstehen ist kein Problem.\n\nViele Grüße\nTim Krause"}
}

// standIn answers for the platform in the example, so an account can be made.
func standIn(_ context.Context, _, _ string, _, out any) error {
	if x, ok := out.(*invited); ok {
		x.Mailed = true
	}
	return nil
}

type invited struct {
	Mailed   bool   `json:"mailed"`
	Password string `json:"password"`
}
