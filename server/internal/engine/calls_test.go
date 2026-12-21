package engine

import (
	"reflect"
	"testing"
)

// withMasterstroke gives the side's captain the masterstroke code.
func withMasterstroke(l Lineup, code string) Lineup {
	cards := append([]Card(nil), l.Cards...)
	captain := CaptainOf(l)
	for i := range cards {
		if cards[i].ID == captain.ID {
			cp := CaptaincyOf(cards[i])
			cp.Masterstroke = code
			cards[i].Captaincy = &cp
		}
	}
	l.Cards, l.CaptainID = cards, captain.ID
	return l
}

// AutoCall is exactly what Play does with the call left to the captains:
// as a prediction, and (when its masterstrokes are legal calls) as input.
func TestAutoCallPredictsPlay(t *testing.T) {
	overs, replays, strokes := 0, 0, 0
	for seed := int64(1); seed <= 300; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 50)} {
			bat, bowl := makeXI("h", 0), withMasterstroke(makeXI("a", 0), "trap_set")
			s := mustInnings(t, setup, bat, bowl)
			for !s.Done() {
				d := s.Pending(bat, bowl)
				if d != nil && d.Kind == DecisionNextBatter {
					if err := s.SetNextBatter(bat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if d == nil { // a paused over: its calls stand
					if a := s.AutoCall(bat, bowl, "bat"); a.Approach != s.Mid.Approach {
						t.Fatalf("seed %d: paused over's approach %q, AutoCall %q", seed, s.Mid.Approach, a.Approach)
					}
					if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
						t.Fatal(err)
					}
					continue
				}
				a, b := s.AutoCall(bat, bowl, "bat"), s.AutoCall(bat, bowl, "bowl")
				batOpt, bowlOpt := s.StrokeOptions(bat, bowl)
				clone := roundTrip(t, s)
				want, err := s.Play(bat, bowl, OverInput{})
				if err != nil {
					t.Fatal(err)
				}
				call := s.Calls[len(s.Calls)-1]
				if a.Approach != call.Approach || b.Field != call.Field || b.NextBowler != s.NextBowler ||
					a.Stroke != (call.MasterstrokeBy == "bat") || b.Stroke != (call.MasterstrokeBy == "bowl") {
					t.Fatalf("seed %d over %d: AutoCall bat %+v bowl %+v, played %+v next bowler %s", seed, d.Over+1, a, b, call, s.NextBowler)
				}
				overs++
				if (a.Stroke && batOpt == "") || (b.Stroke && bowlOpt == "") {
					continue // a captain's off-condition masterstroke: not a legal call for a player
				}
				got, err := clone.Play(bat, bowl, OverInput{Bat: &a, Bowl: &b})
				if err != nil {
					t.Fatalf("seed %d over %d: %v", seed, d.Over+1, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("seed %d over %d: playing the captains' calls changed the over", seed, d.Over+1)
				}
				replays++
				if a.Stroke || b.Stroke {
					strokes++
				}
			}
		}
	}
	if replays == 0 || strokes == 0 {
		t.Fatalf("checked %d overs, replayed %d, %d with a masterstroke", overs, replays, strokes)
	}
}

// Both sides can play their masterstroke in the same over, and both apply.
func TestBothMasterstrokesApply(t *testing.T) {
	bat, bowl := makeXI("h", 0), withMasterstroke(makeXI("a", 0), "trap_set")
	s := mustInnings(t, firstInningsSetup(9), bat, bowl)
	batOpt, bowlOpt := s.StrokeOptions(bat, bowl)
	if batOpt != "steady_hands" || bowlOpt != "trap_set" {
		t.Fatalf("stroke options %q %q", batOpt, bowlOpt)
	}
	evs, err := s.Play(bat, bowl, OverInput{Bat: &SideCall{Stroke: true}, Bowl: &SideCall{Stroke: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Masterstroke != "Steady hands" || e.MasterstrokeBy != "bat" || e.BowlStroke != "Trap set" {
			t.Fatalf("ball %d: masterstroke %q by %q, bowl stroke %q", e.Seq, e.Masterstroke, e.MasterstrokeBy, e.BowlStroke)
		}
	}
	if c := s.Calls[0]; c.Masterstroke != "Steady hands" || c.MasterstrokeBy != "bat" || c.BowlStroke != "Trap set" {
		t.Fatalf("recorded call %+v", c)
	}
	if !s.Mem.Used["home"] || !s.Mem.Used["away"] {
		t.Fatalf("used %v", s.Mem.Used)
	}
	finishOver(t, s, bat, bowl)
	if !s.Done() {
		if b, w := s.StrokeOptions(bat, bowl); b != "" || w != "" {
			t.Fatalf("masterstrokes offered again: %q %q", b, w)
		}
	}
}

// A masterstroke that is used, the other side's kind, or off its condition
// can't be called, and refusing changes nothing.
func TestStrokeRejected(t *testing.T) {
	refuse := func(name string, s *InningsState, bat, bowl Lineup, in OverInput) {
		t.Helper()
		before := stateJSON(t, s)
		if _, err := s.Play(bat, bowl, in); err == nil {
			t.Errorf("%s: masterstroke accepted", name)
		}
		if stateJSON(t, s) != before {
			t.Fatalf("%s: state changed after the refusal", name)
		}
	}
	batStroke := OverInput{Bat: &SideCall{Stroke: true}}

	bat, bowl := withMasterstroke(makeXI("h", 0), "trap_set"), makeXI("a", 0) // a bowling move
	refuse("wrong side", mustInnings(t, firstInningsSetup(1), bat, bowl), bat, bowl, batStroke)

	bat = withMasterstroke(makeXI("h", 0), "ice_veins") // last over only
	refuse("off condition", mustInnings(t, firstInningsSetup(1), bat, bowl), bat, bowl, batStroke)

	bat = makeXI("h", 0)
	s := mustInnings(t, firstInningsSetup(1), bat, bowl)
	playOver(t, s, bat, bowl, batStroke)
	refuse("already used", s, bat, bowl, batStroke)

	setup := firstInningsSetup(1)
	setup.Overs, setup.MaxWickets, setup.SuperOver = 1, SuperOverWickets, true
	refuse("super over", mustInnings(t, setup, bat, bowl), bat, bowl, batStroke)
}

// Calls must be real calls, made by the side that owns them.
func TestBadCallValues(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(2), bat, bowl)
	before := stateJSON(t, s)
	for name, in := range map[string]OverInput{
		"approach":              {Bat: &SideCall{Approach: "yolo"}},
		"field":                 {Bowl: &SideCall{Field: "nonsense"}},
		"batting sets field":    {Bat: &SideCall{Field: FieldAttack}},
		"bowling sets approach": {Bowl: &SideCall{Approach: ApproachAttack}},
		"batting names bowler":  {Bat: &SideCall{NextBowler: "aar"}},
	} {
		if _, err := s.Play(bat, bowl, in); err == nil {
			t.Errorf("%s: call accepted", name)
		}
		if stateJSON(t, s) != before {
			t.Fatalf("%s: state changed after the refusal", name)
		}
	}
}
