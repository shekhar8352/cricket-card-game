package match

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// byRole lists catalogue cricketers of a role, best rated first.
func byRole(t *testing.T, s *Service, ctx context.Context, r engine.Role) []engine.Card {
	t.Helper()
	all, err := s.Store.Players(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out []engine.Card
	for _, c := range all {
		if c.Role == r {
			c.Level, c.Growth = 1, engine.GrowthGap
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return engine.Overall(out[i]) > engine.Overall(out[j]) })
	return out
}

func give(t *testing.T, s *Service, ctx context.Context, u store.User, c engine.Card, level int) string {
	t.Helper()
	row, err := s.Store.InsertCard(ctx, u.ID, c.PlayerID, c.Rarity, level)
	if err != nil {
		t.Fatal(err)
	}
	return row.ID.String()
}

// clubWithRepeat is a player whose saved team has the best batter twice, as
// teams saved before the rule can: seven holds the saved cards (the level 1
// copy second) and spare is their only other batter.
func clubWithRepeat(t *testing.T, s *Service, ctx context.Context) (u store.User, seven []string, spare string) {
	t.Helper()
	u = newPlayer(t, s, ctx)
	dbExec(t, s, `DELETE FROM cards WHERE user_id = $1`, u.ID)
	bat, bowl := byRole(t, s, ctx, engine.RoleBAT), byRole(t, s, ctx, engine.RoleBOWL)
	seven = []string{
		give(t, s, ctx, u, bat[0], 3), give(t, s, ctx, u, bat[0], 1), give(t, s, ctx, u, bat[1], 1),
		give(t, s, ctx, u, byRole(t, s, ctx, engine.RoleWK)[0], 1), give(t, s, ctx, u, byRole(t, s, ctx, engine.RoleAR)[0], 1),
		give(t, s, ctx, u, bowl[0], 1), give(t, s, ctx, u, bowl[1], 1),
	}
	spare = give(t, s, ctx, u, bat[5], 1)
	if err := s.Store.SaveSquad(ctx, u.ID, store.SquadRow{
		CardIDs: parseIDs(seven), BattingOrder: parseIDs(seven),
		BowlingPlan: parseIDs([]string{seven[5], seven[6], seven[5], seven[4], seven[6]}), CaptainID: idPtr(seven[1]),
	}); err != nil {
		t.Fatal(err)
	}
	return u, seven, spare
}

func TestServiceSavedTeamIsRepairedNotRewritten(t *testing.T) {
	s, ctx := testService(t)
	u, seven, spare := clubWithRepeat(t, s, ctx)
	req, swaps, ok, err := s.SavedTeam(ctx, u)
	if err != nil || !ok {
		t.Fatalf("ok %v, %v", ok, err)
	}
	if !reflect.DeepEqual(swaps, []Swap{{seven[1], spare}}) || req.CaptainID != seven[0] {
		t.Errorf("swaps %+v, captain %s; want %s out for %s and captain %s", swaps, req.CaptainID, seven[1], spare, seven[0])
	}
	sq, err := s.Store.Squad(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(strs(sq.CardIDs), seven) {
		t.Errorf("the stored team changed to %v, %v", sq.CardIDs, err)
	}
	nobody := newPlayer(t, s, ctx)
	if _, _, ok, err := s.SavedTeam(ctx, nobody); ok || err != nil {
		t.Errorf("nothing saved: ok %v, %v", ok, err)
	}
}

func TestStaleLineupUsesRepairedTeam(t *testing.T) {
	s, ctx := testService(t)
	u, seven, spare := clubWithRepeat(t, s, ctx)
	rival := newPlayer(t, s, ctx)
	m, err := s.CreateRoom(ctx, rival)
	if err != nil {
		t.Fatal(err)
	}
	if m, err = s.JoinRoom(ctx, u, *m.RoomCode); err != nil {
		t.Fatal(err)
	}
	lockDefault(t, s, ctx, rival, m.ID)
	dbExec(t, s, `UPDATE match_lineups SET locked_at = now() - interval '1 hour' WHERE match_id = $1`, m.ID)
	if err := s.LockStaleLineup(ctx, reload(t, s, m.ID)); err != nil {
		t.Fatal(err)
	}
	row, _ := savedCards(t, s, ctx, m.ID, u.ID.String())
	want := append([]string(nil), seven...)
	want[1] = spare
	if !reflect.DeepEqual(strs(row.CardIDs), want) {
		t.Errorf("locked %v, want %v", strs(row.CardIDs), want)
	}
}

func TestRepeatedCricketerRefused(t *testing.T) {
	s, ctx := testService(t)
	u, seven, spare := clubWithRepeat(t, s, ctx)
	dbExec(t, s, `UPDATE cards SET rarity = 'Bronze' WHERE id = $1`, seven[1]) // another rarity is still the same cricketer
	legal, _, ok, err := s.SavedTeam(ctx, u)
	if err != nil || !ok {
		t.Fatalf("ok %v, %v", ok, err)
	}
	repeat := legal.with(spare, seven[1])
	want := byRole(t, s, ctx, engine.RoleBAT)[0].Name + " is in your team twice. Pick each cricketer once."

	if err := s.SaveDefault(ctx, u, repeat); err == nil || err.Error() != want {
		t.Errorf("saving: %v, want %q", err, want)
	}
	if err := s.SaveDefault(ctx, u, legal); err != nil {
		t.Errorf("saving the repaired team: %v", err)
	}
	rival := newPlayer(t, s, ctx)
	for _, mode := range []string{"bot", ModeRanked, ModeFriendly, ModeTournament} {
		m := store.MatchRow{HomeUserID: u.ID, AwayUserID: &rival.ID, Status: StatusLineup, Mode: mode, Seed: 7}
		if mode == "bot" {
			m, _, err = s.CreateBotMatch(ctx, u)
		} else {
			m, err = s.Store.InsertMatch(ctx, m)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LockLineup(ctx, u, m.ID, repeat); err == nil || err.Error() != want {
			t.Errorf("%s match: %v, want %q", mode, err, want)
		}
		if err := s.LockLineup(ctx, u, m.ID, legal); err != nil {
			t.Errorf("%s match, repaired team: %v", mode, err)
		}
	}
}

// Teams locked before the rule may have a cricketer twice. Those matches must
// still play to the end, with changes at the innings break.
func TestMatchUnderWayWithRepeatFinishes(t *testing.T) {
	s, ctx := testService(t)
	u := newPlayer(t, s, ctx)
	m := botMatchAtCall(t, s, ctx, u)
	row, cs := savedCards(t, s, ctx, m.ID, u.ID.String())
	id := cs[1].ID
	cs[1] = cs[0]
	cs[1].ID = id
	row.Snapshot, _ = json.Marshal(cs)
	if err := s.Store.UpsertLineup(ctx, row); err != nil {
		t.Fatal(err)
	}
	changed := false
	playOut(t, s, ctx, u, m, func(chasing bool) (req BreakReq) {
		changed = true
		if chasing {
			req.BattingOrder = strs(row.BattingOrder)
			slices.Reverse(req.BattingOrder)
		} else {
			req.BowlingPlan = strs(row.BowlingPlan)
			slices.Reverse(req.BowlingPlan)
		}
		return req
	})
	if !changed {
		t.Error("the match had no innings break")
	}
}

// playOut leaves every call to u's captain until the match is over. atBreak
// says what u changes at the innings break; nil changes nothing.
func playOut(t *testing.T, s *Service, ctx context.Context, u store.User, m store.MatchRow, atBreak func(chasing bool) BreakReq) {
	t.Helper()
	for range 400 {
		m = reload(t, s, m.ID)
		var err error
		switch m.Status {
		case StatusAwaitingCall:
			err = s.SubmitCall(ctx, u, m.ID, CallReq{Seq: pendingOf(t, m).Seq, Captain: true})
		case StatusBreak:
			fi, ferr := breakState(m)
			if ferr != nil {
				t.Fatal(ferr)
			}
			var req BreakReq
			if atBreak != nil {
				req = atBreak(fi.RoleOf(SideOf(m, u.ID)) == "chase")
			}
			err = s.SubmitBreak(ctx, u, m.ID, req)
		case StatusSuperOver:
			err = s.SubmitSuperOver(ctx, u, m.ID, engine.SuperOverPicks{})
		case StatusComplete:
			return
		}
		if err != nil {
			t.Fatalf("at %s: %v", m.Status, err)
		}
	}
	t.Fatalf("the match stopped at %s", m.Status)
}

// checkTraining previews and runs a session that uses up fuel on target. want
// is the refusal, "" if it should go through.
func checkTraining(t *testing.T, s *Service, ctx context.Context, u store.User, target, want string, fuel ...string) {
	t.Helper()
	_, perr := s.PreviewTraining(ctx, u, parseIDs([]string{target})[0], parseIDs(fuel), 0, "power")
	_, _, err := s.Train(ctx, u, parseIDs([]string{target})[0], parseIDs(fuel), 0, "power")
	for _, e := range []error{perr, err} {
		if want == "" && e != nil || want != "" && (e == nil || e.Error() != want) {
			t.Errorf("got %v, want %q", e, want)
		}
	}
}

func TestTrainingKeepsALegalTeam(t *testing.T) {
	s, ctx := testService(t)
	u, seven, spare := clubWithRepeat(t, s, ctx)
	dbExec(t, s, `DELETE FROM user_squads WHERE user_id = $1`, u.ID)
	const refusal = "That would leave you without seven different cricketers for a team."
	keeper := seven[3]
	checkTraining(t, s, ctx, u, keeper, refusal, spare)              // the third different batter
	checkTraining(t, s, ctx, u, keeper, refusal, seven[0], seven[1]) // both copies of one
	checkTraining(t, s, ctx, u, keeper, refusal, seven[5])           // one of two bowlers
	checkTraining(t, s, ctx, u, spare, refusal, keeper)              // the only keeper
	checkTraining(t, s, ctx, u, keeper, "", seven[1])                // a second copy

	// Short of bowlers already: cards of other roles can still be used up.
	extra := give(t, s, ctx, u, byRole(t, s, ctx, engine.RoleBAT)[7], 1)
	dbExec(t, s, `DELETE FROM cards WHERE id = $1`, seven[5])
	checkTraining(t, s, ctx, u, keeper, "", extra)
}

func TestTrainingProtectsRepairedTeam(t *testing.T) {
	s, ctx := testService(t)
	u, seven, spare := clubWithRepeat(t, s, ctx)
	bats := byRole(t, s, ctx, engine.RoleBAT)
	worse := give(t, s, ctx, u, bats[len(bats)-1], 1) // so the stand-in isn't also the last different batter
	checkTraining(t, s, ctx, u, seven[3], bats[5].Name+" is in your saved squad. Swap them out of the squad first", spare)
	checkTraining(t, s, ctx, u, seven[3], "", seven[1])
	checkTraining(t, s, ctx, u, seven[3], "", worse)
}

func TestTopUpTeams(t *testing.T) {
	s, ctx := testService(t)
	if _, err := s.TopUpTeams(ctx); err != nil { // players other tests left short
		t.Fatal(err)
	}
	full := newPlayer(t, s, ctx)
	fullHad := countCards(t, s, ctx, full)
	short, seven, spare := clubWithRepeat(t, s, ctx)
	dbExec(t, s, `DELETE FROM cards WHERE id = ANY($1)`, parseIDs([]string{spare, seven[6]}))
	had := countCards(t, s, ctx, short)
	none := newPlayer(t, s, ctx)
	dbExec(t, s, `DELETE FROM cards WHERE user_id = $1`, none.ID)

	if n, err := s.TopUpTeams(ctx); err != nil || n != 9 {
		t.Errorf("gave %d cards, %v; want 9 (a batter and a bowler, and a whole seven)", n, err)
	}
	if got := countCards(t, s, ctx, full); got != fullHad {
		t.Errorf("a player with a full team went from %d to %d cards", fullHad, got)
	}
	cs, err := s.Store.CardsForUser(ctx, short.ID)
	if err != nil {
		t.Fatal(err)
	}
	given := map[engine.Role]int{}
	for _, c := range cs {
		if strings.Contains(strings.Join(seven, " "), c.ID.String()) {
			continue
		}
		given[c.Player.Role]++
		if c.Rarity != engine.RarityBronze || c.Level != 1 {
			t.Errorf("gave a level %d %s", c.Level, c.Rarity)
		}
	}
	if len(cs) != had+2 || given[engine.RoleBAT] != 1 || given[engine.RoleBOWL] != 1 {
		t.Errorf("%d cards, had %d; given %v", len(cs), had, given)
	}
	for _, u := range []store.User{short, none} {
		if _, ok := engine.AutoPick(engineCards(mustCards(t, s, ctx, u)), engine.PitchBalanced); !ok {
			t.Error("a topped-up player still can't field a team")
		}
	}
	if n, err := s.TopUpTeams(ctx); err != nil || n != 0 {
		t.Errorf("a second run gave %d cards, %v", n, err)
	}
}

// One player the cards can't be stored for must not leave the others without a team.
func TestTopUpTeamsCarriesOn(t *testing.T) {
	s, ctx := testService(t)
	if _, err := s.TopUpTeams(ctx); err != nil {
		t.Fatal(err)
	}
	var short []store.User
	for range 12 {
		u := newPlayer(t, s, ctx)
		dbExec(t, s, `DELETE FROM cards WHERE user_id = $1`, u.ID)
		short = append(short, u)
	}
	dbExec(t, s, `ALTER TABLE cards ADD CONSTRAINT test_no_cards CHECK (user_id <> '`+short[0].ID.String()+`') NOT VALID`)
	t.Cleanup(func() { dbExec(t, s, `ALTER TABLE cards DROP CONSTRAINT IF EXISTS test_no_cards`) })

	if n, err := s.TopUpTeams(ctx); err == nil || n != 7*11 {
		t.Errorf("gave %d cards, error %v; want 77 and the failed player's error", n, err)
	}
	dbExec(t, s, `ALTER TABLE cards DROP CONSTRAINT test_no_cards`)
	if n, err := s.TopUpTeams(ctx); err != nil || n != 7 {
		t.Errorf("next start gave %d cards, %v; want 7", n, err)
	}
}

func mustCards(t *testing.T, s *Service, ctx context.Context, u store.User) []store.CardRow {
	t.Helper()
	cs, err := s.Store.CardsForUser(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}
