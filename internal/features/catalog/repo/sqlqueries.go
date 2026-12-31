package repo

import sqlparts "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/sql-parts"

// catalogQuery finds every matching product with its cheapest available offer.
// It uses $1-$6 and is the base of the page and count queries.
const catalogQuery = `
WITH catalog AS (
    SELECT p.id, p.slug, p.title, p.cover_url, p.product_type, p.created_at,
           pl.name AS platform, r.name AS region,
           best.price_cents, best.list_price_cents, best.currency
    FROM products p
    JOIN platforms pl ON pl.id = p.platform_id
    JOIN regions r ON r.id = p.region_id
    CROSS JOIN LATERAL (
        SELECT o.price_cents, o.currency,
               CASE WHEN o.list_price_cents > o.price_cents THEN o.list_price_cents END AS list_price_cents
        FROM offers o
        WHERE o.product_id = p.id
          AND o.is_active
          AND EXISTS (
              SELECT 1
              FROM digital_keys k
              WHERE k.offer_id = o.id
                AND ` + sqlparts.AvailableKey + `
          )
        ORDER BY o.price_cents, o.id
        LIMIT 1
    ) best
    WHERE ($1::text[] IS NULL OR p.product_type = ANY($1))
      AND ($2::text[] IS NULL OR pl.slug = ANY($2))
      AND ($3::text[] IS NULL OR r.code = ANY($3)
           OR (r.code = 'GLOBAL' AND EXISTS (SELECT 1 FROM regions WHERE code = ANY($3))))
      AND ($4::int IS NULL OR best.price_cents >= $4)
      AND ($5::int IS NULL OR best.price_cents <= $5)
      AND ($6::text IS NULL OR word_similarity($6, p.title) > 0.4)
)`

// Every sort is turned into a number where bigger comes first, so one cursor condition fits all sorts.
const listProductsQuery = catalogQuery + `,
ranked AS (
    SELECT c.*,
           CASE $7::text
               WHEN 'price_asc' THEN -c.price_cents
               WHEN 'price_desc' THEN c.price_cents
               WHEN 'discount' THEN COALESCE(round((1 - c.price_cents::numeric / c.list_price_cents) * 10000), 0)::bigint
               WHEN 'newest' THEN (extract(epoch FROM c.created_at) * 1000000)::bigint
               WHEN 'relevance' THEN round(word_similarity($6, c.title) * 1000)::bigint
               ELSE sales.count
           END AS sort_value,
           CASE WHEN $7 = 'relevance' THEN sales.count ELSE 0 END AS tie_value
    FROM catalog c
    CROSS JOIN LATERAL (
        SELECT count(*) AS count
        FROM offers o
        JOIN digital_keys k ON k.offer_id = o.id
        WHERE o.product_id = c.id
          AND $7 IN ('popular', 'relevance')
          AND k.status = 'sold'
          AND ($8::int IS NULL OR k.sold_at >= now() - make_interval(days => $8))
    ) sales
)
SELECT id, slug, title, cover_url, product_type, platform, region,
       price_cents, list_price_cents,
       round(100 - price_cents * 100.0 / list_price_cents)::int AS discount_percent,
       currency, sort_value, tie_value
FROM ranked
WHERE $11::uuid IS NULL
   OR (sort_value, tie_value, id) < ($9::bigint, $10::bigint, $11)
ORDER BY sort_value DESC, tie_value DESC, id DESC
LIMIT $12`

const countProductsQuery = catalogQuery + `
SELECT count(*) FROM catalog`

const priceRangeQuery = catalogQuery + `
SELECT COALESCE(min(price_cents), 0), COALESCE(max(price_cents), 0) FROM catalog`

const listPlatformsQuery = `
SELECT slug, name
FROM platforms
ORDER BY name`

const listRegionsQuery = `
SELECT code, name
FROM regions
ORDER BY name`

const findProductQuery = `
SELECT p.id, p.slug, p.title, p.description, p.product_type, p.cover_url,
       pl.name, r.code, r.name
FROM products p
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
WHERE p.slug = $1`

// Joining only available keys drops the offers that have none.
const listOffersQuery = `
SELECT o.id, s.id, s.name, s.rating::float8, s.avatar,
       o.price_cents,
       NULLIF(o.list_price_cents, o.price_cents),
       round(100 - o.price_cents * 100.0 / NULLIF(o.list_price_cents, o.price_cents))::int,
       o.currency,
       count(*) AS available_count
FROM offers o
JOIN sellers s ON s.id = o.seller_id
JOIN digital_keys k ON k.offer_id = o.id AND ` + sqlparts.AvailableKey + `
WHERE o.product_id = $1
  AND o.is_active
GROUP BY o.id, s.id
ORDER BY o.price_cents, s.rating DESC NULLS LAST, o.id`
