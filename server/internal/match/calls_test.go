package match

import (
	"errors"
	"reflect"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func TestCallReqToAnswer(t *testing.T) {
	for _, c := range []struct {
		name string
		req  CallReq
		want Answer
	}{
		{"batting call", CallReq{Seq: 3, Approach: "attack", Stroke: true},
			Answer{Side: "home", Source: "player", Call: &engine.SideCall{Approach: engine.ApproachAttack, Stroke: true}}},
		{"bowling call", CallReq{Seq: 3, Field: "defend", NextBowler: "b7"},
			Answer{Side: "home", Source: "player", Call: &engine.SideCall{Field: engine.FieldDefend, NextBowler: "b7"}}},
		{"captain decides", CallReq{Seq: 3, Captain: true, Approach: "attack"},
			Answer{Side: "home", Source: "captain"}},
		{"a batting side's field is passed through", CallReq{Seq: 3, Approach: "defend", Field: "attack"},
			Answer{Side: "home", Source: "player", Call: &engine.SideCall{Approach: engine.ApproachDefend, Field: engine.FieldAttack}}},
		{"next batter", CallReq{Seq: 4, Batter: "c9"},
			Answer{Side: "home", Source: "player", Batter: "c9"}},
		{"an empty over call", CallReq{Seq: 5},
			Answer{Side: "home", Source: "player", Call: &engine.SideCall{}}},
	} {
		kind := engine.DecisionOver
		if c.name == "next batter" {
			kind = engine.DecisionNextBatter
		}
		if got := c.req.answer("home", kind); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v (call %+v), want %+v (call %+v)", c.name, got, got.Call, c.want, c.want.Call)
		}
	}

	// Check refuses the batting side's field at a real decision.
	home, away := testSides(11)
	l, _, err := NewLive(11, home, away, "")
	if err != nil {
		t.Fatal(err)
	}
	req := CallReq{Seq: l.Pending.Seq, Approach: "defend", Field: "attack"}
	if err := l.Check(req.Seq, req.answer(l.Inn.BatSide, engine.DecisionOver)); err == nil {
		t.Fatal("a batting side's field was accepted")
	}
	if err := l.Check(req.Seq, CallReq{Seq: req.Seq, Captain: true}.answer(l.Inn.BatSide, engine.DecisionOver)); err != nil {
		t.Fatalf("captain decides: %v", err)
	}
	if !errors.Is(l.Check(req.Seq-1, req.answer(l.Inn.BatSide, engine.DecisionOver)), ErrStaleCall) {
		t.Fatal("an old seq was not stale")
	}
}
