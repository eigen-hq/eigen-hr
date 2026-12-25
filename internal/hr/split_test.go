package hr

import (
	"fmt"
	"testing"
)

// Whose pages are whose. A page goes to someone only when it says so itself.
func TestSplit(t *testing.T) {
	people := []Known{
		{"tom", "Tom Brandt", "104", "65 140390 B 012"}, {"mia", "Mia Müller-Lüdenscheid", "00105", ""}, {"jonas", "Jonas Krume", "100", "65010170K011"},
		{"anna", "Anna Schmidt", "110", ""}, {"anna2", "Anna Schmidt", "111", ""}, {"lukasz", "Dr. Łukasz Maria Nowak", "", ""},
	}
	slip := func(who string) string {
		return "Bäckerei Krume GmbH, Berlin\nEntgeltabrechnung November 2026\nEintritt 01.03.2021\n" + who + "\nGehalt 3.240,00\nGesamt-Brutto 3.440,00 Auszahlungsbetrag 2.301,55"
	}
	owner := func(who string) string { return "Inhaber Jonas Krume\n" + slip(who) }
	more := "Fortsetzung\nUrlaub 12,00 Tage\nKrankheit 2,00"
	for name, x := range map[string]struct {
		files [][]string
		want  string // person or ?guess, with the pages
	}{
		"one page each, three ways to write a name": {[][]string{{slip("Tom Brandt"), slip("MUELLER-LUEDENSCHEID, MIA"), slip("Nowak Lukasz")}}, "tom[0] mia[1] lukasz[2]"},
		"a page that follows, with and without the name": {[][]string{{slip("Brandt, Tom"), more, slip("Mia Müller-Lüdenscheid"), more + "\nMia Müller-Lüdenscheid", slip("Brandt, Tom") + " Berichtigt für Oktober 2026 Oktober 2026"}},
			"tom[0 1] mia[2 3] tom[4]2026-10-01"},
		"someone nobody knows gets nobody's page":            {[][]string{{slip("Tom Brandt"), slip("Neue Kollegin"), more, slip("Mia Müller-Lüdenscheid")}}, "tom[0] ?[1 2] mia[3]"},
		"a form with other words is known by being the same": {[][]string{{"Lohnzettel Steuerklasse Kinderfreibetrag Krankenkasse Bank Tom Brandt", "Lohnzettel Steuerklasse Kinderfreibetrag Krankenkasse Bank Neue Kollegin"}}, "tom[0] ?[1]"},
		"a number of someone else outweighs the name":        {[][]string{{slip("Ansprechpartner Tom Brandt SV-Nummer 12 010190 X 555"), more}}, "?tom[0 1]"},
		"the social security number alone is enough":         {[][]string{{slip("T. Brandt 65140390B012"), slip("Pers.-Nr. 0105")}}, "tom[0] ?mia[1]"},
		"two of a name need the staff number":                {[][]string{{slip("Anna Schmidt Personal-Nr.: 00111"), slip("Anna Schmidt")}}, "anna2[0] ?[1]"},
		"the same page twice is there twice":                 {[][]string{{slip("Tom Brandt"), slip("Tom Brandt")}}, "tom[0] tom[1]"},
		"a new file is a new slip":                           {[][]string{{slip("Tom Brandt")}, {more}, {slip("Mia Müller-Lüdenscheid")}}, "tom[0] ?[1] mia[2]"},
		"the owner's name in the head of every slip":         {[][]string{{owner("Tom Brandt"), owner("65010170K011"), owner("Neue Kollegin"), owner("Mia Müller-Lüdenscheid")}}, "tom[0] jonas[1] ?[2] mia[3]"},
		"an empty back page belongs to the front":            {[][]string{{slip("Tom Brandt"), "", slip("Mia Müller-Lüdenscheid"), " \n"}}, "tom[0 1] mia[2 3]"},
		"a list of everyone goes to nobody":                  {[][]string{{"Lohnjournal\nTom Brandt 3.440,00\nMia Müller-Lüdenscheid 14,60", slip("Tom Brandt")}}, "?[0] tom[1]"},
		"a scan has no words, so a person says whose it is":  {[][]string{{""}, {""}}, "?[0] ?[1]"},
	} {
		got := ""
		for _, s := range Split(x.files, people) {
			who := s.Person
			if who == "" {
				who = "?" + s.Guess
			}
			got += fmt.Sprintf(" %s%v", who, s.Pages)
			if m := s.Month.String(); m != "" && m != "2026-11-01" {
				got += m
			}
		}
		if got != " "+x.want {
			t.Errorf("%s:\n got%s\nwant %s", name, got, x.want)
		}
	}
	s := Split([][]string{{slip("Tom Brandt")}}, people)[0]
	if fmt.Sprint(s.Sums) != "[230155 324000 344000]" {
		t.Errorf("the amounts read as %v", s.Sums)
	}
}
