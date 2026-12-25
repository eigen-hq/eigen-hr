package ops

import (
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// calendar is who works where: in the office some are at home now and then,
// Carla today if it is a day to work, and Tom has his shifts on his phone.
func (x *example) calendar(today civil.Date) {
	works := func(day civil.Date) civil.Date {
		for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday || civil.Holiday("BE", day) != "" {
			day = day.Add(1)
		}
		return day
	}
	one := works(today)
	two := works(one.Add(1))
	three := works(two.Add(1))
	did[hr.HomeDays](x)(x.as("carla", 40).WorkFromHome(hr.SayHome{Weekdays: &[]int{int(one.Weekday()), int(three.Weekday())}}))
	did[hr.HomeDays](x)(x.as("rita", 33).WorkFromHome(hr.SayHome{Weekdays: &[]int{int(two.Weekday())}}))
	did[hr.HomeDays](x)(x.as("jonas", 1).WorkFromHome(hr.SayHome{Home: []civil.Date{works(three.Add(1))}}))
	did[string](x)(x.as("tom", 20).CalendarLink(false))
	if x.err == nil { // his phone was there a moment ago
		x.err = x.as("tom", 0).Fetched(x.id["tom"], "", x.now)
	}
}
