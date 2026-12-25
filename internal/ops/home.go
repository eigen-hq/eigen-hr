package ops

import (
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
)

// homes is who works from home, and when.
func (h *HR) homes() {
	add(h, op.Op{Name: "getHomeDays", Kind: op.Read, Title: t("Tage zu Hause ansehen", "See the days at home"),
		About: "On which weekdays somebody works from home, and single days that are different. Who works from home on which day is in listAway."},
		func(d *hr.Do, in byPerson) (hr.HomeDays, error) { return d.HomeDays(in.Person) })
	add(h, op.Op{Name: "workFromHome", Kind: op.Write, Title: t("Gesagt, wer zu Hause arbeitet", "Said who works from home"), Does: t("Sagen, wer zu Hause arbeitet", "Say who works from home"),
		About: "Keeps when somebody works from home, every week or on single days. They work, so it is no time off and nothing is counted; nobody has to agree. A house rule about it stands in the answer (rule). \"I am at home tomorrow\" may also mean ill or off: ask when it is not clear."},
		func(d *hr.Do, in hr.SayHome) (hr.HomeDays, error) {
			h.about(d, in.Person)
			return d.WorkFromHome(in)
		})
}
