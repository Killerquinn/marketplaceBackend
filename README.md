# Marketplace backend

Go REST API for an Eneba-style game key marketplace. Domain terms are in [GLOSSARY.md](GLOSSARY.md).

## Run with Docker

The only requirement is Docker. Clone both repositories next to each other:

```bash
git clone https://github.com/Killerquinn/marketplaceBackend.git
git clone https://github.com/Killerquinn/marketplaceFrontend.git
cd marketplaceBackend
cp .env.example .env
docker compose up --build
```

Open http://localhost:3000 when the `seed` container has finished.

**Codes and login links** are shown on the page, because `.env.example` turns on [demo mode](#demo-mode). With `APP_DEMO_MODE=false` they are emailed, or written to the backend log if there are no SMTP settings:

```bash
docker compose logs backend | grep email
```

| Service | What it does |
|---|---|
| `db` | Postgres 16, data in the `db-data` volume |
| `backend` | applies the missing migrations, then starts the API as a normal user |
| `seed` | adds the demo products and stops, runs at every `up` |
| `frontend` | nginx: the built site, and `/api` sent to the backend, so there is one origin and the cookie works |

```bash
docker compose up --build -d && ./scripts/docker-check.sh   # buys a product and checks every step
docker compose run --rm backend seed    # add the demo products again, safe to repeat
docker compose exec db psql -U abene    # look into the database
docker compose down                     # stop, keep the data
docker compose down -v                  # stop and delete the data
```

**Settings** are in `.env`, which git ignores. The values in `.env.example` are public and for local use only: with `APP_SERVER_ENV=production` the API refuses them.

- `WEB_PORT`: another port for the site if 3000 is taken.
- `POSTGRES_PASSWORD`: Postgres stores it on the first start. After changing it, run `docker compose down -v`.
- `APP_KEYS_ENCRYPTION_KEY`: the stored keys can't be read with another one, so changing it also needs `down -v`.
- `APP_DEMO_MODE`: show codes and login links on the page, see [demo mode](#demo-mode).
- `APP_MAILER_SMTP_HOST` and the lines below it: send real emails instead of logging them. Demo mode must be off.
- `FRONTEND_DIR`: where the frontend is, if it isn't in `../marketplaceFrontend`.

## Run without Docker

```bash
cp .env.example .env               # set APP_POSTGRES_DSN and APP_POSTGRES_MIGRATE_ON_START=true
go run ./eneba/cmd                 # applies the migrations and starts the API
go run ./eneba/seed                # demo catalog with encrypted keys, safe to run again
```

If you applied the migrations by hand before, leave `APP_POSTGRES_MIGRATE_ON_START` off: the tool doesn't know about them and would start from the first one.

## Deploy

The API runs on Render (free plan, Docker), the database is on Neon, and the [frontend](https://github.com/Killerquinn/marketplaceFrontend#deploy) is on Vercel. [render.yaml](render.yaml) has the Render settings.

1. In Render, choose **New > Blueprint** and this repository.
2. Render asks for three values:
   - `APP_POSTGRES_DSN`: the direct Neon address, without `-pooler` in the host name
   - `APP_KEYS_ENCRYPTION_KEY`: the key that was used to seed this database
   - `APP_OPTIONS_FRONTEND_URL`: the address of the site on Vercel
3. When the deploy is done, `https://<service>.onrender.com/healthz` answers `ok`. Every push to `main` deploys again.

- **It is a demo.** It runs in [demo mode](#demo-mode), because Render's free plan blocks the SMTP ports.
- **It sleeps** after 15 minutes without visitors, and the next visit takes about a minute. Don't keep it awake with pings: the API queries the database every minute, and that would use up Neon's free hours.
- **New migrations** are applied by hand, before pushing the code that needs them: `psql "$DSN" -f migrations/<file>.up.sql`. The seed also runs from your computer, because the free plan has no shell.
- **All visitors share one limit for sign-up and login requests**, because their addresses are hidden behind Vercel and Render. The limit per email works as usual.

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
| `sort` | `popular`, `newest`, `price_asc`, `price_desc`, `discount` (biggest first, products without one last), `relevance` |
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

## Auth

No passwords. A new user gets a code by email, an existing one gets a login link, and both set the session cookie.

| Endpoint | What it does |
|---|---|
| `POST /api/auth/register` | emails a 6-digit code |
| `POST /api/auth/register/verify` | checks the code, creates the account and logs the user in, 201 |
| `POST /api/auth/login` | emails a login link |
| `POST /api/auth/magic` | uses the token from the link and logs the user in |
| `POST /api/auth/logout`, `/logout-all` | ends this session, or all of them |

`register` and `login` answer the same whether or not the email has an account.

### Demo mode

A convenience for reviewers, **not a real auth flow**. With `APP_DEMO_MODE=true` nothing is emailed or logged. The code or link is in the API response, and the site shows it in a "Demo mode" box:

| Endpoint | Extra field | `null` means |
|---|---|---|
| `POST /api/auth/register` | `demo_code` | the email already has an account |
| `POST /api/auth/login` | `demo_link` | no account, or it's blocked |

- **It proves nothing about who you are.** Anyone who types an email can log in as that user and see their orders and keys, and can find out which emails are registered. Use it only with demo data in its own database.
- It is off by default, and then the response has no such fields. `.env.example` turns it on for reviewers.
- With `APP_SERVER_ENV=production` the API refuses to start in demo mode, unless `APP_DEMO_MODE_ALLOWED=true` is set too. SMTP settings aren't required then.
- Everything else is the real flow: rate limits, 15 minutes, single use, 5 attempts per code.

## Homepage

`GET /api/homepage` needs no login and returns every block in the order it should be shown:

```json
{"blocks": [
  {"type": "banners", "items": [{"id": "...", "title": "...", "image_url": "...", "link_url": "/store?platform=xbox", "size": "small"}]},
  {"type": "best_sellers", "title": "Best sellers", "items": ["..."]},
  {"type": "deals", "title": "Best deals", "items": ["..."]},
  {"type": "lowest_prices", "title": "Lowest prices", "items": ["..."]},
  {"type": "new", "title": "New arrivals", "items": ["..."]}
]}
```

Product blocks hold up to 8 cards in the same format as `GET /api/catalog`.

| Block | Content |
|---|---|
| `banners` | banners whose `starts_at` and `ends_at` allow them now, by `position` |
| `best_sellers` | most keys sold in the last 30 days, filled up with the newest products if fewer than 8 sold |
| `deals` | biggest discount first, only products with a discount |
| `lowest_prices` | cheapest first |
| `new` | newest first |

### Decisions

- **One endpoint, one loader per block.** The page needs a single request and the backend controls the order. Each block still has its own source, and they load in parallel.
- **No product SQL here.** The blocks use the catalog service through a small interface, so the homepage can't show a product the catalog wouldn't.
- **Failed blocks.** Each block gets two attempts of up to 2 seconds. If both fail, the error is logged and the block is left out. The client gets a 500 without details only if every block fails.
- **Empty blocks** are left out too. If all are empty, the answer is 200 with `"blocks": []`.

## Cart

Every endpoint needs a login. A guest cart lives in the browser's `localStorage` and is merged after login.
All four return the whole cart with 200, so the frontend never needs a second request.

| Endpoint | What it does |
|---|---|
| `GET /api/cart` | the cart, read in one query |
| `PUT /api/cart/items/{offer_id}` | `{"quantity": 2}` sets the quantity (it doesn't add to it), `0` removes the item |
| `DELETE /api/cart/items/{offer_id}` | removes the item, also succeeds if it isn't there |
| `POST /api/cart/merge` | `{"items": [{"offer_id": "...", "quantity": 2}]}` adds the guest cart to the saved one |

`PUT` errors: 400 for a quantity outside 0-10, 404 for an unknown or inactive offer, and 409 when there isn't enough stock: `{"error": "only 3 available", "available_count": 3}`.

### Decisions

- **Nothing is reserved.** Keys are reserved only when an order is created. Prices, stock and the total are read fresh on every request.
- **Unavailable items stay visible.** An item is `unavailable` when its offer is inactive or has fewer available keys than its quantity. It isn't counted in `total_cents`. `available_count: 0` means it can't be bought at all.
- **Limit.** Up to 10 keys per offer, so the same product can be bought from several sellers.
- **Single currency.** This is a deliberate limitation: everything is in EUR, and multi-currency is out of scope. The `currency` columns stay for later, but a cart can't mix currencies, so an offer in another currency gives 409.
- **Merge.** Quantities are summed, then capped at the stock and at 10. Inactive, unknown and sold-out offers are skipped and never delete a saved item. Everything capped or skipped is listed in `adjusted`, where `quantity` is what the cart holds now.
- **Repeated merge.** Merging the same guest cart twice adds it twice, so the frontend must clear `localStorage` after a 200.

## Orders

Every endpoint needs a login. All amounts are in EUR cents.

| Endpoint | What it does |
|---|---|
| `POST /api/orders` | turns the cart into a pending order and reserves its keys for 15 minutes, 201 |
| `POST /api/orders/{id}/pay` | pays the order and returns it with its keys, safe to repeat |
| `GET /api/orders` | history, newest first, without keys: `limit` (1-50, default 20) and `cursor` |
| `GET /api/orders/{id}` | one order, with `keys` on each item once it's paid |

| Error | When |
|---|---|
| 400 | the cart is empty |
| 402 | the payment was declined, the order is now `cancelled` |
| 404 | unknown order, or another user's order |
| 409 with `items` | not enough keys or an inactive offer: lists `requested` and `available_count` for each |
| 409 with `order_id` | the user already has an unpaid order |
| 409 on payment | the reservation has expired, or the order has failed or was cancelled |

### Decisions

- **One transaction.** Creating an order either reserves everything or changes nothing. `FOR UPDATE SKIP LOCKED` means two buyers never get the same key. The cart rows are locked too, so a double click creates one order.
- **The order has its own deadline.** Once a reservation ends, another order may take the key, and then nothing on the key shows that the first order expired. So payment checks `orders.expires_at` and that the order still holds all its keys.
- **Expired orders** fail when their owner opens the orders or tries to pay, and a job checks the rest every minute. The cart isn't restored.
- **One unpaid order per user**, so nobody can hold the stock for free.
- **Current prices.** The order uses the prices of the moment it's created, and the user sees the total before paying.
- **Mock payment.** This is a test project, so `MockProvider` accepts everything and moves no money. The provider is called inside the transaction, which is fine for a mock. A real one, such as Stripe, would confirm by webhook instead, so a slow call can't hold a database connection and a failed commit can't lose a payment.
- **Encrypted keys.** Codes are stored with AES-256-GCM, nonce first. Encrypting the same code twice gives different bytes, so `code_hash` (HMAC-SHA256) is what stops duplicates. If `APP_KEYS_ENCRYPTION_KEY` is lost or changed, the stored codes can't be read.
