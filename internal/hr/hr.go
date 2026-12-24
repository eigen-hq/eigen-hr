// Package hr is what Eigen HR knows and does: people and their terms, time
// off, working time, papers, applicants, coming and going. Every function
// takes who asks and checks what they may see. What the law says is in
// package law; nothing here calls a model.
package hr

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

//go:embed schema.sql
var Schema string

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
}

// Do is one piece of work: a request with its database, its moment and who
// it is for.
type Do struct {
	Ctx context.Context
	DB  DB
	By  Actor
	Now time.Time      // UTC
	In  *time.Location // the company's zone
}

func (d *Do) today() civil.Date {
	if d.In == nil {
		return civil.On(d.Now)
	}
	return civil.On(d.Now.In(d.In))
}

func (d *Do) stamp() string { return d.Now.UTC().Format(time.RFC3339) }

// Fault is a no, in the three answers a person needs: what happened, why, and
// what to do. Op names the operation that does it.
type Fault struct {
	Status int
	Code   string
	What   Text
	Why    Text
	Next   Text
	Op     string
}

// Text is a sentence in the languages the app speaks.
type Text struct{ DE, EN string }

func (f *Fault) Error() string { return f.What.EN + " " + f.Why.EN }

func fault(status int, code string, what, why, next Text, op string) error {
	return &Fault{status, code, what, why, next, op}
}

var errNotYours = fault(403, "not-yours",
	Text{"Das darfst du hier nicht sehen.", "This is not open to you."},
	Text{"Personalakten sehen nur der Mensch selbst, die eigene Leitung und wer sich um Personal kümmert.", "A file is open to the person, to who leads them and to who looks after people."},
	Text{"Frag jemanden, der sich um Personal kümmert.", "Ask someone who looks after people."}, "")

func notFound(de, en string) error {
	return fault(404, "gone", Text{de + " gibt es nicht mehr.", en + " is not here any more."},
		Text{"Vielleicht wurde es inzwischen gelöscht.", "It may have been deleted meanwhile."}, Text{"Lade die Seite neu.", "Load the page again."}, "")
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
	HR       []string    `json:"hr"`       // usernames who look after people
	Leave    float64     `json:"leave"`    // days a year in a week of five
	Weekly   int         `json:"weekly"`   // minutes
	LeaveAsk bool        `json:"leaveAsk"` // a person decides on every leave, also a clear one
	Away     int         `json:"away"`     // how much of a team may be away at once, in percent
	Lapse    string      `json:"lapse"`    // month and day carried leave lapses, 03-31
	DoctorOn int         `json:"doctorOn"` // the calendar day a doctor's word is asked for
	Adviser  string      `json:"adviser"`  // mail address of who runs the payroll
	Payroll  string      `json:"payroll"`  // table, lodas, lug
	DATEV    struct {
		Adviser string `json:"adviser"`
		Client  string `json:"client"`
		Hours   string `json:"hours"`
		Extra   string `json:"extra"`
		Sunday  string `json:"sunday"`
		Holiday string `json:"holiday"`
		Night   string `json:"night"`
	} `json:"datev"`
}

func defaults() Settings {
	return Settings{Region: "BE", Leave: 28, Weekly: 2400, Away: 50, Lapse: "03-31", DoctorOn: 4, Payroll: "table"}
}

// Settings reads the company's rules.
func (d *Do) Settings() (Settings, error) {
	s := defaults()
	_, _, err := one(d, func(r scanner) (struct{}, error) { return struct{}{}, r.Scan(js[Settings]{&s}) }, `SELECT value FROM settings WHERE key = 'company'`)
	return s, err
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
	return s, d.exec(`INSERT INTO settings (key, value) VALUES ('company', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, asJSON(s))
}

// FreeDay is a day the company gives, such as Christmas Eve.
type FreeDay struct {
	Day   civil.Date `json:"day"`
	Name  string     `json:"name"`
	Share float64    `json:"share"`
}

func (d *Do) freeDays() (map[civil.Date]float64, []FreeDay, error) {
	l, err := list(d, func(r scanner) (f FreeDay, err error) { return f, r.Scan(&f.Day, &f.Name, &f.Share) }, `SELECT day, name, share FROM freedays ORDER BY day`)
	m := map[civil.Date]float64{}
	for _, f := range l {
		m[f.Day] = f.Share
	}
	return m, l, err
}
