package match

import (
	"slices"
	"testing"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

var rankOf = trophy.RankOf

func TestHistoryPeakFloorsAtZero(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := []store.TrophyPoint{{Delta: 10, At: base}, {Delta: -30, At: base.Add(time.Hour)}, {Delta: 35, At: base.Add(2 * time.Hour)}, {Delta: -20, At: base.Add(3 * time.Hour)}}
	// 10 -> 0 (floored, not -20) -> 35 -> 15: peak 35 at the third match.
	peak, at := HistoryPeak(h)
	if peak != 35 || at == nil || !at.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("peak %d at %v", peak, at)
	}
	if p, at := HistoryPeak(nil); p != 0 || at != nil {
		t.Fatal("no history, no peak")
	}
}

func TestRankMove(t *testing.T) {
	cases := []struct {
		arena     string
		from, to  int
		heldAfter string
		want      string
	}{
		{"Silver", 790, 821, "Gold", "up"},
		{"Gold", 760, 729, "Gold", "protected"},
		{"Gold", 715, 686, "Silver", "down"},
		{"Gold", 940, 925, "Gold", "down"}, // Gold II -> Gold III
		{"Gold", 820, 850, "Gold", ""},
	}
	for _, c := range cases {
		before := rankOf(c.arena, c.from)
		after := rankOf(c.heldAfter, c.to)
		if got := rankMove(before, after); got != c.want {
			t.Errorf("%s %d -> %d: %q, want %q", c.arena, c.from, c.to, got, c.want)
		}
	}
}

func TestHistory(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	hour := func(n int) time.Time { return base.Add(time.Duration(n) * time.Hour) }
	hist := func(deltas ...int) (out []store.TrophyPoint) {
		for i, d := range deltas {
			out = append(out, store.TrophyPoint{Delta: d, At: hour(2 * i)})
		}
		return out
	}
	reset := func(n, hours, before, start int) store.SeasonRow {
		return store.SeasonRow{Season: n, Before: before, Start: start, ChosenAt: hour(hours)}
	}
	for _, c := range []struct {
		name    string
		hist    []store.TrophyPoint
		seasons []store.SeasonRow
		now     int
		start   int
		want    []int // trophies at each point, a reset as minus its new total
	}{
		{"nothing yet", nil, nil, 0, 0, nil},
		{"trophies but no matches", nil, nil, 500, 500, nil},
		{"from zero, with the floor", hist(-30, 40, 30), nil, 70, 0, []int{0, 40, 70}},
		{"doesn't add up", hist(30, 30), nil, 560, 500, []int{530, 560}},
		{"one reset", hist(1000, 1000, 400), []store.SeasonRow{reset(1, 3, 2000, 1600)}, 2000, 0, []int{1000, 2000, -1600, 2000}},
		{"reset last", hist(1000, 1000), []store.SeasonRow{reset(1, 3, 2000, 1600)}, 1600, 0, []int{1000, 2000, -1600}},
		{"reset first", hist(400), []store.SeasonRow{reset(1, -1, 2000, 1600)}, 2000, 2000, []int{-1600, 2000}},
		{"two in a row", hist(2000, 100), []store.SeasonRow{reset(1, 1, 2000, 1600), reset(2, 1, 1600, 1400)}, 1500, 0, []int{2000, -1600, -1400, 1500}},
		{"old part doesn't add up", hist(30, 30, 400), []store.SeasonRow{reset(1, 3, 2060, 1630)}, 2030, 2000, []int{2030, 2060, -1630, 2030}},
		{"new part doesn't add up", hist(1000, 1000, 400), []store.SeasonRow{reset(1, 3, 2000, 1600)}, 3000, 0, []int{1000, 2000, -1600, 3000}},
	} {
		start, pts := History(c.hist, c.seasons, c.now)
		var got []int
		for _, p := range pts {
			if p.Season > 0 {
				got = append(got, -p.Trophies)
			} else {
				got = append(got, p.Trophies)
			}
		}
		if start != c.start || !slices.Equal(got, c.want) {
			t.Errorf("%s: from %d %v, want from %d %v", c.name, start, got, c.start, c.want)
		}
	}
	_, pts := History(hist(1000, 1000), []store.SeasonRow{reset(1, 3, 2000, 1600)}, 1600)
	if p := pts[2]; p.Season != 1 || p.Delta != -400 || p.MatchID != "" || p.At != "2026-01-01T03:00:00Z" {
		t.Errorf("the reset is %+v", p)
	}
}
