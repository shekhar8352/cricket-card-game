package match

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

const (
	// SearchTime is how long a player waits for another one before a bot steps in.
	SearchTime = 20 * time.Second

	// SearchLeft is how old a search has to be for its player to have gone away.
	// An open search page asks for a bot long before that.
	SearchLeft = 2 * time.Minute

	// Two players meet at most MaxMeetings times in ranked matches in a
	// MeetingWindow, so that nobody can win trophies from a friend all day.
	MaxMeetings   = 3
	MeetingWindow = 24 * time.Hour
)

// openSince is the time from which a player's ranked matches count towards the
// one they can have open: their reset, or the season's start if they had none to
// do. It is nil outside a season, when there is no limit.
func (s *Service) openSince(ctx context.Context, user store.User, t time.Time) (*time.Time, error) {
	now, on := s.Store.Season.At(t)
	if !on {
		return nil, nil
	}
	row, err := s.Store.SeasonRow(ctx, user.ID, now.Number)
	if err != nil {
		return nil, err
	}
	if row != nil {
		return &row.ChosenAt, nil
	}
	return &now.Start, nil
}

func (s *Service) openMatch(ctx context.Context, user store.User, since *time.Time) (*store.MatchRow, error) {
	if since == nil {
		return nil, nil
	}
	return s.Store.OpenRanked(ctx, user.ID, *since)
}

// OpenMatch is the ranked match a player has to finish before they can start
// another, nil for none.
func (s *Service) OpenMatch(ctx context.Context, user store.User) (*store.MatchRow, error) {
	since, err := s.openSince(ctx, user, time.Now())
	if err != nil {
		return nil, err
	}
	return s.openMatch(ctx, user, since)
}

// CreateBotMatch starts a match against a bot. During a season a player with an
// unfinished ranked match gets that one, and open is true. If it is still a
// search for an opponent, it becomes the bot match.
func (s *Service) CreateBotMatch(ctx context.Context, user store.User) (m store.MatchRow, open bool, err error) {
	t := time.Now()
	if err := s.mustHaveChosen(ctx, user, t); err != nil {
		return m, false, err
	}
	since, err := s.openSince(ctx, user, t)
	if err != nil {
		return m, false, err
	}
	now, err := s.openMatch(ctx, user, since)
	if err != nil {
		return m, false, err
	}
	if now != nil {
		if now.Status == StatusMatching {
			m, err = s.searchToBot(ctx, *now, user)
			return m, true, err
		}
		return *now, true, nil
	}
	seed := t.UnixNano()
	profile, team, err := s.makeBot(ctx, user, seed)
	if err != nil {
		return m, false, err
	}
	return s.Store.StartRanked(ctx, user.ID, since, store.MatchRow{
		HomeUserID: user.ID, IsBot: true, BotProfile: profile, Status: StatusLineup, Seed: seed,
	}, &team)
}

// CreatePvPMatch looks for another player, and searches if none is waiting.
// During a season a player with an unfinished ranked match gets that one, and
// open is true.
func (s *Service) CreatePvPMatch(ctx context.Context, user store.User) (m store.MatchRow, open bool, err error) {
	t := time.Now()
	if err := s.mustHaveChosen(ctx, user, t); err != nil {
		return m, false, err
	}
	// Placement matches are all against bots.
	if p, err := s.placementAt(ctx, user, t); err != nil {
		return m, false, err
	} else if p != nil {
		return s.CreateBotMatch(ctx, user)
	}
	// First of all, forget the players who went away. That can include this one,
	// who then searches again from the start.
	band := trophy.Band(user.Trophies)
	if err := s.Q.DequeueOld(ctx, band, t.Add(-SearchLeft)); err != nil {
		return m, false, err
	}
	since, err := s.openSince(ctx, user, t)
	if err != nil {
		return m, false, err
	}
	now, err := s.openMatch(ctx, user, since)
	if err != nil {
		return m, false, err
	}
	if now != nil {
		lost := false
		if now.Status == StatusMatching {
			_, inQueue, err := s.searched(ctx, *now, user)
			if err != nil {
				return m, false, err
			}
			lost = !inQueue && t.Sub(now.CreatedAt) >= SearchTime
		}
		if !lost {
			return *now, true, nil
		}
		// Nobody can find this player any more. Search again from the start; if
		// the old search has just ended another way, the lock below notices.
		if _, err := s.Store.TransitionStatus(ctx, now.ID, StatusMatching, StatusCancelled); err != nil {
			return m, false, err
		}
	}

	waiting, err := s.Q.Waiting(ctx, band)
	if err != nil {
		return m, false, err
	}
	for _, other := range waiting {
		if other == user.ID {
			continue
		}
		if ok, err := s.mayMeet(ctx, user.ID, other, t); err != nil {
			return m, false, err
		} else if !ok {
			continue
		}
		joined, open, err := s.Store.JoinSearch(ctx, user.ID, since, other)
		if err != nil {
			return m, false, err
		}
		if open {
			return *joined, true, nil
		}
		_ = s.Q.Dequeue(ctx, band, other) // found, or left over from a search that has ended
		if joined != nil {
			_ = s.Q.Dequeue(ctx, band, user.ID)
			return *joined, false, nil
		}
	}
	m, open, err = s.Store.StartRanked(ctx, user.ID, since, store.MatchRow{HomeUserID: user.ID, Status: StatusMatching, Seed: t.UnixNano()}, nil)
	if err != nil || open {
		return m, open, err
	}
	if err := s.Q.Enqueue(ctx, band, user.ID); err != nil {
		_, _ = s.Store.TransitionStatus(ctx, m.ID, StatusMatching, StatusCancelled)
		return store.MatchRow{}, false, err
	}
	return m, false, nil
}

// mayMeet reports whether a waiting player can be this one's opponent. During a
// season one who still has to choose their 14 can't, nor can one this player has
// met often enough today. Both stay in the queue for others.
func (s *Service) mayMeet(ctx context.Context, user, waiting uuid.UUID, t time.Time) (bool, error) {
	if _, on := s.Store.Season.At(t); !on {
		return true, nil
	}
	other, err := s.Store.UserByID(ctx, waiting)
	if err != nil {
		return false, err
	}
	if _, owes, err := s.owesAt(ctx, other, t); err != nil || owes {
		return false, err
	}
	n, err := s.Store.MetSince(ctx, user, waiting, t.Add(-MeetingWindow))
	return n < MaxMeetings, err
}

// searched is how long a player has been looking for an opponent, and whether
// others can still find them. If they have lost their place in the queue, the
// time is counted from when the search began.
func (s *Service) searched(ctx context.Context, m store.MatchRow, user store.User) (time.Duration, bool, error) {
	seconds, inQueue, err := s.Q.WaitedSeconds(ctx, trophy.Band(user.Trophies), user.ID)
	if err != nil {
		return 0, false, err
	}
	if !inQueue {
		return time.Since(m.CreatedAt), false, nil
	}
	return time.Duration(seconds) * time.Second, true, nil
}

// FallbackBotIfNeeded turns a player's search into a bot match once it has gone
// on for SearchTime. Pairing is left to whoever comes looking next: if two
// waiting players were paired here, one of them would be left on a search page
// for a match that isn't theirs.
func (s *Service) FallbackBotIfNeeded(ctx context.Context, m store.MatchRow, user store.User) (store.MatchRow, error) {
	if m.Status != StatusMatching || m.HomeUserID != user.ID {
		return m, nil
	}
	if waited, _, err := s.searched(ctx, m, user); err != nil || waited < SearchTime {
		return m, err
	}
	return s.searchToBot(ctx, m, user)
}

// searchToBot turns a search into a bot match. If someone has joined it in the
// meantime, it returns that match as it is.
func (s *Service) searchToBot(ctx context.Context, m store.MatchRow, user store.User) (store.MatchRow, error) {
	profile, team, err := s.makeBot(ctx, user, m.Seed)
	if err != nil {
		return m, err
	}
	if _, err := s.Store.SearchToBot(ctx, m.ID, profile, team); err != nil {
		return m, err
	}
	if s.Q != nil {
		_ = s.Q.Dequeue(ctx, trophy.Band(user.Trophies), user.ID)
	}
	return s.Store.MatchByID(ctx, m.ID)
}

// makeBot is the bot a player meets in the match with this seed.
func (s *Service) makeBot(ctx context.Context, user store.User, seed int64) (profile []byte, team store.LineupRow, err error) {
	catalog, err := s.Store.Players(ctx)
	if err != nil {
		return nil, team, err
	}
	limits, err := s.botLimits(ctx, user)
	if err != nil {
		return nil, team, err
	}
	deck := bot.Generate(seed, user.Trophies, catalog, limits)
	if profile, err = json.Marshal(deck.Profile); err != nil {
		return nil, team, err
	}
	snapshot, err := json.Marshal(deck.Lineup.Cards)
	now := time.Now()
	return profile, store.LineupRow{
		UserID:  "bot",
		CardIDs: parseIDs(cardIDs(deck.Lineup.Cards)), BattingOrder: parseIDs(deck.Lineup.BattingOrder),
		BowlingPlan: parseIDs(deck.Lineup.BowlingPlan),
		LockedAt:    &now, Snapshot: snapshot, CaptainID: idPtr(deck.Lineup.CaptainID),
	}, err
}
