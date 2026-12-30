// Package season holds the season calendar and the rules for the 14 cards a
// player takes into each season. Nothing here reads or changes stored cards.
package season

import (
	"fmt"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

const (
	week = 7 * 24 * time.Hour
	// Weeks in a season.
	Weeks = 6
	// Length of a season. Each one starts as the last one ends.
	Length = Weeks * week
	// Notice is how long before a season starts its players are told.
	Notice = 3 * week
)

// StartsAt is when Season 1 starts, such as "2030-01-07T00:00:00Z". Empty means
// there are no seasons. Never change it once Season 1 has started: seasons are
// counted from it, so players could be asked to choose their cards again.
var StartsAt = "2026-12-31T18:30:00Z" // midnight in India on 1 January 2027

// Calendar works out which season it is. A zero Start means no seasons.
type Calendar struct{ Start time.Time }

// Season is one season as it stands at some moment.
type Season struct {
	Number, Week int // both count from 1
	Start, End   time.Time
}

// FromBuild is the calendar for StartsAt.
func FromBuild() (Calendar, error) {
	if StartsAt == "" {
		return Calendar{}, nil
	}
	t, err := time.Parse(time.RFC3339, StartsAt)
	if err != nil {
		return Calendar{}, fmt.Errorf("season start date: %w", err)
	}
	return Calendar{Start: t}, nil
}

// At is the season running at t. ok is false before Season 1.
func (c Calendar) At(t time.Time) (s Season, ok bool) {
	if c.Start.IsZero() || t.Before(c.Start) {
		return Season{}, false
	}
	since := t.Sub(c.Start)
	n := since / Length
	s.Number, s.Week = int(n)+1, int(since%Length/week)+1
	s.Start = c.Start.Add(n * Length)
	s.End = s.Start.Add(Length)
	return s, true
}

// Dates are when a season starts and ends, from 1 up.
func (c Calendar) Dates(number int) (start, end time.Time) {
	start = c.Start.Add(time.Duration(number-1) * Length)
	return start, start.Add(Length)
}

// Next is the season after the one running at t, or Season 1 before it starts.
// ok is false until Notice before it does.
func (c Calendar) Next(t time.Time) (number int, startsAt time.Time, ok bool) {
	number, startsAt = 1, c.Start
	if now, on := c.At(t); on {
		number, startsAt = now.Number+1, now.End
	}
	if c.Start.IsZero() || t.Before(startsAt.Add(-Notice)) {
		return 0, time.Time{}, false
	}
	return number, startsAt, true
}

// Opens is when a week of the season starts.
func (s Season) Opens(number int) time.Time {
	return s.Start.Add(time.Duration(number-1) * week)
}

// WeekLimits is the highest level cards can reach in the first weeks of a season.
var WeekLimits = []int{4, 6, 8}

func limitIn(week int) int {
	if week <= len(WeekLimits) {
		return WeekLimits[week-1]
	}
	return engine.LevelCap(engine.RarityLegend) // each card's own maximum
}

// LevelLimit is the highest level a card can reach this week. A card's own
// maximum can be lower. Cards that stayed trained are exempt.
func (s Season) LevelLimit() int { return limitIn(s.Week) }

// NextLimit is the limit that follows this week's, and when it starts. ok is
// false once cards can reach their own maximum.
func (s Season) NextLimit() (level int, at time.Time, ok bool) {
	if s.Week > len(WeekLimits) {
		return 0, time.Time{}, false
	}
	return limitIn(s.Week + 1), s.Start.Add(time.Duration(s.Week) * week), true
}
