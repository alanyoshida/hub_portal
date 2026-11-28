-- +goose Up
-- Only the SHA-256 of each key is kept; the value is shown once, on issue.
CREATE TABLE registration_keys (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text NOT NULL,
    key_hash        bytea NOT NULL UNIQUE,
    system_id       uuid REFERENCES systems (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    created_by_id   text NOT NULL,
    created_by_name text NOT NULL,
    revoked_at      timestamptz,
    last_used_at    timestamptz
);

CREATE INDEX registration_keys_system_idx ON registration_keys (system_id) WHERE system_id IS NOT NULL;

-- +goose Down
DROP TABLE registration_keys;
