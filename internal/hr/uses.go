package hr

import (
	"maps"
	"slices"
	"strings"
)

// What an operation touches is decided where it runs. This says before that who it can be for at all, so that
// nobody's assistant carries tools along that would only ever refuse them. An operation in none of these lists
// is for everyone who works here, each for what is their own.

// ForHR is what only who looks after people does.
var ForHR = strings.Fields(`
	accidentReported answerQuestion askPayrollOffice cancelClosing connectJobMail correctHours draftContract draftFamilyLetter
	draftReference dropHouseRule dropMail dropPayslip endJob enterStaff forgetPaper getJobMail getMonth getMonthFiles getPayRound getPayslips
	handOutConfirmation handOutPayslips handOutRaises handOverMonth hireApplicant hirePerson keepAside keepBalances keepClosing keepExtra
	keepFreeDay keepHouseRule keepPaper keepTrade listOpenBalances lookAtClosing lookAtTerms lookAtTrade offerReturnTalk placePayslip raisePay
	raiseToMinimumWage recommendPay readStaffList seenLine sendMailAgain sendPaper setTerms takeMail takeMonthBack takePayslips tellPayroll tellPayrollOfChild withdrawPaper`)

// ForLeads is what who leads somebody does as well, or stands in for who does.
var ForLeads = strings.Fields(`
	addShift addStep answerBriefing askForCover askForDaysBack askToHire closeClock decideLeave decideShift decideWish draftBriefing dropShift endBriefing findCover
	getNeed getProofs giveBriefing handOutThings holdBriefing keepNeed learnFromAccident moveShift newClockLink openClock
	proposeOneOnOne publishPlan remindAbout rewritePlan suggestThings takeThingsBack`)

// ForHiring is what who fills a job or meets an applicant does as well.
var ForHiring = strings.Fields(`
	addApplicant cancelInterview changeApplicant closeJob findInterviewTimes forgetPerson getApplicant getInterviewLink getJobText keepJob
	listApplicants lookAtForgetting mailApplicant moveApplicant noteApplicant offerInterview openJob readApplicant remindInterview`)

// ForAdmins is what who runs the cell does as well.
var ForAdmins = strings.Fields(`closeAccount keepRules nameHR namePayroll openAccount`)

var kept = func() map[string]int {
	m := map[string]int{}
	for i, l := range [][]string{ForHR, ForLeads, ForHiring, ForAdmins} {
		for _, name := range l {
			m[name] = i + 1
		}
	}
	return m
}()

// Uses are all operations that are not for everyone.
func Uses() []string { return slices.Sorted(maps.Keys(kept)) }

// Everyones says whether an operation is for everyone who works here: then nobody has to be looked up for it.
func Everyones(name string) bool { return kept[name] == 0 }

// MayUse says whether an operation can be for the asker at all: nil, or who does it here.
func (d *Do) MayUse(name string) error {
	set := kept[name]
	if set == 0 || d.By.HR {
		return nil
	}
	ok, who := false, Text{"wer sich um Personal kümmert", "who looks after people"}
	var err error
	some := func(q string, args ...any) {
		n := 0
		n, _, err = one(d, count, `SELECT EXISTS (`+q+`)`, args...)
		ok = n > 0
	}
	switch set {
	case 2:
		who = Text{"wer ein Team leitet oder sich um Personal kümmert", "who leads a team or looks after people"}
		if d.By.ID != "" {
			some(`SELECT 1 FROM people WHERE lead = ?1 UNION ALL SELECT 1 FROM standins WHERE standin = ?1`, d.By.ID)
		}
	case 3:
		who = Text{"wer die Stelle besetzt oder sich um Personal kümmert", "who fills the job or looks after people"}
		if d.By.ID != "" {
			q := `SELECT 1 FROM jobs WHERE lead = ?1 UNION ALL SELECT 1 FROM meets WHERE who = ?1`
			if name == "keepJob" { // whoever leads a team may ask for somebody
				q += ` UNION ALL SELECT 1 FROM people WHERE lead = ?1`
			}
			some(q, d.By.ID)
		}
	case 4:
		who = Text{"wer sich um Personal oder um die IT kümmert", "who looks after people or the IT"}
		ok = d.By.Admin
	}
	if err != nil || ok {
		return err
	}
	return fault(403, "not-yours", Text{"Das erledigen hier andere.", "Others do this here."}, Text{"Das macht, " + who.DE + ".", "It is up to " + who.EN + "."}, d.askThem(), "")
}

// hrNames are who looks after people here, by name; none: the platform's admins do.
func (d *Do) hrNames() []string {
	out := []string{}
	if s, err := d.Settings(); err == nil {
		for _, id := range s.HR {
			if n := d.Name(id); n != "" {
				out = append(out, n)
			}
		}
	}
	return out
}

// askThem is the way out where something is up to who looks after people.
func (d *Do) askThem() Text {
	if l := d.hrNames(); len(l) > 0 {
		return Text{"Frag " + strings.Join(l, " oder ") + ".", "Ask " + strings.Join(l, " or ") + "."}
	}
	return Text{"Frag jemanden, der sich um Personal kümmert.", "Ask someone who looks after people."}
}
