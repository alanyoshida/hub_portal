-- +goose Up
-- Each system has its own origin. Entering one goes through the Hub, which
-- hands the browser a single-use code; the code becomes a session valid only
-- at that system's origin. Both are tied to the Hub session and go with it.
CREATE TABLE system_entry_codes (
    code_hash       bytea PRIMARY KEY,
    session_id_hash bytea NOT NULL REFERENCES sessions (id_hash) ON DELETE CASCADE,
    system_id       uuid NOT NULL REFERENCES systems (id) ON DELETE CASCADE,
    state_hash      bytea NOT NULL,
    return_to       text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE system_sessions (
    id_hash         bytea PRIMARY KEY,
    session_id_hash bytea NOT NULL REFERENCES sessions (id_hash) ON DELETE CASCADE,
    system_id       uuid NOT NULL REFERENCES systems (id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX system_sessions_session_idx ON system_sessions (session_id_hash);

-- A system's links are now paths at its own origin: /cadastro-pets/pets/1
-- becomes /pets/1.
UPDATE notifications n
SET link = CASE WHEN n.link = '/' || s.route THEN '/' ELSE substr(n.link, length(s.route) + 2) END
FROM systems s
WHERE n.system_id = s.id AND (n.link = '/' || s.route OR n.link LIKE '/' || s.route || '/%');

-- +goose Down
UPDATE notifications n
SET link = '/' || s.route || n.link
FROM systems s
WHERE n.system_id = s.id AND n.link <> '';

DROP TABLE system_sessions;
DROP TABLE system_entry_codes;
