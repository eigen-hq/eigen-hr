package hr

import (
	"fmt"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// clock writes a length of time: 7:30 h.
func clock(min int) string { return fmt.Sprintf("%d:%02d h", min/60, min%60) }

// hhmm writes a time of day.
func hhmm(min int) string { return fmt.Sprintf("%d:%02d", min/60%24, min%60) }

func join(l []string) string { return strings.Join(l, ", ") }
