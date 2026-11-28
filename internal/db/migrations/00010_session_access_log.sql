-- +goose Up
-- Systems this session's first entry or first refusal was already audited for,
-- so each is recorded once per session.
ALTER TABLE sessions ADD COLUMN entered uuid[] NOT NULL DEFAULT '{}';
ALTER TABLE sessions ADD COLUMN refused uuid[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE sessions DROP COLUMN refused;
ALTER TABLE sessions DROP COLUMN entered;
