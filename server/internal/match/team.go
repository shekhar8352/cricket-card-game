package match

import (
	"context"
	"errors"
	"fmt"
	"math/rand"

	"github.com/google/uuid"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// Swap is one change made to a saved team so that it can still be played.
type Swap struct {
	Out string `json:"out"` // the card taken out, "" if the player no longer has it
	In  string `json:"in"`
}

// SavedTeam is the user's saved team and strategy as it can be played now. A
// second card of the same cricketer, or a card they no longer own, is replaced
// (see repairTeam) and listed in swaps. The stored team is not changed. ok is
// false when nothing is saved or the team can't be repaired.
func (s *Service) SavedTeam(ctx context.Context, user store.User) (req LineupReq, swaps []Swap, ok bool, err error) {
	owned, err := s.Store.CardsForUser(ctx, user.ID)
	if err != nil {
		return LineupReq{}, nil, false, err
	}
	return s.savedTeam(ctx, user, engineCards(owned))
}

func (s *Service) savedTeam(ctx context.Context, user store.User, owned []engine.Card) (LineupReq, []Swap, bool, error) {
	sq, err := s.Store.Squad(ctx, user.ID)
	if err != nil {
		return LineupReq{}, nil, false, err
	}
	saved := LineupReq{CardIDs: strs(sq.CardIDs), BattingOrder: strs(sq.BattingOrder), BowlingPlan: strs(sq.BowlingPlan), BatPlan: sq.BatPlan, BowlPlan: sq.BowlPlan}
	if saved.validatePlans() != nil {
		saved.BatPlan, saved.BowlPlan = "", ""
	}
	if sq.CaptainID != nil {
		saved.CaptainID = sq.CaptainID.String()
	}
	req, swaps, ok := repairTeam(saved, owned)
	return req, swaps, ok, nil
}

// repairTeam makes a saved team legal with the cards owned now. Of two cards of
// one cricketer the higher rated stays (the first if equal). Each gap goes to
// the best rated cricketer of that role who isn't in the team, in the same
// batting and bowling places. If the captain's card is the copy taken out, the
// copy that stays leads. A team that is already legal comes back as it was.
func repairTeam(saved LineupReq, owned []engine.Card) (req LineupReq, swaps []Swap, ok bool) {
	if len(saved.CardIDs) != 7 {
		return LineupReq{}, nil, false
	}
	team := make([]*engine.Card, 7) // nil is a gap
	stays := map[string]int{}       // cricketer -> their place
	captain := saved.CaptainID
	for i, id := range saved.CardIDs {
		c := engine.CardByID(owned, id)
		if c == nil {
			continue
		}
		at, repeat := stays[c.PlayerID]
		if !repeat {
			team[i], stays[c.PlayerID] = c, i
			continue
		}
		keep, drop := team[at], c
		if engine.Overall(*c) > engine.Overall(*keep) {
			keep, drop = c, keep
			team[at], team[i], stays[c.PlayerID] = nil, c, i
		}
		if captain == drop.ID {
			captain = keep.ID
		}
	}

	replaced := map[string]string{}
	for i, id := range saved.CardIDs {
		if team[i] != nil {
			continue
		}
		role := gapRole(saved, id, owned, team)
		var best *engine.Card
		for j := range owned {
			c := &owned[j]
			if _, in := stays[c.PlayerID]; in || c.Role != role {
				continue
			}
			if best == nil || engine.Overall(*c) > engine.Overall(*best) {
				best = c
			}
		}
		if best == nil {
			return LineupReq{}, nil, false
		}
		team[i], stays[best.PlayerID], replaced[id] = best, i, best.ID
		out := id
		if engine.CardByID(owned, id) == nil {
			out = ""
		}
		swaps = append(swaps, Swap{Out: out, In: best.ID})
	}

	put := func(ids []string) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = id
			if in, was := replaced[id]; was {
				out[i] = in
			}
		}
		return out
	}
	req = saved
	req.CardIDs, req.BattingOrder, req.BowlingPlan = put(saved.CardIDs), put(saved.BattingOrder), put(saved.BowlingPlan)
	lu := engine.Lineup{Cards: make([]engine.Card, 7), BattingOrder: req.BattingOrder, BowlingPlan: req.BowlingPlan, CaptainID: captain}
	for i, c := range team {
		lu.Cards[i] = *c
	}
	lu.CaptainID = engine.CaptainOf(lu).ID
	req.CaptainID = lu.CaptainID
	if engine.ValidateLineup(lu) != nil {
		return LineupReq{}, nil, false
	}
	return req, swaps, true
}

// gapRole is the role of a saved card that has to be replaced. For a card that
// no longer exists, its overs tell: bowlers have two and the all-rounder one.
// The rest are batters, unless the batters are complete.
func gapRole(saved LineupReq, id string, owned []engine.Card, team []*engine.Card) engine.Role {
	if c := engine.CardByID(owned, id); c != nil {
		return c.Role
	}
	overs := 0
	for _, b := range saved.BowlingPlan {
		if b == id {
			overs++
		}
	}
	switch overs {
	case 2:
		return engine.RoleBOWL
	case 1:
		return engine.RoleAR
	}
	// A repeated batter's gap is a batter's too, so count it.
	bats := 0
	for i, c := range team {
		if c == nil {
			c = engine.CardByID(owned, saved.CardIDs[i])
		}
		if c != nil && c.Role == engine.RoleBAT {
			bats++
		}
	}
	if bats < 3 {
		return engine.RoleBAT
	}
	return engine.RoleWK
}

func engineCards(rows []store.CardRow) []engine.Card {
	out := make([]engine.Card, len(rows))
	for i, c := range rows {
		out[i] = c.ToEngine()
	}
	return out
}

// oneOfEach refuses a team with two cards of one cricketer. It is checked when a
// team is saved or locked, not in engine.ValidateLineup: that runs during
// matches too, and teams locked before this rule must be able to finish.
func oneOfEach(cards []engine.Card) error {
	seen := map[string]bool{}
	for _, c := range cards {
		if seen[c.PlayerID] {
			return fmt.Errorf("%s is in your team twice. Pick each cricketer once.", c.Name)
		}
		seen[c.PlayerID] = true
	}
	return nil
}

// keepsATeam refuses to use up cards when that would leave too few different
// cricketers of a role for a team. A role that is short already doesn't stop
// cards of other roles from being used.
func keepsATeam(owned []engine.Card, gone map[string]bool) error {
	before, after := map[engine.Role]map[string]bool{}, map[engine.Role]map[string]bool{}
	for _, place := range engine.TeamShape {
		before[place.Role], after[place.Role] = map[string]bool{}, map[string]bool{}
	}
	for _, c := range owned {
		before[c.Role][c.PlayerID] = true
		if !gone[c.ID] {
			after[c.Role][c.PlayerID] = true
		}
	}
	for _, place := range engine.TeamShape {
		if n := len(after[place.Role]); n < place.Count && n < len(before[place.Role]) {
			return errors.New("That would leave you without seven different cricketers for a team.")
		}
	}
	return nil
}

// TopUpTeams gives every player who can't field seven different cricketers a
// level 1 Bronze card for each missing place, and returns how many it gave. A
// player it fails for doesn't stop the others. Safe to run on every start.
func (s *Service) TopUpTeams(ctx context.Context) (int, error) {
	short, err := s.Store.ShortOfTeam(ctx)
	if err != nil || len(short) == 0 {
		return 0, err
	}
	catalog, err := s.Store.Players(ctx)
	if err != nil {
		return 0, err
	}
	given := 0
	var failed []error
	for userID, roles := range short {
		n, err := s.topUp(ctx, userID, roles, catalog)
		given += n
		if err != nil {
			failed = append(failed, fmt.Errorf("player %s: %w", userID, err))
		}
	}
	return given, errors.Join(failed...)
}

func (s *Service) topUp(ctx context.Context, userID uuid.UUID, roles []engine.Role, catalog []engine.Card) (given int, err error) {
	owned, err := s.Store.CardsForUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	ids, short := newBronze(owned, roles, catalog)
	for _, id := range ids {
		if _, err := s.Store.InsertCard(ctx, userID, id, engine.RarityBronze, 1); err != nil {
			return given, err
		}
		given++
	}
	return given, short
}

// newBronze picks a Bronze cricketer the player doesn't have for each role. With
// an error it returns those it could find.
func newBronze(owned []store.CardRow, roles []engine.Role, catalog []engine.Card) (playerIDs []string, err error) {
	has := map[string]bool{}
	for _, c := range owned {
		has[c.PlayerID] = true
	}
	for _, role := range roles {
		var pool []engine.Card
		for _, p := range catalog {
			if p.Role == role && p.Rarity == engine.RarityBronze && !has[p.PlayerID] {
				pool = append(pool, p)
			}
		}
		if len(pool) == 0 {
			return playerIDs, fmt.Errorf("no Bronze %s left to give", role)
		}
		p := pool[rand.Intn(len(pool))]
		playerIDs = append(playerIDs, p.PlayerID)
		has[p.PlayerID] = true
	}
	return playerIDs, nil
}
