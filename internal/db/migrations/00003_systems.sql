-- +goose Up
CREATE TYPE system_status AS ENUM ('pending', 'approved', 'refused', 'disabled');

CREATE TABLE systems (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name             text NOT NULL,
    description      text NOT NULL DEFAULT '',
    route            text NOT NULL,
    internal_address text NOT NULL,
    status           system_status NOT NULL DEFAULT 'pending',
    owner_group      text,
    refusal_reason   text,
    registered_at    timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT systems_owner_required CHECK (status NOT IN ('approved', 'disabled') OR owner_group IS NOT NULL)
);

-- A refused system gives its route back, so only the others compete for it.
CREATE UNIQUE INDEX systems_route_taken_idx ON systems (route) WHERE status <> 'refused';
CREATE INDEX systems_owner_group_idx ON systems (owner_group) WHERE owner_group IS NOT NULL;

CREATE TABLE system_images (
    system_id    uuid PRIMARY KEY REFERENCES systems (id) ON DELETE CASCADE,
    content_type text NOT NULL,
    data         bytea NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE system_images;
DROP TABLE systems;
DROP TYPE system_status;
