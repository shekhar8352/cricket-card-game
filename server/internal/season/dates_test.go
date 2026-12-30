package season

import (
	"testing"
	"time"
)

func TestDates(t *testing.T) {
	c := Calendar{Start: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	for _, n := range []int{1, 2, 9} {
		from, to := c.Dates(n)
		s, ok := c.At(from)
		if !ok || s.Number != n || !s.Start.Equal(from) || !s.End.Equal(to) {
			t.Errorf("season %d: %v to %v, but the calendar has %+v", n, from, to, s)
		}
	}
}
