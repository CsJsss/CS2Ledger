DELETE FROM bill_records
WHERE id NOT IN (
    SELECT MIN(id) FROM bill_records
    GROUP BY account_id, platform, type_id, type_name, this_money, order_no, add_time
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_bill_unique ON bill_records(account_id, platform, type_id, type_name, this_money, order_no, add_time);
