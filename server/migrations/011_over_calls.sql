-- Matches run on calls (Phase 2b). Rows that exist when this first runs keep
-- the old flow (1); new matches default to 2.
ALTER TABLE matches ADD COLUMN IF NOT EXISTS flow_version INT NOT NULL DEFAULT 1;
ALTER TABLE matches ALTER COLUMN flow_version SET DEFAULT 2;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS state JSONB;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS call_deadline TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS matches_call_due ON matches (call_deadline) WHERE call_deadline IS NOT NULL;
CREATE TABLE IF NOT EXISTS match_calls (
    match_id   UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq        INT NOT NULL,
    side       TEXT NOT NULL,
    kind       TEXT NOT NULL,
    payload    JSONB NOT NULL,
    auto       BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (match_id, seq, side)
);
