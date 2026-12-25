package law

import (
	"math"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Paid days off for a course: every state has a law of its own, Bavaria has
// none. Read on 25 December 2026 at the texts of the laws themselves, except
// where the entry says so.

// Study is what a state gives.
type Study struct {
	// Name is what the state calls it, Law the short name of its law.
	Name, Law string
	// From is the first day of the law, zero: long in force.
	From civil.Date
	// Days are for a week of five days, in one calendar year or in two of them.
	Days, Years int
	// Odd: the two years begin with an odd one. Elsewhere they begin with the
	// first job or the first course, which nobody here can know.
	Odd bool
	// Ahead: the days of the coming year may be taken along with this one's.
	Ahead bool
	// Flat: a week of six days gives no more than one of five.
	Flat bool
	// Months in the job come first.
	Months int
	// Weeks before the course it has to be asked for.
	Weeks int
	// Least is how many people have to work here for it to be a right. Weighed:
	// part-timers count in part, as in section 23 (1) KSchG.
	Least   float64
	Weighed bool
	// Trainee is what someone in an apprenticeship has instead.
	Trainee Learner
	// Answer is until when the company has to answer, and Silence that nothing
	// said by then is a yes.
	Answer  Term
	Silence bool
	// Full is how much the company has to give in a year in all.
	Full func(entitled, days int) Most
	// Open: the law is being written anew or was not read at the source, so the
	// app says what it knows, tells people to ask, and counts nothing.
	Open bool
}

// Learner is what the law gives in an apprenticeship.
type Learner struct {
	Days int
	// All: for the whole of it, not for each year.
	All bool
	// Civic: only for politics and volunteering, not for the job.
	Civic bool
	// Safe: what the company needs is no reason to say no.
	Safe bool
}

// Term is a number of weeks after the wish, or before the course.
type Term struct {
	After, Before int
}

// Most is what the company has to give in a year: days in all, or people.
// Zero: no such end.
type Most struct {
	Days   float64
	People float64
}

var studies = map[civil.State]Study{
	// BzG BW: sections 3, 4, 6 and 7, as changed on 4 February 2021 (LT-Drs.
	// 16/9485); numbers held against the sheet of the RP Karlsruhe.
	"BW": {Name: "Bildungszeit", Law: "BzG BW", Days: 5, Years: 1, Months: 12, Weeks: 9, Least: 10, Weighed: true,
		Trainee: Learner{Days: 5, All: true, Civic: true}, Answer: Term{After: 4}, Silence: true,
		Full: func(_, days int) Most { return Most{Days: float64(days) / 10} }},
	// BiZeitG: sections 2 (1) and (2), 3, 4 (1) to (4).
	"BE": {Name: "Bildungszeit", Law: "BiZeitG", Days: 5, Years: 1, Ahead: true, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 5}, Answer: Term{After: 2}, Silence: true,
		Full: func(n, days int) Most {
			if n > 20 {
				return Most{}
			}
			return Most{Days: float64(days) / 10}
		}},
	// BbgEBG: sections 23 (1) and (2), 24, 25 (1) to (5).
	"BB": {Name: "Bildungszeit", Law: "BbgEBG", Days: 10, Years: 2, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 10}, Answer: Term{After: 2}, Silence: true, Full: times},
	// BremBZG: sections 2 (2), 3 (1) and (2), 6, 7 (1) and (2). No word on what
	// silence means.
	"HB": {Name: "Bildungszeit", Law: "BremBZG", Days: 10, Years: 2, Months: 6, Weeks: 4,
		Trainee: Learner{Days: 10}, Answer: Term{After: 1}},
	// HmbBUG: sections 2, 4, 6, 7 (1) and (2).
	"HH": {Name: "Bildungsurlaub", Law: "HmbBUG", Days: 10, Years: 2, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 10}},
	// HBUG: sections 1 (2), 2 (1), 4, 5 (1) and (4) to (6).
	"HE": {Name: "Bildungsurlaub", Law: "HBUG", Days: 5, Years: 1, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 5, Civic: true, Safe: true}, Answer: Term{After: 3}, Silence: true,
		Full: func(n, _ int) Most { return Most{People: float64(n) / 3} }},
	// BfG M-V: sections 2 (2), 4 (1) and (2), 5, 6 (1), 15 (1).
	"MV": {Name: "Bildungsfreistellung", Law: "BfG M-V", Days: 10, Years: 2, Odd: true, Flat: true, Months: 6, Weeks: 8,
		Trainee: Learner{Days: 5, All: true, Civic: true}, Answer: Term{Before: 4}, Full: times},
	// NBildUG: sections 2 (3) and (4), 3, 8. The parliament has a new law
	// before it (Drs. 19/9709) with eight weeks instead of four.
	"NI": {Name: "Bildungsurlaub", Law: "NBildUG", Days: 5, Years: 1, Months: 6, Weeks: 8,
		Trainee: Learner{Days: 5}, Open: true},
	// AWbG: sections 3 (1) to (3) and (7), 5 (1) to (3), 12a.
	"NW": {Name: "Bildungsurlaub", Law: "AWbG", Days: 5, Years: 1, Months: 6, Weeks: 6, Least: 10,
		Trainee: Learner{Days: 5, All: true, Civic: true}, Answer: Term{After: 3}, Silence: true,
		Full: func(n, _ int) Most {
			if n > 50 {
				return Most{}
			}
			return Most{People: float64(n) / 10}
		}},
	// BFG: sections 2 (1), (3), (4) and (6), 5 (1) to (3).
	"RP": {Name: "Bildungsfreistellung", Law: "BFG", Days: 10, Years: 2, Odd: true, Months: 6, Weeks: 6, Least: 5.25, Weighed: true,
		Trainee: Learner{Days: 5, Civic: true}, Answer: Term{Before: 3},
		Full: func(n, _ int) Most { return Most{Days: float64(n)} }},
	// SBFG: read in the sheet of the Arbeitskammer of September 2025, not in
	// the law, so nothing is counted.
	"SL": {Name: "Bildungsfreistellung", Law: "SBFG", Days: 5, Years: 1, Flat: true, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 5}, Open: true},
	// SächsQZG: sections 1 (1), 2 (1) and (2), 3 (2) to (5), from 2027 on.
	"SN": {Name: "Qualifizierungszeit", Law: "SächsQZG", From: civil.Of(2027, 1, 1), Days: 3, Years: 1, Flat: true, Months: 6, Weeks: 12,
		Trainee: Learner{Days: 3, Safe: true}, Answer: Term{After: 4}, Silence: true,
		Full: func(n, _ int) Most { return Most{People: float64(n) / 4} }},
	// Bildungsfreistellungsgesetz: sections 1 (2), 2 (1) and (4), 4 (1) to (3).
	// The state wrote a new one in 2026; whether it holds yet was not to be
	// found out.
	"ST": {Name: "Bildungsfreistellung", Law: "BiFreistG", Days: 5, Years: 1, Months: 6, Weeks: 6, Least: 5,
		Trainee: Learner{Days: 5}, Open: true},
	// WBG: sections 5 (1), 6 (2), 7 (1) and (2), 11.
	"SH": {Name: "Bildungsfreistellung", Law: "WBG", Days: 5, Years: 1, Months: 6, Weeks: 6,
		Trainee: Learner{Days: 5}},
	// ThürBfG: sections 3 (1), (4) and (6), 4, 6 (1), (2) and (4).
	"TH": {Name: "Bildungsfreistellung", Law: "ThürBfG", Days: 5, Years: 1, Months: 6, Weeks: 8, Least: 5, Weighed: true,
		Trainee: Learner{Days: 3}, Answer: Term{After: 4}, Silence: true,
		Full: func(n, _ int) Most {
			switch {
			case n <= 25:
				return Most{Days: 5}
			case n <= 50:
				return Most{Days: float64(n) / 2}
			}
			return Most{Days: float64(n)}
		}},
}

// times is two and a half days for everyone, one and a half in companies of up
// to twenty (section 25 (3) BbgEBG, section 4 (2) BfG M-V).
func times(n, _ int) Most {
	if n <= 20 {
		return Most{Days: 1.5 * float64(n)}
	}
	return Most{Days: 2.5 * float64(n)}
}

// StudyIn is what a state gives for a course that begins on a day; false: it
// has no such law.
func StudyIn(s civil.State, on civil.Date) (Study, bool) {
	code, _, _ := strings.Cut(string(s), "/")
	x, ok := studies[civil.State(code)]
	return x, ok && !on.Before(x.From)
}

// Course is a wish for such days, with what decides on it.
type Course struct {
	Asked, First civil.Date
	Start        civil.Date // of the job
	Days         float64    // working days the course takes
	Week         int        // days of work a week
	Trainee      bool
	Staff        []Head // everyone who works here
	Proof        bool   // that the state recognizes the course is known
	// Had are the days of the person in the same span of years, Others what
	// the rest of the company had this year.
	Had    float64
	Others Most
}

// What a wish for a course may lack.
const (
	StudyOpen   = "open"  // the law is not sure
	StudyNew    = "new"   // not long enough in the job
	StudySmall  = "small" // too few people work here
	StudyLate   = "late"  // the course begins too soon
	StudyFew    = "few"   // more days than are left
	StudyFull   = "full"  // the company has given its share this year
	StudyProof  = "proof" // nobody has seen that it is recognized
	StudyInside = "civic" // in an apprenticeship only for politics and volunteering
)

// StudyRight is what comes of a wish for a course.
type StudyRight struct {
	// Days are there for the person in the span of years, Left before this one.
	Days, Left float64
	// By was the last day to ask, New the first day there is a right.
	By, New civil.Date
	// AnswerBy is the last day for an answer, zero: the law names none.
	AnswerBy civil.Date
	// Silence: without an answer by then it is a yes.
	Silence bool
	Lacks   []string
}

// Right holds a wish against the law of the state. Parts of a day count as a
// whole one (section 2 (2) BiZeitG, section 23 (2) BbgEBG, section 3 (2)
// BremBZG); where a law says nothing about them, too.
func (s Study) Right(c Course) (r StudyRight) {
	days, week := s.Days, c.Week
	if c.Trainee {
		days = s.Trainee.Days
	}
	if s.Flat {
		week = min(week, 5)
	}
	r.Days = math.Ceil(float64(days*week) / 5)
	r.Left = max(0, r.Days-c.Had)
	r.By = c.First.Add(-7*s.Weeks - 1)
	r.New = c.Start.AddMonths(s.Months)
	switch {
	case s.Answer.After > 0:
		r.AnswerBy = c.Asked.Add(7 * s.Answer.After)
	case s.Answer.Before > 0:
		r.AnswerBy = c.First.Add(-7*s.Answer.Before - 1)
	}
	lack := func(is bool, what string) {
		if is {
			r.Lacks = append(r.Lacks, what)
		}
	}
	lack(s.Open, StudyOpen)
	lack(c.First.Before(r.New), StudyNew)
	heads := 0.0
	for _, h := range c.Staff {
		if !h.Trainee {
			heads++
		}
	}
	if s.Weighed {
		heads = Lines(c.Staff)[0].Count
	}
	lack(heads < s.Least, StudySmall)
	lack(c.Asked.After(r.By), StudyLate)
	left := r.Left
	if s.Ahead {
		left += r.Days
	}
	lack(c.Days > left, StudyFew)
	if s.Full != nil {
		all := len(c.Staff)
		m := s.Full(all, all*s.Days/s.Years)
		lack(m.Days > 0 && c.Others.Days >= m.Days || m.People > 0 && c.Others.People >= m.People, StudyFull)
	}
	lack(c.Trainee && s.Trainee.Civic, StudyInside)
	lack(!c.Proof, StudyProof)
	r.Silence = s.Silence && len(r.Lacks) == 0
	return r
}

// Span is the years a course on a day is counted in. Where they begin with the
// first course, the app looks at the year before too.
func (s Study) Span(on civil.Date) civil.Span {
	y := on.Year()
	switch {
	case s.Years == 1:
		return civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y)}
	case s.Odd && y%2 == 1:
		return civil.Span{From: civil.YearStart(y), To: civil.YearEnd(y + 1)}
	}
	return civil.Span{From: civil.YearStart(y - 1), To: civil.YearEnd(y)}
}
