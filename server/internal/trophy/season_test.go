package trophy

import "testing"

func TestSeasonDelta(t *testing.T) {
	for _, c := range []struct{ mine, opponent, win, loss int }{
		{1000, 1200, 46, -14},
		{1000, 1000, 30, -30},
		{1100, 1000, 22, -38},
		{1200, 1000, 14, -46},
		{5000, BotCeiling, 5, -55},
		{3000, 1000, 1, -60}, // a win always pays something
	} {
		if got := SeasonDelta(c.mine, c.opponent, true); got != c.win {
			t.Errorf("win at %d against %d = %d, want %d", c.mine, c.opponent, got, c.win)
		}
		if got := SeasonDelta(c.mine, c.opponent, false); got != c.loss {
			t.Errorf("loss at %d against %d = %d, want %d", c.mine, c.opponent, got, c.loss)
		}
	}
}

// Two players trading wins must not create trophies between them.
func TestExchangeAddsNothing(t *testing.T) {
	for a := 0; a <= 6000; a += 50 {
		for b := 0; b <= 6000; b += 50 {
			win, loss := SeasonDelta(a, b, true), SeasonDelta(b, a, false)
			if win > 1 && win != -loss {
				t.Fatalf("%d beats %d: winner gets %d, loser %d", a, b, win, loss)
			}
		}
	}
}

func TestSeasonStreakBonus(t *testing.T) {
	for _, c := range []struct{ wins, trophies, want int }{
		{5, 1799, 8}, {5, 1800, 0}, {2, 0, 2}, {1, 0, 0}, {9, 5000, 0},
	} {
		if got := SeasonStreakBonus(c.wins, c.trophies); got != c.want {
			t.Errorf("%d wins at %d = %d, want %d", c.wins, c.trophies, got, c.want)
		}
	}
}

func TestSeasonStart(t *testing.T) {
	for old, want := range map[int]int{
		0: 0, 600: 600, 1200: 1200, 1201: 1200, 2000: 1600, 3000: 2100, 4000: 2600, 5000: 3100, 17000: 3100,
	} {
		if got := SeasonStart(old); got != want {
			t.Errorf("SeasonStart(%d) = %d, want %d", old, got, want)
		}
	}
	prev := 0
	for old := 0; old <= 50000; old++ {
		got := SeasonStart(old)
		if got < prev || got > 3100 || got > old {
			t.Fatalf("SeasonStart(%d) = %d after %d", old, got, prev)
		}
		prev = got
	}
}

func TestPlacementFloor(t *testing.T) {
	for start, want := range map[int]int{
		3100: 1800, 2500: 1800, 2499: 1200, 1200: 800, 400: 0, 399: 0, 0: 0,
	} {
		if got := PlacementFloor(start); got != want {
			t.Errorf("PlacementFloor(%d) = %d, want %d", start, got, want)
		}
	}
}

func TestPlace(t *testing.T) {
	five := func(start int, won bool) []int {
		var out []int
		now := start
		for played := range PlacementSteps {
			now = Place(now, start, played, won)
			out = append(out, now)
		}
		return out
	}
	for _, c := range []struct {
		start int
		won   bool
		want  [5]int
	}{
		{3100, true, [5]int{3500, 3800, 4020, 4180, 4300}},
		{3100, false, [5]int{2700, 2400, 2180, 2020, 1900}},
		{1200, false, [5]int{800, 800, 800, 800, 800}},
		{100, false, [5]int{0, 0, 0, 0, 0}},
	} {
		if got := five(c.start, c.won); [5]int(got) != c.want {
			t.Errorf("five from %d, won %v: %v, want %v", c.start, c.won, got, c.want)
		}
	}
}

// Nobody can be placed in the Hall of Fame, or more than one arena down.
func TestPlacementLimits(t *testing.T) {
	for old := 0; old <= 6000; old += 10 {
		start := SeasonStart(old)
		for results := range 1 << len(PlacementSteps) {
			now := start
			for played := range PlacementSteps {
				now = Place(now, start, played, results>>played&1 == 1)
			}
			if ArenaFor(now).Name == "Hall of Fame" {
				t.Fatalf("placed at %d from %d", now, start)
			}
			if down := arenaIndex(ArenaFor(start).Name) - arenaIndex(ArenaFor(now).Name); down > 1 {
				t.Fatalf("from %d to %d drops %d arenas", start, now, down)
			}
		}
	}
}
