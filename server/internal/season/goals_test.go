package season

import (
	"slices"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
)

func TestGoalList(t *testing.T) {
	if len(Goals) != 24 {
		t.Fatalf("%d goals, want 24", len(Goals))
	}
	seen := map[string]bool{}
	for i, g := range Goals {
		if want := i/4 + 1; g.Week != want {
			t.Errorf("goal %d (%s) opens in week %d, want %d", i+1, g.ID, g.Week, want)
		}
		if g.ID == "" || g.Text == "" || g.Times < 1 || seen[g.ID] {
			t.Errorf("goal %d is not complete, or listed twice: %+v", i+1, g)
		}
		seen[g.ID] = true
		if g.ByCaptain != (g.ID == "captains") {
			t.Errorf("%s: ByCaptain is %v", g.ID, g.ByCaptain)
		}
	}
}

func TestFinished(t *testing.T) {
	for _, x := range []struct {
		name     string
		progress map[string]int
		want     int
	}{
		{"nothing", nil, 0},
		{"one short", map[string]int{"win": 9}, 0},
		{"exactly", map[string]int{"win": 10, "hold": 1}, 2},
		{"past the number", map[string]int{"win": 30}, 1},
		{"a goal that no longer exists", map[string]int{"old": 5}, 0},
	} {
		if got := Finished(x.progress); got != x.want {
			t.Errorf("%s: %d finished, want %d", x.name, got, x.want)
		}
	}
	all := map[string]int{}
	for _, g := range Goals {
		all[g.ID] = g.Times
	}
	if got := Finished(all); got != 24 {
		t.Errorf("every goal at its number: %d finished, want 24", got)
	}
}

// game is a finished match, told from the point of view of "home".
type game struct {
	res   engine.MatchResult
	team  engine.Lineup
	reads int
}

func (g *game) mine() *engine.InningsResult {
	if g.res.Innings[0].BattingSide == "home" {
		return &g.res.Innings[0]
	}
	return &g.res.Innings[1]
}

func (g *game) theirs() *engine.InningsResult {
	if g.res.Innings[0].BattingSide == "home" {
		return &g.res.Innings[1]
	}
	return &g.res.Innings[0]
}

// plain is a win by a few runs, or in the last over of a chase, that moves no
// goal but the ones for winning.
func plain(first bool) *game {
	g := &game{}
	g.res.Winner, g.res.Pitch = "home", engine.PitchBalanced
	bat, bowl := "home", "away"
	if !first {
		bat, bowl = bowl, bat
	}
	g.res.Innings[0] = engine.InningsResult{BattingSide: bat, BowlingSide: bowl}
	g.res.Innings[1] = engine.InningsResult{BattingSide: bowl, BowlingSide: bat}
	*g.mine() = engine.InningsResult{BattingSide: "home", BowlingSide: "away", Runs: 45, Wickets: 3, Balls: 30}
	*g.theirs() = engine.InningsResult{BattingSide: "away", BowlingSide: "home", Runs: 44, Wickets: 2, Balls: 30}
	for i, role := range []engine.Role{engine.RoleBAT, engine.RoleBAT, engine.RoleBAT, engine.RoleWK, engine.RoleAR, engine.RoleBOWL, engine.RoleBOWL} {
		g.team.Cards = append(g.team.Cards, engine.Card{ID: string(rune('a' + i)), Role: role, Rarity: engine.RarityGold, Country: "IND"})
	}
	g.team.Cards[0].Rarity = engine.RarityLegend
	g.team.CaptainID = "a"
	return g
}

func (g *game) met() []string { return Met(g.res, "home", g.team, g.reads) }

func TestMetPlainWin(t *testing.T) {
	if got, want := plain(true).met(), []string{"win", "first", "captains"}; !slices.Equal(got, want) {
		t.Errorf("after batting first: %v, want %v", got, want)
	}
	if got, want := plain(false).met(), []string{"win", "chase", "captains"}; !slices.Equal(got, want) {
		t.Errorf("after batting second: %v, want %v", got, want)
	}
}

func TestMetOnlyForTheWinner(t *testing.T) {
	g := plain(true)
	if got := Met(g.res, "away", g.team, 9); len(got) > 0 {
		t.Errorf("the loser moved %v", got)
	}
	g.res.Winner = "tie"
	for _, side := range []string{"home", "away"} {
		if got := Met(g.res, side, g.team, 9); len(got) > 0 {
			t.Errorf("a tie moved %v for %s", got, side)
		}
	}
}

// Each goal just inside its limit and just outside.
func TestMet(t *testing.T) {
	pitch := func(p engine.Pitch) func(*game) { return func(g *game) { g.res.Pitch = p } }
	cards := func(n int, change func(c *engine.Card, i int)) func(*game) {
		return func(g *game) {
			for i := range n {
				change(&g.team.Cards[i], i)
			}
		}
	}
	batter := func(runs int) func(*game) {
		return func(g *game) {
			g.mine().Batters = []engine.BatterScore{{Runs: 3}, {Runs: runs}}
			g.theirs().Batters = []engine.BatterScore{{Runs: 40}}
		}
	}
	sixes := func(a, b int) func(*game) {
		return func(g *game) {
			g.mine().Batters = []engine.BatterScore{{Sixes: a}, {Sixes: b}}
			g.theirs().Batters = []engine.BatterScore{{Sixes: 6}}
		}
	}
	bowlers := func(mine, theirs []int) func(*game) {
		return func(g *game) {
			for _, n := range mine {
				g.theirs().Bowlers = append(g.theirs().Bowlers, engine.BowlerScore{Wickets: n})
			}
			for _, n := range theirs {
				g.mine().Bowlers = append(g.mine().Bowlers, engine.BowlerScore{Wickets: n})
			}
		}
	}
	fielder := func(mine, theirs engine.FielderScore) func(*game) {
		return func(g *game) {
			g.theirs().Fielders = []engine.FielderScore{{Catches: 2}, mine}
			g.mine().Fielders = []engine.FielderScore{theirs}
		}
	}
	country := func(names ...string) func(*game) {
		return func(g *game) {
			for i, n := range names {
				g.team.Cards[i].Country = n
			}
		}
	}
	rarity := func(r engine.Rarity) func(*engine.Card, int) {
		return func(c *engine.Card, _ int) { c.Rarity = r }
	}
	// ball is a dismissal in the innings where the player bats or bowls.
	ball := func(over int, bowling bool) func(*game) {
		return func(g *game) {
			inn := 0
			if (g.res.Innings[0].BattingSide == "home") == bowling {
				inn = 1
			}
			g.res.Balls = []engine.BallEvent{{Innings: inn, Over: over}, {Innings: inn, Over: over, Dismissal: &engine.Dismissal{}}}
		}
	}
	for _, x := range []struct {
		id      string
		chasing bool
		in, out func(*game)
	}{
		{"bat25", false, batter(25), batter(24)},
		{"sixes", false, sixes(3, 1), sixes(2, 1)},
		{"wickets", false, func(g *game) { g.theirs().Wickets = 4 }, func(g *game) { g.theirs().Wickets, g.mine().Wickets = 3, 5 }},
		{"green", false, pitch(engine.PitchGreen), pitch(engine.PitchDusty)},
		{"dusty", false, pitch(engine.PitchDusty), pitch(engine.PitchFlat)},
		{"flat", false, pitch(engine.PitchFlat), pitch(engine.PitchBalanced)},
		{"bowlers", false, bowlers([]int{1, 1, 1}, nil), bowlers([]int{2, 0, 1}, []int{1, 1, 1})},
		{"nolegend", false, cards(1, rarity(engine.RarityGold)), cards(6, func(c *engine.Card, i int) {})},
		{"reads", false, func(g *game) { g.reads = 5 }, func(g *game) { g.reads = 4 }},
		{"early", true, func(g *game) { g.mine().Balls = 24 }, func(g *game) { g.mine().Balls = 25 }},
		{"early", false, nil, func(g *game) { g.mine().Balls = 20 }},
		{"hands", false, fielder(engine.FielderScore{RunOuts: 1}, engine.FielderScore{}), fielder(engine.FielderScore{Catches: 1}, engine.FielderScore{RunOuts: 1, Stumpings: 1})},
		{"hands", true, fielder(engine.FielderScore{Stumpings: 1}, engine.FielderScore{}), fielder(engine.FielderScore{}, engine.FielderScore{Stumpings: 1})},
		{"humble", false, cards(3, func(c *engine.Card, i int) {
			c.Rarity = []engine.Rarity{engine.RaritySilver, engine.RarityBronze, engine.RaritySilver}[i]
		}), cards(2, rarity(engine.RaritySilver))},
		{"bowler3", false, bowlers([]int{0, 3}, nil), bowlers([]int{2, 2}, []int{3})},
		{"margin", false, func(g *game) { g.theirs().Runs = 35 }, func(g *game) { g.theirs().Runs = 36 }},
		{"safe", false, func(g *game) { g.mine().Wickets = 1 }, func(g *game) { g.mine().Wickets, g.theirs().Wickets = 2, 0 }},
		{"countries", false, country("IND", "AUS", "ENG", "NZ", "SA"), country("IND", "AUS", "ENG", "NZ", "AUS")},
		{"fifty", false, func(g *game) { g.mine().Runs = 50 }, func(g *game) { g.mine().Runs, g.theirs().Runs = 49, 48 }},
		{"hold", true, func(g *game) { g.theirs().Runs = 40 }, func(g *game) { g.theirs().Runs = 41 }},
		{"bowlcap", false, func(g *game) { g.team.CaptainID = "f" }, func(g *game) { g.team.CaptainID = "e" }},
		{"strike", false, ball(0, true), ball(1, true)},
		{"strike", true, ball(0, true), ball(0, false)},
		{"strike", false, nil, ball(0, false)},
	} {
		if x.in != nil {
			g := plain(!x.chasing)
			x.in(g)
			if got := g.met(); !slices.Contains(got, x.id) {
				t.Errorf("%s (chasing %v): not counted, only %v", x.id, x.chasing, got)
			}
		}
		g := plain(!x.chasing)
		x.out(g)
		if got := g.met(); slices.Contains(got, x.id) {
			t.Errorf("%s (chasing %v): counted just outside its limit", x.id, x.chasing)
		}
	}
}

// A tie decided by a Super Over is a win, but nothing in the Super Over itself
// counts, and the scores in the main innings were level.
func TestMetSuperOver(t *testing.T) {
	for _, first := range []bool{true, false} {
		g := plain(first)
		g.mine().Runs = 44  // level
		g.mine().Balls = 20 // all out early
		over := engine.InningsResult{BattingSide: "home", BowlingSide: "away", Runs: 25, Batters: []engine.BatterScore{{Runs: 25, Sixes: 4}}}
		reply := engine.InningsResult{BattingSide: "away", BowlingSide: "home", Runs: 1, Wickets: 2,
			Bowlers: []engine.BowlerScore{{Wickets: 3}}, Fielders: []engine.FielderScore{{RunOuts: 1}}}
		g.res.SuperOver = &engine.SuperOverResult{Winner: "home", Decider: "runs", Innings: [2]engine.InningsResult{over, reply}}
		g.res.Balls = []engine.BallEvent{{Innings: 2, Dismissal: &engine.Dismissal{}}, {Innings: 3, Dismissal: &engine.Dismissal{}}}
		want := []string{"win", "chase", "captains"}
		if first {
			want[1] = "first"
		}
		if got := g.met(); !slices.Equal(got, want) {
			t.Errorf("batting first %v: %v, want %v", first, got, want)
		}
	}
}

// Real matches, with goals worked out a second way from the ball log. It keeps
// Met honest about which innings is which and about calls that were reviewed.
func TestMetAgreesWithTheBalls(t *testing.T) {
	byRole := map[engine.Role][]engine.Card{}
	for _, c := range seedcatalog.All() {
		seedcatalog.Enrich(&c)
		byRole[c.Role] = append(byRole[c.Role], c)
	}
	team := func(side string, n int) engine.Lineup {
		var cs []engine.Card
		for _, x := range engine.TeamShape {
			for i := range x.Count {
				c := byRole[x.Role][(7*n+i)%len(byRole[x.Role])]
				c.ID = side + c.PlayerID
				cs = append(cs, c)
			}
		}
		return engine.Lineup{UserID: side, Cards: cs, BattingOrder: engine.DefaultBattingOrder(cs), BowlingPlan: engine.DefaultBowlingPlan(cs)}
	}
	seen, superOvers := map[string]int{}, 0
	for seed := int64(1); seed <= 1500; seed++ {
		lineups := map[string]engine.Lineup{"home": team("home", int(seed)), "away": team("away", int(seed)+3)}
		res, err := engine.Simulate(seed, lineups["home"], lineups["away"], engine.TossResult{})
		if err != nil {
			t.Fatal(err)
		}
		if res.SuperOver != nil {
			superOvers++
		}
		for side, lu := range lineups {
			met := Met(res, side, lu, 0)
			if res.Winner != side {
				if len(met) > 0 {
					t.Fatalf("seed %d: %s didn't win but moved %v", seed, side, met)
				}
				continue
			}
			mine := map[string]bool{}
			for _, c := range lu.Cards {
				mine[c.ID] = true
			}
			sixes, wickets, runs := 0, 0, map[bool]int{}
			strike, chased := false, res.Balls[0].StrikerID != "" && !mine[res.Balls[0].StrikerID]
			for _, b := range res.Balls {
				if b.Innings > 1 {
					continue
				}
				batting := mine[b.StrikerID]
				runs[batting] = b.Score
				switch {
				case batting && b.Outcome == engine.OutcomeSix:
					sixes++
				case !batting:
					wickets = b.Wickets
					strike = strike || b.Over == 0 && b.Wickets > 0
				}
			}
			for id, want := range map[string]bool{
				"win": true, "chase": chased, "first": !chased, "sixes": sixes >= 4, "wickets": wickets >= 4, "strike": strike,
				"fifty": runs[true] >= 50, "hold": runs[false] <= 40, "margin": !chased && runs[true]-runs[false] >= 10,
			} {
				if got := slices.Contains(met, id); got != want {
					t.Errorf("seed %d, %s: %s is %v, but the balls say %v", seed, side, id, got, want)
				} else if got {
					seen[id]++
				}
			}
		}
	}
	for _, id := range []string{"chase", "first", "sixes", "wickets", "strike", "fifty", "hold", "margin"} {
		if seen[id] < 20 {
			t.Errorf("%s came up only %d times", id, seen[id])
		}
	}
	if superOvers < 5 {
		t.Errorf("only %d Super Overs", superOvers)
	}
}
