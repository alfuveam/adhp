// Package migrations applies the goose migrations in db/migrations.
package migrations

import (
	"context"
	"io/fs"

	"github.com/alfuveam/adhp/backend/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// provider runs over the pool's connections; a Postgres session lock lets several instances
// start together without racing.
func provider(p *pgxpool.Pool) (*goose.Provider, error) {
	sub, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return nil, err
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	// Closing this *sql.DB does not close the pool.
	return goose.NewProvider(goose.DialectPostgres, stdlib.OpenDBFromPool(p), sub, goose.WithSessionLocker(locker))
}

// Up applies every pending migration.
func Up(ctx context.Context, p *pgxpool.Pool) error {
	prov, err := provider(p)
	if err != nil {
		return err
	}
	defer prov.Close()
	_, err = prov.Up(ctx)
	return err
}

// Status lists the migrations and whether each one is applied.
func Status(ctx context.Context, p *pgxpool.Pool) ([]*goose.MigrationStatus, error) {
	prov, err := provider(p)
	if err != nil {
		return nil, err
	}
	defer prov.Close()
	return prov.Status(ctx)
}
