-- +goose Up
ALTER TABLE runs DROP CONSTRAINT IF EXISTS runs_type_check;
ALTER TABLE runs ADD CONSTRAINT runs_type_check
    CHECK (type IN ('simulation', 'imported_assessment', 'internal_processing', 'lab_assessment'));

-- +goose Down
ALTER TABLE runs DROP CONSTRAINT IF EXISTS runs_type_check;
ALTER TABLE runs ADD CONSTRAINT runs_type_check
    CHECK (type IN ('simulation', 'imported_assessment', 'internal_processing'));
