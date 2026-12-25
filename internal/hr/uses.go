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
	keepFreeDay keepHouseRule keepPaper keepTrade listOpenBalances lookAtClosing lookAtTerms lookAtTrade placePayslip raisePay
	raiseToMinimumWage readStaffList seenLine sendMailAgain sendPaper setTerms takeMail takeMonthBack takePayslips tellPayroll tellPayrollOfChild`)

// ForLeads is what who leads somebody does as well, or stands in for who does.
var ForLeads = strings.Fields(`
	addShift addStep answerBriefing askForCover askForDaysBack closeClock decideLeave decideShift decideWish draftBriefing dropShift endBriefing findCover
	getNeed getProofs giveBriefing handOutThings holdBriefing keepNeed learnFromAccident moveShift newClockLink offerReturnTalk openClock
	proposeOneOnOne publishPlan remindAbout rewritePlan suggestThings takeThingsBack`)

// ForHiring is what who fills a job or meets an applicant does as well.
var ForHiring = strings.Fields(`
	addApplicant cancelInterview changeApplicant closeJob findInterviewTimes forgetPerson getApplicant getInterviewLink getJobText keepJob
	listApplicants lookAtForgetting mailApplicant moveApplicant noteApplicant offerInterview openJob readApplicant recommendPay remindInterview`)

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
			some(`SELECT 1 FROM jobs WHERE lead = ?1 UNION ALL SELECT 1 FROM meets WHERE who = ?1`, d.By.ID)
		}
	case 4:
		who = Text{"wer sich um Personal oder um die IT kümmert", "who looks after people or the IT"}
		ok = d.By.Admin
	}
	if err != nil || ok {
		return err
	}
	ask := Text{"Frag jemanden, der sich um Personal kümmert.", "Ask someone who looks after people."}
	if s, err := d.Settings(); err == nil && len(s.HR) > 0 {
		names := make([]string, 0, len(s.HR))
		for _, id := range s.HR {
			if n := d.Name(id); n != "" {
				names = append(names, n)
			}
		}
		if l := strings.Join(names, ", "); l != "" {
			ask = Text{"Frag " + l + ".", "Ask " + l + "."}
		}
	}
	return fault(403, "not-yours", Text{"Das erledigen hier andere.", "Others do this here."}, Text{"Das macht, " + who.DE + ".", "It is up to " + who.EN + "."}, ask, "")
}
