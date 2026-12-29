-- Seasons: at the start of each one a player chooses 14 cards and loses the
-- rest. This file only makes room for the records. It never resets anyone.

-- The last season a card stayed trained in, 0 for never.
ALTER TABLE cards ADD COLUMN IF NOT EXISTS kept_season INT NOT NULL DEFAULT 0;

-- One row per player and season, written with the reset itself. Its key is what
-- makes a reset happen only once.
CREATE TABLE IF NOT EXISTS user_seasons (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    season INT NOT NULL,
    auto BOOLEAN NOT NULL DEFAULT false,  -- the 14 were picked for the player
    credit INT NOT NULL DEFAULT 0,        -- training XP paid back
    xp_dropped INT NOT NULL DEFAULT 0,    -- unspent training XP that was lost
    chosen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, season)
);

-- Every card a player owned just before a reset, so that a mistake can be put
-- right. A player's rows are cleared at their next reset.
CREATE TABLE IF NOT EXISTS season_cards (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    season INT NOT NULL,
    card_id UUID NOT NULL,                -- a lost card is no longer in cards
    fate TEXT NOT NULL CHECK (fate IN ('lost', 'reset', 'trained')),
    player_id TEXT NOT NULL REFERENCES players(id),
    rarity TEXT NOT NULL,
    level INT NOT NULL,
    xp INT NOT NULL,
    captain_rep INT NOT NULL,
    fully_trained BOOLEAN NOT NULL,
    path TEXT NOT NULL,
    path_changed BOOLEAN NOT NULL,
    kept_season INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, season, card_id)
);
