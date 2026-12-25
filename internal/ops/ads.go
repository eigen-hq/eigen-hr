package ops

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
)

// ads is what helps a job to be found and to be fair, beside writing it.
func (h *HR) ads() {
	type like struct {
		Title string `json:"title"`
		Team  string `json:"team,omitempty"`
		Hours string `json:"hours,omitempty" jsonschema:"such as 30 to 40 hours: then it is by the month, otherwise by the hour"`
	}
	type offer struct {
		*hr.PayRange
		Words hr.Text `json:"words,omitzero"`
	}
	add(h, op.Op{Name: "recommendPay", Kind: op.Read, Rare: true, Title: t("Spanne für eine Stelle", "Range for a job"),
		About: "The pay to offer for a job, as a range: around what those with the same work earn here today, rounded so it gives nobody's pay away, and never below the minimum wage. Empty if nobody does such work here. Only for who looks after people. Applicants have to learn the pay before the first talk, so put the range in the ad."},
		func(d *hr.Do, in like) (offer, error) {
			p, err := d.OfferPay(hr.Job{Title: in.Title, Team: in.Team, Hours: in.Hours})
			if err != nil || p == nil {
				return offer{}, err
			}
			return offer{p, p.Words()}, nil
		})
	add(h, op.Op{Name: "getJobText", Kind: op.Read, Rare: true, Title: t("Anzeige zum Kopieren", "Ad to copy"),
		About: "A job's ad as plain text with the address, hours, pay and the link to apply, ready to paste into the employment agency's form and other job boards."},
		func(d *hr.Do, in byID) (out struct {
			Text string `json:"text"`
		}, err error) {
			out.Text, err = d.JobText(in.ID, h.url("/join/"))
			return out, err
		})
}

// posting is an open job in the words search engines know (schema.org/JobPosting), so it is found
// without a job board.
func (h *HR) posting(company string, j hr.PublicJob) map[string]any {
	var all strings.Builder // the whole ad: what stands on the page has to stand here too
	all.WriteString(j.Words)
	if len(j.Needs) > 0 {
		all.WriteString("\n\n## " + words1(tongue(j.Words, "de"), "Das solltest du mitbringen", "What you should bring") + "\n")
		for _, n := range j.Needs {
			all.WriteString("\n- " + n)
		}
	}
	for _, x := range []string{j.Hours, j.Pay} {
		if x != "" {
			all.WriteString("\n\n" + x)
		}
	}
	out := map[string]any{"@context": "https://schema.org", "@type": "JobPosting", "title": j.Title, "description": string(rich(all.String())), "datePosted": j.Opened, "directApply": true, "url": h.url("/join/" + j.Slug),
		"identifier": map[string]any{"@type": "PropertyValue", "name": company, "value": j.Slug}, "hiringOrganization": map[string]any{"@type": "Organization", "name": company, "sameAs": h.url("/join")}}
	if j.Postcode != "" {
		out["jobLocation"] = map[string]any{"@type": "Place", "address": map[string]any{"@type": "PostalAddress", "streetAddress": j.Street, "postalCode": j.Postcode, "addressLocality": j.Town, "addressCountry": "DE"}}
	}
	if len(j.Employment) > 0 {
		out["employmentType"] = j.Employment
	}
	if j.Hours != "" {
		out["workHours"] = j.Hours
	}
	switch {
	case j.Start.After(civil.On(h.Clock().In(h.k.Config.Zone))):
		out["jobStartDate"] = j.Start
	case !j.Start.IsZero():
		out["jobImmediateStart"] = true
	}
	if j.Seats > 1 {
		out["totalJobOpenings"] = j.Seats
	}
	if j.From > 0 {
		v := map[string]any{"@type": "QuantitativeValue", "unitText": strings.ToUpper(j.Per)}
		if from, to := float64(j.From)/100, float64(j.To)/100; j.To > j.From {
			v["minValue"], v["maxValue"] = from, to
		} else {
			v["value"] = from
		}
		out["baseSalary"] = map[string]any{"@type": "MonetaryAmount", "currency": "EUR", "value": v}
	}
	if !j.Until.IsZero() {
		out["validThrough"] = lastMinute(j.Until, h.k.Config.Zone)
	}
	return out
}

func lastMinute(d civil.Date, in *time.Location) string {
	t := d.Time()
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, in).Format(time.RFC3339)
}

// robots leads search engines to the jobs and away from everything else.
func (h *HR) robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("User-agent: *\nAllow: /join\nDisallow: /\nSitemap: " + h.url("/join/sitemap.xml") + "\n"))
}

func (h *HR) sitemap(w http.ResponseWriter, r *http.Request) {
	l, err := Look(r.Context(), h, func(d *hr.Do) ([]hr.PublicJob, error) { return d.PublicJobs() })
	if err != nil {
		h.k.Fail(w, r, err)
		return
	}
	type page struct {
		Loc     string `xml:"loc"`
		Lastmod string `xml:"lastmod,omitempty"`
	}
	out := struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URL     []page   `xml:"url"`
	}{URL: []page{{Loc: h.url("/join")}}}
	for _, j := range l {
		out.URL = append(out.URL, page{h.url("/join/" + j.Slug), j.Opened})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(out)
}
