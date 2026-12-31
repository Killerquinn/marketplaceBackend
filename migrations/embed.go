// Package migrations embeds the SQL files, so the binary can apply them itself.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
