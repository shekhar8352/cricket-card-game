-- One row per player and ranked match: what the Stats page adds up. Everything in
-- it can be worked out again from matches, so it is safe to empty: the API fills
-- it in again.
CREATE TABLE IF NOT EXISTS match_sheets (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    version INT NOT NULL,           -- stats.SheetVersion when it was counted
    played_at TIMESTAMPTZ NOT NULL, -- when the match was made, which decides its season
    vs_bot BOOLEAN NOT NULL,
    pitch TEXT NOT NULL,            -- empty for the oldest matches
    bat_first BOOLEAN NOT NULL,
    outcome TEXT NOT NULL CHECK (outcome IN ('W', 'L', 'T')),
    data JSONB NOT NULL,            -- stats.Sheet
    PRIMARY KEY (user_id, match_id)
);
