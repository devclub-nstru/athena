ALTER TABLE sessions
    ADD COLUMN device_id   TEXT,
    ADD COLUMN device_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN device_type TEXT NOT NULL DEFAULT 'unknown',
    ADD COLUMN browser     TEXT NOT NULL DEFAULT '',
    ADD COLUMN os          TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_sessions_device_id ON sessions (device_id) WHERE device_id IS NOT NULL;
