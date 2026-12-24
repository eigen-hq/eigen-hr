package law

import (
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func TestLeastPay(t *testing.T) {
	c, next := MinWage(civil.Of(2026, 12, 31))
	if c != 1390 || next != civil.Of(2027, 1, 1) {
		t.Errorf("%d until %s", c, next)
	}
	if c, next = MinWage(civil.Of(2027, 1, 1)); c != 1460 || !next.IsZero() {
		t.Errorf("%d until %s", c, next)
	}
	// 40 hours a week are 173.33 a month.
	if got := LeastPay(civil.Of(2027, 1, 1), 2400, false); got != 253067 {
		t.Error(got)
	}
	if got := LeastPay(civil.Of(2027, 1, 1), 600, true); got != 1460 {
		t.Error(got)
	}
}
