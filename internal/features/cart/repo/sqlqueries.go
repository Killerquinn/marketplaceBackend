package repo

import sqlparts "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/sql-parts"

// countKeys needs offers as o.
const countKeys = `(SELECT count(*) FROM digital_keys k WHERE k.offer_id = o.id AND ` + sqlparts.AvailableKey + `)`

// Nothing can be bought from an offer that is inactive or in another currency, so its count is 0.
const listItemsQuery = `
SELECT o.id, c.quantity, o.price_cents,
       CASE WHEN o.is_active AND o.currency = $2 THEN ` + countKeys + ` ELSE 0 END AS available_count,
       p.slug, p.title, p.cover_url, pl.name, r.name,
       s.id, s.name
FROM cart_items c
JOIN offers o ON o.id = c.offer_id
JOIN products p ON p.id = o.product_id
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
JOIN sellers s ON s.id = o.seller_id
WHERE c.user_id = $1
ORDER BY p.title, o.id`

const findStockQuery = `
SELECT o.currency, ` + countKeys + `
FROM offers o
WHERE o.id = $1 AND o.is_active`

const saveItemQuery = `
INSERT INTO cart_items (user_id, offer_id, quantity)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, offer_id) DO UPDATE SET quantity = EXCLUDED.quantity`

const deleteItemQuery = `
DELETE FROM cart_items
WHERE user_id = $1 AND offer_id = $2`

// Offers missing from stock are skipped: they keep the saved quantity, or 0 if there is none.
const mergeItemsQuery = `
WITH guest AS (
    SELECT offer_id, quantity
    FROM unnest($2::uuid[], $3::bigint[]) AS g(offer_id, quantity)
),
stock AS (
    SELECT o.id AS offer_id, count(*) AS available_count
    FROM offers o
    JOIN digital_keys k ON k.offer_id = o.id AND ` + sqlparts.AvailableKey + `
    WHERE o.id = ANY($2) AND o.is_active AND o.currency = $4
    GROUP BY o.id
),
merged AS (
    SELECT g.offer_id,
           g.quantity + COALESCE(c.quantity, 0) AS requested,
           CASE WHEN s.offer_id IS NULL THEN COALESCE(c.quantity, 0)
                ELSE LEAST(g.quantity + COALESCE(c.quantity, 0), s.available_count, $5::bigint)
           END AS quantity,
           s.offer_id IS NOT NULL AS can_buy
    FROM guest g
    LEFT JOIN stock s ON s.offer_id = g.offer_id
    LEFT JOIN cart_items c ON c.offer_id = g.offer_id AND c.user_id = $1
),
saved AS (
    INSERT INTO cart_items (user_id, offer_id, quantity)
    SELECT $1, offer_id, quantity
    FROM merged
    WHERE can_buy
    ORDER BY offer_id
    ON CONFLICT (user_id, offer_id) DO UPDATE SET quantity = EXCLUDED.quantity
)
SELECT offer_id, requested, quantity
FROM merged
ORDER BY offer_id`
