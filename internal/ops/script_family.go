package ops

import (
	"regexp"
	"strconv"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// The sentences of the example around a child, a relative and other hours.

var (
	dated  = regexp.MustCompile(`(\d{1,2})\.\s?(\d{1,2})\.\s?(\d{4})?`)
	weekly = regexp.MustCompile(`(\d{1,2}) ?(?:stunden|hours)`)
	months = regexp.MustCompile(`(jan|feb|mär|mar|apr|mai|may|jun|jul|aug|sep|okt|oct|nov|dez|dec)[a-zä]*`)
	number = map[string]time.Month{"jan": 1, "feb": 2, "mär": 3, "mar": 3, "apr": 4, "mai": 5, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "dez": 12, "dec": 12}
)

func (s *script) hearFamily(q string, has func(...string) bool) (string, map[string]any) {
	today, child := s.clock(), has("kind", "tochter", "sohn", "baby", "child", "daughter", "son ")
	switch {
	case child && has("verloren", "lost", "fehlgeburt") || has("miscarriage"):
		return "childLost", map[string]any{}
	case child && has("krank", "sick"):
		return "sickChild", map[string]any{}
	case child && has("ist da", "geboren", "is here", "was born"):
		return "childBorn", map[string]any{}
	case has("schwanger", "pregnant") || child && has("bekomme", "erwarte", "expecting", "having a"):
		in := map[string]any{"role": "mother"}
		if has("wir ", "we ", "frau", "wife", "partnerin", "partner is") {
			in["role"] = "parent"
		}
		if m := dated.FindStringSubmatch(q); m != nil {
			day, _ := strconv.Atoi(m[1])
			month, _ := strconv.Atoi(m[2])
			year, _ := strconv.Atoi(m[3])
			due := civil.Of(max(year, today.Year()), time.Month(month), day)
			if due.Before(today) && year == 0 {
				due = civil.Of(today.Year()+1, time.Month(month), day)
			}
			in["due"] = due
		}
		return "tellChild", in
	case has("pflege", "mutter", "vater", "mother", "father") && has("kümmern", "pflege", "care", "look after"):
		return "careForRelative", map[string]any{}
	}
	if m := weekly.FindStringSubmatch(q); m != nil && has("möchte", "würde", "will", "like", "want") {
		n, _ := strconv.Atoi(m[1])
		since := today.AddMonths(4).MonthEnd().Add(1)
		if at := months.FindStringSubmatch(q); at != nil {
			if since = civil.Of(today.Year(), number[at[1]], 1); since.Before(today) {
				since = civil.Of(today.Year()+1, number[at[1]], 1)
			}
		}
		in := map[string]any{"since": since, "hours": n}
		for w, d := range weekday {
			if has(w+"s frei", w+"s off", w+" off", w+" frei") && d <= 5 {
				in["week"] = without(n*60, int(d))
			}
		}
		return "askHours", in
	}
	return "", nil
}

// without spreads the minutes of a week over Monday to Friday but one.
func without(minutes, off int) law.Pattern {
	p := law.Even(minutes*5/4, 5)
	p[off] = 0
	return p
}

func tellFamily(op string, x map[string]any, pick func(a, b string) string, when func(string) string) string {
	switch op {
	case "tellChild":
		t := pick("Herzlichen Glückwunsch, das ist eine schöne Nachricht.", "Congratulations, that is lovely news.")
		if r, ok := x["rests"].(map[string]any); ok {
			from, _ := r["from"].(string)
			if d, err := civil.Parse(from); err == nil {
				t += pick(" Ab dem "+d.Time().Format("2.1.")+" bist du im Mutterschutz, mit vollem Gehalt.", " From "+d.Time().Format("2 Jan")+" on you are protected and at home, with full pay.")
			}
		}
		return t + pick(" Wer sich hier um Personal kümmert, weiß es jetzt, sonst niemand. Soll deine Leitung es auch wissen? Du musst nicht.", " Who looks after people here knows now, nobody else. Should who leads you know too? You do not have to say so.")
	case "childBorn":
		return pick("Willkommen auf der Welt. Alles Liebe für euch, um die Daten kümmere ich mich.", "Welcome to the world. All the best to you, I see to the dates.")
	case "childLost":
		t := pick("Es tut mir sehr leid. Du musst jetzt nichts tun.", "I am so sorry. There is nothing you need to do now.")
		if d := when("rest"); d != "" {
			t += pick(" Bis zum "+d+" bist du zu Hause, alles ist geregelt.", " You are at home until "+d+", everything is taken care of.")
		}
		return t
	case "sickChild":
		t := pick("Gute Besserung an dein Kind. Bleib bei ihm, deine Leitung weiß, dass du nicht da bist, und nicht warum.", "I hope your child gets well soon. Stay with it, who leads you knows that you are away, and not why.")
		if d := when("paidTo"); d != "" && d == when("last") {
			t += pick(" Dein Gehalt läuft weiter.", " Your pay goes on.")
		} else if d != "" {
			t += pick(" Bis zum "+d+" läuft dein Gehalt weiter.", " Your pay goes on until "+d+".")
		}
		return t
	case "careForRelative":
		return pick("Geh und kümmere dich. Du hast frei, und deine Leitung weiß, dass du nicht da bist.", "Go and look after them. You are off, and who leads you knows that you are away.")
	case "askHours":
		return pick("Ich habe gefragt. Bis zum "+when("answerBy")+" bekommst du eine Antwort, und wenn es nicht geht, einen Grund.", "I asked. You get an answer by "+when("answerBy")+", and a reason if it does not work.")
	}
	return ""
}
