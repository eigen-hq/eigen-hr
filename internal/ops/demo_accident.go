package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// accidents are the two a small bakery has in a month: Oskar burnt himself on a
// tray and went on working, and Lena changed something about it. Hana slipped
// in the shop and is ill since today for longer than three days, so the
// accident insurer has to know soon.
func (x *example) accidents(today civil.Date) {
	worked := func(sub string, from int) (civil.Date, int) {
		s := did[hr.Sheet](x)(x.as(sub, 0).Days("me", civil.Span{From: today.Add(-20), To: today.Add(-from)}, nil))
		for i := len(s.Days) - 1; i >= 0; i-- {
			if d := s.Days[i]; len(d.Work) > 0 {
				return d.Day, d.Work[0].From
			}
		}
		return today.Add(-from), 540
	}
	day, begin := worked("oskar", 3)
	burn := did[hr.Accident](x)(x.as("oskar", today.Sub(day)).NoteAccident(hr.AccidentIn{Day: day, Minute: ptr(begin + 95), What: ptr("Beim Ausräumen vom Ofen mit dem Unterarm an ein heißes Blech gekommen."), Place: ptr("Backstube, am Ofen"),
		Injury: ptr("Linker Unterarm, kleine Verbrennung"), Aid: ptr("Ali hat zehn Minuten mit Wasser gekühlt und ein Pflaster geklebt."), Witness: ptr("Ali Demir")}))
	did[hr.Accident](x)(x.as("lena", today.Sub(day)-1).LearnFrom(hr.Lesson{ID: burn.ID, Words: "Die langen Handschuhe hängen jetzt neben dem Ofen. Wer Bleche zieht, nimmt sie."}))
	day, begin = worked("hana", 1)
	slip := did[hr.Accident](x)(x.as("sofia", today.Sub(day)).NoteAccident(hr.AccidentIn{Person: x.id["hana"], Day: day, Minute: ptr(begin + 80), What: ptr("Hana ist hinter der Theke auf dem frisch gewischten Boden ausgerutscht und auf die Hand gefallen."), Place: ptr("Laden Kreuzberg, hinter der Theke"),
		Injury: ptr("Rechtes Handgelenk verstaucht"), Aid: ptr("Sofia hat gekühlt und einen Verband angelegt."), Witness: ptr("Paul Winter")}))
	did[hr.Accident](x)(x.as("hana", 0).LinkAccident(hr.Link{ID: slip.ID, Yes: true}))
}
