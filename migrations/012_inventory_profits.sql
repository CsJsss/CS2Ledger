CREATE TABLE inventory_profits (
    account_id INTEGER NOT NULL,
    item_key TEXT NOT NULL,
    name TEXT NOT NULL,
    quantity INTEGER NOT NULL,
    owned INTEGER NOT NULL,
    rented INTEGER NOT NULL,
    buy_price INTEGER,
    market_price INTEGER,
    change INTEGER,
    change_bp INTEGER,
    PRIMARY KEY (account_id, item_key)
);

CREATE TABLE inventory_profit_snapshots (
    account_id INTEGER NOT NULL,
    day TEXT NOT NULL,
    synced_at INTEGER NOT NULL,
    cost INTEGER,
    market_value INTEGER,
    profit INTEGER,
    profit_bp INTEGER,
    missing_cost INTEGER NOT NULL,
    PRIMARY KEY (account_id, day)
);
