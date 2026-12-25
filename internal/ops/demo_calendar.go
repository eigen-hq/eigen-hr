package ops

import "github.com/eigen-hq/eigen-hr/internal/civil"

// calendar is Tom's: he has his shifts on his phone.
func (x *example) calendar(civil.Date) {
	did[string](x)(x.as("tom", 20).CalendarLink(false))
	if x.err == nil { // his phone was there a moment ago
		x.err = x.as("tom", 0).Fetched(x.id["tom"], "", x.now)
	}
}
