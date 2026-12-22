ALTER TABLE workloads
    ADD COLUMN spec_id TEXT,
    ADD COLUMN volumes JSONB NOT NULL DEFAULT '[]'::jsonb;
