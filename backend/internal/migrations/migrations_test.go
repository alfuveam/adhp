package migrations

import (
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/alfuveam/adhp/backend/db"
)

func TestEmbeddedMigrations(t *testing.T) {
	sub, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatalf("fs.Sub(db.Migrations, \"migrations\") failed: %v", err)
	}

	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatalf("fs.ReadDir failed: %v", err)
	}

	sqlCount := 0
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".sql" {
			sqlCount++
		}
	}

	if sqlCount == 0 {
		t.Fatal("expected at least 1 embedded .sql migration file, found 0")
	}
}
