DROP INDEX IF EXISTS idx_sessions_device_id;

ALTER TABLE sessions
    DROP COLUMN IF EXISTS os,
    DROP COLUMN IF EXISTS browser,
    DROP COLUMN IF EXISTS device_type,
    DROP COLUMN IF EXISTS device_name,
    DROP COLUMN IF EXISTS device_id;
