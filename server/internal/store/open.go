package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// openRanked is a player's unfinished ranked match made at since or later, nil
// for none. A match in SIMULATING doesn't count: it is over in a moment, or its
// result couldn't be saved and it stays there for good.
func openRanked(ctx context.Context, q querier, userID uuid.UUID, since time.Time) (*MatchRow, error) {
	return oneMatch(q.QueryRow(ctx, `
		SELECT `+matchCols+` FROM matches
		WHERE (home_user_id=$1 OR away_user_id=$1) AND mode='ranked' AND created_at>=$2
			AND status IN ('MATCHING', 'LINEUP_PENDING', 'AWAITING_CALL', 'INNINGS_BREAK', 'SUPER_OVER')
		ORDER BY created_at DESC LIMIT 1`, userID, since))
}

// oneMatch is nil if there is no row.
func oneMatch(row pgx.Row) (*MatchRow, error) {
	var m MatchRow
	err := row.Scan(matchDest(&m)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &m, err
}

func (s *Store) OpenRanked(ctx context.Context, userID uuid.UUID, since time.Time) (*MatchRow, error) {
	return openRanked(ctx, s.Pool, userID, since)
}

// ifFree runs do in a transaction with the player locked, unless they have an
// unfinished ranked match made at since or later: then it returns that one, and
// open is true. A nil since puts no limit on how many they have.
func (s *Store) ifFree(ctx context.Context, userID uuid.UUID, since *time.Time, do func(pgx.Tx) (*MatchRow, error)) (m *MatchRow, open bool, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)
	if _, err := lockUser(ctx, tx, userID); err != nil {
		return nil, false, err
	}
	if since != nil {
		if m, err = openRanked(ctx, tx, userID, *since); err != nil || m != nil {
			return m, m != nil, err
		}
	}
	if m, err = do(tx); err != nil {
		return nil, false, err
	}
	return m, false, tx.Commit(ctx)
}

// StartRanked makes m, with the bot's team if it is against one, for a player
// who has no open match (see ifFree).
func (s *Store) StartRanked(ctx context.Context, userID uuid.UUID, since *time.Time, m MatchRow, bot *LineupRow) (MatchRow, bool, error) {
	got, open, err := s.ifFree(ctx, userID, since, func(tx pgx.Tx) (*MatchRow, error) {
		m, err := insertMatch(ctx, tx, m)
		if err == nil && bot != nil {
			bot.MatchID = m.ID
			err = upsertLineup(ctx, tx, *bot)
		}
		return &m, err
	})
	if err != nil {
		return MatchRow{}, false, err
	}
	return *got, open, nil
}

// JoinSearch makes a player who has no open match (see ifFree) the opponent of
// one who is searching. It returns nil if that one isn't searching any more. The
// match begins now, however old the search is: what it pays, and whether it
// counts as open, depend on when it was made.
func (s *Store) JoinSearch(ctx context.Context, userID uuid.UUID, since *time.Time, searching uuid.UUID) (*MatchRow, bool, error) {
	return s.ifFree(ctx, userID, since, func(tx pgx.Tx) (*MatchRow, error) {
		return oneMatch(tx.QueryRow(ctx, `
			UPDATE matches SET away_user_id=$1, status='LINEUP_PENDING', created_at=now()
			WHERE status='MATCHING' AND id=(
				SELECT id FROM matches WHERE home_user_id=$2 AND status='MATCHING' AND mode='ranked'
				ORDER BY created_at DESC LIMIT 1)
			RETURNING `+matchCols, userID, searching))
	})
}

// SearchToBot turns a search into a match against a bot. It reports false if the
// search is over, for example because someone has just joined it.
func (s *Store) SearchToBot(ctx context.Context, matchID uuid.UUID, profile []byte, bot LineupRow) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE matches SET is_bot=true, bot_profile=$2, status='LINEUP_PENDING' WHERE id=$1 AND status='MATCHING'`, matchID, profile)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	bot.MatchID = matchID
	if err := upsertLineup(ctx, tx, bot); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// MetSince is how many ranked matches two players have had against each other
// since t.
func (s *Store) MetSince(ctx context.Context, a, b uuid.UUID, t time.Time) (n int, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM matches
		WHERE (home_user_id=$1 AND away_user_id=$2 OR home_user_id=$2 AND away_user_id=$1)
			AND mode='ranked' AND status<>'CANCELLED' AND created_at>=$3`, a, b, t).Scan(&n)
	return n, err
}
