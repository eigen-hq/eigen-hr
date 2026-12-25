package hr

import (
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// payOfYear is what a month pays in a later year of an apprenticeship, when it
// rises by the same share as the law's own steps. It has to rise every year
// (section 17 (1) BBiG).
func payOfYear(pay int64, from, on, then civil.Date) int64 {
	least := law.LeastTrainee(from, then)
	return max(least, (pay*least/law.LeastTrainee(from, on)+50)/100*100)
}

// apprenticeship is the contract of an apprentice: the law's own list of what
// has to be in it (section 11 (1) BBiG), in its order.
func apprenticeship(s Settings, p Person, t Terms, begun civil.Date) string {
	w := &writing{}
	fmt.Fprintf(w, "# Ausbildungsvertrag\n\nzwischen **%s**, %s, %s (Ausbildungsbetrieb) und **%s**, %s, %s (im Folgenden „du“)\n",
		blank(s.Company), blank(s.Street), blank(s.Town), p.Name, blank(p.Street), blank(p.Town))
	w.sec("Ausbildung",
		fmt.Sprintf("(1) Du lernst den Beruf %s.", blank(trade(p.Title))),
		"(2) Ziel ist, dass du am Ende alles kannst, was der Beruf verlangt, und die Abschlussprüfung bestehst.",
		"(3) Was du wann lernst, steht im Ausbildungsplan. Er liegt diesem Vertrag bei und gehört dazu.")
	end := "________________"
	if !t.Until.IsZero() {
		end = german(t.Until)
	}
	begins := "beginnt am " + german(t.Since)
	if !begun.IsZero() {
		begins = "hat am " + german(begun) + " begonnen"
	}
	w.sec("Beginn und Dauer",
		fmt.Sprintf("(1) Die Ausbildung %s und endet am %s.", begins, end),
		"(2) Bestehst du die Abschlussprüfung früher, endet sie, sobald das Ergebnis bekannt ist. Bestehst du sie nicht, kannst du bis zur nächsten Prüfung verlängern, höchstens um ein Jahr.")
	w.sec("Ausbildungsort",
		fmt.Sprintf("(1) Du lernst in %s, %s.", blank(s.Street), blank(s.Town)),
		"(2) Dazu kommen die Berufsschule und die Lehrgänge außerhalb des Betriebs, die zur Ausbildung gehören. Dafür bist du frei, und die Zeit wird bezahlt.")
	young := ""
	if !p.Born.IsZero() && law.Age(p.Born, t.Since) < 18 {
		young = "(2) Solange du noch keine 18 bist, sind es höchstens acht Stunden am Tag und 40 in der Woche an fünf Tagen."
	}
	w.sec("Tägliche Ausbildungszeit",
		fmt.Sprintf("(1) Die Ausbildungszeit beträgt %s Stunden in der Woche: %s.", decimal(float64(t.Week.Weekly())/60), weekWords(t.Week)), young)
	w.sec("Probezeit", fmt.Sprintf("Die Probezeit dauert bis zum %s. In dieser Zeit können beide Seiten jederzeit kündigen, ohne eine Frist.", german(t.TrialTo)))
	pay := []string{"(1) Du bekommst ________________ brutto im Monat."}
	switch {
	case t.Pay > 0 && !begun.IsZero() && begun != t.Since:
		pay[0] = "(1) Du bekommst seit dem " + german(t.Since) + " brutto im Monat " + euro(t.Pay) + ". In jedem weiteren Ausbildungsjahr ist es mehr."
	case t.Pay > 0:
		pay[0] = "(1) Du bekommst brutto im Monat " + euro(t.Pay) + " im ersten Ausbildungsjahr"
		for y := 1; y < 4 && !t.Until.IsZero() && t.Until.After(t.Since.AddMonths(12*y).Add(30)); y++ {
			pay[0] += fmt.Sprintf(", %s im %s", euro(payOfYear(t.Pay, t.Since, t.Since, t.Since.AddMonths(12*y))), [...]string{"", "zweiten", "dritten", "vierten"}[y])
		}
		pay[0] += "."
	}
	w.sec("Vergütung", append(pay,
		"(2) Das Geld für einen Monat ist spätestens an seinem letzten Arbeitstag auf deinem Konto.",
		"(3) Arbeitest du länger als vereinbart, wird das bezahlt oder durch freie Zeit ausgeglichen.")...)
	w.sec("Urlaub", fmt.Sprintf("Du hast %s Arbeitstage Urlaub im Kalenderjahr. Steht dir wegen deines Alters nach dem Gesetz mehr zu, bekommst du mehr. Nimm ihn am besten in den Ferien der Berufsschule.", decimal(t.Leave)))
	w.sec("Ausbildungsnachweis", "Du führst den Ausbildungsnachweis elektronisch, während der Arbeitszeit. Dein Ausbilder sieht ihn regelmäßig durch.")
	w.sec("Krankheit",
		"(1) Wenn du nicht kommen kannst, sag am selben Tag Bescheid, möglichst vor Arbeitsbeginn, und wie lange es voraussichtlich dauert. An Schultagen auch der Berufsschule.",
		doctorWords(s.DoctorOn),
		"(3) Bei Krankheit wird die Vergütung bis zu sechs Wochen weitergezahlt.")
	w.sec("Kündigung",
		"(1) Nach der Probezeit kann nur noch aus einem wichtigen Grund gekündigt werden, dann ohne Frist.",
		"(2) Willst du die Ausbildung aufgeben oder einen anderen Beruf lernen, kannst du mit vier Wochen Frist kündigen.",
		"(3) Eine Kündigung muss auf Papier und mit eigenhändiger Unterschrift erfolgen, nach der Probezeit mit den Gründen.")
	w.sec("Schluss",
		"(1) Auf die Ausbildung sind keine Tarifverträge und keine Betriebs- oder Dienstvereinbarungen anzuwenden.",
		"(2) Mündliche Absprachen daneben gibt es nicht.")
	return w.String()
}

// trade is what an apprentice learns, out of what they are called here.
func trade(title string) string {
	for _, s := range []string{"Auszubildender ", "Auszubildende ", "Azubi ", "zum ", "zur ", "als "} {
		title = strings.TrimPrefix(title, s)
	}
	return title
}

// writing is a contract in the making: its sections number themselves.
type writing struct {
	strings.Builder
	n int
}

func (w *writing) sec(title string, lines ...string) {
	w.n++
	fmt.Fprintf(w, "\n## § %d %s\n\n", w.n, title)
	for _, l := range lines {
		if l != "" {
			w.WriteString(l + "\n\n")
		}
	}
}

// blank leaves room for what is not known yet.
func blank(v string) string {
	if v == "" {
		return "________________"
	}
	return v
}
