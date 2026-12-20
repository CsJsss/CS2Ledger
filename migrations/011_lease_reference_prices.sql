CREATE TABLE IF NOT EXISTS lease_reference_prices (
    template_id TEXT PRIMARY KEY,
    item_name TEXT NOT NULL,
    price_fen INTEGER NOT NULL,
    source TEXT NOT NULL,
    observed_at INTEGER NOT NULL
);
