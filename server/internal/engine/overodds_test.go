package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

// The preview and the win chance come from the same odds: every way the
// over can end, valued by the win table, gives the over game's number.
func TestOverOddsMatchesOverGame(t *testing.T) {
	for _, c := range reasonStates {
		st, bat, bowl := reasonState(t, c[0], c[1], c[2], c[3])
		want, err := st.OverGame(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		wm := NewWinModel(st, bat, bowl)
		for i, a := range OverGameApproaches {
			for j, f := range OverGameFields {
				total, value := 0.0, 0.0
				st.overEnds(st.overModel(bat, bowl, a, f, nil, nil), func(legal, wickets, runs int, p float64) {
					total += p
					value += p * wm.At(st.LegalBalls+legal, st.Wickets+wickets, st.Runs+runs)
				})
				if math.Abs(total-1) > 1e-9 || math.Abs(value-want[i][j]) > 1e-9 {
					t.Errorf("%v %s/%s: chances sum to %v, value %v; want 1 and %v", c, a, f, total, value, want[i][j])
				}
			}
		}
	}
}

// Overs played out with each pair of calls agree with the preview, also when
// the target or the last wicket often ends the over early.
func TestOverOddsMatchesPlay(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const n = 4000
	for _, c := range [][4]int{{0, 0, 0, 0}, {0, 2, 1, 0}, {1, 2, 2, 0}, {1, 4, 2, 1}, {0, 4, 5, 0}} {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			t.Parallel()
			st, bat, bowl := reasonState(t, c[0], c[1], c[2], c[3])
			saved, err := json.Marshal(st)
			if err != nil {
				t.Fatal(err)
			}
			grid, err := st.OverOdds(bat, bowl, "", "")
			if err != nil {
				t.Fatal(err)
			}
			for i, a := range OverGameApproaches {
				for j, f := range OverGameFields {
					counts, wickets := make([]int, overGameRunsCap+1), 0
					for k := 0; k < n; k++ {
						var s InningsState
						if err := json.Unmarshal(saved, &s); err != nil {
							t.Fatal(err)
						}
						s.Seed = int64(k + 1)
						playOver(t, &s, bat, bowl, OverInput{Bat: &SideCall{Approach: a}, Bowl: &SideCall{Field: f}})
						counts[min(overGameRunsCap, s.Runs-st.Runs)]++
						if s.Wickets > st.Wickets {
							wickets++
						}
					}
					quartile := func(share float64) int {
						seen := 0
						for r, x := range counts {
							if seen += x; float64(seen) >= share*n {
								return r
							}
						}
						return overGameRunsCap
					}
					got := grid[i][j]
					for q, share := range []float64{OddsRunsLow, OddsRunsHigh} {
						if d := quartile(share) - got.Runs[q]; d < -1 || d > 1 {
							t.Errorf("%s/%s: %v of overs bring up to %d, the preview says %d", a, f, share, quartile(share), got.Runs[q])
						}
					}
					_, chance := st.overChances(st.overModel(bat, bowl, a, f, nil, nil))
					if played := float64(wickets) / n; math.Abs(played-chance) > 0.04 {
						t.Errorf("%s/%s: a wicket in %.3f of overs, the preview says %.3f", a, f, played, chance)
					}
					if want := int(math.Floor(chance*10 + 0.5)); got.Wicket != want {
						t.Errorf("%s/%s: %d in 10 shown for a chance of %.3f", a, f, got.Wicket, chance)
					}
				}
			}
		})
	}
}

// Tactic cards show in the preview, and only where they can be played.
func TestOverOddsWithCards(t *testing.T) {
	attackField, goBig := 2, 2
	none, saver := 0, 0
	for _, c := range reasonStates {
		st, bat, bowl := reasonState(t, c[0], c[1], c[2], c[3])
		before := stateJSON(t, st)
		plain, err := st.OverOdds(bat, bowl, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if stateJSON(t, st) != before {
			t.Fatalf("%v: the preview changed the state", c)
		}
		digIn, _ := TacticCardByCode("dig_in")
		for i, a := range OverGameApproaches {
			_, without := st.overChances(st.overModel(bat, bowl, a, FieldAttack, nil, nil))
			_, with := st.overChances(st.overModel(bat, bowl, a, FieldAttack, &digIn, nil))
			if with >= without {
				t.Errorf("%v %s: Dig in takes the wicket chance from %.3f to %.3f", c, a, without, with)
			}
			grid, err := st.OverOdds(bat, bowl, "dig_in", "")
			if err != nil {
				t.Fatal(err)
			}
			if grid[i][attackField].Wicket > plain[i][attackField].Wicket {
				t.Errorf("%v %s: Dig in shows %d in 10, without it %d", c, a, grid[i][attackField].Wicket, plain[i][attackField].Wicket)
			}
		}
		rope, err := st.OverOdds(bat, bowl, "", "run_saver")
		if err != nil {
			t.Fatal(err)
		}
		for j := range OverGameFields {
			none += plain[goBig][j].Runs[1]
			saver += rope[goBig][j].Runs[1]
		}

		spinner := CardByID(bowl.Cards, st.NextBowler).BowlType == BowlSpin
		for code, needsSpin := range map[string]bool{"take_on_spin": true, "bouncer_barrage": false} {
			batCard, bowlCard := code, ""
			if !needsSpin {
				batCard, bowlCard = "", code
			}
			if _, err := st.OverOdds(bat, bowl, batCard, bowlCard); (err == nil) != (spinner == needsSpin) {
				t.Errorf("%v: %s with a spinner on %v: %v", c, code, spinner, err)
			}
		}
		if _, err := st.OverOdds(bat, bowl, "run_saver", ""); err == nil {
			t.Errorf("%v: a bowling card was taken from the batting side", c)
		}
	}
	if saver >= none {
		t.Errorf("Run-saver field leaves the top of Go big's runs at %d in all, %d without it", saver, none)
	}

	// Nothing to preview while an over is under way.
	st, bat, bowl := reasonState(t, 0, 0, 0, 0)
	st.Mid = &OverInProgress{}
	if _, err := st.OverOdds(bat, bowl, "", ""); err == nil {
		t.Error("odds given with no over call open")
	}
}

func BenchmarkOverOdds(b *testing.B) {
	bat, bowl := ReferenceSeven("h"), ReferenceSeven("a")
	st, err := NewInnings(firstInningsSetup(1), bat, bowl)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if _, err := st.OverOdds(bat, bowl, "", ""); err != nil {
			b.Fatal(err)
		}
	}
}
