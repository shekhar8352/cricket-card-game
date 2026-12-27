-- Account recovery: a scrambled copy of the player's recovery code (NULL until
-- they have one), and a number that goes up with every password change so that
-- older sign-ins stop working.
ALTER TABLE users ADD COLUMN IF NOT EXISTS recovery_hash TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INT NOT NULL DEFAULT 0;
