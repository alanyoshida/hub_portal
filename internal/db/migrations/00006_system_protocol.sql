-- +goose Up
-- A short sequential number people can read aloud and search for, alongside the uuid.
ALTER TABLE systems ADD COLUMN protocol bigint GENERATED ALWAYS AS IDENTITY;
CREATE UNIQUE INDEX systems_protocol_idx ON systems (protocol);

-- +goose Down
ALTER TABLE systems DROP COLUMN protocol;
