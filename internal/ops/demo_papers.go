package ops

import "github.com/eigen-hq/eigen-hr/internal/hr"

// papers is what people asked for: a letter Tom has long had, one that waits for Rita's yes, a
// question to her, and the answers that became house rules.
func (x *example) papers() {
	c := did[hr.Confirmation](x)(x.as("tom", 41).AskForConfirmation(hr.WantConfirmation{For: "bank"}))
	p := did[hr.Paper](x)(x.as("rita", 40).HandOutConfirmation(c.ID, ""))
	did[none](x)(none{}, x.as("tom", 40).OpenedPaper(p.ID))
	did[hr.Confirmation](x)(x.as("sofia", 1).AskForConfirmation(hr.WantConfirmation{For: "home"}))
	for _, r := range []struct {
		by, question, answer string
		ago                  int
	}{
		{"rita", "Darf ich Brot mit nach Hause nehmen?", "Ja. Was nach Ladenschluss übrig ist, könnt ihr euch teilen. Vorher bezahlt ihr die Hälfte.", 43},
		{"rita", "Wer zahlt die Arbeitskleidung?", "Wir. Schürzen und Hemden liegen im Büro, Schuhe erstatten wir einmal im Jahr bis 80 Euro. Bring den Kassenzettel mit.", 38},
		{"rita", "Kann ich mein Fahrrad im Hof abstellen?", "Ja, links neben der Rampe. Vor dem Tor bitte nicht, dort kommt um vier das Mehl.", 29},
		{"rita", "Ich habe meinen Schlüssel verloren. Was jetzt?", "Ruf sofort im Büro an, auch am Wochenende. Wir sperren das Schloss, und es kostet dich nichts, wenn du gleich Bescheid sagst.", 17},
	} {
		did[hr.HouseRule](x)(x.as(r.by, r.ago).KeepHouseRule(hr.HouseRule{Question: r.question, Answer: r.answer}))
	}
	did[hr.Question](x)(x.as("carla", 1).AskHR("Darf ich im März zwei Wochen aus Spanien arbeiten? Meine Schwester bekommt ein Kind, und ich würde ihr gern helfen."))
}
