package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openRaw(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func versions(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateRunsInOrderOnce(t *testing.T) {
	db := openRaw(t)
	list := []string{
		`CREATE TABLE a (id INTEGER PRIMARY KEY)`,
		`ALTER TABLE a ADD COLUMN name TEXT`, // fails if run before the first one
	}
	if err := migrate(db, list); err != nil {
		t.Fatal(err)
	}
	// A second run must be a no-op, ALTER TABLE would fail if it ran again.
	if err := migrate(db, list); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if got := versions(t, db); got != 2 {
		t.Fatalf("versions = %d, want 2", got)
	}

	// Appending a migration later runs only the new one.
	list = append(list, `CREATE TABLE b (id INTEGER PRIMARY KEY)`)
	if err := migrate(db, list); err != nil {
		t.Fatal(err)
	}
	if got := versions(t, db); got != 3 {
		t.Fatalf("versions = %d, want 3", got)
	}
}

func TestMigrateFailureKeepsPreviousVersion(t *testing.T) {
	db := openRaw(t)
	list := []string{
		`CREATE TABLE a (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE b (id INTEGER PRIMARY KEY); THIS IS NOT SQL`,
	}
	if err := migrate(db, list); err == nil {
		t.Fatal("want error from bad migration")
	}
	if got := versions(t, db); got != 1 {
		t.Fatalf("versions = %d, want 1", got)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'b'`).Scan(&n)
	if n != 0 {
		t.Fatal("table b exists, failed migration was not rolled back")
	}
}

func TestMigrateRejectsNewerDatabase(t *testing.T) {
	db := openRaw(t)
	if err := migrate(db, []string{`CREATE TABLE a (id INTEGER)`, `CREATE TABLE b (id INTEGER)`}); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db, []string{`CREATE TABLE a (id INTEGER)`}); err == nil {
		t.Fatal("want error when database is newer than the build")
	}
}

func TestOpen(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "lanlord.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if got := versions(t, s.DB); got != len(migrations) {
		t.Fatalf("versions = %d, want %d", got, len(migrations))
	}
}
