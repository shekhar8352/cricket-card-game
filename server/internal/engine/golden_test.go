package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

// goldenSimulate is the hash of goldenHash's matches as the engine plays
// them with every call left to the captains. Change it only for a change
// that is meant to alter auto play.
const goldenSimulate = "861f71de5165e765fdaeb4940ecec75877d06a88932eae26431a0bff24a44918"

// goldenHash plays 150 matches with every call left to the captains and
// hashes the results. Player of the match is blanked: ties are broken in
// map order (see TestSimulateDeterministicAcrossSeeds).
func goldenHash(t *testing.T) string {
	t.Helper()
	h := sha256.New()
	play := func(seed int64, home, away Lineup) {
		res, err := Simulate(seed, home, away, TossResult{})
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		res.POTM = ""
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(b)
	}
	for seed := int64(1); seed <= 100; seed++ {
		play(seed, makeXI("h", 0), makeXI("a", 0))
	}
	for seed := int64(1); seed <= 50; seed++ {
		play(seed, makeXI("h", 6), makeXI("a", 0))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Every call left to the captains must play exactly as today.
func TestSimulateGolden(t *testing.T) {
	if got := goldenHash(t); got != goldenSimulate {
		t.Fatalf("auto-played matches changed: hash %s, want %s", got, goldenSimulate)
	}
}

// goldenPlans is the hash of goldenPlansHash's matches: pre-match plans,
// break calls, a new order at the break and Super Overs, the way bot and
// tournament matches use them. Change it only for a change that is meant
// to alter those.
const goldenPlans = "65a852727a9233ecf21ba418ca8a3f12f02d1e2ec83867961061bdb3c3cdd1c0"

// goldenPlansHash plays 240 matches through the plans flow. Home works
// through every pre-match plan pair and break call in turn; away's captain
// picks its own. At the break the chasing side may reverse its order after
// the openers and the defending side may reverse its bowling plan.
func goldenPlansHash(t *testing.T) string {
	t.Helper()
	var bats, bowls []BreakCall
	bats, bowls = append(bats, CallCaptain), append(bowls, CallCaptain)
	for _, d := range BreakCalls {
		if d.Side == "bat" {
			bats = append(bats, d.Code)
		} else {
			bowls = append(bowls, d.Code)
		}
	}
	h := sha256.New()
	superOvers := 0
	for i := 0; i < 240; i++ {
		seed := int64(9000 + i)
		home, away := makeXI("h", []int{0, 3, 0, 6}[i%4]), makeXI("a", 0)
		home.BatPlan, home.BowlPlan = bats[i%len(bats)], bowls[(i/len(bats))%len(bowls)]
		away.BatPlan, away.BowlPlan = AutoPlans(seed, away)
		fi, err := SimulateFirstInnings(seed, home, away, TossResult{})
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		chasing, defending := &home, &away
		if fi.SecondSide == "away" {
			chasing, defending = &away, &home
		}
		if i%2 == 0 {
			o := append([]string(nil), chasing.BattingOrder...)
			for a, b := 2, len(o)-1; a < b; a, b = a+1, b-1 {
				o[a], o[b] = o[b], o[a]
			}
			chasing.BattingOrder = o
		}
		if i%3 == 0 {
			p := append([]string(nil), defending.BowlingPlan...)
			for a, b := 0, len(p)-1; a < b; a, b = a+1, b-1 {
				p[a], p[b] = p[b], p[a]
			}
			defending.BowlingPlan = p
		}
		homeCall := bowls[i%len(bowls)]
		if fi.RoleOf("home") == "chase" {
			homeCall = bats[(i/2)%len(bats)]
		}
		res, err := SimulateSecondInnings(seed, home, away, fi, homeCall, AutoBreakCall(seed, away, fi, "away"))
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if res.Winner == "tie" {
			superOvers++
			if res, err = SimulateSuperOver(seed, home, away, res, AutoSuperOverPicks(home), AutoSuperOverPicks(away)); err != nil {
				t.Fatalf("seed %d super over: %v", seed, err)
			}
		}
		res.POTM = ""
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(b)
	}
	t.Logf("240 matches with plans, %d Super Overs", superOvers)
	return hex.EncodeToString(h.Sum(nil))
}

// Plans, break calls and break-time order changes must play exactly as today.
func TestPlansGolden(t *testing.T) {
	if got := goldenPlansHash(t); got != goldenPlans {
		t.Fatalf("matches with plans changed: hash %s, want %s", got, goldenPlans)
	}
}
