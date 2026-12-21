package match

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func TestCallReqToAnswer(t *testing.T) {
	yes, no := true, false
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
		{"a call with a card", CallReq{Seq: 5, Approach: "attack", Card: "rotate_strike"},
			Answer{Side: "home", Source: "player", Call: &engine.SideCall{Approach: engine.ApproachAttack, Card: "rotate_strike"}}},
		{"captain decides, card and all", CallReq{Seq: 5, Captain: true, Card: "rotate_strike"},
			Answer{Side: "home", Source: "captain"}},
		{"next batter with a card is passed through", CallReq{Seq: 5, Batter: "c9", Card: "rotate_strike"},
			Answer{Side: "home", Source: "player", Batter: "c9", Call: &engine.SideCall{Card: "rotate_strike"}}},
		{"review: yes", CallReq{Seq: 6, Review: &yes},
			Answer{Side: "home", Source: "player", Review: &yes}},
		{"review: no", CallReq{Seq: 6, Review: &no},
			Answer{Side: "home", Source: "player", Review: &no}},
		{"review: unsaid", CallReq{Seq: 6},
			Answer{Side: "home", Source: "player"}},
		{"review: captain decides", CallReq{Seq: 6, Captain: true, Review: &yes},
			Answer{Side: "home", Source: "captain"}},
		{"review: with an approach is passed through", CallReq{Seq: 6, Review: &yes, Approach: "attack"},
			Answer{Side: "home", Source: "player", Review: &yes, Call: &engine.SideCall{Approach: engine.ApproachAttack}}},
		{"a review at an over call is passed through", CallReq{Seq: 6, Review: &no},
			Answer{Side: "home", Source: "player", Review: &no, Call: &engine.SideCall{}}},
	} {
		kind := engine.DecisionOver
		if strings.HasPrefix(c.name, "next batter") {
			kind = engine.DecisionNextBatter
		}
		if strings.HasPrefix(c.name, "review:") {
			kind = engine.DecisionReview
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

// A review answer sent as JSON keeps "no" apart from "not said", and what
// match_calls stores comes back as the same answer.
func TestReviewAnswerRoundTrip(t *testing.T) {
	for body, want := range map[string]string{
		`{"seq": 6, "review": true}`:  `{"review":true,"source":"player"}`,
		`{"seq": 6, "review": false}`: `{"review":false,"source":"player"}`,
		`{"seq": 6}`:                  `{"source":"player"}`,
	} {
		var req CallReq
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatal(err)
		}
		row := callRow(uuid.New(), answerRecord(6, engine.DecisionReview, req.answer("home", engine.DecisionReview)))
		if string(row.Payload) != want || row.Kind != "review" || row.Auto {
			t.Errorf("%s stored as %s (kind %s, auto %v), want %s", body, row.Payload, row.Kind, row.Auto, want)
		}
	}
}
