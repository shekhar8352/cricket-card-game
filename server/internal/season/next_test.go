package season

import (
	"testing"
	"time"
)

// Players hear about a season three weeks before it starts, no earlier.
func TestNextIsAnnouncedThreeWeeksAhead(t *testing.T) {
	c := Calendar{Start: start}
	for _, x := range []struct {
		name   string
		at     time.Time
		number int // 0 for nothing to announce
		starts time.Time
	}{
		{"long before", start.Add(-21*day - time.Second), 0, time.Time{}},
		{"three weeks before", start.Add(-21 * day), 1, start},
		{"a second before", start.Add(-time.Second), 1, start},
		{"season 1 starts", start, 0, time.Time{}},
		{"halfway", start.Add(21 * day), 2, start.Add(42 * day)},
		{"season 2 starts", start.Add(42 * day), 0, time.Time{}},
	} {
		n, at, ok := c.Next(x.at)
		if ok != (x.number > 0) || n != x.number || !at.Equal(x.starts) {
			t.Errorf("%s: season %d at %v (%v), want season %d at %v", x.name, n, at, ok, x.number, x.starts)
		}
	}
	if n, _, ok := (Calendar{}).Next(start); ok {
		t.Errorf("no seasons, but season %d is announced", n)
	}
}
