CREATE TYPE audit_outcome AS ENUM ('success', 'failure', 'denied');

CREATE TABLE audit_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    action      TEXT NOT NULL,
    outcome     audit_outcome NOT NULL,
    actor_id    UUID,
    actor_role  TEXT,
    target_type TEXT,
    target_id   TEXT,
    session_id  UUID,
    device_id   TEXT,
    ip_address  TEXT,
    user_agent  TEXT,
    reason      TEXT,
    metadata    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs (action);
CREATE INDEX idx_audit_logs_outcome ON audit_logs (outcome);
CREATE INDEX idx_audit_logs_actor_id ON audit_logs (actor_id) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_logs_target ON audit_logs (target_type, target_id) WHERE target_type IS NOT NULL;
