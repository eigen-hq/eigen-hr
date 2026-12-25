package ops

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// meets gives two applicants a date: Jan picked the next morning Lena is
// there for a trial day, and Amira has not picked one of hers yet.
func (x *example) meets() {
	list := did[[]hr.Job](x)(x.as("lena", 0).Jobs())
	i := slices.IndexFunc(list, func(j hr.Job) bool { return j.Slug == "baecker" })
	if x.err != nil || i < 0 {
		return
	}
	all := did[[]hr.Applicant](x)(x.as("lena", 0).Applicants(list[i].ID))
	offer := func(name string, ago int, kind, words string) (a hr.Applicant) {
		if x.err != nil {
			return a
		}
		a = all[slices.IndexFunc(all, func(a hr.Applicant) bool { return a.Name == name })]
		ask := hr.MeetAsk{ID: a.ID, Kind: kind, From: x.Day().Add(1)}
		look := did[hr.MeetLook](x)(x.as("lena", ago).LookMeet(ask))
		a, _, err := x.as("lena", ago).OfferMeet(hr.Offer{MeetAsk: ask, Times: look.Times})
		did[none](x)(none{}, err)
		did[hr.Remark](x)(x.as("lena", ago).Remark(a.ID, words, true))
		return a
	}
	jan := offer("Jan Petersen", 2, "trial", "Magst du einen Vormittag mit uns backen?\n\nHallo Jan,\n\nschön war es am Telefon. Komm für etwa 4 Stunden zu uns und sieh dir an, wie wir arbeiten, bezahlt natürlich.\n\nViele Grüße\nLena Vogt")
	if x.err != nil {
		return
	}
	d := x.as("", 1)
	d.By = hr.Actor{Name: jan.Name, Link: jan.Mail}
	_, _, err := d.PickMeet(jan.ID, jan.Meet.Times[0], "")
	did[none](x)(none{}, err)
	offer("Amira Haddad", 3, "here", "Lernen wir uns kennen? Bäcker\n\nHallo Amira,\n\ndanke für deine Bewerbung als Bäcker. Wir haben sie gern gelesen und möchten dich kennenlernen.\n\nViele Grüße\nLena Vogt")
}
