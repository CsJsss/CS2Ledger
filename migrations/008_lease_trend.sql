CREATE TABLE IF NOT EXISTS lease_trend_points (
    account_id INTEGER NOT NULL,
    hour INTEGER NOT NULL,
    collected_at INTEGER NOT NULL,
    orders INTEGER NOT NULL,
    rent_count INTEGER NOT NULL,
    value_count INTEGER NOT NULL,
    matched_count INTEGER NOT NULL,
    rent_fen INTEGER NOT NULL,
    value_fen INTEGER NOT NULL,
    permille REAL,
    PRIMARY KEY (account_id, hour)
);
