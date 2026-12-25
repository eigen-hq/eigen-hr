package civil

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

// Clock is a time of day as somebody says it: "8:30" as people do, or the
// minutes from midnight as programs count, 510. It is read either way, so nobody
// has to work out one from the other, and a model least of all.
type Clock struct {
	Min  int
	said bool // as people say it, so 2:00 after 22:00 is the next day
}

var clock = regexp.MustCompile(`^(\d{1,2})[:.](\d{2})$`)

func (c *Clock) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		c.said = false
		return json.Unmarshal(raw, &c.Min)
	}
	m := clock.FindStringSubmatch(s)
	if m == nil {
		return fmt.Errorf("%q is not a time of day like 8:30", s)
	}
	h, _ := strconv.Atoi(m[1])
	n, _ := strconv.Atoi(m[2])
	if h > 24 || n > 59 || h == 24 && n > 0 {
		return fmt.Errorf("%q is not a time of day like 8:30", s)
	}
	c.Min, c.said = h*60+n, true
	return nil
}

func (c Clock) MarshalJSON() ([]byte, error) { return json.Marshal(c.Min) }

func (c Clock) IsZero() bool { return c.Min == 0 }

// Since is the end of something that began at from, in minutes from midnight of
// the day it began.
func (c Clock) Since(from Clock) int {
	if c.said && c.Min <= from.Min && c.Min < 1440 {
		return c.Min + 1440
	}
	return c.Min
}

// AsClock writes minutes from midnight as people say them.
func AsClock(min int) string { return fmt.Sprintf("%d:%02d", min/60%24, min%60) }
