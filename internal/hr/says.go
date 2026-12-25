package hr

// What a code means, in a sentence. The page shows it and an assistant reads
// it, so nobody has to know the codes.

import (
	"fmt"

	"github.com/eigen-hq/eigen-hr/internal/law"
)

// told gives each reason its sentence.
func told(l []Snag) {
	for i := range l {
		l[i].Says = l[i].words()
	}
}

func (s Snag) words() Text {
	switch year := s.Day.Year(); {
	case s.Code == "few-days" && s.Left > 0:
		left := daysText(s.Left)
		return Text{fmt.Sprintf("So viele Tage sind %d nicht mehr übrig, nur noch %s.", year, left.DE), fmt.Sprintf("There are not that many days left in %d, only %s.", year, left.EN)}
	case s.Code == "few-days":
		return Text{fmt.Sprintf("Für %d ist kein Urlaub mehr übrig.", year), fmt.Sprintf("There is no leave left for %d.", year)}
	case s.Code == "unsure":
		return Text{fmt.Sprintf("Wie viel Urlaub %d noch übrig ist, hat noch niemand eingetragen.", year), fmt.Sprintf("Nobody has entered yet how much leave is left in %d.", year)}
	case s.Code == "team" && len(s.Who) == 1:
		return Text{s.Who[0] + " ist dann auch weg.", s.Who[0] + " is away then too."}
	case s.Code == "team" && len(s.Who) > 1:
		n := len(s.Who) - 1
		return Text{join(s.Who[:n]) + " und " + s.Who[n] + " sind dann auch weg.", join(s.Who[:n]) + " and " + s.Who[n] + " are away then too."}
	case s.Code == "team":
		return Text{"Dann sind schon viele aus dem Team weg.", "Many of the team are away then already."}
	case s.Code == "plan":
		at := dayText(s.Day)
		return Text{"Am " + at.DE + " bliebe eine Schicht leer: Niemand sonst hat da Zeit und noch Stunden frei.", "A shift on " + at.EN + " would stay empty: nobody else is free then and has hours left."}
	case s.Code == "soon":
		return Text{"Das ist sehr kurzfristig.", "That is at very short notice."}
	}
	return Text{"Darüber entscheidet bei euch immer ein Mensch.", "A person always decides on this here."}
}

// Finding is what the law would mind about a day, and what it means.
type Finding struct {
	law.Finding
	Says Text `json:"says"`
}

func findings(l []law.Finding) []Finding {
	out := make([]Finding, 0, len(l))
	for _, f := range l {
		out = append(out, Finding{f, finding(f)})
	}
	return out
}

func finding(f law.Finding) Text {
	is, must, until := clock(f.Is), clock(f.Must), long(f.Until)
	switch f.Code {
	case law.TooLong:
		return Text{is + " sind mehr als erlaubt. Nach " + must + " ist Schluss.", is + " is more than allowed. The limit is " + must + "."}
	case law.BreakMissing:
		return Text{fmt.Sprintf("Pause: %d Minuten. Bei dieser Länge müssen es %d sein.", f.Is, f.Must), fmt.Sprintf("Break: %d minutes. A day this long needs %d.", f.Is, f.Must)}
	case law.NoBreakLong:
		return Text{"Mehr als sechs Stunden am Stück ohne Pause.", "More than six hours in one go without a break."}
	case law.RestShort:
		return Text{"Nur " + is + " Ruhe seit dem letzten Feierabend. Elf Stunden müssen es sein.", "Only " + is + " of rest since the last day's end. It has to be eleven hours."}
	case law.Sunday:
		return Text{"Sonntagsarbeit. Dafür gehört ein freier Tag dazu, bis " + until.DE + ".", "Sunday work. A day off belongs to it, by " + until.EN + "."}
	case law.Holiday:
		return Text{"Arbeit am Feiertag. Dafür gehört ein freier Tag dazu, bis " + until.DE + ".", "Work on a public holiday. A day off belongs to it, by " + until.EN + "."}
	case law.Night:
		return Text{"Unter 18 geht Arbeit nur zwischen 6 und 20 Uhr.", "Under 18, work is only possible between 6 am and 8 pm."}
	case law.WeekLong:
		return Text{is + " in der Woche. Unter 18 sind höchstens " + must + " erlaubt.", is + " in the week. Under 18 the limit is " + must + "."}
	case law.SixDays:
		return Text{"Der sechste Arbeitstag in dieser Woche. Unter 18 sind fünf erlaubt.", "The sixth working day this week. Under 18 five are allowed."}
	case law.AverageLong:
		return Text{"Im Schnitt der letzten 24 Wochen " + is + " am Tag. Erlaubt sind acht Stunden.", is + " a day on average over the last 24 weeks. Eight hours are allowed."}
	}
	return Text{"Zwei Zeiten überschneiden sich.", "Two times overlap."}
}

// words is what an ad risks.
func (n AdNote) words() Text {
	de, en := "„"+n.Word+"“", "“"+n.Word+"”"
	switch n.Code {
	case "gender":
		return Text{"Der Titel spricht nur eine Gruppe an. Mit „(m/w/d)“ dahinter ist er für alle.", "The title speaks to one group only. With “(m/f/d)” after it, it is for everyone."}
	case "age":
		return Text{de + " kann ältere Menschen ausschließen, und das ist angreifbar.", en + " can shut out older people, and that can be challenged."}
	case "native":
		return Text{de + " kann als Benachteiligung nach Herkunft gelten. Besser: „sehr gutes Deutsch“.", en + " can count as discrimination by origin. Better: “very good German”."}
	case "photo":
		return Text{"Fotos und Familienstand darf man nicht verlangen (" + de + ").", "Photos and family status must not be asked for (" + en + ")."}
	case "history":
		return Text{de + ": Was jemand bisher verdient, geht euch nichts an. Danach zu fragen wird in der EU verboten. Nennt lieber, was ihr zahlt.", en + ": what someone earned so far is not your business. Asking for it is being banned in the EU. Say what you pay instead."}
	case "range":
		return Text{de + " sagt nicht, wie viel es höchstens ist. Mit einer Obergrenze weiß jeder, woran er ist.", "The pay has no upper end. With one, everyone knows where they stand."}
	case "wage":
		return Text{"Das liegt unter dem Mindestlohn. Für diese Stunden sind es mindestens " + n.Word + ".", "That is below the minimum wage. For these hours it is at least " + n.Word + "."}
	case "hours":
		return Text{"Vollzeit oder Teilzeit? Mit den Stunden finden euch die Richtigen, auch bei Google.", "Full time or part time? With the hours the right people find you, on Google too."}
	case "address":
		return Text{"Straße, Postleitzahl und Ort fehlen. Nur damit zeigt Google die Stelle Leuten in der Nähe.", "Street, postcode and town are missing. Only with them does Google show the job to people nearby."}
	}
	return Text{"Ohne Gehalt bewerben sich deutlich weniger, und vor dem ersten Gespräch sollte es ohnehin jeder kennen. Eine Spanne genügt.", "Far fewer people apply without the pay, and everyone should know it before the first interview anyway. A range is enough."}
}
