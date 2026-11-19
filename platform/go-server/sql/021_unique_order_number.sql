-- Run the preflight queries on the target database during a maintenance window.
-- Resolve every returned row, then apply the ALTER separately.
-- Archive/renumber decisions must be based on verified business records.
SELECT corp_id, TRIM(order_number) AS normalized_number, COUNT(*) AS copies,
       GROUP_CONCAT(id ORDER BY id) AS order_ids
FROM orders
WHERE order_number IS NOT NULL AND TRIM(order_number) <> ''
GROUP BY corp_id, TRIM(order_number)
HAVING COUNT(*) > 1;

SELECT id, corp_id
FROM orders
WHERE order_number IS NULL OR TRIM(order_number) = ''
   OR BINARY order_number <> BINARY TRIM(order_number);

-- Keep this statement disabled until both checks return no rows.
-- ALTER TABLE orders ADD CONSTRAINT uq_orders_corp_number UNIQUE (corp_id, order_number);
