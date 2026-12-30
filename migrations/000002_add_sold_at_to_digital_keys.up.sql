ALTER TABLE digital_keys ADD COLUMN sold_at TIMESTAMPTZ;

UPDATE digital_keys SET sold_at = now() WHERE status = 'sold';

ALTER TABLE digital_keys
  ADD CONSTRAINT digital_keys_sold_at_check CHECK (status <> 'sold' OR sold_at IS NOT NULL);

CREATE INDEX digital_keys_sold_idx ON digital_keys (offer_id, sold_at) WHERE status = 'sold';
