-- +goose Up

-- Fixed-window API-key rate limiting shared by every gateway replica.
CREATE TABLE api_key_rate_windows (
    api_key_id uuid NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    window_start timestamptz NOT NULL,
    count integer NOT NULL,
    PRIMARY KEY (api_key_id, window_start)
);

CREATE INDEX api_key_rate_windows_start_idx ON api_key_rate_windows (window_start);

-- +goose Down
DROP TABLE IF EXISTS api_key_rate_windows;
