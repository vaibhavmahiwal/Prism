package store

import (
	"context"
	"testing"
)

func TestNewSQLiteInitializesSchemaAndPragmas(t *testing.T) {
	db, err := NewSQLite(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("NewSQLite() error = %v", err)
	}
	defer db.db.Close()

	var foreignKeys int
	if err := db.db.QueryRowContext(context.Background(), "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys pragma: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	var table string
	if err := db.db.QueryRowContext(context.Background(), "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'jobs'").Scan(&table); err != nil {
		t.Fatalf("query initialized schema: %v", err)
	}
	if table != "jobs" {
		t.Fatalf("initialized table = %q, want jobs", table)
	}
}
