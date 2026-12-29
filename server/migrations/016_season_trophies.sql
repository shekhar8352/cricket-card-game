-- Trophies in a season. This file only makes room for the records: it never
-- changes a trophy total. A player's own reset does that (see 015).
ALTER TABLE user_seasons ADD COLUMN IF NOT EXISTS trophies_before INT NOT NULL DEFAULT 0; -- the total just before the reset
ALTER TABLE user_seasons ADD COLUMN IF NOT EXISTS trophies_start INT NOT NULL DEFAULT 0;  -- the total it left
ALTER TABLE user_seasons ADD COLUMN IF NOT EXISTS placed INT NOT NULL DEFAULT 0;          -- placement matches finished

-- A permanent badge for players who reached the Hall of Fame (5,000 trophies)
-- before the seasons. Every migration runs each time the API starts, so it is
-- given only when its column is new: getting there later doesn't earn it.
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                 WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'hof_founder') THEN
    ALTER TABLE users ADD COLUMN hof_founder BOOLEAN NOT NULL DEFAULT false;
    UPDATE users SET hof_founder = true WHERE best_trophies >= 5000;
  END IF;
END $$;
