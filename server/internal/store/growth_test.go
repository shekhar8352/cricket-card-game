package store

import (
	"testing"

	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
)

func TestOwnedCardsUseNewGrowth(t *testing.T) {
	c := CardRow{Rarity: engine.RarityLegend, Level: 10, Player: engine.Card{Role: engine.RoleBOWL, Attrs: engine.Attributes{Accuracy: 80}}}
	if got := engine.Effective(c.ToEngine()).Accuracy; got != 88 {
		t.Errorf("fully trained accuracy %d, want 88", got)
	}
}
