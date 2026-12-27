-- Training XP: a win pays it into the player's balance, and the reward record
-- keeps what each match paid.
ALTER TABLE users ADD COLUMN IF NOT EXISTS training_xp INT NOT NULL DEFAULT 0;
ALTER TABLE reward_grants ADD COLUMN IF NOT EXISTS training_xp INT NOT NULL DEFAULT 0;

-- A permanent badge for cards that were at their level limit when card growth
-- changed. Every migration runs each time the API starts, so the badge is given
-- only when its column is new: cards trained later must not get it.
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                 WHERE table_schema = current_schema() AND table_name = 'cards' AND column_name = 'fully_trained') THEN
    ALTER TABLE cards ADD COLUMN fully_trained BOOLEAN NOT NULL DEFAULT false;
    UPDATE cards SET fully_trained = true
      WHERE level >= CASE rarity WHEN 'Legend' THEN 10 WHEN 'Gold' THEN 9 WHEN 'Silver' THEN 7 ELSE 5 END;
  END IF;
END $$;
