package ops

import (
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// proofs is the bakery three weeks after it said what it does: most is there,
// and what is not shows each step once. Before anyone comes or goes, for they
// get what the others had.
func (x *example) proofs(today civil.Date) {
	rita := x.as("rita", 20)
	did[hr.TradeLook](x)(rita.KeepTrade(hr.TradeIn{Trades: []string{"food", "shop"}}))
	if x.err != nil {
		return
	}
	for i, sub := range []string{"lena", "tom", "ali", "mia", "oskar", "sofia", "paul", "hana", "yusuf", "klara"} { // Ben still owes his
		did[hr.Proof](x)(x.as(sub, 17-i).KeepProof(hr.Proof{Kind: "hygiene", Issued: civil.Must(crewOf(sub).start).Add(-9 - i)}))
	}
	for _, p := range []struct {
		by, sub string
		ago     int
		x       hr.Proof
	}{
		{"rita", "rita", 18, hr.Proof{Kind: "firstaid", Issued: today.Add(-200)}},
		{"oskar", "oskar", 16, hr.Proof{Kind: "firstaid", Issued: today.AddMonths(-24).Add(40)}},
		{"rita", "hana", 15, hr.Proof{Kind: "right", Until: today.Add(47)}},
		{"rita", "yusuf", 15, hr.Proof{Kind: "licence", Issued: today.Add(-15)}},
		{"rita", "carla", 170, hr.Proof{Kind: "licence", Issued: today.AddMonths(-6).Add(6)}},
		{"rita", "lena", 14, hr.Proof{Kind: "training", Title: "Ausbildereignung", Issued: civil.Must("2016-05-20")}},
	} {
		p.x.Person = x.id[p.sub]
		did[hr.Proof](x)(x.as(p.by, p.ago).KeepProof(p.x))
	}
	o := did[hr.Overview](x)(rita.Proofs())
	topic := map[string]string{}
	for _, b := range o.Topics {
		topic[b.Title.DE] = b.ID
	}
	house := did[hr.Draft](x)(rita.Draft("house", ""))
	rules := did[hr.Briefing](x)(x.as("rita", 2).KeepBriefing(hr.Give{Key: "house", Title: house.Title, Words: house.Words}))
	read := func(id string, ago int, subs ...string) {
		for i, sub := range subs {
			did[hr.BriefText](x)(x.as(sub, max(0, ago-i%4)).Say(id, ""))
		}
	}
	for _, name := range []string{"Was wir über dich speichern", "Wenn dich jemand schlecht behandelt", "Sauber arbeiten mit Lebensmitteln"} {
		read(topic[name], 18, "tom", "ali", "mia", "oskar", "lena", "sofia", "paul", "hana", "yusuf", "klara", "ben")
	}
	for _, name := range []string{"Was wir über dich speichern", "Wenn dich jemand schlecht behandelt"} {
		read(topic[name], 18, "carla")
	}
	read(rules.ID, 1, "ali", "mia", "lena", "sofia", "yusuf")
	// Lena talked to the bakehouse yesterday; the shops are still to come.
	safety := topic["Sicher arbeiten"]
	did[hr.Briefing](x)(x.as("lena", 1).Hold(safety, []string{x.id["tom"], x.id["ali"], x.id["mia"], x.id["oskar"]}, civil.Date{}, false))
	read(safety, 0, "ali", "oskar")
	did[hr.BriefText](x)(x.as("mia", 0).Say(safety, "Darf ich die Teigmaschine selbst reinigen, oder macht das nur Oskar?"))
	did[hr.Briefing](x)(x.as("jonas", 4).Hold(safety, []string{x.id["rita"], x.id["lena"], x.id["sofia"], x.id["yusuf"], x.id["carla"]}, civil.Date{}, false))
	read(safety, 3, "rita", "lena", "sofia", "yusuf", "carla")
	for _, c := range []struct {
		sub  string
		have []string
	}{
		{"tom", []string{"Schlüssel Backstube", "Arbeitskleidung"}}, {"ali", []string{"Schlüssel Backstube", "Arbeitskleidung"}}, {"oskar", []string{"Schlüssel Backstube", "Arbeitskleidung"}},
		{"mia", []string{"Schlüssel Backstube", "Arbeitskleidung", "Spritztüllen, eigener Satz"}}, {"paul", []string{"Schlüssel Laden Kreuzberg", "Kassencode", "Schürzen"}}, {"hana", []string{"Kassencode", "Schürzen"}},
		{"klara", []string{"Schlüssel Laden Neukölln", "Kassencode", "Schürzen"}}, {"carla", []string{"Lieferwagen", "Firmenkarte", "Handy"}},
	} {
		did[[]hr.Thing](x)(rita.HandThings(x.id[c.sub], c.have, civil.Must(crewOf(c.sub).start)))
		did[[]hr.Thing](x)(x.as(c.sub, 19).Got(""))
	}
	did[[]hr.Thing](x)(x.as("yusuf", 1).HandThings(x.id["ben"], []string{"Kassencode", "Schürzen"}, civil.Date{}))
}

func crewOf(sub string) staff {
	for _, c := range crew {
		if c.sub == sub {
			return c
		}
	}
	return staff{}
}

var (
	aDay  = regexp.MustCompile(`\d{1,2}\.\d{1,2}\.\d{4}`)
	until = regexp.MustCompile(`(?i)(?:gültig bis|valid until)\D{0,12}(\d{1,2}\.\d{1,2}\.\d{4})`)
	whose = regexp.MustCompile(`(?:Name:|Frau|Herr)\s+(\p{Lu}[\p{L}-]+(?: \p{Lu}[\p{L}-]+)+)`)
)

// scriptProof reads a proof the way the example can, by a few words. On a
// photo it sees nothing, and the person enters the days.
func scriptProof(q string) map[string]any {
	_, words, _ := strings.Cut(q, "<proof>")
	out := map[string]any{"kind": "own"}
	for word, kind := range map[string]string{"Infektionsschutz": "hygiene", "Erste Hilfe": "firstaid", "Aufenthalt": "right"} {
		if strings.Contains(words, word) {
			out["kind"] = kind
		}
	}
	if m := whose.FindStringSubmatch(words); m != nil {
		out["name"] = m[1]
	}
	if m := until.FindStringSubmatch(words); m != nil {
		out["until"], words = m[1], strings.Replace(words, m[0], "", 1)
	}
	if m := aDay.FindAllString(words, -1); m != nil { // the day of birth stands before it
		out["issued"] = m[len(m)-1]
	}
	return out
}

// scriptFit adds the wish to the text, as a point of its own.
func scriptFit(q string) map[string]any {
	part := func(tag string) string {
		_, s, _ := strings.Cut(q, "<"+tag+">")
		s, _, _ = strings.Cut(s, "</"+tag+">")
		return strings.TrimSpace(s)
	}
	return map[string]any{"words": part("text") + "\n\n## Bei uns\n\n- " + part("wish")}
}
