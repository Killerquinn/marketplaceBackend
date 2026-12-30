-- Active: 1798647146911@@localhost@5432@abene@public

DROP TABLE IF EXISTS banners, payments, digital_keys, order_items, orders,
  cart_items, offers, sellers, products, regions, platforms,
  auth_tokens, sessions, users CASCADE;
DROP TYPE IF EXISTS auth_token_purpose;
DROP EXTENSION IF EXISTS pg_trgm;