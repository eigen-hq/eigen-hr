package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// law gives the bakery what comes up in a year: days on which the bakehouse is
// shut, who answers while Lena is away, half a day off, a move, and an
// apprentice who is not eighteen yet and begins next autumn.
func (x *example) law(today civil.Date) {
	mon := today.Monday()
	s := did[hr.Settings](x)(x.Settings())
	s.Special = append(s.Special, hr.Occasion{Name: "Einschulung", Days: 1})
	did[hr.Settings](x)(x.as("rita", 30).KeepSettings(s))
	_, _, err := x.as("rita", 6).KeepClosing(hr.Closing{Name: "Der neue Ofen kommt", First: mon.Add(63), Last: mon.Add(65), Teams: []string{"Backstube"}})
	did[none](x)(none{}, err)
	did[hr.StandIn](x)(x.as("lena", 5).KeepStandIn("", x.id["oskar"]))
	did[hr.LeaveYear](x)(x.as("klara", 40).KeepSevere(hr.Severe{Since: civil.Must("2023-06-01")}))
	open := func(d civil.Date) civil.Date {
		for civil.Holiday(s.State(), d) != "" || d.Weekday()%6 == 0 {
			d = d.Add(1)
		}
		return d
	}
	did[hr.Absence](x)(x.as("yusuf", 2).AskLeave(hr.Ask{Kind: "leave", First: open(mon.Add(9)), Half: true, Part: "afternoon"}))
	did[hr.Absence](x)(x.as("carla", 4).AskLeave(hr.Ask{Kind: "special", Occasion: "move", First: open(mon.Add(31))}))
	begins := civil.Of(today.Year(), 9, 1)
	if begins.Sub(today) < 60 {
		begins = begins.AddMonths(12)
	}
	did[hr.File](x)(x.as("rita", 9).Hire(hr.Hire{NewTerms: hr.NewTerms{Kind: "trainee", Hours: 38, Days: 5, Until: begins.AddMonths(36).Add(-1), Pay: ptr(int64(98000))}, Name: "Finn Albers", OwnMail: "finn@post.example",
		Title: "Auszubildender Bäcker", Team: "Backstube", Lead: x.id["lena"], Start: begins, Born: begins.AddMonths(-12 * 17).Add(40), Street: "Probeweg 9", Town: "12051 Berlin"}))
}
