-- +goose Up

-- Preserve the exact submitted report bytes so the stored SHA-256 matches
-- the exported file. Existing rows keep content_bytes NULL and fall back to
-- the JSONB representation; new imports and worker artifacts populate it.
ALTER TABLE artifacts ADD COLUMN content_bytes bytea;

-- +goose Down
ALTER TABLE artifacts DROP COLUMN IF EXISTS content_bytes;
