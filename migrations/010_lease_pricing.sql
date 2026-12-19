ALTER TABLE lease_policies ADD COLUMN max_change_bp INTEGER NOT NULL DEFAULT 1500;
ALTER TABLE lease_policies ADD COLUMN rent_ratio_overrides TEXT;
