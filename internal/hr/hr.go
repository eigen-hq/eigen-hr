// Package hr is what Eigen HR knows and does: people and their terms, time
// off, working time, papers, applicants, coming and going. Every function
// takes who asks and checks what they may see. What the law says is in
// package law; nothing here calls a model.
package hr

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	kf "github.com/eigen-hq/eigen-kit/fault"
)

// Migrations are the tables, in the order they were added.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// DB is a database or a transaction in it.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Actor is who asks.
type Actor struct {
	ID       string // their entry among the people, empty if they have none
	Username string
	Name     string
	HR       bool // looks after everyone's file
	Admin    bool // runs the company's IT: sets this app up, sees no files for it
	App      bool // another app, asking for this person
	// Link is the private address their link was sent to, for who comes over it
	// instead of an account.
	Link string
}

// Do is one piece of work: a request with its database, its moment and who
// it is for.
type Do struct {
	Ctx context.Context
	DB  DB
	By  Actor
	Now time.Time      // UTC
	In  *time.Location // the company's zone
	// Company is its name as the platform has it, until the rules say another.
	Company string

	read   map[string]any    // what was read before, see Remember
	answer map[string]string // who answers for a lead today, see answers
	asIf   *Absence          // a time off the plan is worked out with, as if it were agreed on
	said   []Text
	back   []Shift   // shifts that are with who had them again
	spared []settled // and who need not step in for them any more
}

// Remember has the request keep in mind the rules, people, their terms and the like once it has read them:
// the start page asks for them again for everybody who waits for something. Only for a request that changes
// nothing, as a change would make them untrue.
func (d *Do) Remember() { d.read = map[string]any{} }

// once reads something once for a request that remembers. What it answers is shared: nobody changes it.
func once[T any](d *Do, name string, read func() (T, error)) (T, error) {
	if v, ok := d.read[name].(T); ok {
		return v, nil
	}
	v, err := read()
	if err == nil && d.read != nil {
		d.read[name] = v
	}
	return v, err
}

// tell keeps a sentence for whoever asked for a change: what came with it, or what it leaves to do.
func (d *Do) tell(x Text) { d.said = append(d.said, x) }

// Said is what the changes so far have to tell.
func (d *Do) Said() Text {
	out := Text{}
	for _, x := range d.said {
		out.DE, out.EN = strings.TrimSpace(out.DE+" "+x.DE), strings.TrimSpace(out.EN+" "+x.EN)
	}
	return out
}

func (d *Do) today() civil.Date {
	if d.In == nil {
		return civil.On(d.Now)
	}
	return civil.On(d.Now.In(d.In))
}

func (d *Do) stamp() string { return d.Now.UTC().Format(time.RFC3339) }

// Text is a sentence in the languages the app speaks. In an answer it is one
// string, in the language of who asks (see Speak).
type Text struct{ DE, EN string }

type both struct {
	DE string `json:"de"`
	EN string `json:"en"`
}

// spoken stands in EN once the language is chosen and DE holds the words.
const spoken = "\x00"

// In is the text in a language, de or en.
func (t Text) In(lang string) string {
	if lang == "de" || t.EN == spoken {
		return t.DE
	}
	return t.EN
}

// Speak chooses the language an answer goes out in.
func (t *Text) Speak(lang string) { t.DE, t.EN = t.In(lang), spoken }

// IsZero leaves an empty text out of an answer (omitzero), also once its language is chosen.
func (t Text) IsZero() bool { return t.DE == "" && (t.EN == "" || t.EN == spoken) }

func (t Text) MarshalJSON() ([]byte, error) {
	if t.EN == spoken {
		return json.Marshal(t.DE)
	}
	return json.Marshal(both(t))
}

// UnmarshalJSON reads both forms, the two languages and the one string.
func (t *Text) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*t = Text{one, spoken}
		return nil
	}
	var x both
	err := json.Unmarshal(b, &x)
	*t = Text(x)
	return err
}

// fault is a no in the three answers a person needs: what happened, why, and
// what to do. op names the operation that does it.
func fault(status int, code string, what, why, next Text, op string) error {
	return kf.New(status, code, what.DE+" | "+why.DE+" | "+next.DE, what.EN+" | "+why.EN+" | "+next.EN).Then(op)
}

var (
	notOpen    = Text{"Das ist hier nicht für dich offen.", "This is not open to you."}
	notOpenWhy = Text{"An eine Personalakte kommen nur der Mensch selbst, die eigene Leitung und wer sich um Personal kümmert, und nicht alles darin ist für die Leitung.", "A file is open to the person, to who leads them and to who looks after people, and not all of it to the lead."}
	// errNotYours is named when it leaves (Named).
	errNotYours = fault(403, "not-yours", notOpen, notOpenWhy, Text{"Frag jemanden, der sich um Personal kümmert.", "Ask someone who looks after people."}, "")
)

func notFound(de, en string) error {
	return fault(404, "gone", Text{de + " gibt es nicht mehr.", en + " is not here any more."},
		Text{"Vielleicht ist der Eintrag inzwischen gelöscht.", "It may have been deleted meanwhile."}, Text{"Such in der Liste, vielleicht hat sich der Name geändert.", "Look for it in the list, it may have another name now."}, "")
}

func bad(code string, what, why, next Text) error { return fault(400, code, what, why, next, "") }

func newID(kind string) string {
	b := make([]byte, 10)
	rand.Read(b)
	return kind + "_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func (d *Do) exec(q string, args ...any) error {
	_, err := d.DB.ExecContext(d.Ctx, q, args...)
	return err
}

// touched runs a change and says whether it met a row.
func (d *Do) touched(q string, args ...any) (bool, error) {
	r, err := d.DB.ExecContext(d.Ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

type scanner interface{ Scan(...any) error }

func list[T any](d *Do, scan func(scanner) (T, error), q string, args ...any) ([]T, error) {
	rows, err := d.DB.QueryContext(d.Ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// one reads a row; none is ok == false.
func one[T any](d *Do, scan func(scanner) (T, error), q string, args ...any) (v T, ok bool, err error) {
	v, err = scan(d.DB.QueryRowContext(d.Ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return v, false, nil
	}
	return v, err == nil, err
}

func text(s scanner) (v string, err error) { return v, s.Scan(&v) }

// js keeps a small list or record in one column.
type js[T any] struct{ V *T }

func (j js[T]) Scan(v any) error {
	s, _ := v.(string)
	if s == "" {
		return nil
	}
	return json.Unmarshal([]byte(s), j.V)
}

func asJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("a value that is no JSON: %v", err))
	}
	return string(b)
}

// Settings are the company's own rules. Every one has a value that works
// without anyone choosing it.
type Settings struct {
	Company  string      `json:"company"`
	Street   string      `json:"street"`
	Town     string      `json:"town"`
	Region   civil.State `json:"region"`
	HR       []string    `json:"hr"`                // ids of who looks after people; nobody: the admins do
	Leave    float64     `json:"leave"`             // days a year in a week of five
	Weekly   int         `json:"weekly"`            // minutes
	LeaveAsk bool        `json:"leaveAsk"`          // a person decides on every leave, also a clear one
	Away     int         `json:"away"`              // how much of a team may be away at once, in percent
	Lapse    string      `json:"lapse"`             // month and day carried leave lapses, 03-31
	DoctorOn int         `json:"doctorOn"`          // the calendar day a doctor's word is asked for
	CarePaid int         `json:"carePaid"`          // working days the company goes on paying each time a child or a relative needs someone
	Lang     string      `json:"lang"`              // the language of mails: de, en
	Hours    int         `json:"hours"`             // how far an hours account may go either way, for a week of forty; 0: any
	AtOnce   bool        `json:"atOnce"`            // a trade that registers new people before the first hour, see law.Trade
	Adviser  string      `json:"adviser,omitempty"` // mail address of who runs the payroll
	Payroll  string      `json:"payroll"`           // table, lodas, lug
	Swaps    string      `json:"swaps"`             // who decides when people swap shifts: free (the rules), lead
	DATEV    struct {
		Adviser string `json:"adviser"`
		Client  string `json:"client"`
		Hours   string `json:"hours"`
		Extra   string `json:"extra"`
		Sunday  string `json:"sunday"`
		Holiday string `json:"holiday"`
		Night   string `json:"night"`
	} `json:"datev,omitzero"`

	Assumption bool       `json:"assumption"` // August 15 is off in this town, as in most of Bavaria
	Special    []Occasion `json:"special"`    // paid days off for a wedding, a death and the like

	AccidentInsurer string `json:"accidentInsurer"` // BGN and the like, or a name in full
	AccidentNumber  string `json:"accidentNumber"`  // the company's number there
	Talks           bool   `json:"talks"`           // once a year who leads somebody takes time for them
}

// State is the company's state with the holidays its town has of its own.
func (s Settings) State() civil.State { return s.Region.In(s.Town, s.Assumption) }

func defaults() Settings {
	return Settings{Region: "BE", Leave: 28, Weekly: 2400, Away: 50, Lapse: "03-31", DoctorOn: 4, CarePaid: 5, Hours: 40, Lang: "de", Payroll: "table", Swaps: "free", Special: occasions(), Talks: true}
}

// Settings reads the company's rules.
func (d *Do) Settings() (Settings, error) {
	return once(d, "settings", func() (Settings, error) {
		s := defaults()
		_, _, err := one(d, func(r scanner) (struct{}, error) { return struct{}{}, r.Scan(js[Settings]{&s}) }, `SELECT value FROM settings WHERE key = 'company'`)
		s.Company = cmp.Or(s.Company, d.Company)
		return s, err
	})
}

// KeepSettings changes the rules.
func (d *Do) KeepSettings(s Settings) (Settings, error) {
	if !d.By.HR && !d.By.Admin {
		return s, errNotYours
	}
	if _, ok := civil.States[s.Region]; !ok {
		return s, bad("no-region", Text{"Welches Bundesland?", "Which state?"}, Text{"Davon hängt ab, welche Tage frei sind.", "It decides which days are off."}, Text{"Wähle eines der sechzehn Länder.", "Pick one of the sixteen states."})
	}
	if _, err := time.Parse("01-02", s.Lapse); err != nil {
		s.Lapse = "03-31"
	}
	s.Away = min(max(s.Away, 0), 100)
	s.DoctorOn = min(max(s.DoctorOn, 1), 4)
	s.Special = tidy(s.Special)
	s.CarePaid = min(max(s.CarePaid, 0), 10)
	s.Hours = min(max(s.Hours, 0), 400)
	if s.Swaps != "lead" {
		s.Swaps = "free"
	}
	return s, d.exec(`INSERT INTO settings (key, value) VALUES ('company', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, asJSON(s))
}

// FreeDay is a day the company gives, such as Christmas Eve.
type FreeDay struct {
	Day   civil.Date `json:"day"`
	Name  string     `json:"name"`
	Share float64    `json:"share"`
}

func (d *Do) freeDays() (map[civil.Date]float64, []FreeDay, error) {
	l, err := once(d, "freedays", func() ([]FreeDay, error) {
		return list(d, func(r scanner) (f FreeDay, err error) { return f, r.Scan(&f.Day, &f.Name, &f.Share) }, `SELECT day, name, share FROM freedays ORDER BY day`)
	})
	m := map[civil.Date]float64{}
	for _, f := range l {
		m[f.Day] = f.Share
	}
	return m, l, err
}

// Rules are the settings with what goes with them.
type Rules struct {
	Settings Settings  `json:"settings"`
	Free     []FreeDay `json:"free"` // days off the company gives beside the public holidays
	// Study is what the state calls paid days for a course; empty: it has none.
	Study string `json:"study,omitempty"`
	// Names is who looks after people here, by name; empty: the platform's admins.
	Names  []string `json:"hrNames,omitempty"`
	Hidden Text     `json:"hidden,omitzero" jsonschema:"what this answer leaves out because it is not the asker's to see: say so, and never take it for zero or missing"`
}

// Rules reads the company's rules: everyone may know them.
func (d *Do) Rules() (Rules, error) {
	s, err := d.Settings()
	if err != nil {
		return Rules{}, err
	}
	_, l, err := d.freeDays()
	var hidden Text
	if !d.By.HR && !d.By.Admin {
		s.Adviser, s.DATEV = "", defaults().DATEV
		hidden = Text{"Wohin die Löhne gehen, sieht nur, wer sich um Personal kümmert.", "Where the pay goes is seen only by who looks after people."}
	}
	if err != nil {
		return Rules{}, err
	}
	study, err := d.studyName(s)
	out := Rules{Settings: s, Free: l, Study: study, Hidden: hidden}
	for _, id := range s.HR {
		if n := d.Name(id); n != "" {
			out.Names = append(out.Names, n)
		}
	}
	return out, err
}

// KeepFreeDay gives everyone a day off, or half of it; with no share it is
// taken back.
func (d *Do) KeepFreeDay(f FreeDay) error {
	if !d.By.HR {
		return errNotYours
	}
	if f.Day.IsZero() {
		return bad("day", Text{"Welcher Tag?", "Which day?"}, Text{"Ohne Datum weiß ich nicht, wann alle frei haben.", "Without a date I do not know when everyone is off."}, Text{"Nenn den Tag.", "Name the day."})
	}
	if f.Share <= 0 {
		return d.exec(`DELETE FROM freedays WHERE day = ?`, f.Day)
	}
	return d.exec(`INSERT INTO freedays (day, name, share) VALUES (?, ?, ?) ON CONFLICT (day) DO UPDATE SET name = excluded.name, share = excluded.share`, f.Day, f.Name, min(f.Share, 1))
}
