package store

import (
	"context"
	"database/sql"
	"testing"
	"time"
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

func TestSQLiteTimeConversions(t *testing.T) {
	local := time.FixedZone("test", 5*60*60)
	instant := time.Unix(1, 234_999_999).In(local)
	if got, want := toMillis(instant), int64(1234); got != want {
		t.Fatalf("toMillis() = %d, want %d", got, want)
	}

	got := fromMillis(0)
	if !got.Equal(time.Unix(0, 0)) {
		t.Fatalf("fromMillis(0) = %v, want Unix epoch", got)
	}
	if got.Location() != time.UTC {
		t.Fatalf("fromMillis(0) location = %v, want UTC", got.Location())
	}
}

func TestNullableTimeConversions(t *testing.T) {
	if got := nullableTime(sql.NullInt64{}); got != nil {
		t.Fatalf("nullableTime(NULL) = %v, want nil", got)
	}
	if got := nullableMillis(nil); got.Valid {
		t.Fatalf("nullableMillis(nil) = %+v, want invalid NULL", got)
	}

	epoch := fromMillis(0)
	storedEpoch := nullableMillis(&epoch)
	if !storedEpoch.Valid || storedEpoch.Int64 != 0 {
		t.Fatalf("nullableMillis(epoch) = %+v, want valid epoch", storedEpoch)
	}

	local := time.FixedZone("test", -4*60*60)
	original := time.Unix(1, 234_999_999).In(local)
	roundTripped := nullableTime(nullableMillis(&original))
	if roundTripped == nil {
		t.Fatal("nullable time round trip returned nil")
	}
	if !roundTripped.Equal(time.UnixMilli(original.UnixMilli())) {
		t.Fatalf("nullable time round trip = %v, want %v", roundTripped, time.UnixMilli(original.UnixMilli()))
	}
	if roundTripped.Location() != time.UTC {
		t.Fatalf("nullable time round trip location = %v, want UTC", roundTripped.Location())
	}
}
