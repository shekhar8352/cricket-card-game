package httpapi

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/cards"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/match"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

var (
	matrixOnce sync.Once
	matrix     []engine.MatrixCell
)

// seasonRules is the season part of the rules page: null until one is announced.
func seasonRules(c season.Calendar) any {
	dates := match.SeasonDates(c, time.Now())
	if dates.Now == nil && dates.Next == nil {
		return nil
	}
	roles := map[engine.Role]int{}
	for _, p := range season.RolePlaces {
		roles[p.Role] = p.Count
	}
	rarities := map[engine.Rarity]int{}
	before := 0
	for _, p := range season.RarityPlaces { // running totals
		rarities[p.Rarity], before = p.Total-before, p.Total
	}
	goals := []map[string]any{}
	for _, g := range season.Goals {
		goals = append(goals, map[string]any{"id": g.ID, "week": g.Week, "times": g.Times, "text": g.Text})
	}
	number := 0 // the season being played, or else the one announced
	if dates.Next != nil {
		number = dates.Next.Number
	}
	if dates.Now != nil {
		number = dates.Now.Number
	}
	return map[string]any{
		"now": dates.Now, "next": dates.Next, "weeks": season.Weeks, "size": season.Size, "weekLimits": season.WeekLimits,
		"rolePlaces": roles, "rarityPlaces": rarities, "botLegends": season.RarityPlaces[0].Total,
		"creditShare": season.CreditShare, "creditMax": season.CreditMax, "trophies": seasonTrophies(),
		"goals": map[string]any{"need": season.GoalsNeeded, "list": goals}, "legends": legendCards(seedcatalog.LegendsOf(number)),
	}
}

// seasonTrophies is how trophies work during a season, with worked examples.
func seasonTrophies() any {
	examples, starts := []map[string]int{}, []map[string]int{}
	for _, lead := range []int{-200, 0, 100, 200, 400} { // over the opponent
		examples = append(examples, map[string]int{"lead": lead, "win": trophy.SeasonDelta(lead, 0, true), "loss": trophy.SeasonDelta(lead, 0, false)})
	}
	for _, old := range []int{600, 1200, 2000, 3000, 4000, 5000, 17000} {
		starts = append(starts, map[string]int{"before": old, "after": trophy.SeasonStart(old)})
	}
	return map[string]any{
		"exchange": trophy.Exchange, "examples": examples, "botCeiling": trophy.BotCeiling, "streakBelow": trophy.StreakBelow,
		"resetLine": trophy.ResetLine, "resetCap": trophy.ResetCap, "starts": starts, "placementSteps": trophy.PlacementSteps,
		"maxMeetings": match.MaxMeetings, "meetingHours": int(match.MeetingWindow.Hours()),
	}
}

// engineModel publishes the numbers the simulation actually uses, so the
// "How matches work" page can never drift from the engine.
func (s *Server) engineModel(w http.ResponseWriter, r *http.Request) {
	matrixOnce.Do(func() { matrix = engine.StrategyMatrix(2000) })

	approaches := map[string]engine.WeightDelta{}
	for k, v := range engine.ApproachEffects {
		approaches[string(k)] = v
	}
	fields := map[string]engine.WeightDelta{}
	for k, v := range engine.FieldEffects {
		fields[string(k)] = v
	}
	rewardOdds := map[string]cards.RewardOdds{}
	for _, a := range trophy.Arenas {
		rewardOdds[a.Name] = cards.OddsForArena(a.Name)
	}
	roles := []engine.Role{engine.RoleBAT, engine.RoleWK, engine.RoleAR, engine.RoleBOWL}
	affinity := map[string]map[string]float64{}
	for _, from := range roles {
		affinity[string(from)] = map[string]float64{}
		for _, to := range roles {
			affinity[string(from)][string(to)] = cards.RoleAffinity(from, to)
		}
	}
	sacrificeXP := map[string]any{
		"base": cards.SacrificeBase, "from": cards.SacrificeFrom, "growth": cards.SacrificeGrowth,
		"min": cards.SacrificeMinXP, "sameMult": cards.SacrificeSameMult, "affinity": affinity,
	}
	arenaBoost := map[string]float64{}
	for _, a := range trophy.Arenas {
		arenaBoost[a.Name] = bot.ArenaBoost(a.Name)
	}
	levelCaps := map[string]int{}
	for _, r := range []engine.Rarity{engine.RarityBronze, engine.RaritySilver, engine.RarityGold, engine.RarityLegend} {
		levelCaps[string(r)] = engine.LevelCap(r)
	}
	writeJSON(w, 200, map[string]any{
		"format": map[string]int{
			"overs": engine.OversPerInnings, "ballsPerOver": engine.BallsPerOver, "maxWickets": engine.MaxWickets,
		},
		"baseWeights": engine.BaseWeights(),
		"skillCurve": map[string]float64{
			"scale": engine.SkillCurveScale, "width": engine.SkillCurveWidth,
		},
		"phases":          engine.PhaseNames,
		"approachEffects": approaches,
		"fieldEffects":    fields,
		"counters":        engine.Counters,
		"matrix":          matrix,
		"pitches":         engine.Pitches,
		"pressure": map[string]int{
			"startsAt": engine.PressureStartsAt, "max": engine.PressureMax,
		},
		"ballShape": map[string]any{
			"baseWicketByPhase": engine.BaseWicketByPhase, "setBatterAt": engine.SetBatterAt,
			"setBatterEffect": engine.SetBatterEffect, "deathEffect": engine.DeathEffect,
			"pressureDeathExtra": engine.PressureDeathExtra, "wicketKnee": engine.WicketKnee, "wicketMax": engine.WicketMax,
			"deathBowlingFrom": engine.DeathBowlingFrom, "deathBowlingWeight": engine.DeathBowlingWeight,
		},
		"matchup": map[string]any{
			"weakBelow": engine.MatchupWeakBelow, "strongAtLeast": engine.MatchupStrongAtLeast,
			"weakEffect": engine.MatchupWeakEffect, "strongEffect": engine.MatchupStrongEffect,
		},
		"traits": engine.TraitCatalog,
		"winChance": map[string]any{
			"method": engine.WinChanceMethod, "settledLow": engine.WinChanceSettledLow, "settledHigh": engine.WinChanceSettledHigh,
			"shownMin": engine.WinChanceShownMin, "shownMax": engine.WinChanceShownMax,
		},
		"calls": map[string]any{
			"botReadShare": engine.BotReadShare, "missedInARow": match.MissedInARow,
			"overCallGraceSeconds": int(match.OverCallGrace.Seconds()), "nextBatterGraceSeconds": int(match.NextBatterGrace.Seconds()),
			"reviewGraceSeconds": int(match.ReviewGrace.Seconds()), "reviewAppealSeconds": int(match.AppealSeconds),
			"botIdleMinutes": int(match.BotIdle.Minutes()),
		},
		"arenas":     trophy.Arenas,
		"arenaBoost": arenaBoost,
		"trophyRules": map[string]any{
			"buffer": trophy.Buffer, "divisions": trophy.Divisions, "road": trophy.Road(),
			"milestoneFloor": func() map[string]string {
				out := map[string]string{}
				for _, a := range trophy.Arenas[1:] {
					out[a.Name] = string(cards.MilestoneFloor(a.Name))
				}
				return out
			}(),
		},
		"progression": map[string]any{
			"rewardCardsPerWin": match.RewardCardsPerWin,
			"rewardOdds":        rewardOdds,
			"lossXP":            cards.LossXP(),
			"xpPerLevel":        cards.XPToNext(1), // XP to next level = level x this
			"growthShare":       engine.GrowthShare,
			"paths":             engine.Paths(),
			"winTrainingXP":     cards.WinTrainingXP,
			"levelCaps":         levelCaps,
			"performanceXP": map[string]float64{
				"min": cards.PerfXPMin, "perPoint": cards.PerfXPPerPoint, "fromRating": cards.PerfXPFromRating,
			},
			"sacrificeXP":   sacrificeXP,
			"maxSacrifices": match.MaxSacrifices,
		},
		"season":        seasonRules(s.Store.Season),
		"ratings":       engine.Ratings,
		"captain":       engine.Captain,
		"masterstrokes": engine.Masterstrokes,
		"tacticCards":   engine.TacticCards,
		"cardCounters":  engine.CardCounters,
		"tacticHand": map[string]any{
			"size": engine.HandSize, "captainPlayBase": engine.CardPlayBase, "captainPlayTacticsDivisor": engine.CardPlayTacticsDivisor,
		},
		"oddsPreview": map[string]float64{"runsLow": engine.OddsRunsLow, "runsHigh": engine.OddsRunsHigh},
		"momentum": struct {
			engine.MomentumRules
			PlayBase       float64 `json:"captainPlayBase"`
			TacticsDivisor float64 `json:"captainPlayTacticsDivisor"`
		}{engine.MomentumRule, engine.ChargedPlayBase, engine.ChargedPlayTacticsDivisor},
		"reviews": struct {
			engine.ReviewRules
			AppealLBWSpin  float64 `json:"appealLbwSpin"`
			AppealLBWPace  float64 `json:"appealLbwPace"`
			ReviewBase     float64 `json:"captainReviewBase"`
			TacticsDivisor float64 `json:"captainReviewTacticsDivisor"`
		}{engine.ReviewRule, engine.AppealLBWSpin, engine.AppealLBWPace, engine.ReviewBase, engine.ReviewTacticsDivisor},
		"breakCalls": engine.BreakCalls,
		"plans":      map[string]any{"chaseOverrideRRR": engine.ChaseOverrideRRR},
		"conditions": engine.ConditionsList,
		"chemistry":  engine.Chemistry,
		"powerplay": map[string]any{
			"overs": 2, "effect": engine.PowerplayEffect, "defendFieldScale": 0.5, "boundarySaves": false,
		},
		"freeHit": engine.FreeHitEffect,
		"rival":   map[string]any{"dismissals": engine.RivalDismissals, "effect": engine.RivalEdge},
		"superOver": map[string]any{
			"batters": engine.SuperOverBatters, "wickets": engine.SuperOverWickets,
			"graceSeconds": int(match.SuperOverGrace.Seconds()),
		},
		"pause": map[string]int{
			"breakGraceSeconds": int(match.BreakGrace.Seconds()), "lineupGraceSeconds": int(match.LineupGrace.Seconds()),
		},
		"streak": map[string]any{
			"bonus":   map[int]int{2: trophy.StreakBonus(2), 3: trophy.StreakBonus(3), 4: trophy.StreakBonus(4), 5: trophy.StreakBonus(5)},
			"boostAt": trophy.StreakBoostAt,
		},
		"reputation": map[string]int{"perMatch": match.RepPerMatch, "perWin": match.RepPerWin, "readsPerPoint": match.ReadsPerRep, "max": 100,
			"perTactics": engine.Captain.RepPerTactics, "maxTactics": engine.Captain.RepMaxBonus},
	})
}

// engineOdds runs the real per-ball calculation for a hypothetical delivery.
func (s *Server) engineOdds(w http.ResponseWriter, r *http.Request) {
	var req engine.OddsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	if err := engine.ValidateTactics(engine.Tactics{
		BatApproach: []engine.Approach{req.Approach}, FieldPlan: []engine.FieldPlan{req.Field},
	}); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, 200, engine.Odds(req))
}
