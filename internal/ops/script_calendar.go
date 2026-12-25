package ops

import "github.com/eigen-hq/eigen-hr/internal/civil"

// hearCalendar understands that somebody wants their shifts on the phone.
func hearCalendar(_ civil.Date, has func(l ...string) bool) (string, map[string]any) {
	switch {
	case has("kalender", "calendar") && has("mein", "handy", "telefon", "my ", "phone"):
		return "getMyCalendar", map[string]any{}
	}
	return "", nil
}

func tellCalendar(op string, x map[string]any, pick func(de, en string) string) string {
	switch op {
	case "getMyCalendar":
		if x["on"] == true {
			return pick("Dein Kalender läuft schon. Eine neue Adresse bekommst du hier: [In deinen Kalender](#calendar).", "Your calendar is running already. You get a new address here: [Into your calendar](#calendar).")
		}
		return pick("Das schaltest du selbst ein, die Adresse gehört nur dir: [In deinen Kalender](#calendar).", "You switch that on yourself, the address is yours alone: [Into your calendar](#calendar).")
	}
	return ""
}
