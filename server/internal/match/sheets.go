package match

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/stats"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

// errUncountable means a match's record can't be counted, now or later.
var errUncountable = errors.New("can't be counted")

// saveSheets records a finished ranked match for the Stats page, once for each
// player in it. Doing it again changes nothing.
func (s *Service) saveSheets(ctx context.Context, m store.MatchRow, res engine.MatchResult, home, away engine.Lineup) error {
	if m.Mode != ModeRanked {
		return nil
	}
	players := map[string]uuid.UUID{"home": m.HomeUserID}
	if !m.IsBot && m.AwayUserID != nil {
		players["away"] = *m.AwayUserID
	}
	teams := map[string]engine.Lineup{"home": home, "away": away}
	cards := slices.Concat(home.Cards, away.Cards)
	var errs []error
	for _, side := range []string{"home", "away"} {
		player, ok := players[side]
		if !ok {
			continue
		}
		sheet, err := stats.Count(res, side, cards)
		if err != nil {
			return fmt.Errorf("%w: %w", errUncountable, err)
		}
		own, err := s.Store.OwnCalls(ctx, m.ID, side)
		if err != nil {
			errs = append(errs, err) // no sheet rather than one that says the captain made every call
			continue
		}
		sheet.Tactics = stats.CountTactics(res, stats.Team{Side: side, Lineup: teams[side], Own: own})
		outcome := "L"
		switch res.Winner {
		case side:
			outcome = "W"
		case "tie":
			outcome = "T"
		}
		errs = append(errs, s.Store.SaveSheet(ctx, store.SheetRow{
			UserID: player, MatchID: m.ID, PlayedAt: m.CreatedAt, VsBot: m.IsBot, BatFirst: res.Innings[0].BattingSide == side,
			Pitch: string(res.Pitch), Outcome: outcome, Data: mustJSON(sheet), Marks: sheet.Marks(),
		}))
	}
	return errors.Join(errs...)
}

// fillSheet records a match that has already been played.
func (s *Service) fillSheet(ctx context.Context, id uuid.UUID) error {
	m, homeL, awayL, err := s.loadSides(ctx, id)
	if err != nil {
		return err
	}
	if homeL == nil || awayL == nil {
		return fmt.Errorf("%w: a line-up is missing", errUncountable)
	}
	home, homeErr := lineupFromRow(*homeL)
	away, awayErr := lineupFromRow(*awayL)
	if err := errors.Join(homeErr, awayErr); err != nil {
		return fmt.Errorf("%w: its teams: %w", errUncountable, err)
	}
	var res engine.MatchResult
	if err := json.Unmarshal(m.Result, &res); err != nil {
		return fmt.Errorf("%w: %w", errUncountable, err)
	}
	return s.saveSheets(ctx, m, res, home, away)
}

// SheetFiller records the matches that have no up-to-date sheet, a few at a
// time and the newest first: those played before there were sheets or their plain
// numbers, counted by older rules, or whose sheet couldn't be saved when they ended.
type SheetFiller struct {
	s      *Service
	before store.MatchKey     // where the pass has got to
	retry  time.Time          // after a failed lookup, when to go on
	saved  int                // in this pass
	bad    map[uuid.UUID]bool // can't be counted, so not tried again
}

func (s *Service) NewSheetFiller() *SheetFiller {
	return &SheetFiller{s: s, bad: map[uuid.UUID]bool{}}
}

// SheetsFilled tells whether a SheetFiller has been through every match since the
// server started. What still has no sheet then can't be counted.
func (s *Service) SheetsFilled() bool { return s.sheetsFilled.Load() }

// Step records up to n matches. It returns true at the end of a pass over them
// all; the next step starts a new one. When the database doesn't answer, steps do
// nothing for a minute.
func (f *SheetFiller) Step(ctx context.Context, n int) (done bool) {
	if time.Now().Before(f.retry) {
		return false
	}
	next, err := f.s.Store.MatchesWithoutSheet(ctx, f.before, n)
	if ctx.Err() != nil {
		return true
	}
	if err != nil {
		log.Printf("match sheets: %v", err)
		f.retry = time.Now().Add(time.Minute)
		return false
	}
	for _, k := range next {
		if f.bad[k.ID] {
			continue
		}
		err := f.s.fillSheet(ctx, k.ID)
		switch {
		case ctx.Err() != nil:
			return true
		case errors.Is(err, errUncountable):
			f.bad[k.ID] = true
			log.Printf("match %s: sheet: %v", k.ID, err)
		case err != nil:
			log.Printf("match %s: sheet: %v", k.ID, err)
		default:
			f.saved++
		}
	}
	if len(next) == n {
		f.before = next[n-1]
		return false
	}
	if f.saved > 0 {
		log.Printf("match sheets: added %d matches", f.saved)
	}
	f.before, f.saved = store.MatchKey{}, 0
	f.s.sheetsFilled.Store(true)
	return true
}
