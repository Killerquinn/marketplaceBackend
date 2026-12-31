package repo

import sqlparts "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/sql-parts"

// Locking the cart makes a second "place order" request wait, and then find the cart empty.
const lockCartQuery = `
SELECT c.offer_id, c.quantity, o.price_cents, p.title, o.is_active AND o.currency = $2
FROM cart_items c
JOIN offers o ON o.id = c.offer_id
JOIN products p ON p.id = o.product_id
WHERE c.user_id = $1
ORDER BY c.offer_id
FOR UPDATE OF c`

const clearCartQuery = `
DELETE FROM cart_items
WHERE user_id = $1 AND offer_id = ANY($2::uuid[])`

const findPendingOrderQuery = `
SELECT id
FROM orders
WHERE user_id = $1 AND status = 'pending'`

// SKIP LOCKED leaves out keys that another order is taking right now, instead of waiting for it.
const pickKeysQuery = `
SELECT k.id
FROM digital_keys k
WHERE k.offer_id = $1 AND ` + sqlparts.AvailableKey + `
ORDER BY k.id
LIMIT $2
FOR UPDATE SKIP LOCKED`

const createOrderQuery = `
INSERT INTO orders (user_id, total_cents, currency, expires_at)
VALUES ($1, $2, $3, now() + make_interval(secs => $4))
RETURNING id`

const createOrderItemQuery = `
WITH item AS (
    INSERT INTO order_items (order_id, offer_id, unit_price_cents, quantity)
    VALUES ($1, $2, $3, $4)
    RETURNING id
)
UPDATE digital_keys
SET status = 'reserved',
    reserved_until = (SELECT expires_at FROM orders WHERE id = $1),
    order_item_id = (SELECT id FROM item)
WHERE id = ANY($5::uuid[])`

const orderColumns = `
SELECT id, status, total_cents, currency, created_at, expires_at
FROM orders`

const listOrdersQuery = orderColumns + `
WHERE user_id = $1
  AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3::uuid))
ORDER BY created_at DESC, id DESC
LIMIT $4`

const findOrderQuery = orderColumns + `
WHERE id = $1 AND user_id = $2`

const lockOrderQuery = `
SELECT status, expires_at < now()
FROM orders
WHERE id = $1 AND user_id = $2
FOR UPDATE`

const listOrderItemsQuery = `
SELECT oi.order_id, oi.id, oi.offer_id, oi.quantity, oi.unit_price_cents, oi.unit_price_cents * oi.quantity,
       p.slug, p.title, p.cover_url, pl.name, r.name,
       s.id, s.name
FROM order_items oi
JOIN offers o ON o.id = oi.offer_id
JOIN products p ON p.id = o.product_id
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
JOIN sellers s ON s.id = o.seller_id
WHERE oi.order_id = ANY($1::uuid[])
ORDER BY p.title, oi.id`

// The status is checked here too, so unpaid keys never leave the database.
const listPaidKeysQuery = `
SELECT k.order_item_id, k.code_encrypted
FROM digital_keys k
JOIN order_items oi ON oi.id = k.order_item_id
JOIN orders o ON o.id = oi.order_id
WHERE o.id = $1 AND o.status = 'paid' AND k.status = 'sold'
ORDER BY k.id`

// Once locked, the keys can't be taken by another order, even if the reservation ends during the payment.
const lockReservedKeysQuery = `
SELECT k.id
FROM digital_keys k
JOIN order_items oi ON oi.id = k.order_item_id
WHERE oi.order_id = $1 AND k.status = 'reserved'
ORDER BY k.id
FOR UPDATE OF k`

const countOrderedKeysQuery = `
SELECT sum(quantity)
FROM order_items
WHERE order_id = $1`

const sellKeysQuery = `
UPDATE digital_keys
SET status = 'sold', reserved_until = NULL, sold_at = now()
WHERE id = ANY($1::uuid[])`

const createPaymentQuery = `
INSERT INTO payments (order_id, provider, provider_ref, status)
VALUES ($1, $2, NULLIF($3, ''), $4)`

const setOrderStatusQuery = `
UPDATE orders
SET status = $2
WHERE id = $1`

const releaseKeysQuery = `
UPDATE digital_keys k
SET status = 'available', reserved_until = NULL, order_item_id = NULL
FROM order_items oi
WHERE oi.id = k.order_item_id AND oi.order_id = $1 AND k.status = 'reserved'`

// failOverdue needs a CTE named overdue. Keys already taken by another order
// point to that order's item, so they are left alone.
const failOverdue = `,
failed AS (
    UPDATE orders o
    SET status = 'failed'
    FROM overdue
    WHERE o.id = overdue.id
    RETURNING o.id
),
released AS (
    UPDATE digital_keys k
    SET status = 'available', reserved_until = NULL, order_item_id = NULL
    FROM order_items oi
    JOIN failed ON failed.id = oi.order_id
    WHERE k.order_item_id = oi.id AND k.status = 'reserved'
)
SELECT count(*) FROM failed`

const failUserOverdueQuery = `
WITH overdue AS (
    SELECT id
    FROM orders
    WHERE user_id = $1 AND status = 'pending' AND expires_at < now()
    FOR UPDATE
)` + failOverdue

const failAllOverdueQuery = `
WITH overdue AS (
    SELECT id
    FROM orders
    WHERE status = 'pending' AND expires_at < now()
    ORDER BY expires_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)` + failOverdue
