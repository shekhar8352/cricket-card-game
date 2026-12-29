package engine

import "sort"

// How much a pitch's bowling bonus counts when picking a team, in hundredths
// of an overall point: bowlers bowl twice the all-rounder's overs.
const (
	pickWeightBowler     = 70
	pickWeightAllRounder = 40
)

// PickValue ranks a card for a team on this pitch: its overall, plus what the
// surface does for its type of bowling over the two innings. 200 is one overall
// point. The web's pickValue must stay the same.
func PickValue(c Card, p Pitch) int {
	w := 0
	switch c.Role {
	case RoleBOWL:
		w = pickWeightBowler
	case RoleAR:
		w = pickWeightAllRounder
	}
	return 200*Overall(c) + w*bowlingBonus(p, c.BowlType)
}

// bowlingBonus is what a pitch does for a type of bowling over two innings.
func bowlingBonus(p Pitch, b BowlType) int {
	d := PitchByCode(p)
	if b == BowlSpin {
		return 2*d.SpinBonus + d.SpinWearBonus
	}
	return 2 * d.PaceBonus
}

// WrongBowling reports whether the pitch favours the other type of bowling.
func WrongBowling(p Pitch, b BowlType) bool {
	other := BowlSpin
	if b == BowlSpin {
		other = BowlPace
	}
	return bowlingBonus(p, b) < bowlingBonus(p, other)
}

// AutoPick chooses the best seven for the pitch, each cricketer once. Equal
// cards go in the order given. ok is false if a place can't be filled.
func AutoPick(cards []Card, p Pitch) (pick []Card, ok bool) {
	ranked := append([]Card(nil), cards...)
	sort.SliceStable(ranked, func(i, j int) bool { return PickValue(ranked[i], p) > PickValue(ranked[j], p) })
	used := map[string]bool{}
	for _, place := range TeamShape {
		n := place.Count
		for _, c := range ranked {
			if n == 0 {
				break
			}
			if c.Role == place.Role && !used[c.PlayerID] {
				used[c.PlayerID] = true
				pick = append(pick, c)
				n--
			}
		}
		if n > 0 {
			return nil, false
		}
	}
	return pick, true
}

// TeamShape is how many of each role make a seven (see ValidateLineup).
var TeamShape = []struct {
	Role  Role
	Count int
}{{RoleBAT, 3}, {RoleWK, 1}, {RoleAR, 1}, {RoleBOWL, 2}}
