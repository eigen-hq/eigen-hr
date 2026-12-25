package hr

import (
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// goneGrowth lets go of what a talk left: what one thought about before goes
// after a year, for a talk that never came three months later, and what the two
// agreed on three years after the year. So do courses, after the year they were in or were asked for: by then nobody can
// claim anything over them (sections 195 and 199 BGB). Talks are in no log, so
// they are deleted right here.
func (d *Do) goneGrowth(g *Gone) error {
	keep := civil.YearStart(d.today().Year() - 3)
	const old = `absence IN (SELECT id FROM absences WHERE max(last, substr(asked, 1, 10)) < ?1)`
	if err := d.exec(`DELETE FROM x_thoughts WHERE talk IN (SELECT id FROM x_talks WHERE coalesce(nullif(day, ''), substr(made, 1, 10)) < ?)`, d.today().AddMonths(-12)); err != nil {
		return err
	}
	// What waited for a talk that never came, and what somebody noted who does not lead them any more.
	if err := d.exec(`DELETE FROM x_ahead WHERE at < ?1 OR by <> person AND by <> (SELECT coalesce(nullif(lead, ''), x_ahead.by) FROM people WHERE id = x_ahead.person)`, d.Now.UTC().AddDate(0, -15, 0).Format(time.RFC3339)); err != nil {
		return err
	}
	if err := d.exec(`DELETE FROM x_talks WHERE coalesce(nullif(day, ''), substr(made, 1, 10)) < ?`, keep); err != nil {
		return err
	}
	files, err := list(d, text, `SELECT file FROM courses WHERE file <> '' AND (`+old+`)`, keep)
	if err != nil {
		return err
	}
	g.Files = append(g.Files, files...)
	_, err = d.gone(g, "courses", old, keep)
	return err
}

// talkParts are somebody's talks to take along. What the two talked about they
// take themselves: a copy made by who looks after people holds what those may
// read, when the yearly talks were and what was asked of the company.
func talkParts(whole bool) []part {
	const mine = `talk IN (SELECT id FROM x_talks WHERE person = ?1 AND state = 'done')`
	talks := part{table: "x_talks", Text: Text{"Gespräche", "Talks"}, order: "day DESC", cols: []column{{"day", Text{"Am", "On"}, asDay}, {"lead", Text{"Mit", "With"}, asIs}}}
	agreed := part{table: "x_agreements", Text: Text{"Im Gespräch vereinbart", "Agreed in a talk"}, of: mine, cols: []column{
		{"words", Text{"Was", "What"}, asIs}, {"day", Text{"Bis", "By"}, asDay}, {"done", Text{"Erledigt", "Done"}, asDay}}}
	if whole {
		talks.only, agreed.only = "yearly = 1 AND state = 'done'", "who = 'company'"
		return []part{talks, agreed}
	}
	talks.cols = append(talks.cols, column{"about", Text{"Worum es ging", "What it was about"}, asIs})
	ahead := part{table: "x_ahead", Text: Text{"Für das nächste Gespräch aufgeschrieben", "Written for the next talk"}, of: `person = ?1 AND by = ?1`, cols: []column{
		{"well", Text{"Was läuft gut", "What goes well"}, asIs}, {"change", Text{"Was soll anders werden", "What should change"}, asIs}, {"next", Text{"Was kommt als Nächstes", "What comes next"}, asIs}}}
	thoughts := part{table: "x_thoughts", Text: Text{"Vor einem Gespräch aufgeschrieben", "Written before a talk"}, of: `talk IN (SELECT id FROM x_talks WHERE person = ?1) AND (by = ?1 OR shared = 1)`, cols: []column{
		{"by", Text{"Von", "By"}, asIs}, {"well", Text{"Was läuft gut", "What goes well"}, asIs}, {"change", Text{"Was soll anders werden", "What should change"}, asIs}, {"next", Text{"Was kommt als Nächstes", "What comes next"}, asIs}}}
	return []part{talks, agreed, thoughts, ahead}
}
