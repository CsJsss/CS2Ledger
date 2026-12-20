CREATE TABLE lease_reference_prices (
    platform TEXT NOT NULL,
    item_name TEXT NOT NULL,
    price_fen INTEGER NOT NULL,
    source TEXT NOT NULL,
    observed_at INTEGER NOT NULL,
    PRIMARY KEY (platform, item_name)
);
