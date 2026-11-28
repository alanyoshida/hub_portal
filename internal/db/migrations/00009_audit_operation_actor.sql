-- +goose Up
-- Operational commands (e.g. `admin authz sync`) act on their own, without a
-- person or a registration key behind them.
ALTER TABLE audit_log DROP CONSTRAINT audit_log_actor_kind_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_actor_kind_check CHECK (actor_kind IN ('pessoa', 'chave', 'operacao'));

-- +goose Down
ALTER TABLE audit_log DROP CONSTRAINT audit_log_actor_kind_check;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_actor_kind_check CHECK (actor_kind IN ('pessoa', 'chave'));
