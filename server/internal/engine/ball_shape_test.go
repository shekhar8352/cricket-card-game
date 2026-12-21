package engine

import "testing"

// neutralBall is a reference batter (70) against a reference bowler (70),
// balanced plans, balanced pitch, first innings, at the given over.
func neutralBall(over int) (BallInput, *Card) {
	bat := &Card{ID: "bat", Name: "Batter", Role: RoleBAT, BatHand: HandRight, Level: 1,
		Attrs: Attributes{Technique: 70, Power: 70, Timing: 70, VsPace: 70, VsSpin: 70, Temperament: 70, Running: 70}}
	bowl := &Card{ID: "bowl", Name: "Bowler", Role: RoleBOWL, BowlType: BowlPace, Level: 1,
		Attrs: Attributes{Accuracy: 70, Variation: 70, WicketTaking: 70, Movement: 70, DeathBowling: 70}}
	return BallInput{
		Striker: bat, Bowler: bowl, Over: over, Approach: ApproachBalanced, Field: FieldBalanced,
		Pitch: PitchBalanced, Powerplay: PhaseOf(over) == PhasePowerplay,
	}, bat
}

func wicketWeight(in BallInput) int { return ComputeBall(in).Weights()[OutcomeWicket] }

func pressureWicket(in BallInput) int {
	for _, f := range ComputeBall(in).Factors {
		if f.Name == "Pressure" {
			return f.Effect.Wicket
		}
	}
	return 0
}

func TestBaseWicketsByPhase(t *testing.T) {
	pp, mid, death := BaseWicketByPhase[PhaseOf(0)], BaseWicketByPhase[PhaseOf(2)], BaseWicketByPhase[PhaseOf(4)]
	if float64(death) < 1.8*float64(pp) {
		t.Errorf("base wicket weight at the death %d, want at least 1.8 × the powerplay's %d", death, pp)
	}
	if mid != baseWeights().wicket {
		t.Errorf("the base weights carry the middle phase's wicket weight: %d, want %d", baseWeights().wicket, mid)
	}
	in0, _ := neutralBall(0)
	in2, _ := neutralBall(2)
	in4, _ := neutralBall(4)
	w0, w2, w4 := wicketWeight(in0), wicketWeight(in2), wicketWeight(in4)
	if !(w0 < w2 && w2 < w4) {
		t.Errorf("wicket weight by over 1/3/5 = %d/%d/%d, want rising", w0, w2, w4)
	}
}

func TestSetBatterScoresFaster(t *testing.T) {
	fresh, _ := neutralBall(2)
	set := fresh
	set.Faced = SetBatterAt
	wf, ws := ComputeBall(fresh).Weights(), ComputeBall(set).Weights()
	if ws[OutcomeFour]+ws[OutcomeSix] <= wf[OutcomeFour]+wf[OutcomeSix] {
		t.Errorf("set batter boundaries %d, fresh %d: want more", ws[OutcomeFour]+ws[OutcomeSix], wf[OutcomeFour]+wf[OutcomeSix])
	}
	if ws[OutcomeWicket] != wf[OutcomeWicket] {
		t.Errorf("set batter wicket weight %d, fresh %d: want equal", ws[OutcomeWicket], wf[OutcomeWicket])
	}
}

func TestPressureStrongerAtDeath(t *testing.T) {
	mid, _ := neutralBall(2)
	mid.Pressure = 4
	last, _ := neutralBall(4)
	last.Pressure = 4
	pm, pl := pressureWicket(mid), pressureWicket(last)
	if pl <= pm {
		t.Errorf("pressure wickets in the last over %d, in over 3 %d: want more at the death", pl, pm)
	}
	if pm > 2 {
		t.Errorf("pressure wickets after 4 dots in over 3 = %d, want at most 2", pm)
	}
}

// Review Focus 2: everything that raises wickets at once still leaves a
// bounded wicket weight, well below the chance of scoring.
func TestDeathStackBounded(t *testing.T) {
	in, bat := neutralBall(4)
	bat.Attrs.VsPace = MatchupWeakBelow - 10
	in.Innings, in.Target, in.Runs = 1, 30, 10 // 20 off the last over
	in.Pressure = 5
	in.Approach, in.Field = ApproachAttack, FieldAttack
	// Both masterstrokes and both cards on top (Phase 3b Review Focus 5).
	allGuns, _ := MasterstrokeByCode("all_guns")
	barrage, _ := MasterstrokeByCode("pace_barrage")
	ph, _ := TacticCardByCode("pinch_hitter")
	bb, _ := TacticCardByCode("bouncer_barrage")
	in.BatStroke, in.BowlStroke, in.BatCard, in.BowlCard = &allGuns, &barrage, &ph, &bb
	w := ComputeBall(in).Weights()
	runs := w[OutcomeOne] + w[OutcomeTwo] + w[OutcomeThree] + w[OutcomeFour] + w[OutcomeSix]
	if w[OutcomeWicket] > WicketMax {
		t.Errorf("stacked wicket weight %d, want at most WicketMax %d", w[OutcomeWicket], WicketMax)
	}
	if w[OutcomeWicket] >= runs {
		t.Errorf("stacked wicket weight %d against %d for the runs: want fewer", w[OutcomeWicket], runs)
	}
}

// TestNeutralBallIsTheBaseTable: a middle-overs ball between two 70-rated
// cards on balanced plans (skill gap 0, nothing else in play) has exactly the
// base weights How it works shows as "an average ball". A clamp in the
// skill-gap step that sits inside a base weight would cut every ball.
func TestNeutralBallIsTheBaseTable(t *testing.T) {
	in, _ := neutralBall(2)
	c := ComputeBall(in)
	if c.SkillGap != 0 || c.SkillShift != 0 {
		t.Fatalf("neutral ball has skill gap %v, shift %d; want 0, 0", c.SkillGap, c.SkillShift)
	}
	got, want := c.Weights(), BaseWeights()
	for o, w := range want {
		if got[o] != w {
			t.Errorf("%s weight %d, the base table says %d", o, got[o], w)
		}
	}
}

// TestCallsMoveDeathWickets: in the last over, with the batter going big,
// each field call still changes the wicket weight. A hard cap that the
// death stack already reaches would swallow every call's wicket effect.
func TestCallsMoveDeathWickets(t *testing.T) {
	at := func(app Approach, fld FieldPlan) int {
		in, _ := neutralBall(4)
		in.Approach, in.Field = app, fld
		return wicketWeight(in)
	}
	bigBal := at(ApproachAttack, FieldBalanced)
	if got := at(ApproachAttack, FieldAttack); got <= bigBal {
		t.Errorf("Go big, last over: Attack field wicket weight %d, Balanced field %d; want Attack higher", got, bigBal)
	}
	if got := at(ApproachAttack, FieldDefend); got <= bigBal {
		t.Errorf("Go big, last over: Protect the rope (Holing out) wicket weight %d, Balanced field %d; want higher", got, bigBal)
	}
	if safe, strangled := at(ApproachDefend, FieldBalanced), at(ApproachDefend, FieldAttack); strangled <= safe {
		t.Errorf("Play safe, last over: Attack field (Strangled) wicket weight %d, Balanced field %d; want higher", strangled, safe)
	}
}
