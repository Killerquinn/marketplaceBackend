package database

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/killerquinn/marketplaceBackend/migrations"
)

// Migrate applies the migrations that are still missing. The applied version is kept in schema_migrations,
// and a database lock makes it safe to start several copies of the API at once.
func Migrate(dsn string) (version uint, err error) {
	const op = "database.Migrate"

	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return 0, fmt.Errorf("%s: read files: %w", op, err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		_ = db.Close()
		return 0, fmt.Errorf("%s: connect: %w", op, err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		_ = db.Close()
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	defer func() { _, _ = m.Close() }()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	version, _, err = m.Version()
	if err != nil {
		return 0, fmt.Errorf("%s: version: %w", op, err)
	}
	return version, nil
}
