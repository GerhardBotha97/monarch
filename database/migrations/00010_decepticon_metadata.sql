-- +goose Up

-- The Decepticon registration was seeded before its upstream license and
-- documentation were verified. Startup preserves existing registry rows, so
-- refresh the metadata for deployments that already have the placeholder.
UPDATE tools
SET license = 'Apache-2.0',
    homepage = 'https://decepticon.red',
    user_guide = 'https://docs.decepticon.red',
    updated_at = now()
WHERE slug = 'decepticon'
  AND (license = 'unverified' OR homepage IS NULL OR user_guide IS NULL);

-- +goose Down
UPDATE tools
SET license = 'unverified', homepage = NULL, user_guide = NULL, updated_at = now()
WHERE slug = 'decepticon';
