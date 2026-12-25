package ops

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// hearCalendar understands where somebody works, and that they want their
// shifts on the phone.
func hearCalendar(today civil.Date, has func(l ...string) bool) (string, map[string]any) {
	switch {
	case has("kalender", "calendar") && has("mein", "handy", "telefon", "my ", "phone"):
		return "getCalendarAddress", map[string]any{}
	case !has("zu hause", "zuhause", "homeoffice", "from home", "at home") || has("krank", "sick", "kind", "child", "wer ", "who "):
		return "", nil
	case has("morgen", "tomorrow"):
		return "workFromHome", map[string]any{"home": []civil.Date{today.Add(1)}}
	case has("heute", "today"):
		return "workFromHome", map[string]any{"home": []civil.Date{today}}
	}
	week := []int{}
	for name, d := range weekday {
		if has(name+"s", "jeden "+name, "every "+name) {
			week = append(week, int(d))
		}
	}
	if len(week) == 0 {
		return "", nil
	}
	slices.Sort(week)
	return "workFromHome", map[string]any{"weekdays": week}
}

func tellCalendar(op string, x map[string]any, pick func(de, en string) string) string {
	switch op {
	case "getCalendarAddress":
		if x["there"] == true {
			return pick("Dein Kalender läuft schon. Eine neue Adresse bekommst du hier: [In deinen Kalender](#calendar).", "Your calendar is running already. You get a new address here: [Into your calendar](#calendar).")
		}
		return pick("Das schaltest du selbst ein, die Adresse gehört nur dir: [In deinen Kalender](#calendar).", "You switch that on yourself, the address is yours alone: [Into your calendar](#calendar).")
	case "workFromHome":
		var days []string
		l, _ := x["weekdays"].([]any)
		for _, n := range l {
			if f, ok := n.(float64); ok && f >= 0 && f < 7 {
				days = append(days, pick([]string{"sonntags", "montags", "dienstags", "mittwochs", "donnerstags", "freitags", "samstags"}[int(f)], []string{"Sundays", "Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays"}[int(f)]))
			}
		}
		if single, _ := x["days"].([]any); len(days) > 0 && len(single) == 0 {
			last := len(days) - 1
			list := strings.Join(days[:last], ", ") + pick(" und ", " and ") + days[last]
			if last == 0 {
				list = days[0]
			}
			return pick("Gemerkt: "+list+" arbeitest du zu Hause. Dein Team sieht es im Kalender.", "Noted: on "+list+" you work from home. Your team sees it in the calendar.")
		}
		return pick("Gemerkt. Dein Team sieht im Kalender, dass du zu Hause arbeitest.", "Noted. Your team sees in the calendar that you work from home.")
	}
	return ""
}
