# Marketplace backend

Go REST API for an Eneba-style game key marketplace. Domain terms are in [GLOSSARY.md](GLOSSARY.md).

## Run

```bash
psql "$DSN" -f migrations/000001_create_first_schema.up.sql
psql "$DSN" -f migrations/000002_add_sold_at_to_digital_keys.up.sql
psql "$DSN" -f sql/seed.sql        # demo catalog, safe to run again
go run ./eneba/cmd                 # settings: see .env.example
```

## Test

```bash
go test ./...
APP_TEST_POSTGRES_DSN="$DSN" go test -race ./...   # also runs the SQL tests, in a temporary schema
```

## Catalog

`GET /api/catalog` lists products that can be bought now: at least one active offer with an available key.
The price on a card is the cheapest such offer.

| Parameter | Values |
|---|---|
| `type`, `platform`, `region` | one or more, comma-separated: `platform=steam,xbox` |
| `min_price`, `max_price` | cents, both ends included |
| `q` | search by title, up to 100 characters |
| `sort` | `popular`, `newest`, `price_asc`, `price_desc`, `relevance` |
| `period` | for `popular`: `all`, `year`, `month`, `week` (last 365, 30 and 7 days) |
| `limit` | 1-60, default 24 |
| `cursor` | `next_cursor` of the previous page |

`GET /api/catalog/filters` returns the options for these filters.

`GET /api/products/{slug}` returns one product with every offer that can be bought now, cheapest first and then by seller rating.
An unknown slug gives 404. A product that is out of stock gives 200 with `offers: []` and `null` for `min_price_cents` and `currency`.

### Decisions

- **Cursor pagination.** `total` is counted only on the first page. The cursor belongs to one sort and period; start without it when a filter changes. If a price or sales count changes while someone is browsing, a product can be skipped or repeated.
- **Global region.** Global keys work everywhere, so filtering by any region also shows them.
- **Expired reservations.** A key whose `reserved_until` has passed is available again, without a cleanup job.
- **One stock rule.** The catalog and the product page share one SQL condition for an available key, so they can't disagree.
- **Search.** It uses `word_similarity > 0.4` from `pg_trgm`. Plain `similarity` compares the query with the whole title, so "witcher" missed the long "Game of the Year Edition" title.
- **Relevance.** It is the default sort when `q` is set, and equal matches go by sales. `sort=relevance` without `q` returns 400 instead of silently using another sort. Any other chosen sort is kept.
