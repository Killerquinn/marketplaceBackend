package seed

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func TestRunTwice(t *testing.T) {
	ctx, pool := context.Background(), dbtest.Pool(t)
	cipher, err := crypto.New(strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}

	var counts [2]int
	for i := range counts {
		if err := Run(ctx, pool, cipher); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM digital_keys`).Scan(&counts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if counts[0] == 0 || counts[0] != counts[1] {
		t.Errorf("keys after each run = %v", counts)
	}

	type key struct {
		Hash      string
		Encrypted []byte
	}
	rows, err := pool.Query(ctx, `SELECT code_hash, code_encrypted FROM digital_keys`)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[key])
	if err != nil {
		t.Fatal(err)
	}
	format := regexp.MustCompile(`^[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}$`)
	for _, k := range keys {
		code, err := cipher.Decrypt(k.Encrypted)
		if err != nil || !format.MatchString(code) || cipher.Hash(code) != k.Hash {
			t.Fatalf("a key can't be read back: %v", err)
		}
	}
}

func TestBanners(t *testing.T) {
	ctx, pool := context.Background(), dbtest.Pool(t)
	cipher, err := crypto.New(strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, pool, cipher); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE banners SET title = 'old'`); err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, pool, cipher); err != nil {
		t.Fatal(err)
	}

	for moment, want := range map[string]string{
		"2027-01-14 23:59:59+00": "New Year discounts",
		"2027-01-15 00:00:00+00": "Elden Ring",
	} {
		rows, err := pool.Query(ctx, `
			SELECT title FROM banners
			WHERE size = 'large'
			  AND (starts_at IS NULL OR starts_at <= $1::text::timestamptz)
			  AND (ends_at IS NULL OR ends_at > $1::text::timestamptz)`, moment)
		if err != nil {
			t.Fatal(err)
		}
		titles, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(titles) != 1 || titles[0] != want {
			t.Errorf("large banners at %s = %v, want %s", moment, titles, want)
		}
	}
}
