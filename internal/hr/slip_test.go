package hr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// What stands on a payslip is said word for word, or not at all.
func TestASlipIsReadByRule(t *testing.T) {
	for row, want := range map[string]string{
		"Gehalt 3.200,00":                                        "Gehalt=3.200,00",
		"1000 Gehalt L L J 3.200,00":                             "1000 Gehalt L L J=3.200,00",
		"Lohnsteuer 250,80-":                                     "Lohnsteuer=250,80-",
		"Nachtzuschlag 12,00 Std x 18,50 25,00 % 55,50":          "Nachtzuschlag=12,00 Std x 18,50 25,00 % 55,50",
		"Gesamt-Brutto: 3.440,00 € Auszahlungsbetrag 2.301,55 €": "Gesamt-Brutto=3.440,00 € | Auszahlungsbetrag=2.301,55 €",
		"3.200,00 3.440,00 2.301,55":                             "", // the words stand in another row
		"Gesamt-Brutto Auszahlungsbetrag":                        "",
		"3.200,00 Auszahlungsbetrag":                             "",
		"Gehalt 3.200,00 Auszahlungsbetrag":                      "",
		"Gehalt 3 200,00":                                        "", // three thousand, or a three and two hundred
		"Überweisung DE89370400440532013000 2.301,55":            "",
	} {
		got := []string{}
		for _, l := range slipLines([]string{"Bäckerei Krume\n" + row + "\nSeite 1"}) {
			got = append(got, l.Words+"="+l.Says)
		}
		if strings.Join(got, " | ") != want {
			t.Errorf("%q reads as %q", row, got)
		}
	}
	oct := []string{"Gehalt Oktober 2026 3.200,00\nPrämie 200,00\nGesamt-Brutto 3.400,00\nLohnsteuer 400,10-\nAuszahlungsbetrag 2.301,55"}
	nov := []string{"Gehalt November 2026 3.200,00\nVWL 40,00-\nGesamt-Brutto 3.200,00\nLohnsteuer 352,10-\nAuszahlungsbetrag 2.149,05"}
	october := Payslip{ID: "o", Month: civil.Must("2026-10-01")}
	for _, x := range []struct {
		before      Payslip
		now, was    []string
		says, other string
	}{
		{october, nov, oct, "Ausgezahlt werden 2.149,05 Euro. Das sind 152,50 Euro weniger als im Oktober. Neu darauf: VWL (40,00-). Nicht mehr darauf: Prämie (200,00).",
			"[{VWL 40,00- } {Prämie  200,00} {Gesamt-Brutto 3.200,00 3.400,00} {Lohnsteuer 352,10- 400,10-} {Auszahlungsbetrag 2.149,05 2.301,55}]"},
		{Payslip{}, nov, nil, "Ausgezahlt werden 2.149,05 Euro.", "[]"},
		{october, nov, nil, "Ausgezahlt werden 2.149,05 Euro. Die Abrechnung für Oktober kann ich nicht lesen, deshalb vergleiche ich nicht.", "[]"},
		{october, nil, oct, "Die Beträge kann ich aus dieser PDF nicht sicher herauslesen. Dort stehen sie.", "[]"},
		{october, []string{nov[0] + "\nAuszahlungsbetrag 99,00"}, oct, "Was ausgezahlt wird, kann ich aus dieser PDF nicht sicher herauslesen. Dort steht es.", ""},
	} {
		s := Payslip{ID: "n", Month: civil.Must("2026-11-01")}
		s.Tell(x.before, x.now, x.was)
		if got := fmt.Sprint(s.Changed); s.Says.DE != x.says || x.other != "" && got != x.other {
			t.Errorf("%s\n%s", s.Says.DE, got)
		}
	}
}
