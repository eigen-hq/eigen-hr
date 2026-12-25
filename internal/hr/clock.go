package hr

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-kit/who"
)

// A clock for people without a desk: a page on a tablet, open for good, on
// which a person taps their name and types four digits. It hangs where
// anybody can touch it, so this is what an attacker finds:
//
//   - The link. 192 random bits, kept as a hash and shown once. It gives first
//     names and the way to press, nothing else: no last names, no pictures, not
//     who is in or away. Closing the clock or a new link ends it at once.
//   - Guessing a PIN. A try is counted before it is looked at, so asking many
//     times at once does not help. After five wrong ones the person waits five
//     minutes, after ten an hour, after fifteen the PIN is gone: 15 of 10,000. A
//     clock takes forty wrong tries an hour over all people. The easy PINs, and
//     those made of the birthday, are refused.
//   - Posing as someone who has no PIN yet. The birthday proves them, five
//     tries for good; a colleague may know it. So the person is told on their
//     page, finds their PIN wrong at the clock, and gets a new one from their
//     lead, after which the birthday no longer opens anything.
//   - Taking the tablet. It keeps presses until there is a network, each sealed
//     for the server: who has the tablet reads neither PINs nor hours. It holds
//     the names, and the link, which is closed with one press.
//   - Sending a press again. Every press has its own id and counts once, holds
//     its own time inside the seal, and is refused after two days. An old one
//     does not clear the wrong tries either.
//   - Taking the database. PINs are hashed slowly, with a secret that is not in
//     it; four digits alone would be tried out in minutes.
//   - Pressing for a friend. Who gives their PIN away can do that. The answer is
//     a talk, not a camera (and no fingerprint: Article 9 GDPR).

// Clock is a clock and who uses it.
type Clock struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Team   string     `json:"team,omitempty"` // empty: everyone
	Made   string     `json:"made"`
	Used   string     `json:"used,omitempty"`
	People []ClockPIN `json:"people"`
}

// ClockPIN says how far someone is with their PIN, never what it is.
type ClockPIN struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// State: has (a PIN), birthday (picks one with it), code (needs one from
	// you), code-out (has a code to pick one with), locked (too many wrong tries).
	State string `json:"state"`
}

const clockCols = `c.id, c.name, c.team, c.made, coalesce(x.used, '') FROM clocks c LEFT JOIN x_clocks x ON x.clock = c.id WHERE c.closed = ''`

func scanClock(r scanner) (c Clock, err error) {
	return c, r.Scan(&c.ID, &c.Name, &c.Team, &c.Made, &c.Used)
}

// Clocks lists the open clocks the asker runs.
func (d *Do) Clocks() ([]Clock, error) {
	l, err := list(d, scanClock, `SELECT `+clockCols+` ORDER BY c.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	teams, err := d.clockTeams()
	if err != nil {
		return nil, err
	}
	l = slices.DeleteFunc(l, func(c Clock) bool { return !slices.Contains(teams, c.Team) })
	for i := range l {
		if l[i].People, err = d.clockPeople(l[i]); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// clockTeams are the teams the asker may hang a clock up for: all of them and
// everyone together for who looks after people, else those they lead whole.
func (d *Do) clockTeams() ([]string, error) {
	all, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE start <> '' AND (end = '' OR end >= ?) ORDER BY team`, d.today())
	if err != nil {
		return nil, err
	}
	led, err := d.led()
	if err != nil {
		return nil, err
	}
	out, no := []string{}, map[string]bool{}
	if d.By.HR {
		out = append(out, "")
	}
	for _, p := range all {
		if p.Stage(d.today()) == "here" && p.ID != d.By.ID && !slices.ContainsFunc(led, func(l Person) bool { return l.ID == p.ID }) {
			no[p.Team] = true
		}
	}
	for _, p := range led {
		if p.Team != "" && !no[p.Team] && !slices.Contains(out, p.Team) {
			out = append(out, p.Team)
		}
	}
	slices.Sort(out)
	return out, nil
}

// ClockTeams names the teams for the choice on the page.
func (d *Do) ClockTeams() ([]string, error) { return d.clockTeams() }

func (d *Do) clockPeople(c Clock) ([]ClockPIN, error) {
	return list(d, func(r scanner) (p ClockPIN, err error) {
		var born, pin, code string
		var tries int
		if err = r.Scan(&p.ID, &p.Name, &born, &pin, &code, &tries); err != nil {
			return p, err
		}
		switch {
		case pin != "" && tries < 15:
			p.State = "has"
		case tries >= 5:
			p.State = "locked"
		case code != "":
			p.State = "code-out"
		case born != "":
			p.State = "birthday"
		default:
			p.State = "code"
		}
		return p, nil
	}, `SELECT p.id, p.name, p.born, coalesce(x.pin, ''), CASE WHEN x.code_to >= ?1 THEN x.code ELSE '' END, coalesce(x.tries, 0)
		FROM people p LEFT JOIN x_pins x ON x.person = p.id
		WHERE p.start <> '' AND p.start <= ?1 AND (p.end = '' OR p.end >= ?1) AND (?2 = '' OR p.team = ?2) ORDER BY p.name COLLATE NOCASE`, d.today(), c.Team)
}

func (d *Do) clock1(id string) (Clock, error) {
	l, err := d.Clocks()
	if err != nil {
		return Clock{}, err
	}
	for _, c := range l {
		if c.ID == id {
			return c, nil
		}
	}
	return Clock{}, notFound("Diese Uhr", "This clock")
}

// OpenClock hangs a clock up for a team or for everyone. Its link comes apart
// (ClockLink): it opens the clock for whoever has it.
func (d *Do) OpenClock(name, team string) (Clock, error) {
	teams, err := d.clockTeams()
	if err != nil {
		return Clock{}, err
	}
	if !slices.Contains(teams, team) {
		if d.By.HR {
			return Clock{}, bad("no-team", Text{"Dieses Team gibt es nicht.", "There is no such team."}, Text{"In keiner Akte steht es so.", "No file names it like that."}, Text{"Nimm ein Team aus der Liste, oder alle.", "Pick a team from the list, or everyone."})
		}
		return Clock{}, fault(403, "not-your-team", Text{"Für dieses Team hängst du keine Uhr auf.", "You do not put a clock up for this team."}, Text{"Das macht, wer das ganze Team leitet, oder wer sich um Personal kümmert.", "Who leads the whole team does, or who looks after people."}, Text{"Nimm dein eigenes Team, oder frag die Personalstelle.", "Pick your own team, or ask who looks after people."}, "")
	}
	if name = strings.TrimSpace(name); name == "" {
		name = team
	}
	if name == "" {
		return Clock{}, bad("no-name", Text{"Wie heißt die Uhr?", "What is the clock called?"}, Text{"Der Name steht groß auf dem Tablet.", "The name stands on the tablet."}, Text{"Nenn sie nach dem Ort, zum Beispiel Backstube.", "Name it after the place, such as Bakehouse."})
	}
	id := newID("c")
	if err := d.exec(`INSERT INTO clocks (id, name, team, by, made) VALUES (?, ?, ?, ?, ?)`, id, name, team, d.By.ID, d.stamp()); err != nil {
		return Clock{}, err
	}
	return d.clock1(id)
}

// CloseClock ends a clock: its link opens nothing from then on.
func (d *Do) CloseClock(id string) (Clock, error) {
	c, err := d.clock1(id)
	if err != nil {
		return c, err
	}
	if err := d.exec(`DELETE FROM x_clocks WHERE clock = ?`, id); err != nil {
		return c, err
	}
	return c, d.exec(`UPDATE clocks SET closed = ? WHERE id = ?`, d.stamp(), id)
}

// ClockLink makes the secret of a clock's link. The one before stops.
func (d *Do) ClockLink(id string) (Clock, string, error) {
	c, err := d.clock1(id)
	if err != nil {
		return c, "", err
	}
	b := make([]byte, 24)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return c, "", err
	}
	return c, token, d.exec(`INSERT INTO x_clocks (clock, token, key) VALUES (?, ?, ?) ON CONFLICT (clock) DO UPDATE SET token = excluded.token, key = excluded.key, tries = 0, hour = ''`,
		id, tokenHash(token), x509.MarshalPKCS1PrivateKey(key))
}

// The link has 192 random bits, nobody tries those out: a plain hash does.
func tokenHash(token string) string {
	h := sha256.Sum256([]byte("clock/" + token))
	return base64.RawStdEncoding.EncodeToString(h[:])
}

// Face is someone on a clock, as anybody standing before it sees them.
type Face struct {
	ID    string `json:"id"`
	Name  string `json:"name"` // the first name
	Short string `json:"short"`
	How   string `json:"how"` // what they prove themselves with: pin, birthday, code
}

// ClockPage is all the link opens: the clock's name, the first names on it,
// and the key to seal a press with.
type ClockPage struct {
	Name    string `json:"name"`
	Company string `json:"company"`
	Now     string `json:"now"`
	Zone    string `json:"zone"`
	Key     string `json:"key"` // SPKI, base64
	People  []Face `json:"people"`
	id      string
	key     *rsa.PrivateKey
}

var noClock = fault(404, "no-clock", Text{"Diese Uhr gibt es nicht mehr.", "This clock is closed."},
	Text{"Sie wurde geschlossen, oder ihr Link wurde erneuert.", "It was closed, or it got a new link."}, Text{"Wer sich um Personal kümmert, hängt sie mit einem neuen Link wieder auf.", "Who looks after people puts it up again with a new link."}, "")

// AtClock opens a clock by its link.
func (d *Do) AtClock(token string) (p ClockPage, err error) {
	var raw []byte
	c, ok, err := one(d, func(r scanner) (c Clock, err error) { return c, r.Scan(&c.ID, &c.Name, &c.Team, &raw) },
		`SELECT c.id, c.name, c.team, x.key FROM x_clocks x JOIN clocks c ON c.id = x.clock WHERE x.token = ? AND c.closed = ''`, tokenHash(token))
	if err != nil || !ok {
		if err == nil {
			err = noClock
		}
		return p, err
	}
	s, err := d.Settings()
	if err != nil {
		return p, err
	}
	p = ClockPage{Name: c.Name, Company: s.Company, Now: d.Now.UTC().Format(time.RFC3339Nano), Zone: "Europe/Berlin", People: []Face{}, id: c.ID}
	if d.In != nil {
		p.Zone = d.In.String()
	}
	if p.key, err = x509.ParsePKCS1PrivateKey(raw); err != nil {
		return p, err
	}
	pub, err := x509.MarshalPKIXPublicKey(&p.key.PublicKey)
	if err != nil {
		return p, err
	}
	p.Key = base64.StdEncoding.EncodeToString(pub)
	l, err := d.clockPeople(c)
	names := map[string]int{}
	for _, x := range l {
		names[first(x.Name)]++
	}
	for _, x := range l {
		f, parts := Face{ID: x.ID, Name: first(x.Name), How: "pin"}, strings.Fields(x.Name)
		if len(parts) == 0 {
			continue
		}
		last := string([]rune(parts[len(parts)-1])[:1])
		f.Short = string([]rune(f.Name)[:1])
		if len(parts) > 1 {
			f.Short += last
		}
		if names[f.Name] > 1 { // two of a name
			f.Name += " " + last + "."
		}
		switch x.State {
		case "birthday":
			f.How = "birthday"
		case "code", "code-out", "locked":
			f.How = "code"
		}
		p.People = append(p.People, f)
	}
	return p, err
}

// Tap is what someone did on a clock. It travels sealed: only the server
// reads who, what and the PIN.
type Tap struct {
	ID     string     `json:"i"`
	Person string     `json:"p"`
	PIN    string     `json:"n"`
	Do     string     `json:"d"`           // look, pick, start, break, stop, rest, end, hours
	At     int64      `json:"t"`           // when it was pressed, in seconds
	Proof  string     `json:"c,omitempty"` // pick: day and month of birth, or the code
	Day    civil.Date `json:"y,omitzero"`  // end: the day it is about
	To     int        `json:"e,omitempty"` // end: when it ended; rest: minutes of break; hours: 1 shows them
}

// Unseal opens a press the tablet sealed for this clock.
func (p ClockPage) Unseal(sealed string) (t Tap, err error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err == nil {
		raw, err = rsa.DecryptOAEP(sha256.New(), nil, p.key, raw, nil)
	}
	if err == nil {
		err = json.Unmarshal(raw, &t)
	}
	if err != nil {
		return t, noClock // sealed for a link that is no more
	}
	if len(t.ID) < 16 || len(t.ID) > 64 || !slices.ContainsFunc(p.People, func(f Face) bool { return f.ID == t.Person }) {
		return t, notFound("Diesen Namen", "This name")
	}
	return t, nil
}

// Try counts a try before anybody looks at it, and says what the PIN has to
// match. It runs in a transaction of its own, so a hundred at once are a
// hundred tries.
func (d *Do) Try(p ClockPage, t Tap) (want string, err error) {
	hour := d.Now.UTC().Format("2006-01-02T15")
	if ok, err := d.touched(`UPDATE x_clocks SET tries = CASE hour WHEN ?1 THEN tries + 1 ELSE 1 END, hour = ?1, used = ?2 WHERE clock = ?3 AND NOT (hour = ?1 AND tries >= 40)`, hour, d.stamp(), p.id); err != nil || !ok {
		if err == nil {
			err = fault(429, "clock-rests", Text{"Diese Uhr macht eine Pause.", "This clock takes a break."}, Text{"Hier wurde zu oft eine falsche PIN eingegeben.", "Too many wrong PINs were typed here."}, Text{"Zur nächsten vollen Stunde geht es weiter. Eilt es, sag deiner Leitung Bescheid.", "It goes on at the next full hour. If it cannot wait, tell your lead."}, "")
		}
		return "", err
	}
	type pin struct {
		born, pin, code, until string
		tries                  int
	}
	x, _, err := one(d, func(r scanner) (x pin, err error) { return x, r.Scan(&x.born, &x.pin, &x.code, &x.until, &x.tries) },
		`SELECT p.born, coalesce(x.pin, ''), CASE WHEN x.code_to >= ? THEN x.code ELSE '' END, coalesce(x.until, ''), coalesce(x.tries, 0) FROM people p LEFT JOIN x_pins x ON x.person = p.id WHERE p.id = ?`, d.today(), t.Person)
	if err != nil {
		return "", err
	}
	if x.until > d.stamp() {
		at, _ := time.Parse(time.RFC3339, x.until)
		if d.In != nil {
			at = at.In(d.In)
		}
		return "", fault(429, "wait", Text{"Das waren zu viele falsche Versuche.", "Those were too many wrong tries."}, Text{"So kann niemand deine PIN erraten.", "That way nobody can guess your PIN."}, Text{"Um " + at.Format("15:04") + " Uhr geht es wieder. Hast du sie vergessen, gibt dir deine Leitung einen Code für eine neue.", "It works again at " + at.Format("15:04") + ". If you forgot it, your lead gives you a code for a new one."}, "")
	}
	switch {
	case t.Do == "pick" && x.pin == "" && x.tries < 5 && x.code != "":
		want = x.code
	case t.Do == "pick" && x.pin == "" && x.tries < 5 && x.born != "":
		// The birthday is no secret worth a slow hash: it stands in the file.
		b := civil.Must(x.born)
		want = "born:" + b.Time().Format("0201")
	case t.Do != "pick" && x.pin != "" && x.tries < 15:
		want = x.pin
	case t.Do == "pick" && x.pin != "":
		return "", fault(409, "has-pin", Text{"Du hast schon eine PIN.", "You have a PIN already."}, Text{"Hier wurde schon eine für dich gewählt.", "One was picked for you here."}, Text{"Warst du das nicht oder weißt du sie nicht mehr, gibt dir deine Leitung einen Code für eine neue.", "If that was not you or you forgot it, your lead gives you a code for a new one."}, "")
	default:
		return "", errCode
	}
	tries, until := x.tries+1, ""
	switch {
	case t.Do == "pick": // no waiting: after the fifth it takes a new code
	case tries == 5:
		until = d.Now.Add(5 * time.Minute).UTC().Format(time.RFC3339)
	case tries == 10:
		until = d.Now.Add(time.Hour).UTC().Format(time.RFC3339)
	}
	return want, d.exec(`INSERT INTO x_pins (person, tries, until) VALUES (?, ?, ?) ON CONFLICT (person) DO UPDATE SET tries = excluded.tries, until = excluded.until`, t.Person, tries, until)
}

var errCode = fault(403, "needs-code", Text{"Dafür brauchst du einen Code.", "You need a code for this."}, Text{"Mit ihm wählst du deine PIN.", "With it you pick your PIN."}, Text{"Deine Leitung oder die Personalstelle gibt ihn dir.", "Your lead or who looks after people gives it to you."}, "newClockCode")

// Proves says whether what was typed is right. Slow on purpose, so it is
// called outside a transaction. secret is not in the database.
func (t Tap) Proves(want, secret string) bool {
	if born, ok := strings.CutPrefix(want, "born:"); ok {
		return subtle.ConstantTimeCompare([]byte(born), []byte(t.Proof)) == 1
	}
	typed := t.PIN
	if t.Do == "pick" {
		typed = t.Proof
	}
	salt, _, _ := strings.Cut(want, ".")
	return subtle.ConstantTimeCompare([]byte(want), []byte(pinHash(secret, t.Person, typed, salt))) == 1
}

// pinHash is PBKDF2 with the rounds OWASP names for SHA-256, over the PIN
// mixed with the server's own secret and the person.
func pinHash(secret, person, pin, salt string) string {
	if salt == "" {
		b := make([]byte, 16)
		rand.Read(b)
		salt = base64.RawStdEncoding.EncodeToString(b)
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("pin/" + person + "/" + pin))
	k, err := pbkdf2.Key(sha256.New, string(m.Sum(nil)), []byte(salt), 600_000, 32)
	if err != nil {
		panic(err) // only for a key of no length
	}
	return salt + "." + base64.RawStdEncoding.EncodeToString(k)
}

// Wrong says what is left after a wrong try.
func (d *Do) Wrong(t Tap) error {
	n, _, err := one(d, count, `SELECT tries FROM x_pins WHERE person = ?`, t.Person)
	if err != nil {
		return err
	}
	what := Text{"Die PIN stimmt nicht.", "The PIN is not right."}
	if t.Do == "pick" {
		what = Text{"Das stimmt nicht mit deiner Akte überein.", "That does not match your file."}
	}
	next := Text{"Versuch es noch einmal.", "Try again."}
	switch {
	case n >= 15 || t.Do == "pick" && n >= 5:
		return fault(403, "wrong", what, Text{"Das war der letzte Versuch.", "That was the last try."}, Text{"Deine Leitung gibt dir einen Code, damit wählst du eine neue PIN.", "Your lead gives you a code, with it you pick a new PIN."}, "newClockCode")
	case n%5 == 0:
		next = Text{"Nach so vielen Versuchen musst du kurz warten. Vergessen? Deine Leitung gibt dir einen Code für eine neue.", "After so many tries you have to wait a little. Forgotten? Your lead gives you a code for a new one."}
	case n%5 == 4:
		next = Text{"Ein Versuch geht noch, danach musst du kurz warten.", "One more try, then you have to wait a little."}
	}
	return fault(403, "wrong", what, Text{"Vielleicht hast du dich vertippt.", "Perhaps you mistyped."}, next, "")
}

// live is how old a press may be to be somebody standing there now.
const live = 90 * time.Second

// Right forgets the wrong tries. The PIN was right, also when what was pressed
// then does not fit. A press from before only takes its own try back: who sends
// it may have found it on the tablet, and must not get new tries for it.
func (d *Do) Right(p ClockPage, t Tap) error {
	if err := d.exec(`UPDATE x_clocks SET tries = max(0, tries - 1) WHERE clock = ?`, p.id); err != nil {
		return err
	}
	left := `0`
	if age := d.Now.Sub(time.Unix(t.At, 0)); age > live || age < -live {
		left = `max(0, tries - 1)`
	}
	return d.exec(`UPDATE x_pins SET tries = `+left+`, until = '' WHERE person = ?`, t.Person)
}

// NewClockCode lets someone pick a new PIN: a code of six digits, good for
// three days and once. The PIN before is gone.
func (d *Do) NewClockCode(person, secret string) (string, error) {
	p, err := d.may(person)
	if err != nil {
		return "", err
	}
	if err := d.leftBy(p, d.today(), Text{}, ""); err != nil {
		return "", err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n)
	return code, d.exec(`INSERT INTO x_pins (person, code, code_to) VALUES (?, ?, ?) ON CONFLICT (person) DO UPDATE SET pin = '', code = excluded.code, code_to = excluded.code_to, tries = 0, until = ''`,
		p.ID, pinHash(secret, p.ID, code, ""), d.today().Add(3))
}

// pick keeps the PIN a person chose.
func (d *Do) pick(t Tap, clock, secret string) error {
	p, err := d.person(t.Person)
	if err != nil {
		return err
	}
	if len(t.PIN) != 4 || strings.Trim(t.PIN, "0123456789") != "" {
		return bad("pin", Text{"Eine PIN hat vier Ziffern.", "A PIN has four digits."}, Text{"So geht sie schnell, auch mit Handschuhen.", "That way it is quick, also with gloves."}, Text{"Wähl vier Ziffern.", "Pick four digits."})
	}
	born := p.Born.Time()
	if strings.Contains("0123456789012", t.PIN) || strings.Contains("9876543210987", t.PIN) || strings.Count(t.PIN, t.PIN[:1]) == 4 ||
		!p.Born.IsZero() && slices.Contains([]string{born.Format("0201"), born.Format("0102"), born.Format("2006")}, t.PIN) {
		return bad("easy-pin", Text{"Diese PIN errät jeder zu schnell.", "Anyone guesses this PIN too quickly."}, Text{"Reihen, gleiche Ziffern und dein Geburtstag sind das Erste, was jemand versucht.", "Runs, four of a kind and your birthday are what people try first."}, Text{"Nimm vier andere Ziffern.", "Pick four other digits."})
	}
	if err := d.exec(`INSERT INTO x_pins (person, pin) VALUES (?, ?) ON CONFLICT (person) DO UPDATE SET pin = excluded.pin, code = '', code_to = ''`, p.ID, pinHash(secret, p.ID, t.PIN, "")); err != nil {
		return err
	}
	// If it was someone else, this is how the person learns of it.
	return d.note(Note{Key: "pin-" + p.ID + "-" + d.stamp(), Person: p.ID, About: p.ID, Kind: "pin",
		Words: Text{"An der Uhr " + clock + " wurde eine PIN für dich gewählt. Warst du das nicht, sag deiner Leitung Bescheid", "A PIN was picked for you at the clock " + clock + ". If that was not you, tell your lead"}})
}

// ClockDay is what a person sees after their PIN: their own day, nothing
// about others and nothing about being away.
type ClockDay struct {
	Name  string        `json:"name"`
	State string        `json:"state"` // out, in, break, done
	Work  []law.Stretch `json:"work"`
	Break int           `json:"break"` // minutes named apart, on top of the gaps
	Due   int           `json:"due"`
	// Rest asks for a break the law wants at this length and nobody pressed.
	Rest int `json:"rest,omitempty"`
	// Before is a day behind that nobody ended or said yes to.
	Before *ClockBefore `json:"before,omitempty"`
	Hours  *int         `json:"hours,omitempty"` // the balance, if they want it here
}

// ClockBefore is a day of the clock that is still open.
type ClockBefore struct {
	Day    civil.Date    `json:"day"`
	Work   []law.Stretch `json:"work"` // with the end they most likely had
	Break  int           `json:"break"`
	Forgot bool          `json:"forgot"` // nobody ended it
}

// Press does what someone pressed, after their PIN was right. d is theirs:
// they act for themself and no one else, whoever they are elsewhere.
func (d *Do) Press(p ClockPage, t Tap, secret string) (out ClockDay, kept bool, err error) {
	now := d.Now
	at := time.Unix(t.At, 0).UTC()
	late := now.Sub(at)
	switch {
	case late < -2*time.Minute:
		return out, false, fault(409, "ahead", Text{"Die Uhr dieses Geräts geht vor.", "This device's clock is fast."}, Text{"Der Druck käme aus der Zukunft.", "The press would be from the future."}, Text{"Stell die Uhrzeit des Geräts richtig und drück noch einmal.", "Set the device's time right and press again."}, "")
	case late > live && (t.Do == "look" || t.Do == "pick" || t.Do == "hours"):
		return out, false, fault(409, "stale", Text{"Das hat zu lange gedauert.", "That took too long."}, Text{"Vielleicht war das Netz kurz weg.", "Perhaps the network was gone."}, Text{"Tipp noch einmal auf deinen Namen.", "Tap your name again."}, "")
	case late > 48*time.Hour:
		return out, false, fault(409, "too-old", Text{"Dieser Druck kam zu spät an.", "This press came in too late."}, Text{"Er ist älter als zwei Tage.", "It is more than two days old."}, Text{"Sag deiner Leitung, wie der Tag war, sie trägt ihn ein.", "Tell your lead how the day was, they enter it."}, "tellDay")
	case late > live:
		kept = true
		d.Now = at // it was pressed then, and counts from then
	}
	defer func() { d.Now = now }()
	switch t.Do {
	case "look":
	case "pick":
		err = d.pick(t, p.Name, secret)
	case "hours":
		err = d.exec(`UPDATE x_pins SET hours = ? WHERE person = ?`, t.To == 1, t.Person)
	default:
		err = d.stamped(t, kept, now)
	}
	if err != nil {
		return out, kept, err
	}
	d.Now = now
	out, err = d.clockDay()
	return out, kept, err
}

// stamped records a press on the day, once and in its order.
func (d *Do) stamped(t Tap, kept bool, now time.Time) error {
	last, _, err := one(d, text, `SELECT coalesce(max(at), '') FROM x_presses WHERE person = ?`, t.Person)
	if err != nil {
		return err
	}
	if fresh, err := d.touched(`INSERT INTO x_presses (id, person, at) VALUES (?, ?, ?) ON CONFLICT (id) DO NOTHING`, t.ID, t.Person, d.stamp()); err != nil || !fresh {
		return err // the same press again changes nothing
	}
	x, _, err := d.onClock()
	if err != nil {
		return err
	}
	if kept && (last > d.stamp() || x.Confirmed > d.stamp()) {
		return fault(409, "out-of-order", Text{"Dieser Druck passt nicht mehr.", "This press no longer fits."}, Text{"Für die Zeit danach steht schon etwas.", "There is something for the time after it already."}, Text{"Stimmt der Tag so nicht, sag deiner Leitung, wie er war. Sie trägt ihn ein.", "If the day is not right as it is, tell your lead how it was. They enter it."}, "tellDay")
	}
	switch t.Do {
	case "start":
		_, err = d.StartWork()
	case "break":
		_, err = d.StopWork()
	case "stop":
		// A day pressed from its beginning to its end, with the PIN only this
		// person knows, is their own word: it counts without a second yes. The
		// day keeps open where something is missing: the break the law asks for,
		// or the end.
		if x.State == "running" || len(x.Work) == 0 { // with nothing to stop it says so
			if x, err = d.StopWork(); err != nil {
				return err
			}
		}
		if n, err := d.needsRest(x); err != nil || n > 0 {
			return err
		}
		err = d.told(x)
	case "rest":
		x.Break += min(max(t.To, 0), 240)
		if len(x.Work) == 0 || x.State == "running" {
			return fault(409, "not-ended", Text{"Der Tag ist noch nicht zu Ende.", "The day has not ended yet."}, Text{"Nach der Pause frage ich erst am Schluss.", "I only ask about the break at the end."}, Text{"Drück zuerst auf Feierabend.", "Press that you are done first."}, "")
		}
		err = d.told(x)
	case "end":
		var b *ClockBefore
		if b, err = d.clockBefore(); err != nil || b == nil || b.Day != t.Day {
			return err // somebody has seen to that day meanwhile
		}
		b.Work[len(b.Work)-1].To = max(t.To, b.Work[len(b.Work)-1].From+1)
		err = d.told(Day{Person: t.Person, Day: b.Day, Work: b.Work, Break: b.Break})
	default:
		err = bad("press", Text{"Diesen Knopf kenne ich nicht.", "I do not know this button."}, Text{"Die Seite ist wohl älter als die App.", "The page is probably older than the app."}, Text{"Lade sie neu.", "Load it again."})
	}
	return err
}

// told says for the person that a day was as the clock has it.
func (d *Do) told(x Day) error {
	_, err := d.TellDay(Tell{Day: x.Day, Work: x.Work, Break: x.Break, Note: x.Note})
	return err
}

// needsRest is the break a day still lacks by law (section 4 ArbZG), so the
// clock asks for it. It never takes one off by itself: who worked through is
// paid for it.
func (d *Do) needsRest(x Day) (int, error) {
	p, err := d.person(x.Person)
	if err != nil {
		return 0, err
	}
	c, err := d.calendar(p)
	w := law.Worked{Day: x.Day, Work: x.Work, Breaks: x.Break}
	return max(0, law.NeedBreak(w.Minutes(), c.job.MinorOn(x.Day))-w.Rested()), err
}

// onClock is the day a press belongs to, and the balance: today, or yesterday
// while a night goes on and for four hours after it.
func (d *Do) onClock() (Day, int, error) {
	s, err := d.Days("me", civil.Span{From: d.today().Add(-1), To: d.today()}, nil)
	if err != nil {
		return Day{}, 0, err
	}
	y, x := s.Days[0], s.Days[1]
	if n := len(y.Work); n > 0 && len(x.Work) == 0 && (y.State == "running" || y.Work[n-1].To > 1440 && 1440+d.minute()-y.Work[n-1].To < 240) {
		return y, s.Balance, nil
	}
	return x, s.Balance, nil
}

func (d *Do) clockDay() (ClockDay, error) {
	x, balance, err := d.onClock()
	if err != nil {
		return ClockDay{}, err
	}
	out := ClockDay{Name: first(d.By.Name), State: "out", Work: x.Work, Break: x.Break, Due: x.Due}
	switch {
	case x.State == "running":
		out.State = "in"
	case x.Confirmed != "" && len(x.Work) > 0:
		out.State = "done"
	case len(x.Work) > 0:
		out.State = "break"
		if out.Rest, err = d.needsRest(x); err != nil {
			return out, err
		}
	}
	if out.Before, err = d.clockBefore(); err != nil {
		return out, err
	}
	if out.Before != nil && out.Before.Day == x.Day { // the night just asked about
		out.Before = nil
	}
	show, _, err := one(d, count, `SELECT hours FROM x_pins WHERE person = ?`, x.Person)
	if show > 0 {
		out.Hours = &balance
	}
	return out, err
}

// clockBefore is the last day behind the person that a clock began and
// nobody ended or said yes to, if it is from the last week.
func (d *Do) clockBefore() (*ClockBefore, error) {
	s, err := d.Days("me", civil.Span{From: d.today().Add(-7), To: d.today().Add(-1)}, nil)
	if err != nil {
		return nil, err
	}
	for _, x := range slices.Backward(s.Days) {
		if x.State == "open" && len(x.Work) > 0 && x.Proposed != nil {
			return &ClockBefore{Day: x.Day, Work: x.Proposed.Work, Break: x.Proposed.Break, Forgot: x.Running}, nil
		}
	}
	return nil, nil
}

// AsPerson is someone as the log names them.
func (d *Do) AsPerson(id string) (who.Person, error) {
	p, err := d.person(id)
	return who.Person{Sub: p.Sub, Name: p.Name, Username: p.Username}, err
}

// forgetClock lets go what a clock only needs for days: which presses it has
// seen, and the PINs of who left, once a press kept without a network is too
// old to count.
func (d *Do) forgetClock() error {
	if err := d.exec(`DELETE FROM x_presses WHERE at < ?`, d.Now.Add(-72*time.Hour).UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return d.exec(`DELETE FROM x_pins WHERE person IN (SELECT id FROM people WHERE end <> '' AND end < ?)`, d.today().Add(-3))
}

// waitPINs tells leads who cannot get on at a clock any more.
func (d *Do) waitPINs() ([]Wait, error) {
	out := []Wait{}
	if d.By.ID == "" {
		return out, nil
	}
	l, err := list(d, scanPerson, `SELECT `+personCols+` FROM people WHERE (lead = ? OR ?) AND id IN (SELECT person FROM x_pins WHERE tries >= 15 OR pin = '' AND tries >= 5) ORDER BY name COLLATE NOCASE`, d.By.ID, d.By.HR)
	for _, p := range l {
		n := first(p.Name)
		out = append(out, Wait{ID: "pin-" + p.ID, Kind: "pin", Urgent: true, Person: p.ID, Name: p.Name, Title: Text{n + " kommt an der Uhr nicht weiter", n + " is stuck at the clock"},
			Why: Text{"Es gab zu viele falsche Versuche. Mit einem Code von dir wählt " + n + " eine neue PIN. Bis dahin fehlen die Zeiten.", "There were too many wrong tries. With a code from you " + n + " picks a new PIN. Until then the hours are missing."},
			Do:  &Act{Label: Text{"Code holen", "Get a code"}, Page: "/settings?code=" + p.ID}, Page: "/settings"})
	}
	return out, err
}
