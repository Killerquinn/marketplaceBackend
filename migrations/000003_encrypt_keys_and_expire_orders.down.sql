DROP INDEX IF EXISTS payments_one_paid_idx, orders_one_pending_idx, orders_pending_expires_idx,
  order_items_order_idx, digital_keys_order_item_idx;

ALTER TABLE orders DROP COLUMN IF EXISTS expires_at;

-- A hash can't be turned back into a code.
DELETE FROM digital_keys;

ALTER TABLE digital_keys DROP COLUMN IF EXISTS code_encrypted;
ALTER TABLE digital_keys RENAME CONSTRAINT digital_keys_offer_id_code_hash_key TO digital_keys_offer_id_code_key;
ALTER TABLE digital_keys RENAME COLUMN code_hash TO code;
