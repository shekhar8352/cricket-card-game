package seedcatalog

import "github.com/sudhanshushekhar/cricket-card-game/internal/engine"

// legendsPerSeason is how many retired legends each season offers.
const legendsPerSeason = 3

// legends are retired cricketers a player can only earn, by finishing enough of
// a season's goals. They are kept apart from rawPlayers so that rewards, starter
// packs and bots can't draw them. Each season offers the next three: a batter or
// keeper, an all-rounder and a bowler. After the last ones it starts again.
//
// They rate in the middle of the Legends that can be won. Never a Pakistan player.
var legends = []Raw{
	// Season 1
	{"sachin-tendulkar", "Sachin Tendulkar", "IND", engine.RoleBAT, engine.HandRight, engine.BowlSpin, engine.RarityLegend, []string{"Anchor", "Pace Basher"}, 91, 78, 46, 42, 8},
	{"jacques-kallis", "Jacques Kallis", "SA", engine.RoleAR, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Anchor", "Safe Hands"}, 86, 75, 77, 75, 10},
	{"shane-warne", "Shane Warne", "AUS", engine.RoleBOWL, engine.HandRight, engine.BowlSpin, engine.RarityLegend, []string{"Mystery Spinner"}, 46, 44, 87, 87, 8},
	// Season 2
	{"ab-de-villiers", "AB de Villiers", "SA", engine.RoleBAT, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Finisher"}, 86, 89, 30, 22, 40},
	{"yuvraj-singh", "Yuvraj Singh", "IND", engine.RoleAR, engine.HandLeft, engine.BowlSpin, engine.RarityLegend, []string{"Finisher", "Spin Basher"}, 82, 92, 74, 73, 8},
	{"muttiah-muralitharan", "Muttiah Muralitharan", "SL", engine.RoleBOWL, engine.HandRight, engine.BowlSpin, engine.RarityLegend, []string{"Mystery Spinner"}, 24, 30, 89, 86, 8},
	// Season 3
	{"virender-sehwag", "Virender Sehwag", "IND", engine.RoleBAT, engine.HandRight, engine.BowlSpin, engine.RarityLegend, []string{"Powerplay Hitter"}, 83, 91, 44, 38, 8},
	{"andrew-flintoff", "Andrew Flintoff", "ENG", engine.RoleAR, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Strike Bowler"}, 75, 89, 80, 82, 8},
	{"dale-steyn", "Dale Steyn", "SA", engine.RoleBOWL, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Strike Bowler"}, 28, 30, 86, 88, 8},
	// Season 4
	{"kumar-sangakkara", "Kumar Sangakkara", "SL", engine.RoleWK, engine.HandLeft, engine.BowlSpin, engine.RarityLegend, []string{"Anchor", "Lightning Gloves"}, 87, 77, 14, 10, 86},
	{"kapil-dev", "Kapil Dev", "IND", engine.RoleAR, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Powerplay Hitter", "Strike Bowler"}, 76, 86, 80, 80, 8},
	{"glenn-mcgrath", "Glenn McGrath", "AUS", engine.RoleBOWL, engine.HandRight, engine.BowlPace, engine.RarityLegend, []string{"Strike Bowler"}, 18, 14, 90, 85, 8},
}

// Legends is every retired legend, in the order the seasons offer them.
func Legends() []engine.Card {
	out := make([]engine.Card, len(legends))
	for i, r := range legends {
		out[i] = Expand(r)
		Enrich(&out[i])
	}
	return out
}

// LegendsOf is the three retired legends a season offers. Seasons count from 1.
func LegendsOf(season int) []engine.Card {
	if season < 1 {
		return nil
	}
	from := (season - 1) * legendsPerSeason % len(legends)
	return Legends()[from : from+legendsPerSeason]
}

// IsRetired reports whether a cricketer is a retired legend.
func IsRetired(playerID string) bool {
	for _, r := range legends {
		if r.ID == playerID {
			return true
		}
	}
	return false
}
