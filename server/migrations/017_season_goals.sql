-- Season goals, and the retired legend a player can choose for finishing enough
-- of them. This file only makes room for the records.

-- One row each time a player does a goal. Its key is what makes a match count
-- once, however often it is settled.
CREATE TABLE IF NOT EXISTS season_goals (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    season INT NOT NULL,
    goal TEXT NOT NULL,
    key TEXT NOT NULL,                    -- the match or, for the goal that counts captains, the captain
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, season, goal, key)
);

-- One row for each legend chosen, written with the card. Its key is what makes a
-- season give only one.
CREATE TABLE IF NOT EXISTS season_legends (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    season INT NOT NULL,                  -- the season it was earned in
    player_id TEXT NOT NULL REFERENCES players(id),
    card_id UUID NOT NULL,                -- the card can be lost later, so it may no longer be in cards
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, season)
);
