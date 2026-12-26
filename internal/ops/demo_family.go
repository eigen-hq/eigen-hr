package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// family is what happens in people's lives at the bakery: Mia told yesterday
// that she is expecting, and only Rita knows. Ali takes two months when his
// child comes. Carla was at home with a sick child. Klara would like fewer
// hours, with a day off on which too few would be in the shop.
func (x *example) family(today civil.Date) {
	did[hr.Told](x)(x.as("mia", 1).TellChild(hr.TellChild{Role: "mother", Due: today.Add(150)}))
	due := today.Add(80)
	did[hr.Told](x)(x.as("ali", 30).TellChild(hr.TellChild{Role: "parent", Due: due}))
	did[hr.ParentalLook](x)(x.as("ali", 24).TakeParental(hr.ParentalAsk{Sections: []hr.Section{{To: due.AddMonths(2).Add(-1)}}}))
	cert := did[hr.Paper](x)(x.as("rita", 23).FamilyLetter(x.id["ali"], "certificate", ""))
	did[hr.Paper](x)(x.as("rita", 23).SendPaper(cert.ID))
	tue := today.Monday().Add(-6)
	did[hr.AtHome](x)(x.as("carla", today.Sub(tue)).SickChild(hr.SickChild{Last: tue.Add(1)}))
	week := law.Even(30*60, 4)
	did[hr.Wish](x)(x.as("klara", 2).AskHours(hr.Hours{Since: today.AddMonths(3).MonthEnd().Add(1), Week: &week, Note: "Freitags hätte ich gern Zeit für meine Oma."}))
}
