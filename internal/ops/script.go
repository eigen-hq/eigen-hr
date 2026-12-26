package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
)

// script answers in the example, where no model is connected: it knows a few
// sentences, calls the real tools for them and says what they answered.
type script struct{ clock func() civil.Date }

func (h *HR) demoModel(k *app.Kit) http.RoundTripper {
	return &script{clock: func() civil.Date { return civil.On(h.Clock().In(k.Config.Zone)) }}
}

type said struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Calls   []struct {
		Function struct{ Name, Arguments string } `json:"function"`
	} `json:"tool_calls"`
}

func (m said) text() string {
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(m.Content, &parts)
	for _, p := range parts {
		s += p.Text
	}
	return s
}

func (s *script) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct {
		Messages []said `json:"messages"`
		Tools    []struct {
			Function struct{ Name string } `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, err
	}
	delta := map[string]any{}
	call := func(name string, args any) {
		raw, _ := json.Marshal(args)
		delta["tool_calls"] = []any{map[string]any{"index": 0, "id": "call_" + strconv.Itoa(len(in.Messages)), "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)}}}
	}
	system, last := "", in.Messages[len(in.Messages)-1]
	if in.Messages[0].Role == "system" {
		system = in.Messages[0].text()
	}
	de := !strings.Contains(system, "in English")
	switch {
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && strings.HasPrefix(last.text(), "Kinds: "):
		call(ai.Answer, scriptProof(last.text()))
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && strings.Contains(last.text(), "<wish>"):
		call(ai.Answer, scriptFit(last.text()))
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && strings.HasPrefix(last.text(), "<accident>"):
		call(ai.Answer, scriptAccident(last.text()))
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && strings.Contains(last.text(), "<said>"):
		call(ai.Answer, scriptAgreed(last.text()))
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && strings.HasPrefix(last.text(), copyText):
		call(ai.Answer, map[string]any{"text": ""}) // the example has no eyes
	case len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer:
		call(ai.Answer, quotes(last.text()))
	case last.Role == "tool":
		name := ""
		for _, m := range in.Messages {
			for _, c := range m.Calls {
				name = c.Function.Name
			}
		}
		if delta["content"] = s.tell(name, last.text(), de); name == "listHouseRules" {
			delta["content"] = s.house(in.Messages, last.text(), de)
		}
	default:
		ask, _, _ := strings.Cut(last.text(), "\n\n[") // what the program says beside their words
		if name, args := s.hear(strings.ToLower(ask)); name != "" {
			call(name, args)
		} else {
			delta["content"] = words1(map[bool]string{true: "de", false: "en"}[de],
				"Hier läuft das Beispiel, noch ohne KI-Modell. Ein paar Sätze verstehe ich trotzdem: „Ich bin krank“, „Wie viel Urlaub habe ich noch?“, „Am Freitag brauche ich frei“, „Mein Kind ist krank“, „Gestern 8 bis 16:30 gearbeitet“ oder „Wer ist heute weg?“",
				"This is the example, without an AI model yet. A few sentences I understand all the same: “I am sick”, “How much leave do I have?”, “I need Friday off”, “My child is sick”, “Worked 8 to 16:30 yesterday” or “Who is away today?”")
		}
	}
	end := "stop"
	if delta["tool_calls"] != nil {
		end = "tool_calls"
	}
	a, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta}}})
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": end}}})
	return &http.Response{StatusCode: 200, Status: "200 OK", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{"Content-Type": {"text/event-stream"}}, Request: r,
		Body: io.NopCloser(bytes.NewReader([]byte("data: " + string(a) + "\n\ndata: " + string(b) + "\n\ndata: [DONE]\n\n")))}, nil
}

var (
	fromTo  = regexp.MustCompile(`(\d{1,2})(?:[:.](\d{2}))?\s*(?:uhr)?\s*(?:bis|to|-|–)\s*(\d{1,2})(?:[:.](\d{2}))?`)
	weekday = map[string]time.Weekday{"montag": 1, "dienstag": 2, "mittwoch": 3, "donnerstag": 4, "freitag": 5, "samstag": 6, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6}
)

func (s *script) hear(q string) (string, map[string]any) {
	has := func(l ...string) bool {
		for _, x := range l {
			if strings.Contains(q, x) {
				return true
			}
		}
		return false
	}
	today := s.clock()
	if op, args := s.hearFamily(q, has); op != "" {
		return op, args
	}
	if op, args := hearCalendar(today, has); op != "" {
		return op, args
	}
	if has("verbrannt", "geschnitten", "gestürzt", "ausgerutscht", "verletzt", "burnt", "cut my", "i fell", "hurt my") && !has("krank", "sick", "?") {
		return "noteAccident", hearAccident(q, today)
	}
	switch {
	case has("bin ", "melde", " am ", "i'm ") && has("krank", "sick") && !has("wer ", "who "):
		return "saySick", map[string]any{}
	case has("wieder da", "wieder gesund", "am back"):
		return "recovered", map[string]any{}
	case has("wer ist") && has("weg", "da", "krank", "urlaub"), has("who is away", "who is here"):
		return "getToday", map[string]any{}
	case has("wie viel", "wieviel", "how much", "how many") && has("urlaub", "leave", "tage", "days"):
		return "getLeave", map[string]any{}
	case has("bescheinigung", "confirmation"):
		for use, l := range map[string][]string{"home": {"vermieter", "wohnung", "landlord", "flat"}, "bank": {"bank", "kredit", "loan"}, "visa": {"visum", "visa"}, "nursery": {"kita", "nursery"}} {
			if has(l...) {
				return "askForConfirmation", map[string]any{"for": use}
			}
		}
		return "askForConfirmation", map[string]any{"for": "other"}
	case has("darf ich", "wer zahlt", "schlüssel", "may i", "who pays", "my key"):
		return "listHouseRules", map[string]any{}
	}
	if m := fromTo.FindStringSubmatch(q); m != nil && !has("frei", "off") {
		n := func(a, b string) int {
			h, _ := strconv.Atoi(a)
			min, _ := strconv.Atoi(b)
			return h*60 + min
		}
		day := today
		if has("gestern", "yesterday") {
			day = today.Add(-1)
		}
		a, b := n(m[1], m[2]), n(m[3], m[4])
		work := []map[string]int{{"from": a, "to": b}}
		if b-a > 360 {
			work = []map[string]int{{"from": a, "to": a + 240}, {"from": a + 270, "to": b}}
		}
		return "tellDay", map[string]any{"day": day, "work": work}
	}
	if has("frei", "urlaub", "off", "leave") {
		for w, d := range weekday {
			if has(w) {
				day := today.Add(1)
				for day.Weekday() != d {
					day = day.Add(1)
				}
				return "askLeave", map[string]any{"kind": "leave", "first": day}
			}
		}
	}
	return "", nil
}

func (s *script) tell(op, raw string, de bool) string {
	pick := func(a, b string) string { return words1(map[bool]string{true: "de", false: "en"}[de], a, b) }
	var x map[string]any
	_ = json.Unmarshal([]byte(raw), &x)
	if d, ok := x["detail"].(string); ok && x["error"] != nil {
		if de { // a model reads a no in English and says it in its own words
			if x["code"] == "free-anyway" {
				return "Da hast du ohnehin frei, dafür brauchst du keinen Urlaub."
			}
			return "So geht das leider nicht. Auf der Seite selbst steht, woran es liegt."
		}
		return fmt.Sprint(x["error"], " ", d, " ", x["next"])
	}
	when := func(key string) string {
		v, _ := x[key].(string)
		d, err := civil.Parse(v)
		if err != nil || d.IsZero() {
			return ""
		}
		return d.Time().Format(pick("2.1.", "2 Jan"))
	}
	num := func(v any) string {
		f, _ := v.(float64)
		n := strconv.FormatFloat(f, 'f', -1, 64)
		if de {
			n = strings.Replace(n, ".", ",", 1)
		}
		return n
	}
	if t := tellFamily(op, x, pick, when); t != "" {
		return t
	}
	if t := tellCalendar(op, x, pick); t != "" {
		return t
	}
	switch op {
	case "saySick":
		t := pick("Gute Besserung. Du bist krankgemeldet, deine Leitung weiß Bescheid, alle anderen sehen nur, dass du nicht da bist.", "Get well soon. You are down as sick, who leads you knows, everyone else only sees that you are away.")
		if d := when("doctorBy"); d != "" {
			t += pick(" Dauert es länger, brauchst du ab dem "+d+" eine Krankschreibung.", " If it takes longer, you need a doctor's note from "+d+" on.")
		}
		if a, ok := x["accident"].(map[string]any); ok {
			t += fmt.Sprint(" ", a["asks"])
		}
		return t
	case "noteAccident":
		t := pick("Gute Besserung. ", "Get well soon. ") + fmt.Sprintf(pick("[Ist aufgeschrieben](#accident/%s).", "[It is written down](#accident/%s)."), x["id"])
		if l, _ := x["asks"].([]any); len(l) > 0 {
			if a, ok := l[0].(map[string]any); ok {
				t += fmt.Sprint(" ", a["asks"])
			}
		}
		return t
	case "recovered":
		return pick("Schön, dass du wieder da bist.", "Good to have you back.")
	case "getLeave":
		return pick("Du hast in diesem Jahr noch "+num(x["left"])+" Tage. Geplant sind "+num(x["planned"])+", genommen hast du "+num(x["taken"])+".", "You have "+num(x["left"])+" days left this year. "+num(x["planned"])+" are planned, you took "+num(x["taken"])+".")
	case "askLeave":
		if x["state"] == "yes" {
			return pick("Erledigt, am "+when("first")+" hast du frei. Nichts sprach dagegen, deshalb ist es gleich zugesagt.", "Done, you are off on "+when("first")+". Nothing spoke against it, so it is agreed on at once.")
		}
		return pick("Ich habe für den "+when("first")+" gefragt. Es gibt etwas abzuwägen, deshalb entscheidet deine Leitung. Du bekommst eine Mail.", "I asked for "+when("first")+". There is something to weigh, so who leads you decides. You will get a mail.")
	case "askForConfirmation":
		return pick(fmt.Sprintf("Ist geschrieben und liegt zum Bestätigen bereit: [%s](#confirmation/%s). Sobald sie bestätigt ist, findest du sie in deiner Akte.", x["title"], x["id"]), fmt.Sprintf("It is written and waits for a yes: [%s](#confirmation/%s). Once confirmed, you find it in your file.", x["title"], x["id"]))
	case "tellDay":
		m, _ := x["minutes"].(float64)
		return pick(fmt.Sprintf("Eingetragen, %d:%02d Stunden Arbeit. Eine halbe Stunde Pause habe ich angenommen, sag Bescheid, wenn es anders war.", int(m)/60, int(m)%60), fmt.Sprintf("Entered, %d:%02d hours of work. I assumed half an hour of break, tell me if it was different.", int(m)/60, int(m)%60))
	case "getToday":
		l, _ := x["away"].([]any)
		var names []string
		for _, a := range l {
			if m, ok := a.(map[string]any); ok {
				names = append(names, fmt.Sprintf("[%s](#person/%s)", m["name"], m["id"]))
			}
		}
		if len(names) == 0 {
			return pick("Heute sind alle da.", "Everyone is here today.")
		}
		return pick("Heute nicht da: ", "Away today: ") + strings.Join(names, ", ") + "."
	}
	return pick("Erledigt.", "Done.")
}

// house answers with the house rule that shares the most words with the question.
func (s *script) house(l []said, raw string, de bool) string {
	var x struct{ Rules []hr.HouseRule }
	_ = json.Unmarshal([]byte(raw), &x)
	asked := ""
	for _, m := range l {
		if m.Role == "user" {
			asked = strings.ToLower(m.text())
		}
	}
	best, most := hr.HouseRule{}, 0
	for _, r := range x.Rules {
		n := 0
		for _, w := range strings.Fields(strings.ToLower(r.Question)) {
			if w = strings.Trim(w, ".,?!"); len(w) > 4 && strings.Contains(asked, w) {
				n++
			}
		}
		if n > most {
			best, most = r, n
		}
	}
	if most == 0 {
		return words1(map[bool]string{true: "de", false: "en"}[de], "Dazu gibt es noch keine Hausregel. Frag in deiner Akte unter „So machen wir das hier“, dann bekommst du eine Antwort.", "There is no house rule on this yet. Ask in your file under “How we do things here” and you will get an answer.")
	}
	return best.Answer + "\n\n" + words1(map[bool]string{true: "de", false: "en"}[de], "Das hat "+best.By+" so festgelegt.", best.By+" has settled it that way.")
}

// quotes finds for each need the sentence of the letter that shares a word
// with it.
func quotes(q string) map[string]any {
	list, rest, _ := strings.Cut(q, "<letter>")
	letter, _, _ := strings.Cut(rest, "</letter>")
	var needs []map[string]any
	for l := range strings.Lines(list) {
		need, ok := strings.CutPrefix(strings.TrimSpace(l), "- ")
		if !ok {
			continue
		}
		n := map[string]any{"need": need, "has": false}
	find:
		for _, s := range regexp.MustCompile(`[^.!?\n]+`).FindAllString(letter, -1) {
			for w := range strings.FieldsSeq(strings.ToLower(need)) {
				if w = strings.Trim(w, ",.()"); len(w) > 6 && strings.Contains(strings.ToLower(s), w[:6]) {
					n["quote"], n["has"] = strings.TrimSpace(s), true
					break find
				}
			}
		}
		needs = append(needs, n)
	}
	return map[string]any{"needs": needs}
}
