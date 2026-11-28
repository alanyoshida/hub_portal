-- +goose Up
-- Credentials a system uses at run time to write relations through the
-- authorization API. Only the SHA-256 of each value is kept.
CREATE TABLE runtime_credentials (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    system_id       uuid NOT NULL REFERENCES systems (id),
    name            text NOT NULL,
    credential_hash bytea NOT NULL UNIQUE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    created_by_id   text NOT NULL,
    created_by_name text NOT NULL,
    revoked_at      timestamptz,
    revoked_by_name text,
    last_used_at    timestamptz
);

CREATE INDEX runtime_credentials_system_idx ON runtime_credentials (system_id);

-- Groups a system has written as subjects through the authorization API. The
-- gateway sends only these of a person's groups as contextual tuples.
CREATE TABLE system_groups (
    system_id  uuid NOT NULL REFERENCES systems (id),
    group_name text NOT NULL,
    PRIMARY KEY (system_id, group_name)
);

-- +goose Down
DROP TABLE system_groups;
DROP TABLE runtime_credentials;
