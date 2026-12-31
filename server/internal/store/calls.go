package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

// CallRow is one side's answer to one decision of a match played on calls.
type CallRow struct {
	MatchID   uuid.UUID
	Seq       int
	Side      string
	Kind      string
	Payload   []byte // JSON {call, batter, source, botRead}
	Auto      bool
	CreatedAt time.Time
}

// InsertCall stores a side's answer. It reports whether the row is new: a
// side answers each decision once, and a repeat is ignored.
func (s *Store) InsertCall(ctx context.Context, c CallRow) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO match_calls (match_id, seq, side, kind, payload, auto)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (match_id, seq, side) DO NOTHING
	`, c.MatchID, c.Seq, c.Side, c.Kind, c.Payload, c.Auto)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// CallsFor is every answer given to decision seq of a match.
func (s *Store) CallsFor(ctx context.Context, matchID uuid.UUID, seq int) ([]CallRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT match_id, seq, side, kind, payload, auto, created_at
		FROM match_calls WHERE match_id=$1 AND seq=$2 ORDER BY side
	`, matchID, seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CallRow
	for rows.Next() {
		var c CallRow
		if err := rows.Scan(&c.MatchID, &c.Seq, &c.Side, &c.Kind, &c.Payload, &c.Auto, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// OwnCalls is what the player of side sent for each over call of a match, in
// order, with nil for those left to their captain. It is nil for a match played
// without calls. A call that was sent isn't always the one played: a player can
// lock it and then hand their calls to the captain.
func (s *Store) OwnCalls(ctx context.Context, matchID uuid.UUID, side string) ([]*engine.SideCall, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT CASE WHEN payload->>'source' = 'player' THEN payload->'call' END
		FROM match_calls WHERE match_id = $1 AND side = $2 AND kind = 'over' ORDER BY seq
	`, matchID, side)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]*engine.SideCall(nil), rows, pgx.RowTo[*engine.SideCall])
}

// MatchesDue is up to limit matches played on calls whose open call, break
// or Super Over pick is past its deadline, oldest first.
func (s *Store) MatchesDue(ctx context.Context, now time.Time, limit int) ([]MatchRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+matchCols+` FROM matches
		WHERE flow_version >= 2 AND status IN ('AWAITING_CALL', 'INNINGS_BREAK', 'SUPER_OVER')
			AND call_deadline IS NOT NULL AND call_deadline <= $1
		ORDER BY call_deadline LIMIT $2
	`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MatchRow
	for rows.Next() {
		var m MatchRow
		if err := rows.Scan(matchDest(&m)...); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
