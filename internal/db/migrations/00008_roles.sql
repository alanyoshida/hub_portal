-- +goose Up
CREATE TABLE roles (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    system_id   uuid NOT NULL REFERENCES systems (id) ON DELETE CASCADE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX roles_name_per_system_idx ON roles (system_id, lower(name));

CREATE TABLE role_permissions (
    role_id    uuid NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission text NOT NULL,
    PRIMARY KEY (role_id, permission)
);

CREATE TABLE role_grants (
    role_id    uuid NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    group_name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, group_name)
);

CREATE INDEX role_grants_group_idx ON role_grants (group_name);

-- +goose Down
DROP TABLE role_grants;
DROP TABLE role_permissions;
DROP TABLE roles;
