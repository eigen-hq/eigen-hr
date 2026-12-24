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

// hhmm writes a time of day.
func hhmm(min int) string { return fmt.Sprintf("%d:%02d", min/60%24, min%60) }

func join(l []string) string { return strings.Join(l, ", ") }

// Name is what someone is called, empty if they are not here.
func (d *Do) Name(id string) string {
	n, _, _ := one(d, text, `SELECT name FROM people WHERE id = ?`, id)
	return n
}

// Day is the day it is where the company works.
func (d *Do) Day() civil.Date { return d.today() }
