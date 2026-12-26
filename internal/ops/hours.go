package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
)

// hours is the time account: how it came about, and putting it right.
func (h *HR) hours() {
	type whose struct {
		Person string `json:"person,omitempty" jsonschema:"left out: the person asking"`
	}
	add(h, op.Op{Name: "getHoursAccount", Kind: op.Read, Title: t("Zeitkonto ansehen", "See the time account"),
		About: "Someone's hours account (overtime, flexitime) and how it came about: what they brought along (before), then month by month worked against due, overtime paid out and corrections with their reason. All of it adds up to the balance. With what to do if it went far (advice). For the days of a month call getDays."},
		func(d *hr.Do, in whose) (hr.HoursAccount, error) { return d.ShowHours(in.Person) })
	add(h, op.Op{Name: "listHoursAccounts", Kind: op.Read, Rare: true, Title: t("Zeitkonten im Team ansehen", "See the team's time accounts"),
		About: "The hours accounts of the people the person leads, or of everyone for who looks after people, by name, each with the limit the company set for it; what they are together and who is over the limit (says), and the asker's own (me). Never rank people by it or compare them."},
		func(d *hr.Do, _ none) (hr.TeamAccounts, error) { return d.TeamHours() })
	add(h, op.Op{Name: "exportHours", Kind: op.Read, Rare: true, Title: t("Arbeitszeiten als Tabelle", "Working time as a table"),
		About: "Working time as a table to hand over: per person and day the begin, end, break, length and kind of contract, and which days are still open. Someone's own; who looks after people gets anyone's or everyone's. It is what customs (Zoll, minimum wage) or the pension insurance ask for: for Minijobs give kind mini. Never why somebody was away."},
		func(d *hr.Do, in hr.AskHours) (table.Sheet, error) { return d.HoursTable(in, who.From(d.Ctx).Lang) })
	add(h, op.Op{Name: "correctHours", Kind: op.Write, Retold: []string{"why"}, Title: t("Zeitkonto richtiggestellt", "Put a time account right"), Does: t("Zeitkonto richtigstellen", "Put a time account right"),
		About: "Adds hours to someone's time account or takes them off, with a reason the person reads. Only for who looks after people. If a day itself is wrong, change the day with tellDay; for overtime paid out use keepExtra."},
		func(d *hr.Do, in hr.Correct) (hr.HoursAccount, error) {
			if err := h.byPerson(d); err != nil {
				return hr.HoursAccount{}, err
			}
			h.about(d, in.Person)
			return d.CorrectHours(in)
		})
	type agree struct {
		Days []civil.Date `json:"days,omitempty" jsonschema:"which ones; left out: all of them"`
	}
	type agreed struct {
		Days int `json:"days" jsonschema:"how many there were"`
	}
	add(h, op.Op{Name: "agreeDays", Kind: op.Write, Later: true, Title: t("Eingetragene Tage bestätigt", "Agreed to days"), Does: t("Eingetragene Tage bestätigen", "Agree to days"),
		About: "Says for the person that days someone else entered or changed for them (look in getDays) are right. Only when they said so. To change one, use tellDay."},
		func(d *hr.Do, in agree) (agreed, error) {
			if err := h.byPerson(d); err != nil {
				return agreed{}, err
			}
			h.about(d, "")
			n, err := d.AgreeDays(in.Days)
			return agreed{n}, err
		})
	type off struct {
		Wait string `json:"wait" jsonschema:"the id of what waits, from getToday"`
	}
	add(h, op.Op{Name: "putOff", Kind: op.Write, Rare: true, Title: t("Später", "Later"), Does: t("Auf später legen", "Put off"),
		About: "Lets a suggestion on the start page rest for four weeks: about a time account or a talk (waits of kind hours and talk in getToday). For a day worked during leave (worked-) it is the no: the day stays leave."},
		func(d *hr.Do, in off) (none, error) { return none{}, d.PutOff(in.Wait) })
}
