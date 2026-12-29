package match

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// savedCards returns one side's saved cards in a match.
func savedCards(t *testing.T, s *Service, ctx context.Context, matchID uuid.UUID, side string) (store.LineupRow, []engine.Card) {
	t.Helper()
	rows, err := s.Store.Lineups(ctx, matchID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.UserID == side {
			var cs []engine.Card
			if err := json.Unmarshal(r.Snapshot, &cs); err != nil {
				t.Fatal(err)
			}
			return r, cs
		}
	}
	t.Fatalf("no line-up for %s", side)
	return store.LineupRow{}, nil
}

// saveAsBefore rewrites a side's cards the way the version before the 2026-12
// ratings change saved them: other skills, and no growth mark.
func saveAsBefore(t *testing.T, s *Service, ctx context.Context, matchID uuid.UUID, side string) []engine.Card {
	t.Helper()
	row, cs := savedCards(t, s, ctx, matchID, side)
	for i := range cs {
		cs[i].Growth = 0
		cs[i].Attrs.Technique, cs[i].Attrs.Accuracy = 99, 99
	}
	row.Snapshot, _ = json.Marshal(cs)
	if err := s.Store.UpsertLineup(ctx, row); err != nil {
		t.Fatal(err)
	}
	return cs
}

func lockDefault(t *testing.T, s *Service, ctx context.Context, u store.User, matchID uuid.UUID) {
	t.Helper()
	req, err := s.DefaultLineup(ctx, u, engine.PitchBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LockLineup(ctx, u, matchID, req); err != nil {
		t.Fatal(err)
	}
}

// checkRenewed checks that a side kept its team and levels but has the current
// skills, scaled for a bot's arena ("" for a player's team).
func checkRenewed(t *testing.T, s *Service, ctx context.Context, matchID uuid.UUID, side, arena string, before []engine.Card) {
	t.Helper()
	players, err := s.Store.Players(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base := map[string]engine.Attributes{}
	for _, p := range players {
		base[p.PlayerID] = p.Attrs
	}
	_, after := savedCards(t, s, ctx, matchID, side)
	if len(after) != len(before) {
		t.Fatalf("%s has %d cards, had %d", side, len(after), len(before))
	}
	for i, c := range after {
		b := before[i]
		if c.ID != b.ID || c.PlayerID != b.PlayerID || c.Level != b.Level || c.Rarity != b.Rarity || c.CaptainRep != b.CaptainRep {
			t.Errorf("%s: %s changed beyond its skills: %+v, was %+v", side, c.Name, c, b)
		}
		want := base[c.PlayerID]
		if arena != "" {
			want = bot.Boost(want, arena)
		}
		if c.Growth != engine.GrowthGap || c.Attrs != want {
			t.Errorf("%s: %s starts with growth %d and skills %+v, want %d and %+v", side, c.Name, c.Growth, c.Attrs, engine.GrowthGap, want)
		}
	}
}

// A bot match made before the release and locked after it must not set old
// strengths against new ones.
func TestServiceOldBotTeamRenewedAtStart(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	u.Trophies = trophy.NextAfter("Mythic").MinTrophy // Hall of Fame, where the boost matters most
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	before := saveAsBefore(t, s, ctx, m.ID, "bot")
	lockDefault(t, s, ctx, u, m.ID)
	checkRenewed(t, s, ctx, m.ID, "bot", "Hall of Fame", before)
}

// The same when one player locked in before the release and the other after.
func TestServiceOldPlayerTeamRenewedAtStart(t *testing.T) {
	s, ctx := testService(t)
	a, b := newPlayer(t, s, ctx), newPlayer(t, s, ctx)
	m, err := s.Store.InsertMatch(ctx, store.MatchRow{HomeUserID: a.ID, AwayUserID: &b.ID, Status: StatusLineup, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	lockDefault(t, s, ctx, a, m.ID)
	before := saveAsBefore(t, s, ctx, m.ID, a.ID.String())
	lockDefault(t, s, ctx, b, m.ID)
	checkRenewed(t, s, ctx, m.ID, a.ID.String(), "", before)
}

// A bot made by this version keeps the exact cards it was given.
func TestServiceNewBotTeamUntouchedAtStart(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m, _, err := s.CreateBotMatch(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	was, _ := savedCards(t, s, ctx, m.ID, "bot")
	lockDefault(t, s, ctx, u, m.ID)
	if now, _ := savedCards(t, s, ctx, m.ID, "bot"); string(now.Snapshot) != string(was.Snapshot) {
		t.Errorf("the bot's cards changed at the start:\n%s\nwere\n%s", now.Snapshot, was.Snapshot)
	}
}
