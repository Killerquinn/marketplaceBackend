// Package sql embeds the SQL files, so the seed command works from any directory.
package sql

import _ "embed"

//go:embed seed.sql
var Seed string
