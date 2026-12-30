DROP INDEX IF EXISTS digital_keys_sold_idx;

ALTER TABLE digital_keys DROP COLUMN IF EXISTS sold_at;
