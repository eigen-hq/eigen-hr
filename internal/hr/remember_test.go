package hr

import (
	"context"
	"database/sql"
	"testing"
)

// counting says how often the database is asked.
type counting struct {
	DB
	n int
}

func (c *counting) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.DB.QueryContext(ctx, q, args...)
}

func (c *counting) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.DB.QueryRowContext(ctx, q, args...)
}

// The start page asks again and again for the same few people and rules. A request that only reads asks the
// database once, answers the same, and one that changes something never answers with what was before.
func TestRemember(t *testing.T) {
	o := newOffice(t)
	must(o.as("mia").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-05")}))(t)
	must(o.as("tom").AskLeave(Ask{Kind: "leave", First: day("2027-02-01"), Last: day("2027-02-05")}))(t)
	asks := func(remember bool) (string, int) {
		d := o.as("rita")
		c := &counting{DB: d.DB}
		if d.DB = c; remember {
			d.Remember()
		}
		return asJSON(must(d.Today())(t)), c.n
	}
	was, all := asks(false)
	is, few := asks(true)
	if is != was {
		t.Errorf("it answers something else:\n%s\n%s", was, is)
	}
	if few > 110 || few >= all {
		t.Errorf("the start page asks the database %d times, without remembering %d", few, all)
	}
	d := o.as("rita")
	s := must(d.Settings())(t)
	s.Away = 10
	must(d.KeepSettings(s))(t)
	if must(d.Settings())(t).Away != 10 {
		t.Error("a change reads what was before it")
	}
}
