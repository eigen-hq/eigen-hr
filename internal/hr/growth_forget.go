package hr

import "github.com/eigen-hq/eigen-hr/internal/civil"

// goneGrowth lets go of courses three years after the year they were in, or
// were asked for: by then nobody can claim anything over them (sections 195
// and 199 BGB).
func (d *Do) goneGrowth(g *Gone) error {
	keep := civil.YearStart(d.today().Year() - 3)
	const old = `absence IN (SELECT id FROM absences WHERE max(last, substr(asked, 1, 10)) < ?1) OR person IN (SELECT id FROM people WHERE end <> '' AND end < ?1)`
	files, err := list(d, text, `SELECT file FROM courses WHERE file <> '' AND (`+old+`)`, keep)
	if err != nil {
		return err
	}
	g.Files = append(g.Files, files...)
	_, err = d.gone(g, "courses", old, keep)
	return err
}
