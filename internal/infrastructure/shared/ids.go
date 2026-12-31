package shared

import "github.com/jackc/pgx/v5/pgtype"

// NormalizeID returns the ID the way Postgres writes it, or false if it isn't a UUID.
func NormalizeID(raw string) (string, bool) {
	var id pgtype.UUID
	if err := id.Scan(raw); err != nil {
		return "", false
	}
	return id.String(), true
}
