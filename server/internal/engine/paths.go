package engine

import "slices"

// PathDef is a training path: how a card spreads the growth its levels give.
// Main and Other are the percent of the gap to 99 that a fully trained card
// closes, in the path's main skills and in the role's other skills. Without a
// path every skill closes GrowthShare.
type PathDef struct {
	ID     string   `json:"id"` // unique within a role
	Role   Role     `json:"role"`
	Name   string   `json:"name"`
	Blurb  string   `json:"blurb"`
	Skills []string `json:"skills"` // main skills, by their names in Attributes
	Main   int      `json:"main"`
	Other  int      `json:"other"`
}

// The shares are set by win rate, not by equal totals, because skills are not
// worth the same in a match. Measured 2026-12-28 against balanced growth, every
// path wins 49 to 51.5% (TestPathsAreEven guards this).
var paths = []PathDef{
	{"power", RoleBAT, "Power hitter", "Built to hit more sixes.", []string{"power", "timing"}, 72, 27},
	{"technician", RoleBAT, "Technician", "Puts technique and a cool head first.", []string{"technique", "temperament"}, 72, 27},
	{"pace", RoleBAT, "Matchup: pace", "Built to face pace bowlers.", []string{"vs_pace"}, 90, 38},
	{"spin", RoleBAT, "Matchup: spin", "Built to face spin bowlers.", []string{"vs_spin"}, 90, 38},

	{"power", RoleWK, "Power hitter", "Built to hit more sixes.", []string{"power", "timing"}, 72, 27},
	{"technician", RoleWK, "Technician", "Puts technique and a cool head first.", []string{"technique", "temperament"}, 72, 27},
	{"gloves", RoleWK, "Gloves", "Built for catches and stumpings.", []string{"keeping", "stumping", "reflexes"}, 72, 16},

	{"batting", RoleAR, "Batting", "A batter first, a bowler second.", []string{"technique", "power"}, 72, 26},
	{"bowling", RoleAR, "Bowling", "A bowler first, a batter second.", []string{"accuracy", "variation", "wicket_taking"}, 55, 18},

	{"wicket", RoleBOWL, "Wicket-taker", "Puts wicket-taking and movement first.", []string{"wicket_taking", "movement"}, 72, 26},
	{"control", RoleBOWL, "Control", "Puts accuracy and variation first.", []string{"accuracy", "variation"}, 48, 24},
	{"death", RoleBOWL, "Death overs", "Built to bowl the last over.", []string{"death_bowling"}, 80, 38},
}

// Paths lists every training path, grouped by role.
func Paths() []PathDef {
	out := slices.Clone(paths)
	for i := range out {
		out[i].Skills = slices.Clone(out[i].Skills)
	}
	return out
}

// PathFor finds a role's path. No path, another role's path and an unknown one
// all report false; such a card grows evenly.
func PathFor(role Role, id string) (PathDef, bool) {
	if id == "" {
		return PathDef{}, false
	}
	for _, p := range paths {
		if p.Role == role && p.ID == id {
			return p, true
		}
	}
	return PathDef{}, false
}
