// Package seed fills the database with the demo catalog.
package seed

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/sql"
)

const listSeedKeysQuery = `
SELECT offer_id, name, status, sold_at
FROM seed_keys`

const insertKeysQuery = `
INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status, sold_at)
SELECT * FROM unnest($1::uuid[], $2::text[], $3::bytea[], $4::text[], $5::timestamptz[])
ON CONFLICT (offer_id, code_hash) DO NOTHING`

type seedKey struct {
	OfferID string
	Name    string
	Status  string
	SoldAt  *time.Time
}

// Run is safe to repeat: existing rows are kept, only banners are updated.
func Run(ctx context.Context, pool *pgxpool.Pool, cipher *crypto.Cipher) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sql.Seed, pgx.QueryExecModeSimpleProtocol); err != nil {
			return fmt.Errorf("seed.Run: seed.sql: %w", err)
		}

		rows, err := tx.Query(ctx, listSeedKeysQuery)
		if err != nil {
			return fmt.Errorf("seed.Run: list keys: %w", err)
		}
		keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[seedKey])
		if err != nil {
			return fmt.Errorf("seed.Run: list keys: %w", err)
		}

		var (
			offerIDs, hashes, statuses []string
			encrypted                  [][]byte
			soldAt                     []*time.Time
		)
		for _, key := range keys {
			code := demoCode(key.Name)
			offerIDs = append(offerIDs, key.OfferID)
			hashes = append(hashes, cipher.Hash(code))
			encrypted = append(encrypted, cipher.Encrypt(code))
			statuses = append(statuses, key.Status)
			soldAt = append(soldAt, key.SoldAt)
		}
		if _, err := tx.Exec(ctx, insertKeysQuery, offerIDs, hashes, encrypted, statuses, soldAt); err != nil {
			return fmt.Errorf("seed.Run: insert keys: %w", err)
		}
		return nil
	})
}

// demoCode always returns the same code for a name, so a second run adds no keys.
func demoCode(name string) string {
	sum := sha256.Sum256([]byte(name))
	code := base32.StdEncoding.EncodeToString(sum[:])
	return code[:5] + "-" + code[5:10] + "-" + code[10:15]
}
