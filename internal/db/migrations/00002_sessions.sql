-- +goose Up
CREATE TABLE login_states (
    state         text PRIMARY KEY,
    nonce         text NOT NULL,
    code_verifier text NOT NULL,
    return_to     text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- The cookie carries a random identifier; only its SHA-256 is stored, so a copy
-- of this table does not let anyone impersonate a session.
CREATE TABLE sessions (
    id_hash          bytea PRIMARY KEY,
    subject          text NOT NULL,
    name             text NOT NULL,
    groups           text[] NOT NULL DEFAULT '{}',
    access_token     text NOT NULL,
    refresh_token    text NOT NULL,
    id_token         text NOT NULL,
    token_expires_at timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sessions_updated_at_idx ON sessions (updated_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE login_states;
