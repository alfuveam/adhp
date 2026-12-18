// Package db holds the database sources: the goose migrations (embedded here and run by
// internal/migrations) and the SQL queries that sqlc compiles into generated.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
