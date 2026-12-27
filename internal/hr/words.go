package hr

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func itoa(n int) string { return strconv.Itoa(n) }

// clock writes a length of time: 7:30 h.
func clock(min int) string { return fmt.Sprintf("%d:%02d h", min/60, min%60) }

// balance is what is on an account, with its sign.
func balance(min int) string {
	if min < 0 {
		return "-" + clock(-min)
	}
	return "+" + clock(min)
}

// hhmm writes a time of day.
func hhmm(min int) string { return fmt.Sprintf("%d:%02d", min/60%24, min%60) }

func join(l []string) string { return strings.Join(l, ", ") }

// Name is what someone is called, empty if they are not here.
func (d *Do) Name(id string) string {
	n, _ := once(d, "name/"+id, func() (string, error) {
		n, _, err := one(d, text, `SELECT name FROM people WHERE id = ?`, id)
		return n, err
	})
	return n
}

// names is what everybody is called, by id.
func (d *Do) names() (map[string]string, error) {
	l, err := list(d, func(r scanner) (x [2]string, err error) { return x, r.Scan(&x[0], &x[1]) }, `SELECT id, name FROM people`)
	out := make(map[string]string, len(l))
	for _, x := range l {
		out[x[0]] = x[1]
	}
	return out, err
}

// Day is the day it is where the company works.
func (d *Do) Day() civil.Date { return d.today() }
