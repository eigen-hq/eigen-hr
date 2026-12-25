package law

import (
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Trade is a line of work and what the law asks of it beyond any other.
type Trade struct {
	Key string
	// AtOnce: new people are registered before the first hour (section 28a (4)
	// SGB IV), the terms of work are on paper (section 2 (1) sentence 6 NachwG),
	// everyone carries an ID (section 2a (1) SchwarzArbG), and everyone's hours
	// are noted within seven days (section 17 (1) MiLoG). One list for all four.
	AtOnce bool
	Food   bool // works with open food: sections 42 and 43 IfSG
	Proofs []string
}

// Trades are the ones to choose from. Forestry left the list of section 2a
// SchwarzArbG on 30 December 2025, hairdressers and beauticians joined it.
// Butchers are crafts and not on it; slaughterhouses are, as is prostitution:
// for them the company says so itself.
var Trades = []Trade{
	{Key: "food", Food: true, Proofs: []string{"hygiene"}},
	{Key: "hospitality", AtOnce: true, Food: true, Proofs: []string{"hygiene"}},
	{Key: "shop"},
	{Key: "craft", Proofs: []string{"licence"}},
	{Key: "building", AtOnce: true, Proofs: []string{"licence"}},
	{Key: "care", Proofs: []string{"measles"}},
	{Key: "logistics", AtOnce: true, Proofs: []string{"licence", "forklift", "driver"}},
	{Key: "cleaning", AtOnce: true, Proofs: []string{"licence"}},
	{Key: "beauty", AtOnce: true},
	{Key: "security", AtOnce: true},
	{Key: "events", AtOnce: true, Proofs: []string{"licence"}},
	{Key: "office"},
	{Key: "other"},
}

// Proof is a kind of paper the app knows how to look after.
type Proof struct {
	Key    string
	Months int  // how long it holds from the day it was given; 0: until the day on it, or for good
	Ahead  int  // days before the end the person is asked for the next one
	All    bool // everyone has to have one, not only who does
	Quiet  bool // about health or where someone is from: the person's and HR's alone
	Seen   bool // the original has to be shown to someone, a picture does not do
}

// Proofs the app knows. Anything else is a "training" or the company's "own",
// with the day that stands on it.
var Proofs = []Proof{
	// The health office's instruction, before the first work with food. It does
	// not run out; the company goes on every two years (section 43 IfSG).
	{Key: "hygiene", All: true},
	// Who was born after 1970 and works in a practice, a day nursery or a home
	// shows it before the first day (section 20 (8) and (9) IfSG).
	{Key: "measles", All: true, Quiet: true},
	// The refresher is due after two years (section 26 (3) DGUV Vorschrift 1).
	// The new version makes it three, from April 2027 on, one accident insurer
	// after the other: change it once they have.
	{Key: "firstaid", Months: 24, Ahead: 56},
	// Who lets someone drive the company's car answers for their licence
	// (section 21 (1) no. 2 StVG). The courts expect a look at the original from
	// time to time; twice a year is the usual measure.
	{Key: "licence", Months: 6, Ahead: 14, Seen: true},
	// Trained, and told to drive in writing (section 7 DGUV Vorschrift 68). It
	// does not run out.
	{Key: "forklift"},
	// Professional drivers: five years (section 5 BKrFQG), and 35 hours of
	// training to be found in time.
	{Key: "driver", Months: 60, Ahead: 180},
	// Residence title or work permit (section 4a (5) AufenthG).
	{Key: "right", Ahead: 56, Quiet: true},
	// Under 18: the doctor's examination before the first day, and the second
	// one within the first year; the company asks for it after nine months
	// (sections 32 and 33 JArbSchG).
	{Key: "youth", Ahead: 92, Quiet: true},
	{Key: "training", Ahead: 56},
	{Key: "own", Ahead: 56},
}

// ProofOf finds a kind; one the app does not know is the company's own.
func ProofOf(key string) Proof {
	i := slices.IndexFunc(Proofs, func(p Proof) bool { return p.Key == key })
	if i < 0 {
		i = len(Proofs) - 1
	}
	return Proofs[i]
}

// FreshInstruction says whether the health office's paper is young enough for
// someone's very first work with food: three months (section 43 (1) IfSG).
func FreshInstruction(given, start civil.Date) bool { return !given.AddMonths(3).Before(start) }

// YouthTo is until when the doctor's paper of someone under 18 holds: the first
// one for a year of work, the second for good (section 33 (1) JArbSchG asks for
// one not older than three months at that point). Who is 18 by then needs none.
func YouthTo(birth, start, seen civil.Date) civil.Date {
	year := start.AddMonths(12)
	if birth.IsZero() || Age(birth, year) >= 18 || !seen.Before(year.AddMonths(-3)) {
		return civil.Date{}
	}
	return year
}

// Again is how many months later something told is told again; 0: once.
// Safety is yearly (section 4 (1) DGUV Vorschrift 1), under 18 every half year
// (section 29 (2) JArbSchG); food hygiene every two years (section 43 (4) IfSG).
func Again(key string, months int, young bool) int {
	if key == "safety" && young {
		return min(months, 6)
	}
	return months
}

// FirstAiders is how many a company needs with so many people at work: one from
// two on, over twenty 5 percent in shops and offices and 10 percent elsewhere
// (section 26 (1) DGUV Vorschrift 1).
func FirstAiders(people int, trades []string) int {
	switch {
	case people < 2:
		return 0
	case people <= 20:
		return 1
	}
	share := 10
	if len(trades) > 0 && !slices.ContainsFunc(trades, func(t string) bool { return t != "shop" && t != "office" }) {
		share = 5
	}
	return (people*share + 99) / 100
}

// Tell is the last day to tell the immigration office that a job someone had a
// permit for ended early: four weeks after it was known (section 4a (5) no. 3
// AufenthG).
func Tell(known civil.Date) civil.Date { return known.Add(28) }

// NotedBy is the last day to note the hours of day for who works in a trade
// that registers at once, and for every minijob (section 17 (1) MiLoG).
func NotedBy(day civil.Date) civil.Date { return day.Add(7) }

// Head is someone as the headcounts see them.
type Head struct {
	Weekly  int  // minutes
	Trainee bool // learning a trade here
}

// Line is a number of people from which more of the law holds. Each counts in
// its own way.
type Line struct {
	Key   string
	From  float64 // the least count it holds from
	Count float64
}

// Lines counts a company against every line.
func Lines(staff []Head) []Line {
	var units, heads, jobs, all float64
	for _, h := range staff {
		all++
		if h.Trainee {
			continue
		}
		heads++
		// Up to 20 hours count as half, up to 30 as three quarters.
		switch {
		case h.Weekly <= 20*60:
			units += .5
		case h.Weekly <= 30*60:
			units += .75
		default:
			units++
		}
		if h.Weekly >= 18*60 {
			jobs++
		}
	}
	return []Line{
		{"dismissal", 10.25, units}, // more than ten: section 23 (1) KSchG
		{"parttime", 16, heads},     // more than fifteen: section 8 (7) TzBfG, section 15 (7) BEEG
		{"disabled", 20, jobs},      // from twenty jobs of 18 hours: sections 154, 156 and 157 SGB IX
		{"bridge", 46, heads},       // more than 45: section 9a (1) TzBfG
		{"report", 50, all},         // from fifty: section 12 (2) HinSchG, section 22 (1) SGB VII
	}
}

// Near says whether a line is worth a word: just ahead or just crossed. The
// one at fifty needs a person and a place, so it is said from 45 on.
func (l Line) Near() bool {
	ahead := 2.
	if l.Key == "report" {
		ahead = 5
	}
	return l.Count >= l.From-ahead && l.Count < l.From+2
}

// Over says whether it holds already.
func (l Line) Over() bool { return l.Count >= l.From }
