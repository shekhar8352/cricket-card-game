-- The plain numbers of each match (stats.Marks), for ranking all players on the
-- records boards without reading every summary. Empty in rows saved before this
-- file: the API fills them in, as it does missing rows.
ALTER TABLE match_sheets
    ADD COLUMN IF NOT EXISTS runs INT,          -- the team's batting
    ADD COLUMN IF NOT EXISTS balls INT,
    ADD COLUMN IF NOT EXISTS wickets INT,
    ADD COLUMN IF NOT EXISTS sixes INT,
    ADD COLUMN IF NOT EXISTS opp_runs INT,      -- its bowling
    ADD COLUMN IF NOT EXISTS opp_balls INT,
    ADD COLUMN IF NOT EXISTS opp_wickets INT,
    ADD COLUMN IF NOT EXISTS score_player TEXT, -- its best score, empty without a run
    ADD COLUMN IF NOT EXISTS score_runs INT,
    ADD COLUMN IF NOT EXISTS score_balls INT,
    ADD COLUMN IF NOT EXISTS spell_player TEXT, -- its best spell, empty without a wicket
    ADD COLUMN IF NOT EXISTS spell_wickets INT,
    ADD COLUMN IF NOT EXISTS spell_runs INT;
