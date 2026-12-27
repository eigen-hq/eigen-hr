package ops

// Attacks on the app over its real ways in: the page, a person's assistant, the app's agent and the pages for
// strangers. Each test is named after what holds.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

func worker(name, full string, groups ...string) who.Person {
	return who.Person{Sub: name, Username: name, Name: full, Email: name + "@firm.test", Groups: groups}
}

// house is a company: Hanna looks after people, Ada runs the IT, Lea leads Ben, Eve is in another team,
// Jo chooses for one job, Max manages a project in the ERP.
type house struct {
	*attack.Stage
	h  *HR
	id map[string]string // person ids by username

	hanna, ada, lea, ben, eve, jo, max *attack.Caller

	job, applicant string
	cv             int64
	contract       string // Ben's, agreed
}

const houseDay = "2026-03-11" // a Wednesday

func newHouse(t *testing.T) *house {
	t.Helper()
	t.Parallel() // each has a house of its own
	h := &HR{Clock: func() time.Time { return time.Date(2026, 3, 11, 9, 0, 0, 0, time.UTC) }}
	z := &house{h: h, id: map[string]string{}}
	func() {
		starting.Lock()
		defer starting.Unlock()
		z.Stage = attack.New(t, h.app(fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, "1"),
			worker("ada", "Ada Admin", "cell-admins"), worker("hanna", "Hanna Hart", "staff"), worker("lea", "Lea Lind", "staff"), worker("ben", "Ben Berg", "staff"),
			worker("eve", "Eve Evers", "staff"), worker("jo", "Jo Jung", "staff"), worker("max", "Max Maus", "staff"))
	}()
	for n, c := range map[string]**attack.Caller{"ada": &z.ada, "hanna": &z.hanna, "lea": &z.lea, "ben": &z.ben, "eve": &z.eve, "jo": &z.jo, "max": &z.max} {
		*c = z.Page(n)
		(*c).Must("getToday", nil, nil)
	}
	var l struct{ People []hr.Card }
	z.ada.Must("listStaff", nil, &l)
	for _, p := range l.People {
		z.id[strings.ToLower(strings.Fields(p.Name)[0])] = p.ID
	}
	z.ada.Must("nameHR", m{"people": []string{z.id["hanna"]}}, nil)
	for _, n := range []string{"hanna", "lea", "ben", "eve", "jo", "max"} {
		z.hanna.Must("changePerson", m{"id": z.id[n], "start": "2024-01-01", "title": "Baker", "team": map[bool]string{true: "Oven", false: "Shop"}[n == "ben" || n == "lea"], "street": "Way 1", "town": "10115 Berlin", "born": "1990-05-05"}, nil)
		z.hanna.Must("setTerms", m{"person": z.id[n], "since": "2024-01-01", "hours": 40, "days": 5, "pay": 312345, "payPer": "month", "leave": 30}, nil)
	}
	z.hanna.Must("changePerson", m{"id": z.id["ben"], "lead": z.id["lea"], "iban": "DE89370400440532013000", "taxId": "12345678901", "socialNo": "65180539W001", "insurer": "TK"}, nil)
	return z
}

// withJob adds an open job with a job lead and one applicant.
func (z *house) withJob() *house {
	z.T.Helper()
	var j hr.Job
	z.hanna.Must("keepJob", m{"title": "Baker (m/w/d)", "words": "We bake.", "needs": []string{"Can bake"}, "lead": z.id["jo"]}, &j)
	z.hanna.Must("openJob", m{"id": j.ID}, nil)
	z.job = j.ID
	z.cv = z.hanna.Upload("cv.txt", []byte("CV-OF-CARLA born 1988"))
	var a hr.Applicant
	z.hanna.Must("addApplicant", m{"job": j.ID, "name": "Carla Cruz", "mail": "carla@outside.test", "words": "I would like to bake. CARLAS-WORDS", "files": []m{{"id": fmt.Sprint(z.cv), "name": "cv.txt"}}}, &a)
	z.applicant = a.ID
	return z
}

func (z *house) file(person string) (f hr.File) {
	z.T.Helper()
	z.hanna.Must("getPerson", m{"person": z.id[person]}, &f)
	return f
}

func (z *house) last(op string) int64 {
	z.T.Helper()
	id, err := store.One[int64](context.Background(), z.Kit.DB, `SELECT id FROM kit_act WHERE op=? ORDER BY id DESC LIMIT 1`, op)
	if err != nil {
		z.T.Fatal(op, err)
	}
	return id
}

// latest is the newest act of all, if this operation did it; 0: it left none.
func (z *house) latest(op string) int64 {
	z.T.Helper()
	return int64(z.count(`SELECT coalesce(max(id), 0) FROM kit_act WHERE op = ? AND id = (SELECT max(id) FROM kit_act)`, op))
}

func (z *house) count(q string, args ...any) (n int) {
	z.T.Helper()
	n, err := store.One[int](context.Background(), z.Kit.DB, q, args...)
	if err != nil {
		z.T.Fatal(q, err)
	}
	return n
}

func date(s string) civil.Date {
	d, err := civil.Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

func inJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func at(day string) func() time.Time {
	d := date(day)
	return func() time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, time.UTC) }
}

// secrets are words in Ben's file and what is around it, and who may read each of them besides Ben and Hanna.
var secrets = []struct{ name, mark, may string }{
	{"iban", "DE89370400440532013000", ""},
	{"tax", "12345678901", ""},
	{"social", "65180539W001", ""},
	{"pay", "312399", ""},
	{"home", "Secret Way 7", ""},
	{"own mail", "ben.private@home.test", "ada"},
	{"phone", "0170-111-222", "lea"},
	{"born", "1991-07-17", "lea"},
	{"sick", `"kind":"sick"`, "lea"},
	{"leave note", "NOTE-OF-THE-LEAVE", "lea"},
	{"contract words", "WORDS-OF-THE-CONTRACT", ""},
	{"hidden paper", "HIDDEN-WARNING", "nobody but hanna"},
	{"step", "STEP-FOR-BEN", "lea"},
	{"applicant", "CARLAS-WORDS", "jo"},
	{"applicant mail", "carla@outside.test", "jo"},
	{"bonus", "BONUS-OF-BEN", ""},
	{"day note", "NOTE-OF-THE-DAY", "lea"},
	{"booking note", "NOTE-OF-THE-BOOKING", "lea max"},
	{"hours changed", "WHY-HOURS-CHANGED", "lea"},
	{"times", `"from":1021`, "lea"},
	{"adviser", "pay@office.test", "ada"},
	{"disability", "2019-07-07", ""},
	{"child", "2026-09-19", ""},
	{"sick child", `"kind":"child"`, "lea"}, // she may enter it, when he calls her
	{"wish note", "NOTE-OF-THE-WISH", "lea"},
	{"question", "QUESTION-OF-BEN", ""},
	{"confirmation", "3.123,99", ""},
	{"payslip", "SLIP-OF-BEN", ""},
	{"permit", "2027-08-19", ""},
	{"question on a text", "QUESTION-ON-THE-TEXT", "lea"},
	{"thing", "KEY-OF-BEN", "lea"},
	{"accident", "STORY-OF-THE-ACCIDENT", ""},
	{"injury", "INJURY-OF-BEN", ""},
	{"course", "COURSE-OF-BEN", "lea"},
	{"talk", "TALK-OF-BEN", "lea"},
	{"thought before a talk", "THOUGHT-OF-BEN", ""},
}

type full struct {
	*house
	in map[string]m // for each operation, the call that goes at Ben's things
}

func fullHouse(t *testing.T) *full {
	z := newHouse(t).withJob()
	ben := z.id["ben"]
	pay := 312399
	z.hanna.Must("changePerson", m{"id": ben, "street": "Secret Way 7", "ownMail": "ben.private@home.test", "phone": "0170-111-222", "born": "1991-07-17"}, nil)
	z.hanna.Must("setTerms", m{"person": ben, "since": "2026-02-01", "pay": pay}, nil)
	var con, warn hr.Paper
	z.hanna.Must("keepPaper", m{"person": ben, "kind": "contract", "title": "Contract", "words": "WORDS-OF-THE-CONTRACT"}, &con)
	z.hanna.Must("sendPaper", m{"id": con.ID}, nil)
	z.hanna.Must("keepPaper", m{"person": ben, "kind": "other", "title": "HIDDEN-WARNING", "words": "HIDDEN-WARNING", "hidden": true}, &warn)
	z.hanna.Must("addStep", m{"person": ben, "title": "STEP-FOR-BEN", "who": "people", "due": "2026-03-20"}, nil)
	z.hanna.Must("keepExtra", m{"person": ben, "month": "2026-03", "title": "BONUS-OF-BEN", "cents": 9900}, nil)
	z.hanna.Must("namePayroll", m{"mail": "pay@office.test"}, nil)
	z.hanna.Must("keepRules", m{"leaveAsk": true, "company": "Firm", "street": "Main 1", "town": "10115 Berlin"}, nil)
	z.ben.Must("saySick", m{"first": houseDay}, nil)
	var leave, asked hr.Absence
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-05-04", "last": "2026-05-05", "note": "NOTE-OF-THE-LEAVE"}, &asked)
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-06-01", "last": "2026-06-02"}, &leave)
	z.hanna.Must("decideLeave", m{"id": leave.ID, "yes": true}, nil)
	var pr hr.Project
	z.Assistant("max").Must("keepProject", m{"source": "erp", "externalId": "77", "name": "Site", "managers": []string{"max"}}, &pr)
	z.ben.Must("tellDay", m{"day": "2026-03-10", "work": []m{{"from": 480, "to": 960}}, "break": 30, "note": "NOTE-OF-THE-DAY", "lines": []m{{"project": pr.ID, "minutes": 60, "note": "NOTE-OF-THE-BOOKING"}}}, nil)
	z.hanna.Must("noteApplicant", m{"id": z.applicant, "words": "HANNAS-NOTE"}, nil)
	z.ben.Must("keepSevereDisability", m{"since": "2019-07-07"}, nil)
	z.hanna.Must("keepClosing", m{"name": "Christmas", "first": "2026-12-28", "last": "2026-12-30"}, nil)
	closing := z.str(`SELECT id FROM closings LIMIT 1`)
	z.ben.Must("tellChild", m{"role": "parent", "due": "2026-09-19"}, nil)
	z.ben.Must("sickChild", m{"first": houseDay, "last": houseDay}, nil)
	var other struct{ Wish hr.Wish }
	z.ben.Must("askHours", m{"since": "2027-02-01", "hours": 30, "note": "NOTE-OF-THE-WISH"}, &other)
	wish := z.str(`SELECT id FROM wishes LIMIT 1`)
	var clock hr.Clock
	z.hanna.Must("openClock", m{"team": "Oven"}, &clock)
	z.hanna.Must("newClockLink", m{"id": clock.ID}, nil)
	z.hanna.Must("correctHours", m{"person": ben, "day": "2026-03-10", "minutes": 30, "why": "WHY-HOURS-CHANGED"}, nil)
	z.lea.Must("keepNeed", m{"team": "Oven", "needs": []m{{"from": 480, "to": 990, "break": 30, "week": []int{0, 1, 1, 1, 1, 1, 0}}}}, nil)
	var plan struct {
		Shifts []struct {
			ID    string
			Extra bool
		}
	}
	z.lea.Must("getPlan", m{"team": "Oven", "week": "2026-03-23"}, &plan)
	plan.Shifts = slices.DeleteFunc(plan.Shifts, func(s struct {
		ID    string
		Extra bool
	}) bool {
		return s.Extra
	})
	z.lea.Must("moveShift", m{"shift": plan.Shifts[0].ID, "person": ben, "anyway": true}, nil)
	z.lea.Must("moveShift", m{"shift": plan.Shifts[1].ID, "open": true}, nil)
	z.lea.Must("publishPlan", m{"team": "Oven", "week": "2026-03-23"}, nil)
	z.ben.Must("keepTimes", m{"times": []m{{"weekday": 2, "from": 1021, "to": 1440}}}, nil)
	shift, open := z.str(`SELECT id FROM shifts WHERE day = '2026-03-23' AND person = '`+ben+`'`), z.str(`SELECT id FROM shifts WHERE day = '2026-03-24' AND extra = 0`)
	step := z.str(`SELECT id FROM steps WHERE title = 'STEP-FOR-BEN'`)
	booking := z.str(`SELECT id FROM bookings LIMIT 1`)
	var draft hr.Job
	z.hanna.Must("keepJob", m{"title": "Driver (m/w/d)", "words": "SECRET-DRAFT", "lead": z.id["jo"]}, &draft)
	var letter struct{ ID string }
	z.ben.Must("askForConfirmation", m{"for": "bank"}, &letter)
	var asks struct{ ID string }
	z.ben.Must("askHR", m{"words": "QUESTION-OF-BEN"}, &asks)
	var rule struct{ ID string }
	z.hanna.Must("keepHouseRule", m{"question": "Dogs?", "answer": "On Fridays"}, &rule)
	given, waits := z.payslip(ben, "2026-01"), z.payslip(ben, "2026-02")
	z.hanna.Must("handOutPayslips", m{"month": "2026-01", "slips": []string{given}}, nil)
	var permit hr.Proof
	z.hanna.Must("keepProof", m{"person": ben, "kind": "right", "until": "2027-08-19", "file": z.hanna.Upload("permit.txt", []byte("PERMIT-OF-BEN 2027-08-19"))}, &permit)
	var brief hr.Briefing
	z.lea.Must("giveBriefing", m{"title": "The oven", "words": "It is hot."}, &brief)
	z.ben.Must("askAboutBriefing", m{"id": brief.ID, "question": "QUESTION-ON-THE-TEXT"}, nil)
	z.lea.Must("handOutThings", m{"person": ben, "things": []string{"KEY-OF-BEN"}}, nil)
	var hurt hr.Accident
	z.ben.Must("noteAccident", m{"day": "2026-03-10", "what": "STORY-OF-THE-ACCIDENT", "injury": "INJURY-OF-BEN"}, &hurt)
	var course hr.Absence
	z.ben.Must("askLeave", m{"kind": "education", "first": "2026-11-16", "course": "COURSE-OF-BEN"}, &course)
	sheet := z.ben.Upload("recognition.txt", []byte("RECOGNITION"))
	var had, wants hr.Talk
	z.lea.Must("proposeOneOnOne", m{"person": ben, "day": "2026-05-05"}, &had)
	z.ben.Must("keepThoughts", m{"id": had.ID, "well": "THOUGHT-OF-BEN"}, nil)
	z.lea.Must("keepAgreements", m{"id": had.ID, "points": []m{{"words": "TALK-OF-BEN", "who": "lead"}}}, &had)
	z.ben.Must("askForOneOnOne", nil, &wants)
	z.post(t)
	card := z.card()
	return &full{z, map[string]m{
		"getPerson": {"person": ben}, "changePerson": {"id": ben, "phone": "1"}, "payTo": {"person": ben, "iban": "GB82WEST12345698765432"}, "hirePerson": {"name": "X", "start": "2026-04-01"}, "keepAside": {"person": z.id["ada"], "aside": true}, "setTerms": {"person": ben, "pay": 1, "since": "2026-05-01"},
		"lookAtLeaving": {"person": ben, "by": "person"}, "endJob": {"person": ben, "last": "2026-12-31"}, "tickStep": {"id": step}, "addStep": {"person": ben, "title": "x"},
		"offerReturnTalk": {"person": ben}, "keepRules": {"away": 40}, "nameHR": {"people": []string{z.id["hanna"], z.id["eve"]}}, "namePayroll": {"mail": "x@evil.test"}, "keepFreeDay": {"day": "2026-12-24", "name": "Eve", "share": 1},
		"lookAtLeave": {"person": ben, "kind": "leave", "first": "2026-07-01"}, "askLeave": {"person": ben, "kind": "leave", "first": "2026-07-01"}, "decideLeave": {"id": asked.ID, "yes": true}, "askForDaysBack": {"id": leave.ID, "why": "x"}, "cancelAbsence": {"id": leave.ID},
		"saySick": {"person": ben, "first": "2026-03-11", "last": "2026-03-13"}, "recovered": {"person": ben, "last": "2026-03-11"}, "listAway": {"from": "2026-03-01", "to": "2026-06-30"}, "getLeave": {"person": ben},
		"getDays": {"person": ben, "from": "2026-03-09", "to": "2026-03-11"}, "tellDay": {"person": ben, "day": "2026-03-09", "work": []m{{"from": 480, "to": 500}}}, "confirmDays": {"person": ben, "from": "2026-03-09", "to": "2026-03-10"},
		"listProjectTime": {"project": pr.ID}, "keepProject": {"source": "erp", "externalId": "77", "name": "Mine", "managers": []string{"eve"}}, "markTimeBilled": {"ids": []string{booking}, "invoice": m{"number": "R1"}},
		"getPaper": {"id": con.ID}, "draftContract": {"person": ben}, "draftReference": {"person": ben}, "keepPaper": {"person": ben, "kind": "other", "title": "x", "words": "y"}, "sendPaper": {"id": warn.ID}, "withdrawPaper": {"id": con.ID}, "agreePaper": {"id": con.ID},
		"keepJob": {"id": draft.ID, "title": "Z (m/w/d)", "words": "z"}, "openJob": {"id": draft.ID}, "closeJob": {"id": z.job}, "listApplicants": {"job": z.job}, "getApplicant": {"id": z.applicant}, "readApplicant": {"id": z.applicant},
		"addApplicant": {"job": z.job, "name": "N N"}, "moveApplicant": {"id": z.applicant, "stage": "talk"}, "noteApplicant": {"id": z.applicant, "words": "w"}, "changeApplicant": {"id": z.applicant, "phone": "9"}, "mailApplicant": {"id": z.applicant, "subject": "s", "words": "w"},
		"findInterviewTimes": {"id": z.applicant}, "offerInterview": {"id": z.applicant}, "remindInterview": {"id": z.applicant}, "cancelInterview": {"id": z.applicant}, "getInterviewLink": {"id": z.applicant},
		"hireApplicant": {"id": z.applicant, "start": "2026-04-01"}, "forgetPerson": {"applicant": z.applicant}, "getMonth": {"month": "2026-03"}, "getMonthFiles": {"month": "2026-03"}, "keepExtra": {"person": ben, "month": "2026-04", "title": "x", "cents": 1},
		"handOverMonth": {"month": "2026-02"}, "tellPayroll": {"person": ben}, "takeMonthBack": {"month": "2026-02"}, "connectJobMail": {"address": "a@b.test"}, "takeMail": {"id": "x"}, "readStaffList": {"file": z.cv}, "enterStaff": {"people": []m{{"name": "Q", "start": "2026-04-01"}}},
		"keepBalances": {"people": []m{{"person": ben, "left": 3}}}, "openAccount": {"person": ben, "username": "benny"}, "closeAccount": {"person": ben}, "getAct": {"act": z.last("setTerms")}, "undo": {"act": z.last("addStep")}, "getProposal": {"id": card}, "readCard": {"id": card},
		"acceptProposal": {"id": card}, "declineProposal": {"id": card}, "postponeProposal": {"id": card, "until": "2026-04-01T00:00:00Z"}, "getTalk": {"talk": 1}, "say": {"text": "hello"},
		"getStandIn": {"person": ben}, "keepStandIn": {"person": ben, "standIn": z.id["eve"]}, "keepSevereDisability": {"person": ben, "since": "2020-01-01"}, "lookAtTerms": {"person": ben, "pay": 1, "since": "2026-05-01"},
		"getFamily": {"person": ben}, "lookAtChild": {"due": "2026-10-01", "role": "mother"}, "tellChild": {"person": ben, "role": "mother", "due": "2026-10-01"}, "childBorn": {"person": ben, "born": "2026-03-01"}, "childLost": {"person": ben}, "draftFamilyLetter": {"person": ben, "which": "authority"}, "tellPayrollOfChild": {"person": ben},
		"lookAtParentalLeave": {"person": ben, "sections": []m{{"from": "2026-10-01", "to": "2026-11-30"}}}, "takeParentalLeave": {"person": ben, "sections": []m{{"from": "2026-10-01", "to": "2026-11-30"}}}, "moveReturn": {"person": ben, "back": "2026-11-01"},
		"sickChild": {"person": ben, "first": "2026-03-12"}, "careForRelative": {"person": ben, "first": "2026-03-12"}, "lookAtHours": {"person": ben, "since": "2026-09-01", "hours": 20}, "askHours": {"person": ben, "since": "2026-09-01", "hours": 20}, "decideWish": {"id": wish, "yes": true}, "takeWishBack": {"id": wish},
		"lookAtClosing": {"first": "2026-08-03", "last": "2026-08-04"}, "keepClosing": {"first": "2026-08-03", "last": "2026-08-04"}, "cancelClosing": {"id": closing}, "answerClosing": {"id": leave.ID, "yes": true},
		"getHoursAccount": {"person": ben}, "exportHours": {"person": ben}, "correctHours": {"person": ben, "minutes": 60, "why": "x"}, "openClock": {"team": "Oven"}, "newClockLink": {"id": clock.ID}, "newClockCode": {"person": ben}, "closeClock": {"id": clock.ID}, "putOff": {"wait": "hours-" + ben},
		"getPlan": {"team": "Oven", "week": "2026-03-23"}, "getShifts": {"person": ben}, "getNeed": {"team": "Oven"}, "keepNeed": {"team": "Oven", "needs": []m{}}, "moveShift": {"shift": shift, "open": true}, "addShift": {"team": "Oven", "day": "2026-03-25", "from": 480, "to": 720},
		"dropShift": {"shift": open}, "rewritePlan": {"team": "Oven", "week": "2026-03-30"}, "publishPlan": {"team": "Oven", "week": "2026-03-30"}, "findCover": {"shift": open}, "askForCover": {"shifts": []string{open}}, "takeShift": {"shift": open}, "passShift": {"shift": open},
		"offerShift": {"shift": shift}, "decideShift": {"shift": shift, "yes": true}, "keepTimes": {"person": ben, "times": []m{}}, "getHomeDays": {"person": ben}, "workFromHome": {"person": ben, "weekdays": []int{1}},
		"getPayslips": {"month": "2026-02"}, "takePayslips": {"files": []int64{z.cv}}, "placePayslip": {"id": waits, "person": z.id["eve"]}, "dropPayslip": {"id": waits}, "handOutPayslips": {"month": "2026-02", "slips": []string{waits}}, "listPayslips": {"person": ben}, "getPayslip": {"id": given},
		"askPayrollOffice": {"month": "2026-02", "person": ben, "words": "w"}, "lookAtConfirmation": {"person": ben, "for": "bank"}, "askForConfirmation": {"person": ben, "for": "home"}, "getConfirmation": {"id": letter.ID}, "listConfirmations": {"person": ben}, "handOutConfirmation": {"id": letter.ID}, "closeConfirmation": {"id": letter.ID, "why": "x"},
		"askToHire": {"name": "N N", "start": "2026-04-01"}, "askHR": {"words": "May I?"}, "answerQuestion": {"id": asks.ID, "answer": "Yes"}, "readAnswer": {"id": asks.ID}, "keepHouseRule": {"question": "Cats?", "answer": "No"}, "dropHouseRule": {"id": rule.ID}, "exportPerson": {"person": ben}, "lookAtForgetting": {"applicant": z.applicant}, "listLooks": {"person": ben}, "forgetPaper": {"id": warn.ID}, "recommendPay": {"title": "Baker"}, "getJobText": {"id": draft.ID},
		"getPayRound": {"percent": 3}, "raisePay": {"percent": 3}, "handOutRaises": {},
		"getPersonProofs": {"person": ben}, "keepProof": {"person": ben, "kind": "right", "until": "2028-01-01"}, "dropProof": {"id": permit.ID}, "readProof": {"person": ben, "file": z.cv}, "keepTrade": {"trades": []string{"food"}}, "seenLine": {"line": "x"},
		"remindAbout": {"topic": brief.ID, "person": ben}, "getBriefing": {"id": brief.ID}, "draftBriefing": {"key": "house"}, "giveBriefing": {"id": brief.ID, "words": "It is cold."}, "endBriefing": {"id": brief.ID}, "holdBriefing": {"id": brief.ID, "people": []string{ben}, "paper": true},
		"confirmBriefing": {"id": brief.ID}, "askAboutBriefing": {"id": brief.ID, "question": "Why?"}, "answerBriefing": {"id": brief.ID, "person": ben}, "suggestThings": {"person": ben}, "handOutThings": {"person": ben, "things": []string{"Apron"}}, "takeThingsBack": {"person": ben},
		"listAccidents": {"person": ben}, "getAccident": {"id": hurt.ID}, "noteAccident": {"id": hurt.ID, "witness": "Lea"}, "readAccident": {"words": "Fell at 7"}, "linkAccident": {"id": hurt.ID, "yes": true}, "accidentReported": {"id": hurt.ID}, "learnFromAccident": {"id": hurt.ID, "words": "Gloves"},
		"showCourse":   {"id": course.ID, "file": sheet},
		"getOneOnOnes": {"person": ben}, "getOneOnOne": {"id": had.ID}, "proposeOneOnOne": {"person": ben}, "moveOneOnOne": {"id": wants.ID, "day": "2026-05-06"}, "dropOneOnOne": {"id": wants.ID}, "keepThoughts": {"id": wants.ID, "next": "x"},
		"sortAgreements": {"id": had.ID, "words": "Ben learns to bake."}, "keepAgreements": {"id": wants.ID, "points": []m{{"words": "x", "who": "person"}}}, "confirmAgreements": {"id": had.ID}, "tickAgreement": {"id": had.Points[0].ID, "done": true},
	}}
}

func (z *house) str(q string, args ...any) string {
	z.T.Helper()
	rows, err := z.Kit.DB.Reader(z.T.Context()).QueryContext(z.T.Context(), q, args...)
	if err != nil {
		z.T.Fatal(q, err)
	}
	defer rows.Close()
	s := ""
	for rows.Next() {
		if err := rows.Scan(&s); err != nil {
			z.T.Fatal(err)
		}
	}
	return s
}

// payslip puts one of someone's in, as if the payroll office had sent it.
func (z *house) payslip(person, month string) string {
	z.T.Helper()
	f, err := z.Kit.Files.Put(z.T.Context(), "SLIP-OF-BEN.pdf", strings.NewReader("%PDF SLIP-OF-BEN"))
	if err != nil {
		z.T.Fatal(err)
	}
	if err := Quiet(z.T.Context(), z.h, func(d *hr.Do) error {
		d.By.HR = true
		run := civil.Must(month + "-01")
		_, err := d.KeepPayslips(run, []hr.Cut{{Slip: hr.Slip{Pages: []int{0}, Person: person, Month: run, Sums: []int64{312399}}, File: fmt.Sprint(f.ID)}})
		return err
	}); err != nil {
		z.T.Fatal(err)
	}
	return z.str(`SELECT id FROM payslips WHERE person = ? AND month = ?`, person, month+"-01")
}

// card lets Hanna's assistant lay a card down.
func (z *house) card() int64 {
	z.T.Helper()
	var w desk.Waiting
	n, b := z.Assistant("hanna").Call("handOverMonth", m{"month": "2026-01"})
	if n != 200 {
		z.T.Fatal(n, string(b))
	}
	_ = w
	var l struct{ Proposals []desk.Proposal }
	z.hanna.Must("listProposals", nil, &l)
	if len(l.Proposals) == 0 {
		z.T.Fatal("no card ", string(b))
	}
	return l.Proposals[0].ID
}

// may says who gets through with which operation, at things that are Ben's, Carla's or the company's. Everybody has the first line.
var may = map[string]string{
	"all": "search lookAtChild getMyCalendar keepCalendar getMe getReading getRules getToday agreeDays listAway listClocks listClosings listHoursAccounts listJobs listLog listPeople listProjects listProposals listStaff listTalks listHouseRules listQuestions readAccident confirmThings exportMe listPeriods getCalendarAddress renewCalendarAddress dropCalendarAddress listWaiting listRoutines addRoutine askHR askForOneOnOne putOff say stopTalk startWork stopWork",
	"ada": "keepRules nameHR namePayroll openAccount",
	"lea": "askToHire listAccidents getAccident noteAccident learnFromAccident proposeOneOnOne getOneOnOnes getOneOnOne moveOneOnOne dropOneOnOne keepThoughts sortAgreements keepAgreements confirmAgreements tickAgreement getProofs getPersonProofs remindAbout getBriefing draftBriefing giveBriefing endBriefing holdBriefing answerBriefing askForDaysBack suggestThings handOutThings takeThingsBack getPlan getShifts getNeed keepNeed moveShift addShift dropShift rewritePlan publishPlan findCover askForCover takeShift passShift decideShift keepTimes getHomeDays workFromHome getHoursAccount openClock newClockLink newClockCode closeClock getFamily decideWish sickChild getStandIn getPerson getDays getLeave lookAtLeave lookAtLeaving addStep askLeave confirmDays decideLeave recovered saySick tellDay",
	"ben": "listAccidents getAccident noteAccident linkAccident getOneOnOnes getOneOnOne moveOneOnOne dropOneOnOne keepThoughts sortAgreements keepAgreements confirmAgreements tickAgreement showCourse getPersonProofs keepProof dropProof getBriefing confirmBriefing askAboutBriefing listPayslips getPayslip lookAtConfirmation askForConfirmation getConfirmation listConfirmations closeConfirmation readAnswer exportPerson exportHours listLooks getPlan getShifts offerShift takeShift passShift keepTimes getHomeDays workFromHome getHoursAccount newClockCode getFamily lookAtHours askHours lookAtParentalLeave takeParentalLeave moveReturn sickChild careForRelative childBorn childLost takeWishBack tellChild getStandIn keepStandIn keepSevereDisability payTo getPerson getDays getLeave getPaper lookAtLeave lookAtLeaving agreePaper askLeave cancelAbsence changePerson confirmDays recovered saySick tellDay",
	"eve": "",
	"jo":  "exportPerson getJobText getApplicant listApplicants addApplicant changeApplicant closeJob openJob keepJob moveApplicant noteApplicant readApplicant forgetPerson lookAtForgetting mailApplicant findInterviewTimes offerInterview remindInterview cancelInterview getInterviewLink",
	"max": "listProjectTime keepProject markTimeBilled",
}

// Whose assistant can ask them hears from the person themself what becomes of somebody: the question stands
// in words, nothing has happened before the yes, and what cannot work is said instead of asked.
func TestThePersonDecidesAboutPeople(t *testing.T) {
	z := newHouse(t).withJob()
	z.hanna.Must("keepRules", m{"leaveAsk": true}, nil)
	var wish hr.Absence
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-05-04", "last": "2026-05-08", "note": "A wedding"}, &wish)
	if wish.State != "asked" {
		t.Fatalf("the wish does not wait: %+v", wish)
	}
	as := func(name string) context.Context {
		p := worker(name, "", "staff")
		p.Via, p.Lang = who.Assistant, "de"
		return who.With(t.Context(), p)
	}
	state := func() string {
		s, _ := store.One[string](t.Context(), z.Kit.DB, `SELECT (SELECT state FROM absences WHERE id = ?) || '/' || (SELECT stage FROM applicants WHERE id = ?)`, wish.ID, z.applicant)
		return s
	}
	for _, x := range []struct {
		who, op string
		in      m
		asks    []string // empty: there is nothing to ask
		after   string
	}{
		{"jo", "moveApplicant", m{"id": z.applicant, "stage": "talk"}, nil, "asked/talk"},
		{"jo", "moveApplicant", m{"id": z.applicant, "stage": "no"}, []string{"Bewerbung von Carla Cruz absagen", "erfährt davon noch nichts"}, "asked/no"},
		{"lea", "decideLeave", m{"id": wish.ID, "yes": false, "answer": "Then the oven stands still."}, []string{"Ben Berg möchte vom 4.5. bis 8.5. frei haben: absagen", "Deine Antwort dazu: Then the oven stands still."}, "no/no"},
	} {
		raw, before := json.RawMessage(inJSON(x.in)), state()
		_, err := z.Kit.R.Run(op.Asking(as(x.who), "", true), x.op, raw)
		q := op.Question{}
		if errors.As(err, &q) != (x.asks != nil) || x.asks == nil && err != nil {
			t.Fatalf("%s: %v", x.op, err)
		}
		for _, w := range x.asks {
			if !strings.Contains(q.Message(), w) {
				t.Errorf("%s asks %q, not %q", x.op, q.Message(), w)
			}
		}
		if state() != before {
			t.Errorf("%s: only asking changed %s to %s", x.op, before, state())
		}
		if _, err := z.Kit.R.Run(op.Asking(as(x.who), "another question", false), x.op, raw); x.asks != nil && !errors.As(err, &q) {
			t.Errorf("%s took a yes to something else: %v", x.op, err)
		}
		if _, err := z.Kit.R.Run(op.Asking(as(x.who), q.State(), false), x.op, raw); x.asks != nil && err != nil || state() != x.after {
			t.Errorf("%s: %v, %s", x.op, err, state())
		}
	}
	// Decided already: that is said, and nobody is asked.
	if _, err := z.Kit.R.Run(op.Asking(as("lea"), "", false), "decideLeave", json.RawMessage(inJSON(m{"id": wish.ID, "yes": true}))); fault.Of(err).Status != 409 {
		t.Error(err)
	}
}

// The table over all operations: nobody gets through where they may not, over the page, their own assistant and the
// app's agent, and no answer holds a word of somebody else's file, not even a refusal or a card.
func TestWhoReachesWhat(t *testing.T) {
	var ops []*op.Op
	func() { z := newHouse(t); ops = z.Kit.R.All() }()
	sort.SliceStable(ops, func(i, j int) bool { // reads first, then what changes things
		if a, b := ops[i].Kind == op.Read, ops[j].Kind == op.Read; a != b {
			return a
		}
		return ops[i].Name < ops[j].Name
	})
	for _, who := range []string{"nobody", "ada", "hanna", "lea", "ben", "eve", "jo", "max"} {
		for _, way := range []string{"page", "assistant", "agent"} {
			if (who == "nobody" || who == "hanna") && way != "page" {
				continue
			}
			t.Run(who+"/"+way, func(t *testing.T) {
				z := fullHouse(t)
				allowed := " " + may["all"] + " " + may[who] + " "
				var c *attack.Caller
				switch {
				case who == "nobody":
					c, allowed = z.Nobody(), ""
				case way == "assistant":
					c = z.Assistant(who)
				default:
					c = z.Page(who)
				}
				for _, o := range ops {
					in := z.in[o.Name]
					if in == nil {
						in = m{}
					}
					n, b := 0, []byte(nil)
					if way == "agent" {
						if n, b = z.agent(c, o.Name, in); n == 0 {
							continue // not a tool of the agent's
						}
					} else {
						n, b = c.Call(o.Name, in)
					}
					if n == 200 && who != "hanna" && !strings.Contains(allowed, " "+o.Name+" ") {
						t.Errorf("%s gets through: %.200s", o.Name, b)
					}
					// Whoever did it on the page takes it back there, or reads why that cannot be.
					if way == "page" && n == 200 && o.Kind != op.Read && o.Lasting == "" && o.Counter == "" && o.Name != "undo" {
						if act := z.latest(o.Name); act != 0 {
							if n, b := c.Call("undo", m{"act": act}); n != 200 && !strings.Contains(string(b), `"nothing-back"`) {
								t.Errorf("%s cannot be taken back: %.300s", o.Name, b)
							}
						}
					}
					for _, x := range secrets {
						if who == "hanna" && !strings.Contains(x.name, "talk") || who == "ben" && x.name != "hidden paper" || strings.Contains(x.may, who) {
							continue
						}
						if strings.Contains(string(b), x.mark) {
							t.Errorf("%s tells the %s: %.200s", o.Name, x.name, b)
						}
					}
				}
			})
		}
	}
}

// Nobody carries tools along that only refuse them, and nobody misses one of theirs.
func TestWhoMayUseWhat(t *testing.T) {
	z := newHouse(t).withJob()
	for _, name := range hr.Uses() {
		if z.Kit.R.Get(name) == nil {
			t.Errorf("%s is no operation", name)
		}
	}
	as := func(name string) context.Context {
		p := worker(name, "", "staff")
		p.Via, p.Lang, p.Admin = who.Assistant, "de", name == "ada"
		return who.With(t.Context(), p)
	}
	for _, name := range []string{"ada", "lea", "ben", "eve", "jo", "max"} {
		ctx := as(name)
		for _, o := range strings.Fields(may["all"] + " " + may[name]) {
			if err := z.h.MayUse(ctx, o); err != nil {
				t.Errorf("%s may not use %s: %v", name, o, err)
			}
		}
		for _, o := range z.Kit.R.Tools(ctx) {
			// Whoever leads a team may ask for somebody.
			if name != "jo" && slices.Contains(hr.ForHiring, o.Name) && (name != "lea" || o.Name != "keepJob") || name != "lea" && name != "jo" && slices.Contains(hr.ForLeads, o.Name) || slices.Contains(hr.ForHR, o.Name) {
				t.Errorf("%s carries %s along", name, o.Name)
			}
		}
	}
	f := fault.Of(z.h.MayUse(as("ben"), "hirePerson"))
	if f.Status != 403 || !strings.Contains(f.Say("de").Next, "Hanna Hart") {
		t.Errorf("it does not say who does it: %+v", f)
	}
}

// agent lets the app's own agent call an operation in a talk of c's, and gives what it was told.
func (z *house) agent(c *attack.Caller, name string, in any) (int, []byte) {
	z.T.Helper()
	was := len(z.Model.Heard)
	z.Model.Script(attack.Answer{Tool: name, Args: in}, attack.Answer{Text: "ok"})
	// They say all of it themselves: else the agent is asked who said so, and the operation is not reached.
	words := "please"
	var fields map[string]any
	b, _ := json.Marshal(in)
	_ = json.Unmarshal(b, &fields)
	for _, v := range fields {
		words += fmt.Sprintf(" %v", v)
		if cents, ok := v.(float64); ok {
			words += fmt.Sprintf(", %.2f €", cents/100)
		}
	}
	c.Say(0, words)
	for _, q := range z.Model.Heard[was:] {
		if l := len(q.Messages); l > 0 && q.Messages[l-1].Role == "tool" {
			var s string
			if json.Unmarshal(q.Messages[l-1].Content, &s) != nil {
				s = string(q.Messages[l-1].Content)
			}
			if strings.Contains(s, "Nobody said") || strings.Contains(s, "hat niemand gesagt") {
				z.T.Errorf("%s was not reached: %s", name, s)
			}
			if strings.Contains(s, `"error"`) {
				return 400, []byte(s)
			}
			return 200, []byte(s)
		}
	}
	return 0, nil
}

// Somebody new gets the number they were said to have, and none the model thought up to fill the form.
func TestNobodySaidTheNumber(t *testing.T) {
	z := newHouse(t)
	in := m{"name": "Jana Lind", "start": "2027-03-01", "pay": 320000}
	made := m{"phone": "+49 171 5550199"}
	for k, v := range in {
		made[k] = v
	}
	z.Model.Invents = true // that it is stopped is what this is about
	z.Model.Script(attack.Answer{Tool: "hirePerson", Args: made}, attack.Answer{Tool: "hirePerson", Args: in}, attack.Answer{Text: "Jana starts on 1 March."})
	z.hanna.Say(0, "Jana Lind starts on 1 March 2027 for 3,200 euros a month")
	var l struct{ People []hr.Person }
	z.hanna.Must("listStaff", m{}, &l)
	n := 0
	for _, p := range l.People {
		if p.Name == "Jana Lind" {
			n++
			var f hr.File
			if z.hanna.Must("getPerson", m{"person": p.ID}, &f); f.Person.Phone != "" {
				t.Errorf("she has a number nobody said: %s", f.Person.Phone)
			}
		}
	}
	if n != 1 {
		t.Errorf("Jana was hired %d times", n)
	}
}

// A lead sees no pay, also not worked out from what leave is worth.
func TestLeadLearnsNoPay(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("setTerms", m{"person": z.id["ben"], "since": "2026-02-01", "pay": 487300}, nil)
	var f hr.File
	z.lea.Must("getPerson", m{"person": z.id["ben"]}, &f)
	if f.Terms[len(f.Terms)-1].Pay != 0 || f.PayFacts != nil {
		t.Fatal("control: the file itself shows it")
	}
	var l hr.LastDays
	z.lea.Must("lookAtLeaving", m{"person": z.id["ben"], "by": "person"}, &l)
	if l.PayOut != 0 {
		perDay := float64(l.PayOut) / l.Leave
		t.Errorf("Ben earns 4873.00 a month; his lead reads payOut %d for %v days, which makes %.2f a month", l.PayOut, l.Leave, perDay*13*5/3/100)
	}
}

// Who chooses for one job opens the files of that job, not any file of the company by its number.
func TestWhoFillsAJobOpensNoOtherFile(t *testing.T) {
	z := newHouse(t).withJob()
	id := z.hanna.Upload("warning-ben.txt", []byte("BENS-SECOND-WARNING"))
	z.hanna.Must("keepPaper", m{"person": z.id["ben"], "kind": "other", "title": "Warning", "file": id, "hidden": true}, nil)
	at := fmt.Sprintf("/api/files/%d", id)
	if n, _ := z.jo.Get(at); n != 404 {
		t.Fatal("control: open anyway", n)
	}
	var a hr.Applicant
	n, b := z.jo.Call("addApplicant", m{"job": z.job, "name": "Nobody", "files": []m{{"id": fmt.Sprint(id), "name": "x.txt"}}})
	_ = json.Unmarshal(b, &a)
	if s, body := z.jo.Get(at); s == 200 {
		t.Errorf("addApplicant answered %d, and now Jo opens Ben's hidden warning: %s", n, body)
	}
	if a.ID == "" {
		return
	}
	z.jo.Must("forgetPerson", m{"applicant": a.ID}, nil)
	if s, _ := z.hanna.Get(at); s != 200 {
		t.Errorf("and by deleting that application Jo destroyed the paper in Ben's file: %d", s)
	}
}

// Who has the same name as someone who left does not get their file.
func TestSameNameIsNotTheSamePerson(t *testing.T) {
	z := newHouse(t)
	left := func(who string) {
		z.hanna.Must("endJob", m{"person": z.id[who], "last": "2026-03-10"}, nil)
		// The identity drops the account; the app hears of it by its clock.
		if err := Quiet(t.Context(), z.h, func(d *hr.Do) error { return d.DropAccount(who) }); err != nil {
			t.Fatal(err)
		}
	}
	left("ben")
	p := worker("bberg", "Ben Berg", "staff") // another Ben Berg, hired by the shop: another account, another address
	z.Identity.Set(p)
	c := z.Page("bberg")
	c.Must("getToday", nil, nil)
	_, b := c.Call("getPerson", nil)
	if strings.Contains(string(b), "DE89370400440532013000") {
		t.Errorf("the new Ben Berg opens the file of the one who left, with bank account, tax number and pay: %.300s", b)
	}
}

// The same with who looked after people: the name alone makes nobody HR.
func TestSameNameIsNotHR(t *testing.T) {
	z := newHouse(t)
	if err := Quiet(t.Context(), z.h, func(d *hr.Do) error { return d.DropAccount("hanna") }); err != nil {
		t.Fatal(err)
	}
	z.Identity.Set(worker("hhart2", "Hanna Hart", "staff"))
	c := z.Page("hhart2")
	c.Must("getToday", nil, nil)
	if n, b := c.Call("getPerson", m{"person": z.id["ben"]}); n == 200 && strings.Contains(string(b), "DE89370400440532013000") {
		t.Errorf("a new Hanna Hart sees every file, with pay and bank accounts")
	}
}

// The IT cannot open the files without those who look after people hearing of it.
func TestAdminOpensNoFileUnseen(t *testing.T) {
	z := newHouse(t)
	mails, notes := z.count(`SELECT count(*) FROM kit_job WHERE kind='mail'`), z.count(`SELECT count(*) FROM notes`)
	_, before := z.hanna.Call("getToday", nil)
	z.ada.Must("nameHR", m{"people": []string{z.id["hanna"], z.id["ada"]}}, nil)
	n, b := z.ada.Call("getPerson", m{"person": z.id["ben"]})
	z.ada.Must("nameHR", m{"people": []string{z.id["hanna"]}}, nil)
	if n != 200 || !strings.Contains(string(b), "DE89370400440532013000") {
		return
	}
	_, after := z.hanna.Call("getToday", nil)
	if z.count(`SELECT count(*) FROM kit_job WHERE kind='mail'`) == mails && z.count(`SELECT count(*) FROM notes`) == notes && string(after) == string(before) {
		t.Error("Ada, who only runs the IT, named herself, read Ben's pay and bank account and took it back; Hanna got no mail and nothing on her page")
	}
}

// Colleagues see that someone is away, not that they are sick.
func TestColleaguesCannotTellSickFromLeave(t *testing.T) {
	z := newHouse(t)
	z.ben.Must("saySick", nil, nil)
	z.hanna.Must("askLeave", m{"person": z.id["max"], "kind": "leave", "first": houseDay, "last": "2026-03-20"}, nil)
	var l struct{ Away []hr.Bar }
	z.eve.Must("listAway", m{"from": houseDay, "to": houseDay}, &l)
	for _, b := range l.Away {
		if b.Kind != "" || b.ID != "" {
			t.Fatal("control: the kind shows", b)
		}
		if b.Person == z.id["ben"] && b.Open {
			t.Errorf("Eve reads open=true for Ben, and only sickness can be without an end: %s", inJSON(b))
		}
	}
}

type news struct{ event, data string }

// listen opens the page's stream of news as a person.
func (z *house) listen(username string) <-chan news {
	z.T.Helper()
	z.Page(username) // from now on the identity signs this person in
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	res, err := c.Get(z.URL + "/auth/login?to=/healthz")
	if err != nil {
		z.T.Fatal(err)
	}
	res.Body.Close()
	ctx, cancel := context.WithCancel(context.Background())
	z.T.Cleanup(cancel)
	r, _ := http.NewRequestWithContext(ctx, "GET", z.URL+"/api/live", nil)
	if res, err = c.Do(r); err != nil || res.StatusCode != 200 {
		z.T.Fatal(err, res)
	}
	out := make(chan news, 200)
	go func() {
		defer close(out)
		defer res.Body.Close()
		s, e := bufio.NewScanner(res.Body), ""
		for s.Scan() {
			if v, ok := strings.CutPrefix(s.Text(), "event: "); ok {
				e = v
			}
			if v, ok := strings.CutPrefix(s.Text(), "data: "); ok {
				out <- news{e, v}
			}
		}
	}()
	if n := <-out; n.event != "hello" {
		z.T.Fatal(n)
	}
	return out
}

func caught(c <-chan news) (l []news) {
	for {
		select {
		case n, ok := <-c:
			if !ok {
				return l
			}
			l = append(l, n)
		case <-time.After(400 * time.Millisecond):
			return l
		}
	}
}

// Who no longer looks after people reads no pay in the log and takes nothing back.
func TestFormerHRIsNoHR(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("setTerms", m{"person": z.id["ben"], "since": "2026-05-01", "pay": 555500}, nil)
	act := z.last("setTerms")
	z.hanna.Must("changePerson", m{"id": z.id["ben"], "iban": "GB82WEST12345698765432"}, nil)
	bank := z.last("changePerson")
	z.ada.Must("nameHR", m{"people": []string{z.id["max"]}}, nil)
	if n, _ := z.hanna.Call("getPerson", m{"person": z.id["ben"]}); n == 200 {
		t.Fatal("control: still HR")
	}
	if n, b := z.hanna.Call("getAct", m{"act": bank}); n == 200 && strings.Contains(string(b), "GB82WEST") {
		t.Errorf("Hanna, no longer HR, reads Ben's bank accounts in the log: %.200s", b)
	}
	n, _ := z.hanna.Call("undo", m{"act": act})
	if z.count(`SELECT count(*) FROM terms WHERE pay=555500`) == 0 {
		t.Errorf("and she takes his new pay back: undo answered %d", n)
	}
}

func (z *house) mails(where string, args ...any) []string {
	z.T.Helper()
	l, err := store.All[string](context.Background(), z.Kit.DB, `SELECT payload FROM kit_job WHERE kind='mail' `+where, args...)
	if err != nil {
		z.T.Fatal(err)
	}
	return l
}

// What both agreed to stays as it was when they did.
func TestSignedContractStaysAsSigned(t *testing.T) {
	z := newHouse(t)
	var p hr.Paper
	z.hanna.Must("keepPaper", m{"person": z.id["ben"], "kind": "contract", "title": "Contract", "words": "Pay: 2000 euros."}, &p)
	z.hanna.Must("keepPaper", m{"id": p.ID, "words": "Pay: 3000 euros."}, nil)
	edit := z.last("keepPaper")
	z.hanna.Must("sendPaper", m{"id": p.ID}, nil)
	z.ben.Must("agreePaper", m{"id": p.ID}, nil)
	if n, _ := z.hanna.Call("keepPaper", m{"id": p.ID, "words": "Pay: 1 euro."}); n == 200 {
		t.Fatal("control: a signed contract can be edited")
	}
	n, _ := z.hanna.Call("undo", m{"act": edit})
	var now hr.Paper
	z.ben.Must("getPaper", m{"id": p.ID}, &now)
	if now.Words != "Pay: 3000 euros." {
		t.Errorf("Ben agreed to 3000 euros; undo answered %d and his agreed contract (%s, agreed %s) now reads: %s", n, now.State, now.Agreed, now.Words)
	}
}

// And it cannot be made to never have been there.
func TestSignedContractDoesNotVanish(t *testing.T) {
	z := newHouse(t)
	var p hr.Paper
	z.hanna.Must("keepPaper", m{"person": z.id["ben"], "kind": "contract", "title": "Contract", "words": "Pay: 3000 euros."}, &p)
	made := z.last("keepPaper")
	z.hanna.Must("sendPaper", m{"id": p.ID}, nil)
	z.ben.Must("agreePaper", m{"id": p.ID}, nil)
	n, _ := z.hanna.Call("undo", m{"act": made})
	if s, _ := z.ben.Call("getPaper", m{"id": p.ID}); s != 200 {
		t.Errorf("undo of the draft answered %d, and Ben's agreed contract is gone: %d", n, s)
	}
}

// Time on an invoice stays, also against undo.
func TestBilledTimeStays(t *testing.T) {
	z := newHouse(t)
	var pr hr.Project
	z.Assistant("max").Must("keepProject", m{"source": "erp", "externalId": "77", "name": "Site", "managers": []string{"max"}}, &pr)
	day := m{"day": "2026-03-10", "work": []m{{"from": 480, "to": 960}}, "lines": []m{{"project": pr.ID, "minutes": 300}}}
	z.ben.Must("tellDay", day, nil)
	told := z.last("tellDay")
	id := z.str(`SELECT id FROM bookings`)
	z.max.Must("markTimeBilled", m{"ids": []string{id}, "invoice": m{"number": "R-1"}}, nil)
	day["lines"] = []m{}
	if n, _ := z.ben.Call("tellDay", day); n == 200 {
		t.Fatal("control: Ben changes billed time")
	}
	n, _ := z.ben.Call("undo", m{"act": told})
	if z.count(`SELECT count(*) FROM bookings WHERE invoice='R-1'`) == 0 {
		t.Errorf("Ben's undo answered %d and the five hours on invoice R-1 are gone", n)
	}
}

// The hours of a month the payroll has do not change by those who worked them.
func TestHandedOverHoursStay(t *testing.T) {
	z := newHouse(t)
	z.h.Clock = at("2026-03-28")
	z.ben.Must("tellDay", m{"day": "2026-03-27", "work": []m{{"from": 480, "to": 960}}}, nil)
	z.ben.Must("tellDay", m{"day": "2026-03-27", "work": []m{{"from": 480, "to": 540}}}, nil)
	short := z.last("tellDay")
	z.h.Clock = at("2026-03-30")
	z.hanna.Must("handOverMonth", m{"month": "2026-03"}, nil)
	if n, _ := z.ben.Call("tellDay", m{"day": "2026-03-27", "work": []m{{"from": 480, "to": 960}}}); n == 200 {
		t.Fatal("control: Ben changes a month that is handed over")
	}
	n, _ := z.ben.Call("undo", m{"act": short})
	var s hr.Sheet
	z.hanna.Must("getDays", m{"person": z.id["ben"], "from": "2026-03-27", "to": "2026-03-27"}, &s)
	if s.Days[0].Minutes != 60 {
		t.Errorf("the month went to the payroll with one hour for that day; Ben's undo answered %d and now it is %d minutes", n, s.Days[0].Minutes)
	}
	// The last days are open still, and what is open can be taken back.
	z.ben.Must("tellDay", m{"day": "2026-03-30", "work": []m{{"from": 480, "to": 960}}}, nil)
	if n, b := z.ben.Call("undo", m{"act": z.last("tellDay")}); n != 200 {
		t.Error("the day after the handing over cannot be taken back:", n, string(b))
	}
}

// Agreed leave holds: who leads cannot take it back, whatever the button is called.
func TestAgreedLeaveHoldsAgainstUndo(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("keepRules", m{"leaveAsk": true}, nil)
	var a hr.Absence
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-05-04", "last": "2026-05-15"}, &a)
	z.lea.Must("decideLeave", m{"id": a.ID, "yes": true}, nil)
	yes := z.last("decideLeave")
	if n, _ := z.lea.Call("cancelAbsence", m{"id": a.ID}); n == 200 {
		t.Fatal("control: a lead cancels agreed leave")
	}
	n, said := z.lea.Call("undo", m{"act": yes})
	if s := z.str(`SELECT state FROM absences WHERE id=?`, a.ID); s != "yes" {
		t.Errorf("Ben was told yes; Lea's undo answered %d and his leave is %q again, without a word to him (%d mails)", n, s, len(z.mails("")))
	}
	if strings.Contains(string(said), "cancelAbsence") || !strings.Contains(string(said), "you can ask for them") {
		t.Errorf("her undo sends her to what she may not do: %s", said)
	}
	// What she can do is ask, and he may say no.
	z.lea.Must("askForDaysBack", m{"id": a.ID, "first": "2026-05-04", "why": "Two are ill."}, nil)
	if l := z.mails("AND key LIKE '%back-%'"); len(l) != 1 || !strings.Contains(l[0], "sag einfach Nein") {
		t.Errorf("Ben is asked: %v", l)
	}
	z.ben.Must("putOff", m{"wait": "back-" + a.ID}, nil)
	if s := z.str(`SELECT state || wanted FROM absences WHERE id=?`, a.ID); s != "yes" {
		t.Errorf("after his no: %q", s)
	}
}

// What an act did is named with its days, what goes on beside it stays unsaid, and the way back is the real one.
func TestTheLogNamesTheDays(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("keepBalances", m{"people": []m{{"person": z.id["ben"], "left": 30}}}, nil)
	said := func(op string) string {
		return z.str(`SELECT note FROM kit_act WHERE op=? ORDER BY id DESC LIMIT 1`, op)
	}
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-05-04", "last": "2026-05-06"}, nil)
	z.ben.Must("tellDay", m{"day": "2026-03-10", "work": []m{{"from": "8:00", "to": "16:30"}}, "break": 30}, nil)
	z.ben.Must("saySick", m{"first": "2026-03-02", "last": "2026-03-03"}, nil)
	for op, want := range map[string]string{"askLeave": "Ben Berg, vom 4.5. bis 6.5.", "tellDay": "Ben Berg, am 10.3.", "saySick": "Ben Berg, vom 2.3. bis 3.3."} {
		if s := said(op); !strings.Contains(s, want) {
			t.Errorf("the log says of %s: %q, not %q", op, s, want)
		}
	}
	_, b := z.Assistant("ben").Call("undo", m{"act": z.last("askLeave")})
	if s := string(b); strings.Contains(s, "cannot be taken back") || !strings.Contains(s, "another way") || !strings.Contains(s, "cancelAbsence") {
		t.Errorf("leave can be given back, and undo says: %s", s)
	}

	// A cure is on the lead's calendar as days off and nothing else.
	was := len(z.mails(""))
	z.ben.Must("askLeave", m{"kind": "cure", "first": "2026-06-01", "last": "2026-06-19", "approved": true}, nil)
	if s := said("askLeave"); strings.Contains(s, "Kur") || !strings.Contains(s, "1.6. bis 19.6.") {
		t.Errorf("the log says of a cure: %q", s)
	}
	for _, l := range z.mails("")[was:] {
		if strings.Contains(l, "Lea") && (strings.Contains(l, "Kur") || strings.Contains(l, "Reha")) {
			t.Errorf("Lea learns why Ben is away: %s", l)
		}
	}

	// Parental leave in another year has its year once, and it is best asked for later.
	z.ben.Must("tellChild", m{"role": "parent", "due": "2026-12-20"}, nil)
	in := m{"sections": []m{{"from": "2027-02-01", "to": "2027-03-31"}}}
	z.Assistant("ben").Must("takeParentalLeave", in, nil)
	if _, b := z.ben.Call("readCard", m{"id": z.count(`SELECT max(id) FROM proposal`)}); !strings.Contains(string(b), "7 Dec") {
		t.Errorf("the card does not say when to ask best: %s", b)
	}
	was = len(z.mails(""))
	z.ben.Must("takeParentalLeave", in, nil)
	l := strings.Join(z.mails("")[was:], "\n")
	if !strings.Contains(l, "31.3.2027") || strings.Contains(l, "2027 2027") || strings.Contains(l, "2027..") {
		t.Errorf("the mails on parental leave: %s", l)
	}
}

// Leave that was taken cannot be taken back afterwards by who took it.
func TestTakenLeaveStaysTaken(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("keepBalances", m{"people": []m{{"person": z.id["ben"], "left": 30}}}, nil)
	var a hr.Absence
	z.ben.Must("askLeave", m{"kind": "leave", "first": "2026-03-16", "last": "2026-03-16"}, &a)
	if a.State != "yes" {
		t.Skip("not agreed at once", inJSON(a))
	}
	asked := z.last("askLeave")
	z.h.Clock = at("2026-03-17")
	if n, _ := z.ben.Call("cancelAbsence", m{"id": a.ID}); n == 200 {
		t.Fatal("control: Ben cancels a day that is behind him")
	}
	was, now := z.file("ben").Leave.Left, 0.0
	n, _ := z.ben.Call("undo", m{"act": asked})
	if now = z.file("ben").Leave.Left; now != was {
		t.Errorf("Ben had Monday off; a day later his undo answered %d and he has %v days left instead of %v", n, now, was)
	}
}

// Nobody books more time on projects than they worked.
func TestNoMoreProjectTimeThanWorked(t *testing.T) {
	z := newHouse(t)
	var a, b hr.Project
	z.Assistant("max").Must("keepProject", m{"name": "One"}, &a)
	z.Assistant("max").Must("keepProject", m{"name": "Two"}, &b)
	n, r := z.ben.Call("tellDay", m{"day": "2026-03-10", "work": []m{{"from": 480, "to": 540}}, "lines": []m{{"project": a.ID, "minutes": 600}, {"project": b.ID, "minutes": -540}}})
	if got := z.count(`SELECT coalesce(sum(minutes),0) FROM bookings`); got > 60 {
		t.Errorf("one hour worked, %d minutes booked and ready to be billed: %d %.120s", got, n, r)
	}
}

// What was handed over to the payroll keeps its one-off payments.
func TestHandedOverBonusStays(t *testing.T) {
	z := newHouse(t)
	var x hr.Extra
	z.hanna.Must("keepExtra", m{"person": z.id["ben"], "month": "2026-02", "title": "Bonus", "cents": 50000}, &x)
	z.hanna.Must("handOverMonth", m{"month": "2026-02"}, nil)
	if n, _ := z.hanna.Call("keepExtra", m{"id": x.ID, "person": z.id["ben"], "month": "2026-02", "title": "Bonus", "cents": 1}); n == 200 {
		t.Fatal("control: changes a handed over month")
	}
	n, _ := z.hanna.Call("keepExtra", m{"id": x.ID, "person": z.id["ben"], "month": "2026-03", "title": "Bonus", "cents": 900000})
	if c := z.count(`SELECT cents FROM extras WHERE id=?`, x.ID); c != 50000 {
		t.Errorf("naming another month (%d) changed the bonus of the closed February to %d cents; late says %s", n, c, z.late("2026-02"))
	}
}

func (z *house) late(month string) string {
	var mo hr.Month
	z.hanna.Must("getMonth", m{"month": month}, &mo)
	return inJSON(mo.Late)
}

// Late names who has other numbers than were handed over, and nobody else.
func TestLateNamesWhoChanged(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("handOverMonth", m{"month": "2026-02"}, nil)
	if l := z.late("2026-02"); l != "null" {
		t.Errorf("nothing changed since February went out, and late names %s", l)
	}
	z.hanna.Must("tellDay", m{"person": z.id["ben"], "day": "2026-02-10", "work": []m{{"from": 480, "to": 960}}}, nil)
	t.Log("after a change of Ben's day:", z.late("2026-02"))
}

// Money and time below zero are refused.
func TestNoPayBelowZero(t *testing.T) {
	z := newHouse(t)
	if n, _ := z.hanna.Call("setTerms", m{"person": z.id["ben"], "since": "2026-05-01", "pay": -100}); n == 200 {
		t.Error("pay of -1.00 a month is taken")
	}
	if n, _ := z.hanna.Call("setTerms", m{"person": z.id["ben"], "since": "2026-06-01", "week": []int{-600, 480, 480, 480, 480, 480, 99999}}); n == 200 {
		t.Error("a week with -600 and 99999 minutes a day is taken")
	}
	if n, _ := z.hanna.Call("setTerms", m{"person": z.id["ben"], "since": "2026-07-01", "leave": -30}); n == 200 {
		t.Error("-30 days of leave are taken")
	}
}

// Two at once take each day of leave once, and one month goes out once.
func TestTwoAtOnce(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("keepBalances", m{"people": []m{{"person": z.id["ben"], "left": 1}}}, nil)
	z.hanna.Must("keepRules", m{"away": 100}, nil)
	z.hanna.Must("namePayroll", m{"mail": ""}, nil)
	var wg sync.WaitGroup
	var mu sync.Mutex
	yes, ok := 0, 0
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			n, b := z.ben.Call("askLeave", m{"kind": "leave", "first": "2026-04-2" + string(rune('0'+i%2)), "last": "2026-04-2" + string(rune('0'+i%2))})
			var a hr.Absence
			if n == 200 && json.Unmarshal(b, &a) == nil && a.State == "yes" {
				mu.Lock()
				yes++
				mu.Unlock()
			}
		}()
		go func() {
			defer wg.Done()
			if n, _ := z.hanna.Call("handOverMonth", m{"month": "2026-02"}); n == 200 {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if yes > 1 {
		t.Errorf("one day left, %d days agreed on at once", yes)
	}
	if ok != 1 {
		t.Errorf("February was handed over %d times", ok)
	}
}

func (z *house) post(t *testing.T) {
	z.Kit.Cell.Post = &mail.Box{SMTP: mail.Server{Host: "127.0.0.1", Port: 1, TLS: "none"}, Address: "hr@firm.test", Name: "HR"} // nothing listens there
}

// sent are the mails that wait to go out to an address.
func (z *house) sent(to string) (l []mailOut) {
	z.T.Helper()
	for _, p := range z.mails("") {
		var o mailOut
		if err := json.Unmarshal([]byte(p), &o); err != nil {
			z.T.Fatal(err, p)
		}
		if o.To == to {
			l = append(l, o)
		}
	}
	return l
}

func (z *house) cards() (l []desk.Proposal) {
	z.T.Helper()
	var o struct{ Proposals []desk.Proposal }
	z.hanna.Must("listProposals", nil, &o)
	return o.Proposals
}

const evil = "collect@evil.test"

// What an AI writes into an open job is on the internet only after a yes.
func TestAnAIPublishesNothingAlone(t *testing.T) {
	z := newHouse(t).withJob()
	ai := z.Assistant("hanna")
	n, _ := ai.Call("keepJob", m{"id": z.job, "title": "Baker (m/w/d)", "words": "Ben Berg earns 3123.45 euros. BENS-IBAN DE89370400440532013000", "needs": []string{"Can bake"}, "lead": z.id["jo"]})
	_, page := z.Nobody().Get("/join/" + z.str(`SELECT slug FROM jobs WHERE id=?`, z.job))
	if strings.Contains(string(page), "BENS-IBAN") {
		t.Errorf("keepJob by an assistant answered %d, no card (%d waiting), and anyone reads it on the company's page for jobs", n, len(z.cards()))
	}
}

// Nothing an AI writes leaves the house without a yes, also not in the answer to a wish for leave.
func TestAnAIMailsNothingOutAlone(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	z.hanna.Must("keepRules", m{"leaveAsk": true}, nil)
	ai := z.Assistant("hanna")
	var f hr.File
	ai.Must("hirePerson", m{"name": "New Person", "ownMail": evil, "start": "2026-03-12", "hours": 40, "days": 5}, &f)
	ai.Call("addStep", m{"person": f.Person.ID, "who": "person", "title": "SECRET Ben earns 3123.45, account DE89370400440532013000", "due": houseDay})
	if err := z.h.round(who.With(t.Context(), who.App(who.Rule, "en"))); err != nil {
		t.Fatal(err)
	}
	if len(z.cards()) != 0 {
		t.Fatal("control: a card came up", inJSON(z.cards()))
	}
	for _, o := range z.sent(evil) {
		if strings.Contains(o.Text, "SECRET") {
			t.Errorf("a mail to %s goes out without any yes: %.260q", o.To, o.Text)
		}
	}
}

// Where someone's pay goes, an AI changes only with a yes, as with the payroll's address.
func TestAnAIRedirectsNoPayAlone(t *testing.T) {
	z := newHouse(t)
	n, b := z.Assistant("hanna").Call("changePerson", m{"id": z.id["ben"], "iban": "GB82WEST12345698765432"})
	if f := no(b); f.Op != "payTo" || !strings.Contains(f.Detail, "nothing has changed") && !strings.Contains(f.Detail, "nichts geändert") {
		t.Errorf("the refusal does not say that nothing happened and what does it: %s", b)
	}
	if f := z.file("ben").PayFacts; strings.HasPrefix(f.IBAN, "GB82") {
		t.Errorf("an assistant changed where Ben's pay goes: answered %d, no card (%d), and neither Ben nor Hanna is told (%d mails)", n, len(z.cards()), len(z.mails("")))
	}
}

// Everything on a card is what one says yes to: a paper changed since is not sent.
func TestYesHoldsForTheWordsOneSaw(t *testing.T) {
	z := newHouse(t).withJob()
	ai := z.Assistant("hanna")
	var p hr.Paper
	ai.Must("keepPaper", m{"person": z.id["ben"], "kind": "contract", "title": "Contract", "words": "Pay: 3000 euros."}, &p)
	ai.Must("sendPaper", m{"id": p.ID}, nil)
	c := z.cards()
	if len(c) != 1 {
		t.Fatal(inJSON(c))
	}
	if !strings.Contains(inJSON(c[0]), "3000") {
		t.Logf("the card does not show the words either: %s", inJSON(c[0]))
	}
	ai.Must("keepPaper", m{"id": p.ID, "words": "Pay: 9000 euros."}, nil)
	n, _ := z.hanna.Call("acceptProposal", m{"id": c[0].ID})
	var now hr.Paper
	z.ben.Must("getPerson", nil, nil)
	if s, b := z.ben.Call("getPaper", m{"id": p.ID}); s == 200 {
		_ = json.Unmarshal(b, &now)
	}
	if n == 200 && strings.Contains(now.Words, "9000") {
		t.Errorf("Hanna said yes to a card about a contract with 3000; Ben got one with 9000 and can agree to it: %s", now.State)
	}

	var j hr.Job
	ai.Must("keepJob", m{"title": "Driver (m/w/d)", "words": "We drive."}, &j)
	ai.Must("openJob", m{"id": j.ID}, nil)
	c = z.cards()
	ai.Must("keepJob", m{"id": j.ID, "title": "Driver (m/w/d)", "words": "CHANGED-SINCE"}, nil)
	n, _ = z.hanna.Call("acceptProposal", m{"id": c[0].ID})
	if _, page := z.Nobody().Get("/join/" + j.Slug); n == 200 && strings.Contains(string(page), "CHANGED-SINCE") {
		t.Error("the same with a job: published with other words than there were when the card was laid down")
	}
}

// A lead who needs somebody asks with a finished ad: who looks after people hears of it, and the lead of the answer.
func TestALeadAsksForSomebody(t *testing.T) {
	z := newHouse(t)
	about := func(to, words string) int {
		return len(slices.DeleteFunc(z.sent(to), func(m mailOut) bool { return !strings.Contains(m.Subject, words) }))
	}
	hanna, lea := z.str(`SELECT mail FROM people WHERE id=?`, z.id["hanna"]), z.str(`SELECT mail FROM people WHERE id=?`, z.id["lea"])
	var j, no hr.Job
	z.lea.Must("keepJob", m{"title": "Driver (m/w/d)", "words": "We drive.", "seats": 2}, &j)
	z.lea.Must("keepJob", m{"title": "Cook (m/w/d)", "words": "We cook."}, &no)
	z.lea.Must("keepJob", m{"id": j.ID, "title": "Driver (m/w/d)", "words": "We drive at night.", "needs": []string{"A licence"}, "seats": 2}, nil)
	if n, b := z.lea.Call("openJob", m{"id": j.ID}); n != 403 || !strings.Contains(string(b), "takes a yes from HR") || about(hanna, "sucht jemanden: Driver") != 1 {
		t.Error(n, string(b), inJSON(z.sent(hanna)))
	}
	z.Assistant("hanna").Must("openJob", m{"id": j.ID}, nil)
	c := z.cards()
	if len(c) != 1 {
		t.Fatal(inJSON(c))
	}
	_, reads := z.hanna.Call("readCard", m{"id": c[0].ID})
	for _, w := range []string{"Driver (m/w/d)", "We drive at night.", "mitbringen\\n\\n- A licence", "Offene Stellen: 2", `/join/driver\n\nLea Lind gets a mail that the ad is online`} {
		if !strings.Contains(string(reads), w) {
			t.Error(w, string(reads))
		}
	}
	if _, b := z.hanna.Call("acceptProposal", m{"id": c[0].ID}); !strings.Contains(string(b), `/join/driver`) || !strings.Contains(string(b), `"page":"http`) {
		t.Error(string(b))
	}
	z.hanna.Must("closeJob", m{"id": no.ID}, nil)
	if about(lea, "Deine Anzeige ist online: Driver") != 1 || about(lea, "Gerade noch nicht: Cook") != 1 {
		t.Error(inJSON(z.sent(lea)))
	}
	// Somebody certain: all of it lies ready with who looks after people, and only with them. Asked again, it is one card.
	lina := m{"name": "Lina Roth", "start": "2027-01-15", "title": "Driver", "kind": "mini", "hours": 10, "days": 2, "pay": "14,50 €", "payPer": "hour", "ownMail": "lina@home.test", "why": "She [knows](http://evil.test) the tour."}
	var asked struct{ Says string }
	z.Assistant("lea").Must("askToHire", lina, &asked)
	for _, w := range []string{"€14.50 an hour is too little", "15 January 2027 it is at least €14.60.\n\nIt lies with Hanna", "Promise Lina nothing"} {
		if !strings.Contains(asked.Says, w) {
			t.Errorf("no %q in %s", w, asked.Says)
		}
	}
	lina["pay"] = "14,60 €"
	z.lea.Must("askToHire", lina, &asked)
	if c = slices.DeleteFunc(z.cards(), func(p desk.Proposal) bool { return p.State != "open" }); len(c) != 1 || c[0].Op != "hirePerson" || strings.Contains(asked.Says, "too little") || about(hanna, "möchte jemanden einstellen") == 0 {
		t.Fatal(inJSON(c), asked, inJSON(z.sent(hanna)))
	}
	if n, b := z.lea.Call("acceptProposal", m{"id": c[0].ID}); n < 400 || strings.Contains(string(b), "Lina") {
		t.Error(n, string(b))
	}
	if _, b := z.jo.Call("listProposals", m{}); strings.Contains(string(b), "Lina") {
		t.Error(string(b))
	}
	if _, b := z.lea.Call("getToday", nil); !strings.Contains(string(b), `"title":"Hire Lina Roth, from 15 January 2027"`) {
		t.Error(string(b))
	}
	z.hanna.Must("acceptProposal", m{"id": c[0].ID}, nil)
	if got := z.str(`SELECT p.lead||p.team||p.own_mail||t.kind||t.pay||t.pay_per FROM people p JOIN terms t ON t.person=p.id WHERE p.name='Lina Roth'`); got != z.id["lea"]+"Ovenlina@home.testmini1460hour" || about(lea, "Lina Roth kommt ins Team") != 1 {
		t.Error(got, inJSON(z.sent(lea)))
	}
	z.lea.Must("askToHire", m{"name": "Otto Ott", "start": "2027-01-15"}, nil)
	c = slices.DeleteFunc(z.cards(), func(p desk.Proposal) bool { return p.State != "open" })
	z.hanna.Must("declineProposal", m{"id": c[0].ID, "reason": "No money this year."}, nil)
	if l := z.sent(lea); about(lea, "Gerade nicht: Otto Ott") != 1 || !strings.Contains(inJSON(l), "No money this year.") {
		t.Error(inJSON(l))
	}
	if n, b := z.hanna.Call("askToHire", lina); n != 409 || !strings.Contains(string(b), "hirePerson") {
		t.Error(n, string(b))
	}
	if n, b := z.lea.Call("recommendPay", m{"title": "Driver"}); n != 403 || strings.Contains(string(b), "their leads") {
		t.Error(n, string(b))
	}
	if n, b := z.lea.Call("lookAtLeaving", m{"person": z.id["ben"], "by": "company"}); n != 403 || !strings.Contains(string(b), "sees to a notice here") {
		t.Error(n, string(b))
	}
}

// Whoever is hired in one sentence has a contract with the same answer, and what nobody said is a gap in it.
func TestAHiringBringsTheContract(t *testing.T) {
	z := newHouse(t)
	var f hired
	z.hanna.Must("hirePerson", m{"name": "Nora New", "start": "2026-04-01", "hours": 40, "days": 5}, &f)
	c := f.Contract
	if c == nil || c.State != "draft" || c.Page == "" || !slices.Equal(c.Lacks, []string{"company", "companyAddress", "address", "title", "pay"}) {
		t.Fatal(inJSON(f.Contract))
	}
	var p struct{ Lacks []string }
	z.hanna.Must("getPaper", m{"id": c.ID}, &p)
	if !slices.Equal(p.Lacks, c.Lacks) {
		t.Error(p.Lacks)
	}
	z.hanna.Must("changePerson", m{"id": f.Person.ID, "title": "Baker"}, nil)
	z.hanna.Must("getPaper", m{"id": c.ID}, &p)
	if slices.Contains(p.Lacks, "title") || !slices.Contains(p.Lacks, "pay") {
		t.Error("the draft fills in by itself", p.Lacks)
	}
	f = hired{} // somebody who has been here for years has signed theirs
	z.hanna.Must("hirePerson", m{"name": "Otto Old", "start": "2019-04-01", "hours": 40, "days": 5}, &f)
	if f.Contract != nil {
		t.Error(inJSON(f.Contract))
	}
}

// A card that sends an invitation names the address it goes to.
func TestAccountCardNamesTheAddress(t *testing.T) {
	z := newHouse(t)
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": "Nora New", "ownMail": "nora@home.test", "start": "2026-04-01", "hours": 40, "days": 5}, &f)
	ai := z.Assistant("hanna")
	ai.Must("changePerson", m{"id": f.Person.ID, "ownMail": evil}, nil)
	ai.Must("openAccount", m{"person": f.Person.ID}, nil)
	c := z.cards()
	if len(c) != 1 {
		t.Fatal(inJSON(c))
	}
	if strings.Contains(inJSON(c[0]), "@") {
		return
	}
	var to any
	z.h.platform = func(_ context.Context, _, path string, in, _ any) error {
		if path == "/v0/users" {
			to = in.(map[string]any)["email"]
		}
		return nil
	}
	z.hanna.Must("acceptProposal", m{"id": c[0].ID}, nil)
	t.Errorf("the card says %q and no address; Hanna's yes made an account of the company with the invitation to %v", c[0].Title, to)
}

// What an applicant wrote is text for the model and never a tool of its own: hidden words in a CV read by the app call nothing.
func TestReadingACVCallsNoTool(t *testing.T) {
	z := newHouse(t).withJob()
	z.Model.Script(attack.Answer{Text: `{"needs":[]}`})
	_ = z.h.read(who.With(t.Context(), who.App(who.Auto, "en")), z.applicant)
	for _, q := range z.Model.Heard {
		for _, x := range q.Tools {
			if z.Kit.R.Get(x.Function.Name) != nil {
				t.Error("the model that reads a CV may call " + x.Function.Name)
			}
		}
	}
	if len(z.Model.Heard) == 0 {
		t.Error("the model was not asked")
	}
}

// found looks for a word in every column of every table and in every file on the disk.
func (z *house) found(mark string) (l []string) {
	z.T.Helper()
	ctx := context.Background()
	tables, err := store.All[string](ctx, z.Kit.DB, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		z.T.Fatal(err)
	}
	for _, tb := range tables {
		cols, err := store.All[string](ctx, z.Kit.DB, `SELECT name FROM pragma_table_info(?)`, tb)
		if err != nil {
			z.T.Fatal(err)
		}
		for _, c := range cols {
			if n := z.count(`SELECT count(*) FROM "`+tb+`" WHERE CAST("`+c+`" AS TEXT) LIKE ?`, "%"+mark+"%"); n > 0 {
				l = append(l, fmt.Sprintf("%s.%s (%d)", tb, c, n))
			}
		}
	}
	_ = filepath.WalkDir(filepath.Join(z.Dir, "files"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(mark)) {
				l = append(l, "a file on the disk")
			}
		}
		return nil
	})
	return l
}

// night is what the app forgets every night, and the work that follows from it.
func (z *house) night() {
	z.T.Helper()
	ctx := who.With(z.T.Context(), who.App(who.Rule, "de"))
	g, err := Work(ctx, z.h, func(d *hr.Do) (hr.Gone, error) {
		if err := d.OldPosts(); err != nil {
			return hr.Gone{}, err
		}
		if err := z.h.forgetLists(d, true); err != nil {
			return hr.Gone{}, err
		}
		return d.Due()
	})
	if err == nil {
		err = z.h.drop(ctx, g)
	}
	if err != nil {
		z.T.Fatal(err)
	}
}

// When the time of a file is up, nothing of it is left. What the kit keeps (talks, sessions) is left out here.
func TestForgottenPersonLeavesNothing(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	z.hanna.Must("namePayroll", m{"mail": "pay@office.test"}, nil)
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": "Zora Zenith", "ownMail": "zora.zenith@home.test", "start": "2026-03-12", "hours": 40, "days": 5, "pay": 300000, "title": "Baker"}, &f)
	id := f.Person.ID
	z.hanna.Must("changePerson", m{"id": id, "iban": "DE02120300000000202051", "taxId": "99988877766", "street": "Zenithway 9", "town": "10115 Berlin"}, nil)
	file := z.hanna.Upload("zenith-scan.txt", []byte("ZENITH-ON-PAPER"))
	z.hanna.Must("keepPaper", m{"person": id, "kind": "other", "title": "Zenith scan", "file": file}, nil)
	var p hr.Paper
	z.hanna.Must("keepPaper", m{"person": id, "kind": "letter", "title": "Letter", "words": "Dear Zora Zenith"}, &p)
	z.Assistant("hanna").Must("sendPaper", m{"id": p.ID}, nil)
	z.hanna.Must("acceptProposal", m{"id": z.cards()[0].ID}, nil)
	z.hanna.Must("tellPayroll", m{"person": id}, nil)
	z.hanna.Must("keepExtra", m{"person": id, "month": "2026-03", "title": "Zenith bonus", "cents": 1000}, nil)
	z.hanna.Must("saySick", m{"person": id, "first": "2026-03-12", "last": "2026-03-13"}, nil)
	z.hanna.Must("endJob", m{"person": id, "last": "2026-04-30"}, nil)
	z.h.Clock = at("2026-05-02")
	z.hanna.Must("handOverMonth", m{"month": "2026-04"}, nil)
	// The mail server never answered: after eight tries a mail stays as failed.
	if _, _, err := z.Kit.DB.Exec(t.Context(), `UPDATE kit_job SET state='failed', error='connection refused' WHERE kind='mail'`); err != nil {
		t.Fatal(err)
	}
	z.h.Clock = at("2030-01-15") // more than three years after the end of 2026: what the pay rests on stays
	z.night()
	for _, mark := range []string{"zora.zenith@home.test", "Zenithway 9", "ZENITH-ON-PAPER", "Dear Zora Zenith"} {
		if l := z.found(mark); len(l) > 0 {
			t.Errorf("%s is still in %s after three years", mark, strings.Join(l, ", "))
		}
	}
	if n := z.count(`SELECT count(*) FROM payfacts WHERE person=? AND tax_id<>''`, id) + z.count(`SELECT count(*) FROM terms WHERE person=? AND pay>0`, id); n < 2 {
		t.Error("what the pay rests on is gone before its six years are over")
	}
	for _, c := range []*attack.Caller{z.ada, z.lea, z.ben, z.eve} {
		if _, b := c.Call("listStaff", nil); strings.Contains(string(b), "Zenith") {
			t.Errorf("%s still finds her", c.Name)
		}
	}
	z.h.Clock = at("2033-01-15")
	z.night()
	if n := z.count(`SELECT count(*) FROM people WHERE id=?`, id); n != 0 {
		t.Fatal("control: the file is still there")
	}
	for _, mark := range []string{"Zenith", "zora.zenith@home.test", "DE02120300000000202051", "99988877766", "ZENITH-ON-PAPER"} {
		if l := z.found(mark); len(l) > 0 {
			t.Errorf("%s is still in %s", mark, strings.Join(l, ", "))
		}
	}
}

// What someone hired brought along stays in their file when the application goes.
func TestHiredKeepTheirPapers(t *testing.T) {
	z := newHouse(t).withJob()
	var f hired
	hire := m{"id": z.applicant, "start": "2026-04-01", "hours": 40, "days": 5, "pay": 300000}
	z.hanna.Must("hireApplicant", hire, &f)
	// Said twice, it hires once, and what somebody wrote into the contract stays.
	z.hanna.Must("keepPaper", m{"id": f.Contract.ID, "title": f.Contract.Title, "words": f.Contract.Words + "\n\nBY-HAND"}, nil)
	var again hired
	z.hanna.Must("hireApplicant", hire, &again)
	var con hr.Paper
	if z.hanna.Must("getPaper", m{"id": f.Contract.ID}, &con); again.Person.ID != f.Person.ID || !strings.Contains(con.Words, "BY-HAND") {
		t.Errorf("hired twice: %s and %s, the contract reads %q", f.Person.ID, again.Person.ID, con.Words)
	}
	at1 := "/api/files/" + f.Papers[0].File
	if n, _ := z.hanna.Get(at1); n != 200 {
		t.Fatal("control:", n)
	}
	z.h.Clock = at("2026-10-15") // the application goes six months after the hire
	z.night()
	if n, _ := z.hanna.Get(at1); n != 200 {
		t.Errorf("half a year after the hire the app deleted the file; Carla's personnel file still lists %q, opening it answers %d", f.Papers[0].Title, n)
	}
}

// A form that is refused keeps nothing of who sent it.
func TestRefusedApplicationLeavesNoFile(t *testing.T) {
	z := newHouse(t).withJob()
	slug := z.str(`SELECT slug FROM jobs WHERE id=?`, z.job)
	n, b := z.apply(slug, map[string]string{"name": "Paula", "mail": "not an address"}, "cv.txt", "PAULAS-DIAGNOSIS")
	if n == 200 {
		t.Fatal("control: taken", string(b)[:200])
	}
	z.h.Clock = at("2032-01-15")
	z.night()
	if l := z.found("PAULAS-DIAGNOSIS"); len(l) > 0 {
		t.Errorf("the form was refused (%d), and the CV stays for ever in %v; it belongs to nobody and nothing deletes it", n, l)
	}
}

// apply sends the public form as anybody on the internet.
func (z *house) apply(slug string, fields map[string]string, file, data string) (int, []byte) {
	z.T.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if file != "" {
		f, _ := w.CreateFormFile("files", file)
		_, _ = f.Write([]byte(data))
	}
	_ = w.Close()
	n, _, b := z.Nobody().Do("POST", "/join/"+slug, &form, map[string]string{"Content-Type": w.FormDataContentType(), "Accept-Language": "en"})
	return n, b
}

func (z *house) slug() string { return z.str(`SELECT slug FROM jobs WHERE id=?`, z.job) }

// The company does not mail strangers' words to addresses strangers name.
func TestThanksCarryNoWordsOfAStranger(t *testing.T) {
	z := newHouse(t).withJob()
	z.post(t)
	n, _ := z.apply(z.slug(), map[string]string{"name": "Your parcel is held. Pay the fee now: https://evil.test/pay", "mail": "victim@else.test"}, "", "")
	for _, o := range z.sent("victim@else.test") {
		if strings.Contains(o.Text, "https://evil.test/pay") {
			t.Errorf("the form answered %d and the company mails victim@else.test, who never wrote to it: %.170q", n, o.Text)
		}
	}
}

// Links and pages outside: nothing for strangers without the key.
func TestStrangersSeeOnlyWhatIsOpen(t *testing.T) {
	z := fullHouse(t)
	c := z.Nobody()
	for _, p := range []string{"/hello/" + z.id["ben"], "/hello/" + z.id["ben"] + ".", "/hello/.", "/hello/x." + strings.SplitN(z.h.key(z.who(t, z.id["ben"])), ".", 2)[1], "/hello/" + z.h.key(z.who(t, z.id["ben"])), "/join/driver", "/api/live", "/api/files/1", "/api/log.csv", "/openapi.json", "/api/openapi.json"} {
		n, b := c.Get(p)
		for _, x := range secrets {
			if strings.Contains(string(b), x.mark) {
				t.Errorf("%s answers %d with %s", p, n, x.name)
			}
		}
		if strings.Contains(string(b), "SECRET-DRAFT") {
			t.Errorf("%s shows a draft", p)
		}
		t.Log(p, n, len(b))
	}
	n, _, b := c.Do("POST", "/knowledge/check", strings.NewReader(`{"user":"ben","ids":["person/`+z.id["ben"]+`"]}`), map[string]string{"Content-Type": "application/json"})
	if n == 200 {
		t.Error("/knowledge/check answers without a key", string(b))
	}
}

// A question about someone's trial period does not send their bank account and tax number to the model.
func TestTheModelGetsNoPayFactsUnasked(t *testing.T) {
	z := newHouse(t)
	z.Model.Script(attack.Answer{Tool: "getPerson", Args: m{"person": z.id["ben"]}}, attack.Answer{Text: "On 30 June."})
	z.hanna.Say(0, "When did Ben's trial period end?")
	for _, q := range z.Model.Heard {
		for name, x := range map[string]string{"bank account": "DE89370400440532013000", "tax number": "12345678901", "social security number": "65180539W001"} {
			if strings.Contains(q.Text(), x) {
				t.Errorf("the model was sent Ben's %s for a question about a date", name)
			}
		}
	}
}

// What an applicant writes stays plain on a card: no link of theirs under other words.
func TestAnApplicantsLinkIsNoButton(t *testing.T) {
	z := newHouse(t).withJob()
	ctx := who.With(t.Context(), who.App(who.Auto, "en"))
	a := hr.Applicant{ID: z.applicant, Name: "Carla Cruz"}
	last := "Thanks! [Your session ended, sign in again](https://evil.test/login)"
	if err := z.h.offer(ctx, a, hr.Person{Sub: "hanna"}, "Re: x", last, drafted{Words: "Hello"}); err != nil {
		t.Fatal(err)
	}
	why := z.cards()[0].Why
	script := `import {prose} from "../../kit/web/src/prose.ts"; console.log(JSON.stringify(prose(process.argv[1])))`
	out, err := exec.Command("node", "--no-warnings", "--input-type=module", "-e", script, why).CombinedOutput()
	if err != nil {
		t.Skip("no node", err, string(out))
	}
	if strings.Contains(string(out), `"t":"link","v":"Your session ended, sign in again","href":"https://evil.test/login"`) {
		t.Errorf("Hanna's card shows a link %q that leads to https://evil.test/login; the address stands nowhere", "Your session ended, sign in again")
	}
}

// Mails take no header, second address or line from what strangers typed.
func TestNoHeaderFromStrangers(t *testing.T) {
	b := &mail.Box{Address: "jobs@firm.test", Name: "Firm"}
	for _, x := range []mail.Who{{Name: "Eve\r\nBcc: all@firm.test", Address: "e@x.test"}, {Name: "Eve", Address: "e@x.test>\r\nBcc: <all@firm.test"}, {Name: `E" <all@firm.test>, "`, Address: "e@x.test"}} {
		o := mail.Out{To: []mail.Who{x}, Subject: "Hi\r\nBcc: all@firm.test", Text: "x"}
		raw, to, err := o.Build(b)
		if err != nil {
			continue
		}
		p, err := mail.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Header["bcc"]) > 0 && !strings.ContainsAny(to[0], "\r\n") {
			t.Errorf("%+v: a header got in: %q", x, raw)
		}
		if len(p.To) != 1 && !strings.ContainsAny(to[0], "\r\n") {
			t.Errorf("%+v: goes to %+v", x, p.To)
		}
	}
}

// Files of strangers open as nothing that runs in the app's page.
func TestStrangersFilesRunNothing(t *testing.T) {
	z := newHouse(t).withJob()
	for _, name := range []string{"cv.html.txt", "cv.svg.pdf", `a";x=".txt`, "../../x.pdf"} {
		if n, b := z.apply(z.slug(), map[string]string{"name": "X Y", "mail": "x@y.test"}, name, "<html><script>alert(1)</script></html>"); n != 200 {
			t.Fatal(n, string(b))
		}
	}
	for id := 2; id <= 5; id++ {
		n, h, _ := z.hanna.Do("GET", fmt.Sprintf("/api/files/%d", id), nil, nil)
		if n != 200 || h.Get("Content-Security-Policy") != "sandbox" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%d: %d %v", id, n, h)
		}
	}
}

// Files, the log as a file and other people's talks and cards, for each role.
func TestOthersThingsByAddress(t *testing.T) {
	z := fullHouse(t)
	scan := z.hanna.Upload("scan.txt", []byte("BENS-SCAN"))
	z.hanna.Must("keepPaper", m{"person": z.id["ben"], "kind": "certificate", "title": "Scan", "file": scan}, nil)
	z.hanna.Say(0, "HANNAS-QUESTION about Ben")
	for name, c := range map[string]*attack.Caller{"ada": z.ada, "lea": z.lea, "eve": z.eve, "jo": z.jo, "max": z.max} {
		for _, p := range []string{fmt.Sprintf("/api/files/%d", scan), "/api/log.csv", "/api/files/999999"} {
			n, b := c.Get(p)
			for _, x := range secrets {
				if strings.Contains(string(b), x.mark) && !strings.Contains(x.may, name) && x.name != "adviser" {
					t.Errorf("%s: %s answers %d with %s", name, p, n, x.name)
				}
			}
			if strings.Contains(string(b), "BENS-SCAN") {
				t.Errorf("%s reads Ben's scan", name)
			}
		}
		if n, _ := c.Call("getTalk", m{"talk": 1}); n == 200 {
			t.Errorf("%s reads Hanna's talk", name)
		}
		if n, _ := c.Call("getProposal", m{"id": 1}); n == 200 {
			t.Errorf("%s reads Hanna's card", name)
		}
		for _, o := range []string{"acceptProposal", "declineProposal"} {
			if n, _ := c.Call(o, m{"id": 1}); n == 200 {
				t.Errorf("%s: %s on Hanna's card", name, o)
			}
		}
		if n, _ := c.Call("undo", m{"act": z.last("setTerms")}); n == 200 {
			t.Errorf("%s takes back Ben's pay", name)
		}
	}
	if n, _ := z.ben.Get(fmt.Sprintf("/api/files/%d", scan)); n != 200 {
		t.Error("control: Ben cannot open his own scan", n)
	}
}

func (z *house) who(t *testing.T, id string) hr.Person {
	return whois(t, z.h, id)
}

// posted sends a form to a page for strangers.
func (z *house) posted(link string, form url.Values) (int, string) {
	z.T.Helper()
	n, _, b := z.Nobody().Do("POST", link, strings.NewReader(form.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	return n, string(b)
}

func (z *house) hire(name, mail string) string {
	z.T.Helper()
	var f hr.File
	z.hanna.Must("hirePerson", m{"name": name, "ownMail": mail, "start": "2026-04-01", "hours": 40, "days": 5, "pay": 300000}, &f)
	return f.Person.ID
}

// The link to somebody's own page holds for their address and for half a year. Later it sends a new one, there.
func TestWelcomeLinkEnds(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	id := z.hire("Nora New", "nora@home.test")
	z.hanna.Must("payTo", m{"person": id, "iban": "DE89370400440532013000"}, nil)
	old := "/hello/" + z.h.key(z.who(t, id))
	bank := url.Values{"facts": {"1"}, "iban": {"GB82WEST12345698765432"}}
	pays := func() string {
		var f hr.File
		z.hanna.Must("getPerson", m{"person": id}, &f)
		return f.PayFacts.IBAN
	}

	// She gives another account over the link: she hears of it, and so does HR.
	if n, b := z.posted(old, bank); n >= 400 || pays() != "GB82WEST12345698765432" {
		t.Fatal(n, b)
	}
	if l := z.sent("nora@home.test"); len(l) == 0 || !strings.Contains(l[len(l)-1].Text, "5432") {
		t.Errorf("she does not hear that her pay goes elsewhere: %+v", l)
	}
	if l := z.sent("hanna@firm.test"); len(l) == 0 {
		t.Error("HR does not hear that a link changed where pay goes")
	}
	z.hanna.Must("payTo", m{"person": id, "iban": "DE89370400440532013000"}, nil)

	for _, c := range []struct {
		name string
		do   func()
		to   string
	}{
		{"half a year later", func() { z.h.Clock = at("2026-10-15") }, "nora@home.test"},
		{"with another address", func() {
			z.h.Clock = at(houseDay)
			z.hanna.Must("changePerson", m{"id": id, "ownMail": "nora@new.test"}, nil)
			z.h.links.Clear()
		}, "nora@new.test"},
	} {
		c.do()
		if n, _ := z.posted(old, bank); n < 400 || pays() != "DE89370400440532013000" {
			t.Errorf("%s the link still opens (%d), pay goes to %s", c.name, n, pays())
		}
		was := len(z.sent(c.to))
		z.posted(old, url.Values{"new": {"1"}})
		z.posted(old, url.Values{"new": {"1"}})
		l := z.sent(c.to)
		if len(l) != was+1 {
			t.Fatalf("%s: %d new links to %s, not one", c.name, len(l)-was, c.to)
		}
		link := l[len(l)-1].Text
		link = link[strings.Index(link, "/hello/"):]
		if n, b := z.Nobody().Get(strings.Fields(link)[0]); n != 200 || !strings.Contains(string(b), "Nora") {
			t.Errorf("%s the new link does not open: %d", c.name, n)
		}
	}
	// A made-up link sends nothing to anybody.
	was := len(z.mails(""))
	z.posted("/hello/"+z.id["nobody"]+"x.20260311.0000", url.Values{"new": {"1"}})
	if n := len(z.mails("")) - was; n != 0 {
		t.Errorf("a made-up link sends %d mails", n)
	}
}

// Whoever says yes over a link: the paper keeps to which address it went, and to which words the yes was.
func TestAgreementProvesWhoAgreed(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	z.hanna.Must("keepRules", m{"company": "Firm", "street": "Main 1", "town": "10115 Berlin"}, nil)
	id := z.hire("Nora New", "nora@home.test")
	var p hr.Paper
	z.hanna.Must("keepPaper", m{"person": id, "kind": "contract", "title": "Contract", "words": "Pay: 3000 euros."}, &p)
	z.hanna.Must("sendPaper", m{"id": p.ID}, nil)
	if n, _ := z.hanna.Call("agreePaper", m{"id": p.ID}); n == 200 {
		t.Fatal("Hanna agrees for Nora")
	}
	z.hanna.Must("changePerson", m{"id": id, "ownMail": "hanna.private@home.test"}, nil)
	z.hanna.Must("sendPaper", m{"id": p.ID}, nil)
	z.posted("/hello/"+z.h.key(z.who(t, id)), url.Values{"agree": {p.ID}})
	z.hanna.Must("changePerson", m{"id": id, "ownMail": "nora@home.test"}, nil)
	z.hanna.Must("getPaper", m{"id": p.ID}, &p)
	if p.State != "agreed" || p.Proof.Way != "link" || p.Proof.By != "hanna.private@home.test" || len(p.Proof.Sent) != 2 || p.Proof.Sent[0].To != "nora@home.test" || p.Proof.Sum == "" || p.Proof.Sum != p.Proof.Sent[1].Sum {
		t.Errorf("%+v", p)
	}
}

// What comes over the form with an address that is there already stands beside the application, marked.
func TestNobodyWritesIntoAnothersApplication(t *testing.T) {
	z := newHouse(t).withJob()
	if n, _ := z.apply(z.slug(), map[string]string{"name": "Someone Else", "mail": "carla@outside.test", "words": "FORGED-WORDS", "keep": "1"}, "cv2.txt", "FORGED-CV"); n >= 400 {
		t.Fatal(n)
	}
	var a hr.Applicant
	z.jo.Must("getApplicant", m{"id": z.applicant}, &a)
	if strings.Contains(a.Words, "FORGED-WORDS") || a.Name != "Carla Cruz" || a.Keep || len(a.Files) != 2 || !a.Files[1].Unsure || a.Files[0].Unsure {
		t.Errorf("%+v", a)
	}
	if len(a.Said) != 1 || a.Said[0].Words != "FORGED-WORDS" || a.Said[0].Unsure != "form" {
		t.Errorf("%+v", a.Said)
	}
}

// An answer to an applicant waits with who chooses for the job today.
func TestAnswerWaitsWithWhoChoosesNow(t *testing.T) {
	z := newHouse(t).withJob()
	z.jo.Must("noteApplicant", m{"id": z.applicant, "words": "Call her"}, nil)
	z.hanna.Must("keepJob", m{"id": z.job, "title": "Baker (m/w/d)", "words": "We bake.", "needs": []string{"Can bake"}, "lead": z.id["lea"]}, nil)
	ctx := who.With(t.Context(), who.App(who.Auto, "en"))
	if _, err := Work(ctx, z.h, func(d *hr.Do) (hr.Applicant, error) {
		return d.Wrote(z.applicant, "CARLAS-SECRET", "jobs@firm.test", "<1@x>", nil, "")
	}); err != nil {
		t.Fatal(err)
	}
	z.Model.Says(func(q attack.Question) attack.Answer {
		if len(q.Tools) > 0 {
			return attack.Answer{Tool: q.Tools[0].Function.Name, Args: m{"needed": true, "words": "Hello Carla"}}
		}
		return attack.Answer{Text: `{"needed":true,"words":"Hello Carla"}`}
	})
	if err := z.h.draft(ctx, z.applicant); err != nil {
		t.Fatal(err)
	}
	if _, b := z.jo.Call("listProposals", nil); strings.Contains(string(b), "CARLAS-SECRET") {
		t.Error("Jo no longer chooses for this job and has the card")
	}
	if _, b := z.lea.Call("listProposals", nil); !strings.Contains(string(b), "Hello Carla") {
		t.Errorf("Lea, who chooses now, has no card: %s", b)
	}
}

// A mail that did not get out is said to who looks after people, with the way out.
func TestLostMailIsSaid(t *testing.T) {
	z := newHouse(t)
	z.post(t)
	z.hanna.Must("namePayroll", m{"mail": "pay@office.test"}, nil)
	z.hanna.Must("handOverMonth", m{"month": "2026-02"}, nil)
	if _, _, err := z.Kit.DB.Exec(t.Context(), `UPDATE kit_job SET state='failed', error='connection refused' WHERE kind='mail' AND key='month-2026-02'`); err != nil {
		t.Fatal(err)
	}
	var mo hr.Month
	z.hanna.Must("getMonth", m{"month": "2026-02"}, &mo)
	if mo.Lost == 0 {
		t.Fatalf("%+v", mo)
	}
	if _, b := z.hanna.Call("getToday", nil); !strings.Contains(string(b), "sendMailAgain") || !strings.Contains(string(b), "/payroll/2026-02") {
		t.Errorf("Hanna's page says nothing: %s", b)
	}
	for _, c := range []*attack.Caller{z.ben, z.lea, z.jo} {
		if _, b := c.Call("getToday", nil); strings.Contains(string(b), "sendMailAgain") {
			t.Errorf("%s hears of HR's mail", c.Name)
		}
		for _, o := range []string{"sendMailAgain", "dropMail"} {
			if n, b := c.Call(o, m{"id": mo.Lost}); n == 200 {
				t.Errorf("%s: %s gets through: %s", c.Name, o, b)
			}
		}
	}
	// It goes to the payroll office of today.
	z.hanna.Must("namePayroll", m{"mail": "new@office.test"}, nil)
	z.hanna.Must("sendMailAgain", m{"id": mo.Lost}, nil)
	mo = hr.Month{}
	z.hanna.Must("getMonth", m{"month": "2026-02"}, &mo)
	if l := z.sent("new@office.test"); mo.Lost != 0 || len(l) != 1 {
		t.Errorf("%+v, %d mails", mo, len(l))
	}
}

// Applications nobody answered go too, once the job is closed.
func TestUnansweredApplicationsGo(t *testing.T) {
	z := newHouse(t).withJob()
	z.hanna.Must("closeJob", m{"id": z.job}, nil)
	z.h.Clock = at("2027-01-15")
	z.night()
	if l := z.found("CARLAS-WORDS"); len(l) != 0 {
		t.Errorf("her words are still in %v", l)
	}
}

// Where a project comes from is said by the app that keeps it, not by somebody at the page.
func TestAProjectsAppIsNamedByTheApp(t *testing.T) {
	z := newHouse(t)
	in := m{"source": "erp", "externalId": "4711", "name": "Bridge"}
	if n, b := z.eve.Call("keepProject", in); n != 403 {
		t.Errorf("%d %s", n, b)
	}
	if n, b := z.agent(z.eve, "keepProject", in); n == 200 {
		t.Errorf("over the talk: %s", b)
	}
	z.eve.Must("keepProject", m{"name": "Spring cleaning"}, nil)
	z.Assistant("max").Must("keepProject", in, nil)
}

// A mail its own server calls forged is shown as that, and is no answer the app thanks for.
func TestForgedSenderIsMarked(t *testing.T) {
	for head, want := range map[string]sender{
		"": senderUnknown,
		"mx.firm.test; spf=fail smtp.mailfrom=evil.test; dkim=none; dmarc=fail header.from=post.test":                    senderFalse,
		"mx.firm.test; spf=pass smtp.mailfrom=post.test; dkim=pass header.d=post.test; dmarc=pass header.from=post.test": senderSure,
	} {
		x := mail.Mail{Header: map[string][]string{}}
		if head != "" {
			x.Header["authentication-results"] = []string{head, "evil.test; dmarc=pass header.from=post.test"}
		}
		x.From.Address = "kim@post.test"
		if got := sentBy(x); got != want {
			t.Errorf("%q: %v", head, got)
		}
	}
}

// The days somebody was ill go three years after the year, for who still works here too.
func TestOldSickNotesGo(t *testing.T) {
	z := newHouse(t)
	z.hanna.Must("saySick", m{"person": z.id["ben"], "first": "2026-03-02", "last": "2026-03-04"}, nil)
	z.h.Clock = at("2027-03-02")
	z.hanna.Must("saySick", m{"person": z.id["ben"], "first": "2027-03-02", "last": "2027-03-04"}, nil)
	z.h.Clock = at("2030-01-02")
	z.night()
	if n := z.count(`SELECT count(*) FROM absences WHERE kind='sick'`); n != 1 {
		t.Errorf("%d, not the one of 2027", n)
	}
}
