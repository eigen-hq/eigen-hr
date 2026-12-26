package law

import (
	"regexp"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Every state has somebody a letter reaches, and a town that is not certain is left to a person.
func TestSafetyFor(t *testing.T) {
	last := regexp.MustCompile(`\n\d{5} [A-ZÄÖÜ][^\n]+$`)
	for s := range civil.States {
		x := SafetyFor(s, "")
		if x.Office == nil && len(x.Offices) < 2 && x.Online == "" {
			t.Errorf("%s: nobody", s)
		}
		for _, o := range append(x.Offices, func() []Office {
			if x.Office == nil {
				return nil
			}
			return []Office{*x.Office}
		}()...) {
			if !last.MatchString("\n"+o.Address) || strings.Contains(o.Address, "Str.") {
				t.Errorf("%s: %s has no address: %q", s, o.Name, o.Address)
			}
		}
	}
	for _, x := range []struct {
		state      civil.State
		town, want string
	}{
		{"NW", "50667 Köln", "Bezirksregierung Köln"}, {"NW", "45468 Mülheim an der Ruhr", "Bezirksregierung Düsseldorf"}, {"NW", "50321 Brühl", ""}, {"NW", "", ""},
		{"NI", "31535 Neustadt am Rübenberge", ""}, {"RP", "67433 Neustadt an der Weinstraße", "Struktur- und Genehmigungsdirektion Süd"}, {"RP", "56759 Kaisersesch", ""},
		{"BY", "92637 Weiden in der Oberpfalz", "Regierung der Oberpfalz"}, {"BY", "82256 Fürstenfeldbruck", ""}, {"HB", "27580 Bremerhaven", "Gewerbeaufsicht des Landes Bremen, Dienstort Bremerhaven"}, {"BE", "10115 Berlin", "Landesamt für Arbeitsschutz, Gesundheitsschutz und technische Sicherheit Berlin"},
	} {
		got := ""
		if o := SafetyFor(x.state, x.town).Office; o != nil {
			got = o.Name
		}
		if got != x.want {
			t.Errorf("%s: %q, want %q", x.town, got, x.want)
		}
	}
	for _, l := range safetyOffices {
		for i, o := range l {
			if got, ok := (Safety{Offices: l}).Named(o.Name); !ok || got.Address != l[i].Address {
				t.Errorf("%s stands twice: whoever picks it gets the other one", o.Name)
			}
		}
	}
}
