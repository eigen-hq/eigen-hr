package law

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Office is an authority for safety at work with the address a letter goes to.
type Office struct {
	Name    string `json:"name"`
	Address string `json:"address"`       // the lines under the name
	For     string `json:"for,omitempty"` // whom it looks after, where a state has several
	towns   []string
}

// Safety is who has to know that a pregnant woman works here (section 27 (1) MuSchG): the authority of the state.
type Safety struct {
	// Online is the state's own form for it, where it has one.
	Online string `json:"online,omitempty"`
	// Office is the one that looks after the town, where that is certain.
	Office *Office `json:"office,omitempty"`
	// Offices are all of the state, for whom the town does not settle it.
	Offices []Office `json:"offices,omitempty"`
}

// SafetyList is where the federal ministry for families keeps all authorities.
const SafetyList = "https://www.bmbfsfj.bund.de/bmbfsfj/themen/familie/familienleistungen/aufsichtsbehoerden-fuer-mutterschutz-und-kuendigungsschutz-informationen-der-laender-73648"

// The addresses are from that list as it stood on 23 January 2026. Where one authority looks after the whole state, its
// head office stands for all of it. The forms are the ones the states' own pages lead to; docs/law.md names them.
var (
	safetyForms = map[civil.State]string{
		"BW": "https://www.service-bw.de/zufi/leistungen/1086",
		"BY": "https://www.bayernportal.de/dokumente/leistung/7622824562138",
		"HE": "https://portal-civ-hel.ekom21.de/civ-hel.public/start.html?oe=00.00.HE.HMSI.III.MUS&mode=cc&cc_key=Mutterschutzanzeige",
		"NW": "https://www.arbeitsschutz.nrw.de/antraege-formulare-hinweise/mitteilung-ueber-die-beschaeftigung-einer-schwangeren-oder-stillenden",
	}
	safetyOffices = map[civil.State][]Office{
		"BY": {
			{"Regierung von Oberbayern", "Gewerbeaufsichtsamt\nHeßstraße 130\n80797 München", "Oberbayern", []string{"München", "Ingolstadt", "Rosenheim"}},
			{"Regierung von Niederbayern", "Gewerbeaufsichtsamt\nGestütstraße 10\n84028 Landshut", "Niederbayern", []string{"Landshut", "Passau", "Straubing"}},
			{"Regierung der Oberpfalz", "Gewerbeaufsichtsamt\nÄgidienplatz 1\n93039 Regensburg", "Oberpfalz", []string{"Regensburg", "Amberg", "Weiden"}},
			{"Regierung von Oberfranken", "Gewerbeaufsichtsamt\nOberer Bürglaß 34-36\n96450 Coburg", "Oberfranken", []string{"Bamberg", "Bayreuth", "Coburg", "Hof"}},
			{"Regierung von Mittelfranken", "Gewerbeaufsichtsamt\nRoonstraße 20\n90429 Nürnberg", "Mittelfranken", []string{"Nürnberg", "Fürth", "Erlangen", "Ansbach", "Schwabach"}},
			{"Regierung von Unterfranken", "Gewerbeaufsichtsamt\nGeorg-Eydel-Straße 13\n97082 Würzburg", "Unterfranken", []string{"Würzburg", "Schweinfurt", "Aschaffenburg"}},
			{"Regierung von Schwaben", "Gewerbeaufsichtsamt\nMorellstraße 30d\n86159 Augsburg", "Schwaben", []string{"Augsburg", "Kaufbeuren", "Kempten", "Memmingen"}},
		},
		"BE": {{Name: "Landesamt für Arbeitsschutz, Gesundheitsschutz und technische Sicherheit Berlin", Address: "Turmstraße 21\n10559 Berlin"}},
		"BB": {{Name: "Landesamt für Arbeitsschutz, Verbraucherschutz und Gesundheit", Address: "Horstweg 57\n14478 Potsdam"}},
		"HB": {
			{"Gewerbeaufsicht des Landes Bremen, Dienstort Bremen", "Parkstraße 58/60\n28209 Bremen", "Bremen", []string{"Bremen"}},
			{"Gewerbeaufsicht des Landes Bremen, Dienstort Bremerhaven", "Lange Straße 119\n27580 Bremerhaven", "Bremerhaven", []string{"Bremerhaven"}},
		},
		"HH": {{Name: "Behörde für Justiz und Verbraucherschutz", Address: "Staatliche Arbeitsschutzaufsicht\nBillstraße 80\n20539 Hamburg"}},
		"MV": {{Name: "Landesamt für Gesundheit und Soziales", Address: "Abteilung Arbeitsschutz und technische Sicherheit\nErich-Schlesinger-Straße 35\n18059 Rostock"}},
		"NI": {
			{"Staatliches Gewerbeaufsichtsamt Braunschweig", "Ludwig-Winter-Straße 2\n38120 Braunschweig", "Braunschweig, Salzgitter, Wolfsburg, Landkreise Gifhorn, Goslar, Helmstedt, Peine und Wolfenbüttel", []string{"Braunschweig", "Salzgitter", "Wolfsburg"}},
			{"Staatliches Gewerbeaufsichtsamt Celle", "Im Werder 9\n29221 Celle", "Landkreise Celle, Heidekreis und Verden", []string{"Celle", "Verden"}},
			{"Staatliches Gewerbeaufsichtsamt Cuxhaven", "Elfenweg 15\n27474 Cuxhaven", "Landkreise Cuxhaven, Osterholz, Rotenburg (Wümme) und Stade", []string{"Cuxhaven"}},
			{"Staatliches Gewerbeaufsichtsamt Emden", "Brückstraße 38\n26725 Emden", "Emden, Landkreise Aurich, Leer, Wittmund und der Norden des Emslands bis Meppen", []string{"Emden", "Papenburg", "Meppen"}},
			{"Staatliches Gewerbeaufsichtsamt Göttingen", "Alva-Myrdal-Weg 1\n37085 Göttingen", "Landkreise Göttingen und Northeim", []string{"Göttingen"}},
			{"Staatliches Gewerbeaufsichtsamt Hannover", "Freundallee 9c\n30173 Hannover", "Region Hannover, Landkreise Diepholz und Nienburg (Weser)", []string{"Hannover"}},
			{"Staatliches Gewerbeaufsichtsamt Hildesheim", "Goslarsche Straße 3\n31134 Hildesheim", "Landkreise Hildesheim, Hameln-Pyrmont, Holzminden und Schaumburg", []string{"Hildesheim"}},
			{"Staatliches Gewerbeaufsichtsamt Lüneburg", "Auf der Hude 2\n21339 Lüneburg", "Landkreise Lüneburg, Harburg, Lüchow-Dannenberg und Uelzen", []string{"Lüneburg"}},
			{"Staatliches Gewerbeaufsichtsamt Oldenburg", "Theodor-Tantzen-Platz 8\n26122 Oldenburg", "Delmenhorst, Oldenburg, Wilhelmshaven, Landkreise Ammerland, Cloppenburg, Friesland, Oldenburg, Vechta und Wesermarsch", []string{"Oldenburg", "Delmenhorst", "Wilhelmshaven"}},
			{"Staatliches Gewerbeaufsichtsamt Osnabrück", "Johann-Domann-Straße 2\n49080 Osnabrück", "Osnabrück, Landkreise Osnabrück und Grafschaft Bentheim und der Süden des Emslands um Lingen", []string{"Osnabrück", "Lingen"}},
		},
		"NW": {
			{"Bezirksregierung Arnsberg", "Seibertzstraße 1\n59821 Arnsberg", "Regierungsbezirk Arnsberg", []string{"Arnsberg", "Bochum", "Dortmund", "Hagen", "Hamm", "Herne"}},
			{"Bezirksregierung Detmold", "Leopoldstraße 15\n32756 Detmold", "Regierungsbezirk Detmold", []string{"Detmold", "Bielefeld"}},
			{"Bezirksregierung Düsseldorf", "Cecilienallee 2\n40474 Düsseldorf", "Regierungsbezirk Düsseldorf", []string{"Düsseldorf", "Duisburg", "Essen", "Krefeld", "Mönchengladbach", "Mülheim", "Oberhausen", "Remscheid", "Solingen", "Wuppertal"}},
			{"Bezirksregierung Köln", "Zeughausstraße 2-10\n50667 Köln", "Regierungsbezirk Köln", []string{"Köln", "Aachen", "Bonn", "Leverkusen"}},
			{"Bezirksregierung Münster", "Domplatz 1-3\n48143 Münster", "Regierungsbezirk Münster", []string{"Münster", "Bottrop", "Gelsenkirchen"}},
		},
		"RP": {
			{"Struktur- und Genehmigungsdirektion Nord", "Zentralreferat Gewerbeaufsicht\nStresemannstraße 3-5\n56068 Koblenz", "Koblenz, Trier und der Norden des Landes", []string{"Koblenz", "Trier"}},
			{"Struktur- und Genehmigungsdirektion Süd", "Abteilung 2, Gewerbeaufsicht\nFriedrich-Ebert-Straße 14\n67433 Neustadt an der Weinstraße", "Mainz, Rheinhessen und die Pfalz", []string{"Mainz", "Worms", "Ludwigshafen", "Kaiserslautern", "Neustadt", "Speyer", "Landau", "Frankenthal", "Pirmasens", "Zweibrücken"}},
		},
		"SL": {{Name: "Landesamt für Umwelt- und Arbeitsschutz", Address: "Don-Bosco-Straße 1\n66119 Saarbrücken"}},
		"SN": {{Name: "Landesdirektion Sachsen", Address: "Abteilung 5, Arbeitsschutz und Marktüberwachung\nBrückenstraße 10\n09111 Chemnitz"}},
		"ST": {{Name: "Landesamt für Verbraucherschutz", Address: "Fachbereich 5, Arbeitsschutz\nFreiimfelder Straße 68\n06112 Halle (Saale)"}},
		"SH": {{Name: "Staatliche Arbeitsschutzbehörde bei der Unfallkasse Nord", Address: "Seekoppelweg 5a\n24113 Kiel"}},
		"TH": {{Name: "Landesamt für Verbraucherschutz", Address: "Abteilung Arbeitsschutz\nKarl-Liebknecht-Straße 4\n98527 Suhl"}},
	}
)

// SafetyFor finds the authority for a company by its state and its town, which may carry a postcode. A town no list
// names is not guessed at.
func SafetyFor(state civil.State, town string) Safety {
	s := Safety{Online: safetyForms[state], Offices: safetyOffices[state]}
	if len(s.Offices) == 1 {
		s.Office, s.Offices = &s.Offices[0], nil
		return s
	}
	in := strings.TrimLeft(town, "0123456789 ")
	for i, o := range s.Offices {
		if slices.ContainsFunc(o.towns, func(t string) bool {
			rest, ok := strings.CutPrefix(in, t)
			// "Mülheim an der Ruhr" is Mülheim; "Landshuter Heide" would not be Landshut, and "Neustadt am Rübenberge" is another one.
			return ok && (rest == "" || strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, " (") || slices.Contains([]string{" an der Ruhr", " am Rhein", " an der Weinstraße", " in der Pfalz", " in der Oberpfalz", " im Allgäu"}, rest))
		}) {
			s.Office, s.Offices = &s.Offices[i], nil
			return s
		}
	}
	return s
}

// Named is the office with that name in a state, for whom somebody picked it.
func (s Safety) Named(name string) (Office, bool) {
	i := slices.IndexFunc(s.Offices, func(o Office) bool { return o.Name == name })
	if i < 0 {
		return Office{}, false
	}
	return s.Offices[i], true
}
