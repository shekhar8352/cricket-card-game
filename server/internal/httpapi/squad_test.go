package httpapi

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

func TestSquadReportsSwaps(t *testing.T) {
	s, ctx := testServer(t), context.Background()
	name, me := signUp(t, s)
	u, err := s.Store.UserByName(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if got := getJSON(t, s, "/squad", me.Token); !reflect.DeepEqual(got["swaps"], []any{}) {
		t.Errorf("nothing saved: swaps %v, want []", got["swaps"])
	}

	// A legal team, straight from the starter pack.
	req, err := s.Match.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Match.SaveDefault(ctx, u, req); err != nil {
		t.Fatal(err)
	}
	got := getJSON(t, s, "/squad", me.Token)
	if !reflect.DeepEqual(got["swaps"], []any{}) || !reflect.DeepEqual(got["cardIds"], anys(req.CardIDs)) || got["captainId"] != req.CaptainID {
		t.Errorf("a legal team came back changed: %v", got)
	}

	// The same team with the first batter's second copy in place of the second.
	first, err := s.Store.CardByID(ctx, uuid.MustParse(req.CardIDs[0]))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Store.InsertCard(ctx, u.ID, first.PlayerID, first.Rarity, 1)
	if err != nil {
		t.Fatal(err)
	}
	sq, err := s.Store.Squad(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]uuid.UUID{sq.CardIDs, sq.BattingOrder} {
		for i := range ids {
			if ids[i].String() == req.CardIDs[1] {
				ids[i] = second.ID
			}
		}
	}
	if err := s.Store.SaveSquad(ctx, u.ID, store.SquadRow{CardIDs: sq.CardIDs, BattingOrder: sq.BattingOrder, BowlingPlan: sq.BowlingPlan, CaptainID: &second.ID}); err != nil {
		t.Fatal(err)
	}
	got = getJSON(t, s, "/squad", me.Token)
	if want := []any{map[string]any{"out": second.ID.String(), "in": req.CardIDs[1]}}; !reflect.DeepEqual(got["swaps"], want) {
		t.Errorf("swaps %v, want %v", got["swaps"], want)
	}
	if !reflect.DeepEqual(got["cardIds"], anys(req.CardIDs)) || got["captainId"] != req.CardIDs[0] {
		t.Errorf("the squad page gets %v, want the repaired team %v", got, req.CardIDs)
	}

	// Their public profile shows the same seven.
	profile := getJSON(t, s, "/users/"+u.ID.String(), me.Token)["squad"].(map[string]any)
	if !reflect.DeepEqual(profile["battingOrder"], anys(req.BattingOrder)) || !reflect.DeepEqual(profile["bowlingPlan"], anys(req.BowlingPlan)) || profile["captainId"] != req.CardIDs[0] {
		t.Errorf("the profile shows %v, want the repaired team %+v", profile, req)
	}
	if cards := profile["cards"].([]any); len(cards) != 7 || cards[0].(map[string]any)["id"] != req.BattingOrder[0] {
		t.Errorf("the profile shows %d cards, want the repaired seven in batting order", len(cards))
	}
}

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
