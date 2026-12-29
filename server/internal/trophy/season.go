package trophy

import "math"

// The rules for matches made during a season. Delta and StreakBonus are for
// matches made outside one.
const (
	// Exchange is what a match is worth: the winner's and the loser's changes
	// both come out of it, split by how likely each result was.
	Exchange = 60
	// BotCeiling is the most trophies a bot counts as having. A player above it
	// gains less for each win and loses more for each loss.
	BotCeiling = 4600
	// StreakBelow is where win streaks stop paying trophies.
	StreakBelow = 1800

	// A new season keeps everything up to ResetLine and half of the rest.
	// Trophies above ResetCap don't count.
	ResetLine = 1200
	ResetCap  = 5000
)

// PlacementSteps is what each placement match moves a player, up or down.
var PlacementSteps = []int{400, 300, 220, 160, 120}

// SeasonDelta is what a match changes for a player: at least 1 for a win, and
// zero or less for a loss.
func SeasonDelta(mine, opponent int, won bool) int {
	if won {
		return max(1, share(mine, opponent))
	}
	return -share(opponent, mine) // what the opponent wins
}

// share is the part of the exchange that goes to the winner.
func share(winner, loser int) int {
	return int(math.Round(Exchange / (1 + math.Pow(10, float64(winner-loser)/400))))
}

// SeasonStreakBonus is StreakBonus for a player who had this many trophies
// before the match.
func SeasonStreakBonus(n, trophies int) int {
	if trophies >= StreakBelow {
		return 0
	}
	return StreakBonus(n)
}

// SeasonStart is where a player who ended on old trophies starts a season.
func SeasonStart(old int) int {
	if old <= ResetLine {
		return old
	}
	return ResetLine + (min(old, ResetCap)-ResetLine)/2
}

// PlacementFloor is the lowest total placements can leave a player with: the
// floor of the arena under the one they started in.
func PlacementFloor(start int) int {
	return Arenas[max(0, arenaIndex(ArenaFor(start).Name)-1)].MinTrophy
}

// Place is a player's total after a placement match. now is the total before
// it, start the total before the first one, and played how many came before it
// (less than len(PlacementSteps)).
func Place(now, start, played int, won bool) int {
	if won {
		return now + PlacementSteps[played]
	}
	return max(now-PlacementSteps[played], PlacementFloor(start))
}
