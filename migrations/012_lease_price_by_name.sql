CREATE TABLE lease_reference_prices_by_name (
    platform TEXT NOT NULL,
    item_name TEXT NOT NULL,
    price_fen INTEGER NOT NULL,
    source TEXT NOT NULL,
    observed_at INTEGER NOT NULL,
    PRIMARY KEY (platform, item_name)
);

INSERT INTO lease_reference_prices_by_name (platform, item_name, price_fen, source, observed_at)
SELECT 'uuyp', TRIM(item_name), price_fen, source, observed_at
FROM (
    SELECT *, ROW_NUMBER() OVER (
        PARTITION BY TRIM(item_name) ORDER BY observed_at DESC, rowid DESC
    ) AS rank
    FROM lease_reference_prices
    WHERE TRIM(item_name) <> '' AND price_fen > 0
)
WHERE rank = 1;

DROP TABLE lease_reference_prices;
ALTER TABLE lease_reference_prices_by_name RENAME TO lease_reference_prices;
