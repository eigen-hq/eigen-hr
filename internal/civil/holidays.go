package civil

import "time"

// State is one of the sixteen German states, by its ISO 3166-2 code without
// the country: BY, NW, BE. Which days are off depends on where someone works.
type State string

// States are all sixteen, with the names people know them by.
var States = map[State]string{
	"BW": "Baden-Württemberg", "BY": "Bayern", "BE": "Berlin", "BB": "Brandenburg",
	"HB": "Bremen", "HH": "Hamburg", "HE": "Hessen", "MV": "Mecklenburg-Vorpommern",
	"NI": "Niedersachsen", "NW": "Nordrhein-Westfalen", "RP": "Rheinland-Pfalz", "SL": "Saarland",
	"SN": "Sachsen", "ST": "Sachsen-Anhalt", "SH": "Schleswig-Holstein", "TH": "Thüringen",
}

// Easter is Easter Sunday of the year (Gauss, in the form of Butcher).
func Easter(y int) Date {
	a, b, c := y%19, y/100, y%100
	d, e := b/4, b%4
	g := (8*b + 13) / 25
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 19*l) / 433
	month := (h + l - 7*m + 90) / 25
	day := (h + l - 7*m + 33*month + 19) % 32
	return Of(y, time.Month(month), day)
}

// Holiday is the name of the public holiday d is in the state, or empty.
// Days that are off only in some towns (Assumption in parts of Bavaria,
// Corpus Christi in parts of Saxony and Thuringia, the peace festival in
// Augsburg) are not known here: the company enters those itself.
func Holiday(s State, d Date) string {
	in := func(l ...State) bool {
		for _, x := range l {
			if x == s {
				return true
			}
		}
		return false
	}
	e := Easter(d.Year())
	switch d.Sub(e) {
	case -2:
		return "Karfreitag"
	case 0:
		if in("BB") {
			return "Ostersonntag"
		}
	case 1:
		return "Ostermontag"
	case 39:
		return "Christi Himmelfahrt"
	case 49:
		if in("BB") {
			return "Pfingstsonntag"
		}
	case 50:
		return "Pfingstmontag"
	case 60:
		if in("BW", "BY", "HE", "NW", "RP", "SL") {
			return "Fronleichnam"
		}
	}
	switch m, day := d.Month(), d.Day(); {
	case m == 1 && day == 1:
		return "Neujahr"
	case m == 1 && day == 6 && in("BW", "BY", "ST"):
		return "Heilige Drei Könige"
	case m == 3 && day == 8 && (in("BE") && d.Year() >= 2019 || in("MV") && d.Year() >= 2023):
		return "Frauentag"
	case m == 5 && day == 1:
		return "Tag der Arbeit"
	case m == 8 && day == 15 && in("SL"):
		return "Mariä Himmelfahrt"
	case m == 9 && day == 20 && in("TH") && d.Year() >= 2019:
		return "Weltkindertag"
	case m == 10 && day == 3:
		return "Tag der Deutschen Einheit"
	case m == 10 && day == 31 && in("BB", "HB", "HH", "MV", "NI", "SN", "ST", "SH", "TH"):
		return "Reformationstag"
	case m == 11 && day == 1 && in("BW", "BY", "NW", "RP", "SL"):
		return "Allerheiligen"
	case m == 11 && in("SN") && day >= 16 && day <= 22 && d.Weekday() == time.Wednesday:
		return "Buß- und Bettag"
	case m == 12 && day == 25:
		return "Erster Weihnachtstag"
	case m == 12 && day == 26:
		return "Zweiter Weihnachtstag"
	}
	return ""
}
