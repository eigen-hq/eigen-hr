package shiftplan

import (
	"cmp"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Need is a kind of shift and how many people it takes on each weekday.
type Need struct {
	From  int
	To    int
	Break int
	Skill string
	Week  [7]int // from Sunday
}

// Told is how someone worked on one day.
type Told struct {
	Person string
	Title  string // empty for who leads: their title says nothing about the shift
	Day    civil.Date
	From   int
	To     int
	Break  int
}

func near(a, b, by int) bool { return max(a-b, b-a) <= by }

func half(n int) int { return (n + 15) / 30 * 30 }

// Learn reads from the days people told what a team needs: which shifts there
// are, and how many people usually stood there on each weekday. A shift asks
// for a trade only where one trade always worked it and others in the team
// have another.
func Learn(told []Told) []Need {
	type key struct{ from, to int }
	count := map[key]int{}
	weeks := map[civil.Date]bool{} // days somebody worked at all
	for _, t := range told {
		count[key{half(t.From), half(t.To)}]++
		weeks[t.Day] = true
	}
	keys := []key{}
	for k := range count {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	// What begins and ends about the same is the same shift; the most usual
	// times name it.
	kinds := []key{}
	kind := func(from, to int) int {
		return slices.IndexFunc(kinds, func(k key) bool { return near(k.from, from, 45) && near(k.to, to, 60) })
	}
	for _, k := range keys {
		if kind(k.from, k.to) < 0 {
			kinds = append(kinds, k)
		}
	}
	trades := map[string]bool{}
	in := make([][]Told, len(kinds))
	for _, t := range told {
		i := kind(half(t.From), half(t.To))
		in[i] = append(in[i], t)
		if t.Title != "" {
			trades[Trade(t.Title)] = true
		}
	}
	out := []Need{}
	for i, k := range kinds {
		n := Need{From: k.from, To: k.to}
		breaks, on := []int{}, map[civil.Date]int{}
		skill, one := "", true
		for _, t := range in[i] {
			breaks = append(breaks, t.Break)
			on[t.Day]++
			if t.Title == "" || skill != "" && Trade(skill) != Trade(t.Title) {
				one = false
			}
			skill = t.Title
		}
		slices.Sort(breaks)
		n.Break = max((breaks[len(breaks)/2]+7)/15*15, law.BreakFor(k.to-k.from, false))
		if one && len(trades) > 1 {
			n.Skill = skill
		}
		any := false
		for wd := range 7 {
			per := []int{}
			for day := range weeks {
				if int(day.Weekday()) == wd {
					per = append(per, on[day])
				}
			}
			if len(per) == 0 {
				continue
			}
			slices.Sort(per)
			n.Week[wd] = per[len(per)/2]
			any = any || n.Week[wd] > 0
		}
		if any {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b Need) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	return out
}
