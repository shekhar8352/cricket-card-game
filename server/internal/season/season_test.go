package season

import (
	"testing"
	"time"
)

var start = time.Date(2030, 1, 7, 0, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func TestNoStartNoSeason(t *testing.T) {
	for _, at := range []time.Time{{}, start, time.Now()} {
		if s, ok := (Calendar{}).At(at); ok {
			t.Errorf("no start date, but %v is in season %d", at, s.Number)
		}
	}
}

func TestSeasonBoundaries(t *testing.T) {
	c := Calendar{Start: start}
	if s, ok := c.At(start.Add(-time.Second)); ok {
		t.Errorf("season %d is running before the start", s.Number)
	}
	for _, x := range []struct {
		after        time.Duration
		number, week int
	}{
		{0, 1, 1}, {7*day - time.Second, 1, 1}, {7 * day, 1, 2}, {42*day - time.Second, 1, 6},
		{42 * day, 2, 1}, {84 * day, 3, 1},
	} {
		s, ok := c.At(start.Add(x.after))
		if !ok || s.Number != x.number || s.Week != x.week {
			t.Errorf("%v after the start: season %d week %d (%v), want season %d week %d", x.after, s.Number, s.Week, ok, x.number, x.week)
		}
		from := start.Add(time.Duration(x.number-1) * 42 * day)
		if !s.Start.Equal(from) || !s.End.Equal(from.Add(42*day)) {
			t.Errorf("season %d runs %v to %v, want 42 days from %v", s.Number, s.Start, s.End, from)
		}
	}
}

func TestLevelLimits(t *testing.T) {
	c := Calendar{Start: start}
	for i, want := range []int{4, 6, 8, 10, 10, 10} {
		s, _ := c.At(start.Add(time.Duration(i)*7*day + time.Hour))
		if got := s.LevelLimit(); got != want {
			t.Errorf("week %d: limit %d, want %d", i+1, got, want)
		}
		level, at, ok := s.NextLimit()
		if i >= 3 {
			if ok {
				t.Errorf("week %d: another limit (%d) is still to come", i+1, level)
			}
			continue
		}
		wantNext, wantAt := []int{6, 8, 10}[i], start.Add(time.Duration(i+1)*7*day)
		if !ok || level != wantNext || !at.Equal(wantAt) {
			t.Errorf("week %d: next limit %d at %v (%v), want %d at %v", i+1, level, at, ok, wantNext, wantAt)
		}
	}
}

func TestBuildDateParses(t *testing.T) {
	c, err := FromBuild()
	if err != nil {
		t.Fatalf("the start date in the code, %q: %v", StartsAt, err)
	}
	if (StartsAt == "") != c.Start.IsZero() {
		t.Errorf("StartsAt %q gives a start of %v", StartsAt, c.Start)
	}

	defer func(s string) { StartsAt = s }(StartsAt)
	StartsAt = "2030-01-07T00:00:00Z"
	if c, err := FromBuild(); err != nil || !c.Start.Equal(start) {
		t.Errorf("got %v, %v, want %v", c.Start, err, start)
	}
	StartsAt = "7 January 2030"
	if _, err := FromBuild(); err == nil {
		t.Error("a date that can't be read was accepted")
	}
}
