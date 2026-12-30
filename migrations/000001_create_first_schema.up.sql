--auth
CREATE TABLE users(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(25) NOT NULL UNIQUE,
    email VARCHAR(255) NOT NULL UNIQUE,
    email_verified_at TIMESTAMPTZ,
    is_blocked BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE sessions(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    ip_address INET NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    browser TEXT NOT NULL DEFAULT 'unknown',
    os TEXT NOT NULL DEFAULT 'unknown',
    device_type TEXT NOT NULL DEFAULT 'unknown' CHECK (device_type IN ('desktop','mobile','tablet','unknown')),
    country_code CHAR(2),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TYPE auth_token_purpose AS ENUM ('signup_otp', 'login_link');

CREATE TABLE auth_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email       VARCHAR(255) NOT NULL,
    purpose     auth_token_purpose NOT NULL,
    token_hash  TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    attempts    SMALLINT NOT NULL DEFAULT 0,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON auth_tokens (email, purpose, created_at DESC);
CREATE UNIQUE INDEX ON auth_tokens (token_hash) WHERE purpose = 'login_link';

--catalogue

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE platforms (            -- Steam, Xbox, PSN
    id   SMALLSERIAL PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE regions (              -- GLOBAL, EUROPE, NORTH_AMERICA
    id   SMALLSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE products (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        TEXT NOT NULL UNIQUE,          -- composite slug for product url
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    product_type TEXT NOT NULL CHECK (product_type IN ('game', 'gift_card', 'in_game_currency', 'subscription', 'egift_card')),
    cover_url   TEXT,
    platform_id SMALLINT NOT NULL REFERENCES platforms(id),
    region_id   SMALLINT NOT NULL REFERENCES regions(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX products_filter_idx ON products (product_type, platform_id, region_id);
CREATE INDEX products_title_trgm_idx ON products USING gin (title gin_trgm_ops);

--offers/sellers

CREATE TABLE sellers (
    id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name   TEXT NOT NULL,
    rating NUMERIC(3,2),
    avatar TEXT
);

CREATE TABLE offers (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id  UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    seller_id   UUID NOT NULL REFERENCES sellers(id),
    price_cents INTEGER NOT NULL CHECK (price_cents > 0),
    list_price_cents INTEGER CHECK (list_price_cents >= price_cents),
    currency    CHAR(3) NOT NULL DEFAULT 'EUR',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    UNIQUE (product_id, seller_id)
);

CREATE TABLE digital_keys (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    offer_id      UUID NOT NULL REFERENCES offers(id),
    code          TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'available'
                  CHECK (status IN ('available','reserved','sold')),
    reserved_until TIMESTAMPTZ,
    order_item_id UUID,
    UNIQUE (offer_id, code)
);

--cart/orders

CREATE TABLE cart_items (
    user_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    offer_id UUID NOT NULL REFERENCES offers(id),
    quantity SMALLINT NOT NULL DEFAULT 1 CHECK (quantity > 0),
    PRIMARY KEY (user_id, offer_id)
);

CREATE TABLE orders (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id),
    status      TEXT NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','paid','failed','cancelled')),
    total_cents INTEGER NOT NULL CHECK (total_cents >= 0),
    currency    CHAR(3) NOT NULL DEFAULT 'EUR',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX orders_created_at_idx ON orders (user_id, created_at DESC);

CREATE TABLE order_items (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id         UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    offer_id         UUID NOT NULL REFERENCES offers(id),
    unit_price_cents INTEGER NOT NULL,
    quantity SMALLINT NOT NULL DEFAULT 1 CHECK (quantity > 0)
);

ALTER TABLE digital_keys
  ADD FOREIGN KEY (order_item_id) REFERENCES order_items(id);

CREATE INDEX digital_keys_status_idx ON digital_keys (offer_id, status);


CREATE TABLE payments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id     UUID NOT NULL REFERENCES orders(id),
    provider     TEXT NOT NULL,            -- 'stripe_test' or 'mock'
    provider_ref TEXT,                     -- provider's payment id
    status       TEXT NOT NULL CHECK (status IN ('pending','paid','failed','cancelled')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

--banner

CREATE TABLE banners (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title      TEXT NOT NULL,              
    image_url  TEXT NOT NULL,
    link_url   TEXT NOT NULL,              -- /store?discount=15 or /product/...
    size       TEXT NOT NULL DEFAULT 'small' CHECK (size IN ('large','small')),
    position   SMALLINT NOT NULL,
    starts_at  TIMESTAMPTZ,
    ends_at    TIMESTAMPTZ
);