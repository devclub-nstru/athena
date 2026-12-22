ALTER TABLE workloads
    DROP COLUMN IF EXISTS volumes,
    DROP COLUMN IF EXISTS spec_id;
