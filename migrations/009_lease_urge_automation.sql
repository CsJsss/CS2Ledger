ALTER TABLE lease_policies ADD COLUMN urge_interval_minutes INTEGER NOT NULL DEFAULT 60;
ALTER TABLE lease_targets ADD COLUMN last_urge_at INTEGER NOT NULL DEFAULT 0;
