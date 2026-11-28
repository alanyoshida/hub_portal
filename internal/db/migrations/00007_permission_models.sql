-- +goose Up
-- The OpenFGA store that mirrors the system's roles and grants.
ALTER TABLE systems ADD COLUMN fga_store_id text;

CREATE TABLE permission_models (
    system_id    uuid NOT NULL REFERENCES systems (id) ON DELETE CASCADE,
    version      integer NOT NULL,
    module       text NOT NULL,
    permissions  text[] NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    published_by text NOT NULL,
    PRIMARY KEY (system_id, version)
);

-- +goose Down
DROP TABLE permission_models;
ALTER TABLE systems DROP COLUMN fga_store_id;
