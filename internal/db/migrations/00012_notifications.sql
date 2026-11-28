-- +goose Up
-- Notifications keep their audience as a rule, checked when someone reads:
-- groups against the reader's groups, system notifications against her
-- current access to the system.
CREATE TABLE notifications (
    id          bigserial PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    sender_kind text NOT NULL CHECK (sender_kind IN ('admin', 'system')),
    sender_id   text NOT NULL,
    sender_name text NOT NULL,
    system_id   uuid REFERENCES systems (id),
    title       text NOT NULL,
    body        text NOT NULL DEFAULT '',
    link        text NOT NULL DEFAULT '',
    urgent      boolean NOT NULL DEFAULT false,
    audience    text NOT NULL CHECK (audience IN ('all', 'groups', 'people', 'users')),
    groups      text[] NOT NULL DEFAULT '{}',
    subjects    text[] NOT NULL DEFAULT '{}',
    CHECK ((sender_kind = 'system') = (system_id IS NOT NULL))
);

CREATE INDEX notifications_created_idx ON notifications (created_at DESC, id DESC);
CREATE INDEX notifications_system_idx ON notifications (system_id, created_at DESC) WHERE system_id IS NOT NULL;

CREATE TABLE notification_reads (
    notification_id bigint NOT NULL REFERENCES notifications (id) ON DELETE CASCADE,
    subject         text NOT NULL,
    read_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (notification_id, subject)
);

CREATE INDEX notification_reads_subject_idx ON notification_reads (subject);

-- +goose Down
DROP TABLE notification_reads;
DROP TABLE notifications;
