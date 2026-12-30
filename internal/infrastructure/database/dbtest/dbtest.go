// Package dbtest gives repo tests a real Postgres with a temporary schema.
package dbtest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var pool *pgxpool.Pool

// Main runs the package tests. Call it from TestMain.
func Main(m *testing.M) int {
	dsn := os.Getenv("APP_TEST_POSTGRES_DSN")
	if dsn == "" {
		return m.Run()
	}

	cleanup, err := open(context.Background(), dsn)
	defer cleanup()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest:", err)
		return 1
	}
	return m.Run()
}

// Pool skips the test if APP_TEST_POSTGRES_DSN is not set.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if pool == nil {
		t.Skip("APP_TEST_POSTGRES_DSN is not set")
	}
	return pool
}

// ExecFile runs an SQL file. The path starts at the backend root.
func ExecFile(ctx context.Context, db *pgxpool.Pool, path string) error {
	sql, err := os.ReadFile(filepath.Join(root(), path))
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, string(sql), pgx.QueryExecModeSimpleProtocol); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../..")
}

func open(ctx context.Context, dsn string) (cleanup func(), err error) {
	cleanup = func() {}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return cleanup, err
	}
	schema := fmt.Sprintf("test_%d_%d", os.Getpid(), time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"

	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return cleanup, err
	}
	cleanup = db.Close

	// The lock is needed because packages are tested in parallel.
	_, err = db.Exec(ctx, `
		BEGIN;
		SELECT pg_advisory_xact_lock(7301);
		CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public;
		COMMIT`, pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		return cleanup, err
	}

	if _, err := db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		return cleanup, err
	}
	cleanup = func() {
		if _, err := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			fmt.Fprintln(os.Stderr, "dbtest:", err)
		}
		db.Close()
	}

	migrations, err := filepath.Glob(filepath.Join(root(), "migrations/*.up.sql"))
	if err != nil {
		return cleanup, err
	}
	if len(migrations) == 0 {
		return cleanup, fmt.Errorf("no migrations found in %s", root())
	}
	for _, path := range migrations {
		if err := ExecFile(ctx, db, "migrations/"+filepath.Base(path)); err != nil {
			return cleanup, err
		}
	}

	pool = db
	return cleanup, nil
}
