package match

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
)

var (
	errNeedsPath   = errors.New("Choose a training path for this card first")
	errHasPath     = errors.New("This card already has a training path")
	errPathChanged = errors.New("You have already changed this card's path")
	errWrongPath   = errors.New("That path is not for this card")
)

// choosePath is the rule for picking a path: the first pick is free, then a
// card has one change. Picking the path it already has costs nothing.
func choosePath(c store.CardRow, path string) (saved string, changed bool, err error) {
	if _, ok := engine.PathFor(c.Player.Role, path); !ok {
		return "", false, errWrongPath
	}
	switch {
	case c.Path == "" || c.Path == path:
		return path, c.PathChanged, nil
	case c.PathChanged:
		return "", false, errPathChanged
	}
	return path, true, nil
}

// trainingPath is the path a card trains on when path is sent with the session.
// Training can set a card's first path but never change one. It returns "" for
// a card without a path when none is sent.
func trainingPath(c store.CardRow, path string) (string, error) {
	if path == "" {
		return c.Path, nil
	}
	if _, ok := engine.PathFor(c.Player.Role, path); !ok {
		return "", errWrongPath
	}
	if c.Path != "" && c.Path != path {
		return "", errHasPath
	}
	return path, nil
}

// SetPath picks or changes a card's training path. It works at any level, so
// cards at their level limit can take one too.
func (s *Service) SetPath(ctx context.Context, user store.User, cardID uuid.UUID, path string) (store.CardRow, error) {
	err := s.Store.SetPath(ctx, user.ID, cardID, func(c store.CardRow) (string, bool, error) {
		return choosePath(c, path)
	})
	if err != nil {
		return store.CardRow{}, err
	}
	return s.Store.CardByID(ctx, cardID)
}

// PathOption is how a card would rate on a path.
type PathOption struct {
	ID   string `json:"id"`   // "" for even growth
	Now  int    `json:"now"`  // at its level
	Full int    `json:"full"` // fully trained
}

// PathOptions rates one of the player's cards on even growth and on each path
// of its role.
func (s *Service) PathOptions(ctx context.Context, user store.User, cardID uuid.UUID) ([]PathOption, error) {
	c, err := s.Store.CardByID(ctx, cardID)
	if err != nil || c.UserID != user.ID {
		return nil, store.ErrNotOwned
	}
	rate := func(path string) PathOption {
		e := c.ToEngine()
		e.Path = path
		now := engine.Overall(e)
		e.Level = engine.LevelCap(e.Rarity)
		return PathOption{ID: path, Now: now, Full: engine.Overall(e)}
	}
	out := []PathOption{rate("")}
	for _, p := range engine.Paths() {
		if p.Role == c.Player.Role {
			out = append(out, rate(p.ID))
		}
	}
	return out, nil
}
