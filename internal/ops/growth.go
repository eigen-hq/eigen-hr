package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
)

// growth is what helps people get further here: paid days for a course, and
// the talk once a year.
func (h *HR) growth() {
	type shown struct {
		ID   string `json:"id" jsonschema:"the id of the education leave"`
		File int64  `json:"file" jsonschema:"the uploaded paper, a photo is enough"`
	}
	add(h, op.Op{Name: "showCourse", Kind: op.Write, Title: t("Anerkennung für einen Kurs gezeigt", "Showed the recognition of a course"),
		About: "Adds the paper that says the state recognizes a course to an education leave that was asked for without it. From then on the law counts the time for an answer; say until when it is due and whether silence is a yes (course)."},
		func(d *hr.Do, in shown) (hr.Absence, error) {
			if err := h.theirs(d, in.File); err != nil {
				return hr.Absence{}, err
			}
			a, err := d.ShowCourse(in.ID, in.File)
			h.about(d, a.Person)
			return a, err
		})
}
