-- A card's training path (engine.PathDef), and whether its one change is used.
-- Existing cards start without a path and keep growing evenly.
ALTER TABLE cards ADD COLUMN IF NOT EXISTS path TEXT NOT NULL DEFAULT '';
ALTER TABLE cards ADD COLUMN IF NOT EXISTS path_changed BOOLEAN NOT NULL DEFAULT false;
