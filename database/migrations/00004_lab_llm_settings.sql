-- +goose Up

-- ---------------------------------------------------------------------------
-- Lab LLM credentials
--
-- The API key is stored encrypted with MONARCH_ENCRYPTION_KEY (AES-256-GCM)
-- and is never returned by the API. Only a display hint is kept in clear.
-- ---------------------------------------------------------------------------
CREATE TABLE lab_llm_settings (
    workspace_id uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    model text NOT NULL DEFAULT '',
    base_url text NOT NULL DEFAULT '',
    api_key_ciphertext text NOT NULL DEFAULT '',
    api_key_hint text NOT NULL DEFAULT '',
    updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS lab_llm_settings;
