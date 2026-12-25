// Package dayplan proposes what a day looked like, so nobody fills in a form:
// the hours from how this person usually works, the projects from their
// calendar and from what they booked lately. A rule, no model. It is only a
// proposal: working time counts once the person says that is how it was.
package dayplan

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Past is a day the person confirmed.
type Past struct {
	Day   civil.Date
	Work  []law.Stretch
	Break int
	Lines []Line
}

// Event is something in the person's calendar, in minutes from midnight.
type Event struct {
	Title    string
	From, To int
}

// Project is one time can be booked on.
type Project struct {
	ID       string
	Name     string
	Customer string
	Number   string
}

// Line is time on a project. An empty project is work on none.
type Line struct {
	Project string `json:"project"`
	Minutes int    `json:"minutes"`
	Note    string `json:"note"`
	// From says where the line comes from: calendar, lately, or empty for
	// what the person wrote.
	From string `json:"from,omitempty"`
}

// Plan is a proposed day.
type Plan struct {
	Work  []law.Stretch `json:"work"`
	Break int           `json:"break"`
	Lines []Line        `json:"lines"`
	// Usual says that the hours come from earlier weeks and not only from the
	// contract.
	Usual bool `json:"usual"`
}

const quarter = 15

func round(n int) int { return (n + quarter/2) / quarter * quarter }

func median(v []int) int {
	sort.Ints(v)
	return v[len(v)/2]
}

// Propose says how the day most likely was. due are the minutes the contract
// expects; past is newest first.
func Propose(day civil.Date, due int, minor bool, past []Past, events []Event, projects []Project) Plan {
	if due == 0 && len(events) == 0 {
		return Plan{}
	}
	var p Plan
	p.Work, p.Usual = hours(day, due, minor, past, events)
	total := law.Worked{Work: p.Work, Breaks: p.Break}.Minutes()
	p.Lines = split(total, past, events, projects)
	return p
}

// hours takes the usual begin and break of this weekday (or of any day, with
// fewer than two), works what the contract expects from there, and stretches
// to a meeting that lies outside.
func hours(day civil.Date, due int, minor bool, past []Past, events []Event) ([]law.Stretch, bool) {
	var begin, lunch, pause []int
	take := func(same bool) {
		for _, d := range past {
			if len(d.Work) == 0 || day.Sub(d.Day) > 60 || same && d.Day.Weekday() != day.Weekday() {
				continue
			}
			begin = append(begin, d.Work[0].From)
			if len(d.Work) > 1 {
				lunch = append(lunch, d.Work[0].To)
				pause = append(pause, d.Work[1].From-d.Work[0].To)
			}
		}
	}
	if take(true); len(begin) < 2 {
		begin, lunch, pause = nil, nil, nil
		take(false)
	}
	start, noon, rest, usual := 9*60, 12*60+30, 0, len(begin) > 0
	if usual {
		start = median(begin)
	}
	if len(lunch) > 0 {
		noon, rest = median(lunch), median(pause)
	}
	first, last := start, 0
	for _, e := range events {
		first, last = min(first, e.From), max(last, e.To)
	}
	start = first / quarter * quarter
	rest = max(rest, law.NeedBreak(due, minor))
	if rest == 0 {
		return []law.Stretch{{From: start, To: max(start+due, last)}}, usual
	}
	// The break moves out of the way of a meeting, by a quarter of an hour at a
	// time and at most two hours.
	busy := func(at int) bool {
		for _, e := range events {
			if at < e.To && at+rest > e.From {
				return true
			}
		}
		return false
	}
	for _, move := range []int{0, 15, -15, 30, -30, 45, -45, 60, -60, 75, 90, 105, 120} {
		if !busy(noon + move) {
			noon += move
			break
		}
	}
	noon = min(max(noon, start+quarter), start+max(due, last-start)-quarter)
	return []law.Stretch{{From: start, To: noon}, {From: noon + rest, To: max(start+due+rest, last)}}, usual
}

// split puts the calendar's meetings on their projects and spreads the rest
// as the person booked lately.
func split(total int, past []Past, events []Event, projects []Project) (out []Line) {
	left := total
	add := func(l Line) {
		for i := range out {
			if out[i].Project == l.Project && out[i].From == l.From {
				out[i].Minutes += l.Minutes
				if l.Note != "" && !strings.Contains(out[i].Note, l.Note) {
					out[i].Note = strings.Trim(out[i].Note+", "+l.Note, ", ")
				}
				return
			}
		}
		out = append(out, l)
	}
	for _, e := range events {
		id := match(e.Title, projects)
		if id == "" {
			continue
		}
		if n := min(left, round(e.To-e.From)); n > 0 {
			add(Line{Project: id, Minutes: n, Note: e.Title, From: "calendar"})
			left -= n
		}
	}
	if left <= 0 {
		return out
	}
	// The last five confirmed days say what else is going on.
	share, sum := map[string]int{}, 0
	for i, n := 0, 0; i < len(past) && n < 5; i++ {
		if len(past[i].Lines) == 0 {
			continue
		}
		n++
		for _, l := range past[i].Lines {
			if l.Project != "" && !slices.ContainsFunc(projects, func(p Project) bool { return p.ID == l.Project }) {
				continue // closed since
			}
			share[l.Project] += l.Minutes
			sum += l.Minutes
		}
	}
	if sum == 0 {
		return out
	}
	ids := make([]string, 0, len(share))
	for id := range share {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, k int) bool {
		if share[ids[i]] != share[ids[k]] {
			return share[ids[i]] > share[ids[k]]
		}
		return ids[i] < ids[k]
	})
	rest := left
	for _, id := range ids[:min(3, len(ids))] {
		if n := min(rest, round(left*share[id]/sum)); n >= 2*quarter {
			add(Line{Project: id, Minutes: n, From: "lately"})
			rest -= n
		}
	}
	// Rounding leaves a little over: the largest share takes it.
	if rest > 0 && rest < 2*quarter {
		for i := range out {
			if out[i].From == "lately" {
				out[i].Minutes += rest
				break
			}
		}
	}
	return out
}

// match finds the one project a calendar title speaks of: by its number, its
// name or its customer. Two that fit equally well are none.
func match(title string, projects []Project) string {
	words := tokens(title)
	best, id, tie := 0, "", false
	for _, p := range projects {
		score := 0
		if p.Number != "" && slices.Contains(words, strings.ToLower(p.Number)) {
			score += 10
		}
		score += 3*hits(words, tokens(p.Name)) + 2*hits(words, tokens(p.Customer))
		switch {
		case score > best:
			best, id, tie = score, p.ID, false
		case score == best && score > 0:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return id
}

// small are words that say nothing about a project.
var small = map[string]bool{"gmbh": true, "und": true, "the": true, "and": true, "mit": true, "with": true, "der": true, "die": true, "das": true,
	"projekt": true, "project": true, "termin": true, "meeting": true, "call": true, "für": true, "von": true, "neue": true, "neuer": true, "new": true, "team": true}

func hits(have, want []string) (n int) {
	for _, w := range want {
		if len([]rune(w)) >= 3 && !small[w] && slices.Contains(have, w) {
			n++
		}
	}
	return n
}

func tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' })
}

// End is when this person usually goes, on this weekday or, with fewer than
// two of them, on any day. Zero: they never went later than after.
func End(day civil.Date, after int, past []Past) int {
	for _, same := range []bool{true, false} {
		var ends []int
		for _, d := range past {
			if n := len(d.Work); n > 0 && day.Sub(d.Day) <= 60 && (!same || d.Day.Weekday() == day.Weekday()) && d.Work[n-1].To > after {
				ends = append(ends, d.Work[n-1].To)
			}
		}
		if len(ends) > 1 || !same && len(ends) > 0 {
			return median(ends)
		}
	}
	return 0
}
