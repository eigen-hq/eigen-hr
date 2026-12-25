package ops

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestHeardOf(t *testing.T) {
	today := civil.Must("2027-01-13") // a Wednesday
	for _, c := range []struct {
		words, day string
		minute     int
		way        bool
	}{
		{"Ich habe mich am Blech verbrannt", "", -1, false},
		{"Tom ist gestern um 7:40 auf der Treppe gestürzt", "2027-01-12", 460, false},
		{"Am Dienstag gegen halb 8 in den Finger geschnitten", "2027-01-12", 450, false},
		{"Am Mittwoch um 14 Uhr ausgerutscht", "2027-01-06", 840, false},
		{"Um 2 Stufen verschätzt", "", -1, false},
		{"Heute um 6 am Ofen verbrannt.", "", 360, false},
		{"Auf dem Weg zur Arbeit mit dem Rad gestürzt", "", -1, true},
		{"I fell yesterday at 3 pm on my way home", "2027-01-12", 900, true},
	} {
		in, day := heardOf(c.words, today), civil.Date{}
		if c.day != "" {
			day = civil.Must(c.day)
		}
		minute := -1
		if in.Minute != nil {
			minute = *in.Minute
		}
		if in.Day != day || minute != c.minute || (in.Way != nil) != c.way {
			t.Errorf("%s: %s, %d, way %v", c.words, in.Day, minute, in.Way != nil)
		}
	}
}
