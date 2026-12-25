package ops

import (
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
)

type found struct {
	Results []hr.Hit `json:"results"`
}

// search is one way to everything here by its name: for the line on the page, for assistants, and for the one
// search the platform has over all apps (mcp.search in cell.yaml).
func (h *HR) search() {
	type words struct {
		Query string `json:"query" jsonschema:"a name, a few words, or the whole question"`
	}
	add(h, op.Op{Name: "search", Kind: op.Read, Title: t("Gesucht", "Searched"), Does: t("Suchen", "Search"),
		About: "Finds people, applications, jobs, papers, projects and how things are done here (kind rule, its answer in text) by a name, a few words or a whole question, each only where the person asking sees it. Papers are found by their title, then those written here by their words too, with the line in text; what stands in an uploaded file is not searched. Every hit has its id for the other tools, and the page that shows it."},
		func(d *hr.Do, in words) (found, error) {
			l, err := d.Search(in.Query)
			for i := range l {
				l[i].URL = strings.TrimRight(h.k.Config.URL, "/") + "/to/" + ref(l[i].Kind, l[i].ID)
			}
			return found{l}, err
		})
}
