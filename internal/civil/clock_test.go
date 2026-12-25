package civil

import (
	"encoding/json"
	"testing"
)

func TestClock(t *testing.T) {
	for _, c := range []struct {
		in       string
		from, to int // to: -1, it is refused
	}{
		{`{"from":"8:30","to":"17:00"}`, 510, 1020}, {`{"from":510,"to":1020}`, 510, 1020}, {`{"from":"08.30","to":1020}`, 510, 1020},
		{`{"from":"22:00","to":"6:15"}`, 1320, 1815}, {`{"from":"14:00","to":"24:00"}`, 840, 1440}, {`{"from":600,"to":300}`, 600, 300},
		{`{"from":"8:30","to":"17"}`, 0, -1}, {`{"from":"8:30","to":"25:00"}`, 0, -1}, {`{"from":"8:30","to":"8:60"}`, 0, -1}, {`{"from":"8:30","to":true}`, 0, -1},
	} {
		var x struct{ From, To Clock }
		if err := json.Unmarshal([]byte(c.in), &x); err != nil || c.to < 0 {
			if err == nil || c.to >= 0 {
				t.Errorf("%s: %v", c.in, err)
			}
			continue
		}
		if x.From.Min != c.from || x.To.Since(x.From) != c.to {
			t.Errorf("%s: %d to %d", c.in, x.From.Min, x.To.Since(x.From))
		}
	}
	if s := AsClock(1815); s != "6:15" {
		t.Error(s)
	}
}
