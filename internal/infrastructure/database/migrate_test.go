package database

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// It gets its own database, because the migrations and their lock belong to a whole database.
func TestMigrate(t *testing.T) {
	dsn := os.Getenv("APP_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("APP_TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)

	name := fmt.Sprintf("test_migrate_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	}()
	target, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/" + name

	// Three copies start together on an empty database.
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if version, err := Migrate(target.String()); err != nil || version < 3 {
				t.Errorf("version = %d, err = %v", version, err)
			}
		})
	}
	wg.Wait()

	db, err := pgx.Connect(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, "SELECT code_encrypted FROM digital_keys"); err != nil {
		t.Errorf("the last migration is missing: %v", err)
	}
}
