-- SQL can't encrypt with AES-GCM, so the demo keys are deleted. Create new ones with: go run ./eneba/seed
DELETE FROM digital_keys;

ALTER TABLE digital_keys RENAME COLUMN code TO code_hash;
ALTER TABLE digital_keys RENAME CONSTRAINT digital_keys_offer_id_code_key TO digital_keys_offer_id_code_hash_key;
ALTER TABLE digital_keys ADD COLUMN code_encrypted BYTEA NOT NULL;

CREATE INDEX digital_keys_order_item_idx ON digital_keys (order_item_id) WHERE order_item_id IS NOT NULL;
CREATE INDEX order_items_order_idx ON order_items (order_id);

ALTER TABLE orders ADD COLUMN expires_at TIMESTAMPTZ;
UPDATE orders SET expires_at = created_at + interval '15 minutes';
ALTER TABLE orders ALTER COLUMN expires_at SET NOT NULL;

CREATE INDEX orders_pending_expires_idx ON orders (expires_at) WHERE status = 'pending';
CREATE UNIQUE INDEX orders_one_pending_idx ON orders (user_id) WHERE status = 'pending';
CREATE UNIQUE INDEX payments_one_paid_idx ON payments (order_id) WHERE status = 'paid';
