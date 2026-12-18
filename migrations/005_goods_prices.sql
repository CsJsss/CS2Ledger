CREATE TABLE IF NOT EXISTS goods_prices (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    good_id         INTEGER NOT NULL,
    parent_good_id  INTEGER,
    variant_key     TEXT,
    variant_label   TEXT,

    -- identification
    name                TEXT NOT NULL,
    market_hash_name    TEXT NOT NULL,
    group_hash_name     TEXT DEFAULT '',
    type_localized_name     TEXT DEFAULT '',
    rarity_localized_name   TEXT DEFAULT '',
    exterior_localized_name TEXT DEFAULT '',
    img                 TEXT DEFAULT '',

    -- buff
    buff_sell_price REAL NOT NULL DEFAULT 0,
    buff_buy_price  REAL NOT NULL DEFAULT 0,
    buff_sell_num   INTEGER NOT NULL DEFAULT 0,
    buff_buy_num    INTEGER NOT NULL DEFAULT 0,

    -- yyyp
    yyyp_sell_price  REAL NOT NULL DEFAULT 0,
    yyyp_buy_price   REAL NOT NULL DEFAULT 0,
    yyyp_sell_num    INTEGER NOT NULL DEFAULT 0,
    yyyp_buy_num     INTEGER NOT NULL DEFAULT 0,
    yyyp_lease_price        REAL NOT NULL DEFAULT 0,
    yyyp_long_lease_price   REAL NOT NULL DEFAULT 0,
    yyyp_lease_num          INTEGER NOT NULL DEFAULT 0,
    yyyp_lease_annual       REAL NOT NULL DEFAULT 0,
    yyyp_long_lease_annual  REAL NOT NULL DEFAULT 0,
    yyyp_transfer_price     REAL NOT NULL DEFAULT 0,
    yyyp_steam_price        REAL NOT NULL DEFAULT 0,

    -- c5
    c5_sell_price  REAL NOT NULL DEFAULT 0,
    c5_buy_price   REAL NOT NULL DEFAULT 0,
    c5_sell_num    INTEGER NOT NULL DEFAULT 0,
    c5_buy_num     INTEGER NOT NULL DEFAULT 0,
    c5_lease_price       REAL NOT NULL DEFAULT 0,
    c5_long_lease_price  REAL NOT NULL DEFAULT 0,

    -- igxe
    igxe_sell_price  REAL NOT NULL DEFAULT 0,
    igxe_buy_price   REAL NOT NULL DEFAULT 0,
    igxe_sell_num    INTEGER NOT NULL DEFAULT 0,
    igxe_buy_num     INTEGER NOT NULL DEFAULT 0,
    igxe_lease_price       REAL NOT NULL DEFAULT 0,
    igxe_long_lease_price  REAL NOT NULL DEFAULT 0,
    igxe_lease_num         INTEGER NOT NULL DEFAULT 0,

    -- eco
    eco_sell_price  REAL NOT NULL DEFAULT 0,
    eco_buy_price   REAL NOT NULL DEFAULT 0,
    eco_sell_num    INTEGER NOT NULL DEFAULT 0,
    eco_buy_num     INTEGER NOT NULL DEFAULT 0,

    -- price trends (buff sell price change rates)
    sell_price_rate_1   REAL NOT NULL DEFAULT 0,
    sell_price_rate_7   REAL NOT NULL DEFAULT 0,
    sell_price_rate_15  REAL NOT NULL DEFAULT 0,
    sell_price_rate_30  REAL NOT NULL DEFAULT 0,
    sell_price_rate_90  REAL NOT NULL DEFAULT 0,
    sell_price_rate_180 REAL NOT NULL DEFAULT 0,
    sell_price_rate_365 REAL NOT NULL DEFAULT 0,

    -- stats & metadata
    statistic           INTEGER NOT NULL DEFAULT 0,
    rank_num            INTEGER NOT NULL DEFAULT 0,
    rank_num_change     INTEGER NOT NULL DEFAULT 0,
    turnover_number     INTEGER NOT NULL DEFAULT 0,
    turnover_avg_price  REAL NOT NULL DEFAULT 0,
    min_float           REAL NOT NULL DEFAULT 0,
    max_float           REAL NOT NULL DEFAULT 0,

    -- platform id mapping
    buff_id  INTEGER NOT NULL DEFAULT 0,
    yyyp_id  INTEGER NOT NULL DEFAULT 0,
    c5_id    INTEGER NOT NULL DEFAULT 0,
    igxe_id  INTEGER NOT NULL DEFAULT 0,
    eco_id   INTEGER NOT NULL DEFAULT 0,
    eco_sku_id TEXT DEFAULT '',

    -- item attributes
    def_index   INTEGER NOT NULL DEFAULT 0,
    paint_index INTEGER NOT NULL DEFAULT 0,

    -- computed best strategy
    best_buy_platform   TEXT DEFAULT '',
    best_buy_price      REAL NOT NULL DEFAULT 0,
    best_sell_platform  TEXT DEFAULT '',
    best_sell_price     REAL NOT NULL DEFAULT 0,
    max_spread          REAL NOT NULL DEFAULT 0,
    max_spread_rate     REAL NOT NULL DEFAULT 0,

    -- state
    is_starred      INTEGER NOT NULL DEFAULT 0,
    raw_json        TEXT DEFAULT '',
    csqaq_updated_at INTEGER NOT NULL DEFAULT 0,
    created_at      DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at      DATETIME NOT NULL DEFAULT (datetime('now')),
    deleted_at      DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_gp_good_variant ON goods_prices(good_id, variant_key);
CREATE INDEX IF NOT EXISTS idx_gp_type ON goods_prices(type_localized_name);
CREATE INDEX IF NOT EXISTS idx_gp_rarity ON goods_prices(rarity_localized_name);
CREATE INDEX IF NOT EXISTS idx_gp_exterior ON goods_prices(exterior_localized_name);
CREATE INDEX IF NOT EXISTS idx_gp_starred ON goods_prices(is_starred);
CREATE INDEX IF NOT EXISTS idx_gp_spread_rate ON goods_prices(max_spread_rate DESC);
CREATE INDEX IF NOT EXISTS idx_gp_updated ON goods_prices(csqaq_updated_at);
CREATE INDEX IF NOT EXISTS idx_gp_parent ON goods_prices(parent_good_id);

CREATE TABLE IF NOT EXISTS goods_price_history (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    good_id         INTEGER NOT NULL,
    variant_key     TEXT,
    best_buy_platform   TEXT DEFAULT '',
    best_buy_price      REAL NOT NULL DEFAULT 0,
    best_sell_platform  TEXT DEFAULT '',
    best_sell_price     REAL NOT NULL DEFAULT 0,
    max_spread          REAL NOT NULL DEFAULT 0,
    max_spread_rate     REAL NOT NULL DEFAULT 0,
    raw_json        TEXT DEFAULT '',
    recorded_at     DATETIME NOT NULL DEFAULT (datetime('now')),
    created_at      DATETIME NOT NULL DEFAULT (datetime('now')),
    updated_at      DATETIME NOT NULL DEFAULT (datetime('now')),
    deleted_at      DATETIME
);

CREATE INDEX IF NOT EXISTS idx_gph_good_time ON goods_price_history(good_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS user_config (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
