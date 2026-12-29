package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sudhanshushekhar/cricket-card-game/internal/cards"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

type Store struct {
	Pool *pgxpool.Pool
	// Season sets how far cards can level up this week. Zero means no seasons.
	Season season.Calendar
}

func Connect(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := p.Ping(ctx); err != nil {
		return nil, err
	}
	return &Store{Pool: p}, nil
}

func (s *Store) Close() { s.Pool.Close() }

func (s *Store) Migrate(ctx context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, string(b))
	return err
}

func (s *Store) Seed(ctx context.Context) error {
	for _, t := range engine.TraitCatalog {
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO traits (code, name, description) VALUES ($1,$2,$3)
			ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, description=EXCLUDED.description
		`, t.Code, t.Name, t.Description)
		if err != nil {
			return err
		}
	}
	// Retired legends need a row for the cards of players who earned one. Players
	// leaves them out, so they are never offered.
	for _, c := range append(seedcatalog.All(), seedcatalog.Legends()...) {
		attrs, _ := json.Marshal(c.Attrs)
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO players (id, name, country, role, bat_hand, bowl_type, base_rarity, attrs, traits)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (id) DO UPDATE SET
				name=EXCLUDED.name, country=EXCLUDED.country, role=EXCLUDED.role,
				bat_hand=EXCLUDED.bat_hand, bowl_type=EXCLUDED.bowl_type,
				base_rarity=EXCLUDED.base_rarity, attrs=EXCLUDED.attrs, traits=EXCLUDED.traits
		`, c.ID, c.Name, c.Country, c.Role, c.BatHand, c.BowlType, c.Rarity, attrs, c.Traits)
		if err != nil {
			return err
		}
	}
	return nil
}

type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Trophies     int       `json:"trophies"`
	Arena        string    `json:"arena"` // arena held, which the 100-trophy buffer can keep above the count
	BestTrophies int        `json:"bestTrophies"`
	BestAt       *time.Time `json:"bestAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`

	// Only the lookups of a single user fill these in.
	RecoveryHash *string `json:"-"` // nil until the player has a recovery code
	TokenVersion int     `json:"-"` // goes up with every password change
	TrainingXP   int     `json:"-"` // unspent training XP, shown only to the player
	Founder      bool    `json:"-"` // reached the Hall of Fame before the seasons
}

const userCols = `id, username, password_hash, trophies, arena, created_at, best_trophies, best_at, recovery_hash, token_version, training_xp, hof_founder`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Trophies, &u.Arena, &u.CreatedAt, &u.BestTrophies, &u.BestAt, &u.RecoveryHash, &u.TokenVersion, &u.TrainingXP, &u.Founder)
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, username, hash string) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `INSERT INTO users (username, password_hash) VALUES ($1,$2) RETURNING `+userCols, username, hash))
}

func (s *Store) UserByName(ctx context.Context, username string) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE username=$1`, username))
}

func (s *Store) UserByID(ctx context.Context, id uuid.UUID) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
}

// SetRecoveryHash saves the scrambled copy of a new recovery code, which
// replaces any earlier one.
func (s *Store) SetRecoveryHash(ctx context.Context, id uuid.UUID, hash string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET recovery_hash=$2 WHERE id=$1`, id, hash)
	return err
}

// ChangePassword sets a new password and ends every sign-in. It returns
// pgx.ErrNoRows when the password is no longer oldHash.
func (s *Store) ChangePassword(ctx context.Context, id uuid.UUID, oldHash, newHash string) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `UPDATE users SET password_hash=$3, token_version=token_version+1
		WHERE id=$1 AND password_hash=$2 RETURNING `+userCols, id, oldHash, newHash))
}

// RecoverPassword swaps a recovery code for a new password and a fresh code,
// and ends every sign-in. It returns pgx.ErrNoRows when the code is no longer
// the player's, so one code can't be used twice.
func (s *Store) RecoverPassword(ctx context.Context, id uuid.UUID, codeHash, newHash, newCodeHash string) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `UPDATE users SET password_hash=$3, recovery_hash=$4, token_version=token_version+1
		WHERE id=$1 AND recovery_hash=$2 RETURNING `+userCols, id, codeHash, newHash, newCodeHash))
}

// TrophyState is the part of a user a trophy change touches.
type TrophyState struct {
	Trophies     int
	Arena        string
	BestTrophies int
	Reset        *SeasonRow // the player's latest season reset, nil for none
}

// ApplyTrophies changes a user's trophies under a row lock, so concurrent
// results for the same player can't overwrite each other, both claim the same
// first-time milestone or both be the same placement match. change gives the new
// total, and whether the match was a placement, which is then counted. resolve
// picks the arena held after the change. It returns the state before and after.
func (s *Store) ApplyTrophies(ctx context.Context, id uuid.UUID, change func(now TrophyState) (total int, placed bool), resolve func(arena string, trophies int) string) (before, after TrophyState, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return before, after, err
	}
	defer tx.Rollback(ctx)
	if err = tx.QueryRow(ctx, `SELECT trophies, arena, best_trophies FROM users WHERE id=$1 FOR UPDATE`, id).
		Scan(&before.Trophies, &before.Arena, &before.BestTrophies); err != nil {
		return before, after, err
	}
	if before.Reset, err = lastReset(ctx, tx, id); err != nil {
		return before, after, err
	}
	total, placed := change(before)
	after.Trophies = max(0, total)
	if placed {
		if _, err = tx.Exec(ctx, `UPDATE user_seasons SET placed=placed+1 WHERE user_id=$1 AND season=$2`, id, before.Reset.Season); err != nil {
			return before, after, err
		}
	}
	after.Arena = resolve(before.Arena, after.Trophies)
	after.BestTrophies = max(before.BestTrophies, after.Trophies)
	if _, err = tx.Exec(ctx, `UPDATE users SET trophies=$2, arena=$3, best_trophies=$4::int,
			best_at = CASE WHEN $4::int > $5::int THEN now() ELSE best_at END
		WHERE id=$1`, id, after.Trophies, after.Arena, after.BestTrophies, before.BestTrophies); err != nil {
		return before, after, err
	}
	return before, after, tx.Commit(ctx)
}

// SetArenaAndBest corrects a player's held arena and raises their personal best
// (with when it happened). Used when the arena list or rules change.
func (s *Store) SetArenaAndBest(ctx context.Context, id uuid.UUID, arena string, best int, bestAt *time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET arena=$2,
			best_at = CASE WHEN $3::int > best_trophies OR best_at IS NULL THEN COALESCE($4::timestamptz, best_at, now()) ELSE best_at END,
			best_trophies = GREATEST(best_trophies, $3::int)
		WHERE id=$1`, id, arena, best, bestAt)
	return err
}

// AllTrophyHistory returns every completed ranked match's trophy change, per
// user, oldest first: one query for the whole player base.
func (s *Store) AllTrophyHistory(ctx context.Context) (map[uuid.UUID][]TrophyPoint, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u, id, at, d FROM (
			SELECT home_user_id AS u, id, COALESCE(completed_at, created_at) AS at, COALESCE(trophy_delta_home, 0) AS d
			FROM matches WHERE status = 'COMPLETE' AND mode = 'ranked'
			UNION ALL
			SELECT away_user_id, id, COALESCE(completed_at, created_at), COALESCE(trophy_delta_away, 0)
			FROM matches WHERE status = 'COMPLETE' AND mode = 'ranked' AND away_user_id IS NOT NULL AND NOT is_bot
		) x ORDER BY u, at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]TrophyPoint{}
	for rows.Next() {
		var u uuid.UUID
		var p TrophyPoint
		if err := rows.Scan(&u, &p.MatchID, &p.At, &p.Delta); err != nil {
			return nil, err
		}
		out[u] = append(out[u], p)
	}
	return out, rows.Err()
}

// EveryUser returns all users, unlimited (AllUsers is capped for the leaderboard).
func (s *Store) EveryUser(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, username, password_hash, trophies, arena, created_at, best_trophies, best_at FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Trophies, &u.Arena, &u.CreatedAt, &u.BestTrophies, &u.BestAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// TrophyHistory returns each completed ranked match's trophy change for the
// user, oldest first.
func (s *Store) TrophyHistory(ctx context.Context, userID uuid.UUID) ([]TrophyPoint, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, COALESCE(completed_at, created_at),
			CASE WHEN home_user_id = $1 THEN COALESCE(trophy_delta_home, 0) ELSE COALESCE(trophy_delta_away, 0) END
		FROM matches
		WHERE (home_user_id = $1 OR away_user_id = $1) AND status = 'COMPLETE' AND mode = 'ranked'
		ORDER BY COALESCE(completed_at, created_at), id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrophyPoint
	for rows.Next() {
		var p TrophyPoint
		if err := rows.Scan(&p.MatchID, &p.At, &p.Delta); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TrophyPoint is one ranked result's trophy change.
type TrophyPoint struct {
	MatchID uuid.UUID `json:"matchId"`
	At      time.Time `json:"at"`
	Delta   int       `json:"delta"`
}

type CardRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	PlayerID  string
	Rarity    engine.Rarity
	Level     int
	XP        int
	CreatedAt  time.Time
	CaptainRep int
	// FullyTrained is the badge for a card that was at its level limit when
	// card growth changed (migration 013). It is never given later.
	FullyTrained bool
	Path         string // training path (engine.PathDef.ID), "" for none
	PathChanged  bool   // the one change of path is used
	KeptSeason   int    // the last season the card stayed trained in, 0 for never
	LevelLimit   int    // the level it can reach now: its own maximum, or less early in a season
	Player       engine.Card
}

func (c CardRow) ToEngine() engine.Card {
	e := c.Player
	e.ID = c.ID.String()
	e.PlayerID = c.PlayerID
	e.Rarity = c.Rarity
	e.Level = c.Level
	e.XP = c.XP
	e.CaptainRep = c.CaptainRep
	e.Growth = engine.GrowthGap
	e.Path = c.Path
	e.FullyTrained = c.FullyTrained
	return e
}

// scanCard reads a card as it stands now: XP saved while a season held its level
// down turns into levels once the week allows them.
func (s *Store) scanCard(row pgx.Row) (CardRow, error) {
	var c CardRow
	var attrs []byte
	var traits []string
	var rarity string
	var joined time.Time // when the player did
	var last int         // the last season they chose their cards for
	err := row.Scan(&c.ID, &c.UserID, &c.PlayerID, &rarity, &c.Level, &c.XP, &c.CreatedAt, &c.CaptainRep, &c.FullyTrained, &c.Path, &c.PathChanged, &c.KeptSeason, &joined, &last,
		&c.Player.Name, &c.Player.Country, &c.Player.Role, &c.Player.BatHand, &c.Player.BowlType, &attrs, &traits)
	if err != nil {
		return c, err
	}
	c.Rarity = engine.Rarity(rarity)
	c.LevelLimit = s.levelLimit(c, joined, last)
	if c.Level < c.LevelLimit {
		c.Level, c.XP, _ = cards.ApplyXP(c.Level, c.XP, c.Rarity, 0, c.LevelLimit)
	}
	_ = json.Unmarshal(attrs, &c.Player.Attrs)
	c.Player.Traits = traits
	c.Player.PlayerID = c.PlayerID
	seedcatalog.Enrich(&c.Player)
	return c, nil
}

// levelLimit is the level a card can reach now. It is never below the level it
// has, nor above its own maximum. Cards that stayed trained this season are exempt, and
// so are players who still have to choose: until then they have last season's cards.
func (s *Store) levelLimit(c CardRow, joined time.Time, last int) int {
	most := engine.LevelCap(c.Rarity)
	now, ok := s.Season.At(time.Now())
	if !ok || c.KeptSeason == now.Number || OwesSeason(now, joined, last) {
		return most
	}
	return min(most, max(c.Level, now.LevelLimit()))
}

const cardSelect = `
	SELECT c.id, c.user_id, c.player_id, c.rarity, c.level, c.xp, c.created_at, c.captain_rep, c.fully_trained, c.path, c.path_changed, c.kept_season,
		u.created_at, (SELECT coalesce(max(us.season), 0) FROM user_seasons us WHERE us.user_id = c.user_id),
		p.name, p.country, p.role, p.bat_hand, p.bowl_type, p.attrs, p.traits
	FROM cards c JOIN players p ON p.id = c.player_id JOIN users u ON u.id = c.user_id`

func (s *Store) CardsForUser(ctx context.Context, userID uuid.UUID) ([]CardRow, error) {
	rows, err := s.Pool.Query(ctx, cardSelect+` WHERE c.user_id=$1 ORDER BY c.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return s.scanCards(rows)
}

func (s *Store) scanCards(rows pgx.Rows) ([]CardRow, error) {
	defer rows.Close()
	var out []CardRow
	for rows.Next() {
		c, err := s.scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CardByID(ctx context.Context, id uuid.UUID) (CardRow, error) {
	return s.scanCard(s.Pool.QueryRow(ctx, cardSelect+` WHERE c.id=$1`, id))
}

func (s *Store) InsertCard(ctx context.Context, userID uuid.UUID, playerID string, rarity engine.Rarity, level int) (CardRow, error) {
	var id uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO cards (user_id, player_id, rarity, level) VALUES ($1,$2,$3,$4) RETURNING id
	`, userID, playerID, rarity, level).Scan(&id)
	if err != nil {
		return CardRow{}, err
	}
	return s.CardByID(ctx, id)
}

func (s *Store) UpdateCardXP(ctx context.Context, id uuid.UUID, xp, level int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE cards SET xp=$2, level=$3 WHERE id=$1`, id, xp, level)
	return err
}

func (s *Store) DeleteCards(ctx context.Context, ids []uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM cards WHERE id = ANY($1)`, ids)
	return err
}

// Players returns the active catalog: only players still listed in seedcatalog.
// Rows for retired players stay in the table so existing cards keep their
// foreign key, but they are never offered to bots, starter packs or rewards.
func (s *Store) Players(ctx context.Context) ([]engine.Card, error) {
	all := seedcatalog.All()
	ids := make([]string, len(all))
	for i, c := range all {
		ids[i] = c.ID
	}
	rows, err := s.Pool.Query(ctx, `SELECT id, name, country, role, bat_hand, bowl_type, base_rarity, attrs, traits FROM players WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []engine.Card
	for rows.Next() {
		var c engine.Card
		var attrs []byte
		var rarity string
		if err := rows.Scan(&c.ID, &c.Name, &c.Country, &c.Role, &c.BatHand, &c.BowlType, &rarity, &attrs, &c.Traits); err != nil {
			return nil, err
		}
		c.PlayerID = c.ID
		c.Rarity = engine.Rarity(rarity)
		c.Level = 1
		_ = json.Unmarshal(attrs, &c.Attrs)
		seedcatalog.Enrich(&c)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) PlayersByRarity(ctx context.Context, r engine.Rarity) ([]engine.Card, error) {
	all, err := s.Players(ctx)
	if err != nil {
		return nil, err
	}
	var out []engine.Card
	for _, p := range all {
		if p.Rarity == r {
			out = append(out, p)
		}
	}
	return out, nil
}

type MatchRow struct {
	ID              uuid.UUID
	HomeUserID      uuid.UUID
	AwayUserID      *uuid.UUID
	IsBot           bool
	BotProfile      []byte
	Status          string
	Seed            int64
	Toss            []byte
	Result          []byte
	BallLog         []byte
	WinnerUserID    *uuid.UUID
	TrophyDeltaHome *int
	TrophyDeltaAway *int
	CreatedAt       time.Time
	CompletedAt     *time.Time
	BreakState      []byte     // engine.FirstInnings while paused at the innings break
	BreakStartedAt  *time.Time
	SuperState      []byte     // engine.MatchResult of the tied match, while picking a Super Over
	SuperStartedAt  *time.Time
	Mode            string // "ranked", "friendly" or "tournament"
	RoomCode        *string
	TournamentID    *uuid.UUID
	Stage           *string // tournament stage: "league", "qualifier1", "eliminator", "qualifier2", "final"
	FlowVersion     int        // 1: the first innings plays at once; 2: played on calls, over by over
	State           []byte     // flow 2: match.LiveState while the match is played
	CallDeadline    *time.Time // flow 2: when the open call, break or Super Over pick is due
}

const matchCols = `id, home_user_id, away_user_id, is_bot, bot_profile, status, seed, toss, result, ball_log,
	winner_user_id, trophy_delta_home, trophy_delta_away, created_at, completed_at,
	break_state, break_started_at, super_state, super_started_at, mode, room_code, tournament_id, stage,
	flow_version, state, call_deadline`

func matchDest(m *MatchRow) []any {
	return []any{&m.ID, &m.HomeUserID, &m.AwayUserID, &m.IsBot, &m.BotProfile, &m.Status, &m.Seed, &m.Toss, &m.Result, &m.BallLog,
		&m.WinnerUserID, &m.TrophyDeltaHome, &m.TrophyDeltaAway, &m.CreatedAt, &m.CompletedAt,
		&m.BreakState, &m.BreakStartedAt, &m.SuperState, &m.SuperStartedAt, &m.Mode, &m.RoomCode, &m.TournamentID, &m.Stage,
		&m.FlowVersion, &m.State, &m.CallDeadline}
}

// querier is the pool or a transaction.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) InsertMatch(ctx context.Context, m MatchRow) (MatchRow, error) {
	return insertMatch(ctx, s.Pool, m)
}

func insertMatch(ctx context.Context, q querier, m MatchRow) (MatchRow, error) {
	if m.Mode == "" {
		m.Mode = "ranked"
	}
	err := q.QueryRow(ctx, `
		INSERT INTO matches (home_user_id, away_user_id, is_bot, bot_profile, status, seed, mode, room_code, tournament_id, stage)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING id, created_at
	`, m.HomeUserID, m.AwayUserID, m.IsBot, m.BotProfile, m.Status, m.Seed, m.Mode, m.RoomCode, m.TournamentID, m.Stage).Scan(&m.ID, &m.CreatedAt)
	return m, err
}

func (s *Store) MatchByID(ctx context.Context, id uuid.UUID) (MatchRow, error) {
	var m MatchRow
	err := s.Pool.QueryRow(ctx, `
		SELECT `+matchCols+`
		FROM matches WHERE id=$1
	`, id).Scan(matchDest(&m)...)
	return m, err
}

func (s *Store) MatchesForUser(ctx context.Context, userID uuid.UUID, limit int) ([]MatchRow, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT `+matchCols+`
		FROM matches
		WHERE (home_user_id=$1 OR away_user_id=$1) AND status <> 'CANCELLED'
		ORDER BY created_at DESC LIMIT $2
	`, userID, limit)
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

func (s *Store) UpdateMatch(ctx context.Context, m MatchRow) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE matches SET status=$2, toss=$3, result=$4, ball_log=$5, winner_user_id=$6,
			trophy_delta_home=$7, trophy_delta_away=$8, completed_at=$9, away_user_id=$10, is_bot=$11, bot_profile=$12,
			break_state=$13, break_started_at=$14, super_state=$15, super_started_at=$16, state=$17, call_deadline=$18
		WHERE id=$1
	`, m.ID, m.Status, m.Toss, m.Result, m.BallLog, m.WinnerUserID, m.TrophyDeltaHome, m.TrophyDeltaAway, m.CompletedAt, m.AwayUserID, m.IsBot, m.BotProfile,
		m.BreakState, m.BreakStartedAt, m.SuperState, m.SuperStartedAt, m.State, m.CallDeadline)
	return err
}

type LineupRow struct {
	MatchID      uuid.UUID
	UserID       string
	CardIDs      []uuid.UUID
	BattingOrder []uuid.UUID
	BowlingPlan  []uuid.UUID
	TossPref     string
	LockedAt     *time.Time
	Snapshot     []byte
	Tactics      []byte // engine.Tactics as JSON; nil means the captain decides
	CaptainID    *uuid.UUID
	BreakCall    *string
	BreakOrder   []uuid.UUID // new batting order (chasing) or bowling plan (defending)
	BreakLocked  *time.Time
	SuperPicks   []byte // engine.SuperOverPicks
	SuperLocked  *time.Time
	BatPlan      string // first-innings game plans ("" = captain decides)
	BowlPlan     string
}

func (s *Store) UpsertLineup(ctx context.Context, l LineupRow) error {
	return upsertLineup(ctx, s.Pool, l)
}

func upsertLineup(ctx context.Context, q querier, l LineupRow) error {
	_, err := q.Exec(ctx, `
		INSERT INTO match_lineups (match_id, user_id, card_ids, batting_order, bowling_plan, toss_pref, locked_at, cards_snapshot, tactics, captain_id, bat_plan, bowl_plan)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (match_id, user_id) DO UPDATE SET
			card_ids=EXCLUDED.card_ids, batting_order=EXCLUDED.batting_order, bowling_plan=EXCLUDED.bowling_plan,
			toss_pref=EXCLUDED.toss_pref, locked_at=EXCLUDED.locked_at, cards_snapshot=EXCLUDED.cards_snapshot,
			tactics=EXCLUDED.tactics, captain_id=EXCLUDED.captain_id, bat_plan=EXCLUDED.bat_plan, bowl_plan=EXCLUDED.bowl_plan
	`, l.MatchID, l.UserID, l.CardIDs, l.BattingOrder, l.BowlingPlan, l.TossPref, l.LockedAt, l.Snapshot, l.Tactics, l.CaptainID, l.BatPlan, l.BowlPlan)
	return err
}

func (s *Store) Lineups(ctx context.Context, matchID uuid.UUID) ([]LineupRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT match_id, user_id, card_ids, batting_order, bowling_plan, toss_pref, locked_at, cards_snapshot, tactics,
			captain_id, break_call, break_order, break_locked_at, super_picks, super_locked_at, bat_plan, bowl_plan
		FROM match_lineups WHERE match_id=$1
	`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LineupRow
	for rows.Next() {
		var l LineupRow
		if err := rows.Scan(&l.MatchID, &l.UserID, &l.CardIDs, &l.BattingOrder, &l.BowlingPlan, &l.TossPref, &l.LockedAt, &l.Snapshot, &l.Tactics,
			&l.CaptainID, &l.BreakCall, &l.BreakOrder, &l.BreakLocked, &l.SuperPicks, &l.SuperLocked, &l.BatPlan, &l.BowlPlan); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Reward is what a match paid a player.
type Reward struct {
	CardIDs    []uuid.UUID
	TrainingXP int
}

// InsertReward records a match's reward and adds its training XP to the
// player's balance, both or neither. The cards themselves already exist.
func (s *Store) InsertReward(ctx context.Context, userID, matchID uuid.UUID, r Reward) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO reward_grants (user_id, match_id, card_ids, training_xp) VALUES ($1,$2,$3,$4)`,
		userID, matchID, r.CardIDs, r.TrainingXP); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET training_xp = training_xp + $2 WHERE id = $1`, userID, r.TrainingXP); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RewardsForMatch is what the match paid the player: nothing for a loss.
func (s *Store) RewardsForMatch(ctx context.Context, userID, matchID uuid.UUID) (Reward, error) {
	var r Reward
	err := s.Pool.QueryRow(ctx, `SELECT card_ids, training_xp FROM reward_grants WHERE user_id=$1 AND match_id=$2`, userID, matchID).
		Scan(&r.CardIDs, &r.TrainingXP)
	if err == pgx.ErrNoRows {
		return Reward{}, nil
	}
	return r, err
}

func (s *Store) InsertTraining(ctx context.Context, userID, target uuid.UUID, sac []uuid.UUID, xp, level int) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO training_log (user_id, target_card_id, sacrifice_ids, xp_gained, new_level)
		VALUES ($1,$2,$3,$4,$5)
	`, userID, target, sac, xp, level)
	return err
}

// SquadRow is a user's saved default team and strategy.
type SquadRow struct {
	CardIDs      []uuid.UUID
	BattingOrder []uuid.UUID
	BowlingPlan  []uuid.UUID
	TossPref     string
	Tactics      []byte // unused since captains decide tactics
	CaptainID    *uuid.UUID
	BatPlan      string
	BowlPlan     string
}

func (s *Store) SaveSquad(ctx context.Context, userID uuid.UUID, sq SquadRow) error {
	if sq.TossPref == "" {
		sq.TossPref = "chase"
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO user_squads (user_id, card_ids, batting_order, bowling_plan, toss_pref, tactics, captain_id, bat_plan, bowl_plan)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (user_id) DO UPDATE SET card_ids=EXCLUDED.card_ids, batting_order=EXCLUDED.batting_order,
			bowling_plan=EXCLUDED.bowling_plan, toss_pref=EXCLUDED.toss_pref, tactics=EXCLUDED.tactics,
			captain_id=EXCLUDED.captain_id, bat_plan=EXCLUDED.bat_plan, bowl_plan=EXCLUDED.bowl_plan, updated_at=now()
	`, userID, sq.CardIDs, sq.BattingOrder, sq.BowlingPlan, sq.TossPref, sq.Tactics, sq.CaptainID, sq.BatPlan, sq.BowlPlan)
	return err
}

// Squad returns the saved default, or a zero SquadRow if none is saved.
func (s *Store) Squad(ctx context.Context, userID uuid.UUID) (SquadRow, error) {
	var sq SquadRow
	err := s.Pool.QueryRow(ctx, `SELECT card_ids, batting_order, bowling_plan, toss_pref, tactics, captain_id, bat_plan, bowl_plan FROM user_squads WHERE user_id=$1`, userID).
		Scan(&sq.CardIDs, &sq.BattingOrder, &sq.BowlingPlan, &sq.TossPref, &sq.Tactics, &sq.CaptainID, &sq.BatPlan, &sq.BowlPlan)
	if err == pgx.ErrNoRows {
		return SquadRow{}, nil
	}
	return sq, err
}

// ShortOfTeam lists the players who don't own enough different cricketers for a
// team, with the role of each missing place.
func (s *Store) ShortOfTeam(ctx context.Context) (map[uuid.UUID][]engine.Role, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id, coalesce(p.role, ''), count(DISTINCT c.player_id)
		FROM users u LEFT JOIN cards c ON c.user_id = u.id LEFT JOIN players p ON p.id = c.player_id
		GROUP BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[uuid.UUID]map[engine.Role]int{}
	for rows.Next() {
		var id uuid.UUID
		var role string
		var n int
		if err := rows.Scan(&id, &role, &n); err != nil {
			return nil, err
		}
		if have[id] == nil {
			have[id] = map[engine.Role]int{}
		}
		have[id][engine.Role(role)] = n
	}
	short := map[uuid.UUID][]engine.Role{}
	for id, n := range have {
		for _, place := range engine.TeamShape {
			for i := n[place.Role]; i < place.Count; i++ {
				short[id] = append(short[id], place.Role)
			}
		}
	}
	return short, rows.Err()
}

// onBoard is who the leaderboard has in a season, as a condition on users: the
// players who have finished its placement matches, and the accounts made since it
// started. The others still have last season's trophies. A zero season, for when
// none is running, has everyone.
func onBoard(now season.Season) (cond string, args []any) {
	if now.Number == 0 {
		return `true`, nil
	}
	return `(users.created_at >= $1 OR EXISTS (
		SELECT 1 FROM user_seasons us WHERE us.user_id = users.id AND us.season = $2 AND us.placed >= $3))`,
		[]any{now.Start, now.Number, len(trophy.PlacementSteps)}
}

func (s *Store) Leaderboard(ctx context.Context, now season.Season, arena string, limit int) ([]User, error) {
	cond, args := onBoard(now)
	q := `SELECT id, username, password_hash, trophies, arena, created_at, best_trophies, best_at FROM users WHERE ` + cond
	if arena != "" {
		args = append(args, arena)
		q += fmt.Sprintf(` AND arena=$%d`, len(args))
	}
	q += ` ORDER BY trophies DESC, created_at ASC LIMIT ` + fmt.Sprintf("%d", limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Trophies, &u.Arena, &u.CreatedAt, &u.BestTrophies, &u.BestAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) AllUsers(ctx context.Context) ([]User, error) {
	return s.Leaderboard(ctx, season.Season{}, "", 10000)
}

// CompletedMatch is the slim view of a finished match used for career stats
// (it skips the ball log, which is the bulk of each row).
type CompletedMatch struct {
	ID              uuid.UUID
	HomeUserID      uuid.UUID
	AwayUserID      *uuid.UUID
	IsBot           bool
	BotProfile      []byte
	Result          []byte
	TrophyDeltaHome *int
	TrophyDeltaAway *int
	CreatedAt       time.Time
	Snapshot        []byte // the viewing user's lineup cards
}

// CompletedMatchesWithLineup returns every finished match the user played,
// joined with that user's own lineup snapshot.
func (s *Store) CompletedMatchesWithLineup(ctx context.Context, userID uuid.UUID) ([]CompletedMatch, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT m.id, m.home_user_id, m.away_user_id, m.is_bot, m.bot_profile, m.result,
			m.trophy_delta_home, m.trophy_delta_away, m.created_at, l.cards_snapshot
		FROM matches m
		JOIN match_lineups l ON l.match_id = m.id AND l.user_id = $2
		WHERE (m.home_user_id = $1 OR m.away_user_id = $1)
			AND m.status = 'COMPLETE' AND m.result IS NOT NULL AND m.mode = 'ranked'
		ORDER BY m.created_at
	`, userID, userID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompletedMatch
	for rows.Next() {
		var m CompletedMatch
		if err := rows.Scan(&m.ID, &m.HomeUserID, &m.AwayUserID, &m.IsBot, &m.BotProfile, &m.Result,
			&m.TrophyDeltaHome, &m.TrophyDeltaAway, &m.CreatedAt, &m.Snapshot); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Rank is a player's 1-based position on the leaderboard, nil if they aren't on it.
func (s *Store) Rank(ctx context.Context, now season.Season, userID uuid.UUID) (*int, error) {
	cond, args := onBoard(now)
	me := fmt.Sprintf("$%d", len(args)+1)
	var n *int
	err := s.Pool.QueryRow(ctx, `
		SELECT (SELECT count(*) + 1 FROM users WHERE `+cond+` AND trophies > (SELECT trophies FROM users WHERE id = `+me+`))
		FROM users WHERE id = `+me+` AND `+cond, append(args, userID)...).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return n, err
}

// CountUsers returns how many players the leaderboard has, for "rank X of Y".
func (s *Store) CountUsers(ctx context.Context, now season.Season) (int, error) {
	cond, args := onBoard(now)
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE `+cond, args...).Scan(&n)
	return n, err
}
