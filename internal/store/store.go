// Package store keeps Lanlord's local data in a SQLite file.
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // pure Go driver, keeps the build free of CGO
)

// migrations is the ordered list of schema changes. Version N is migrations[N-1].
// Only append to this list. Editing or reordering an entry that already ran
// on someone's machine leaves their database out of sync with the code.
// All times are stored as RFC 3339 text in UTC.
var migrations = []string{
	// 1: router profiles, devices, groups, blocks, snapshots, alerts.
	`
	-- One row per router we have set up, keyed by gateway MAC (or "ip:<addr>"
	-- when the MAC is unknown). Credentials live in the OS keychain, not here.
	CREATE TABLE routers (
		key          TEXT PRIMARY KEY,
		driver_id    TEXT NOT NULL,
		profile_json TEXT NOT NULL,
		cert_hash    TEXT NOT NULL DEFAULT '',
		updated_at   TEXT NOT NULL
	);

	CREATE TABLE groups (
		name TEXT PRIMARY KEY
	);

	CREATE TABLE devices (
		mac        TEXT PRIMARY KEY,
		name       TEXT NOT NULL DEFAULT '',
		group_name TEXT REFERENCES groups(name) ON UPDATE CASCADE ON DELETE SET NULL,
		ip         TEXT NOT NULL DEFAULT '',
		hostname   TEXT NOT NULL DEFAULT '',
		conn       TEXT NOT NULL DEFAULT '',
		first_seen TEXT NOT NULL,
		last_seen  TEXT NOT NULL
	);

	-- until is NULL for a permanent block.
	CREATE TABLE blocks (
		mac        TEXT PRIMARY KEY,
		until      TEXT,
		created_at TEXT NOT NULL
	);

	CREATE TABLE snapshots (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at TEXT NOT NULL,
		reason     TEXT NOT NULL,
		cap        TEXT NOT NULL,
		data       TEXT NOT NULL
	);

	CREATE TABLE alerts (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		kind       TEXT NOT NULL,
		mac        TEXT NOT NULL,
		message    TEXT NOT NULL,
		created_at TEXT NOT NULL,
		read       INTEGER NOT NULL DEFAULT 0
	);
	`,

	// 2: the router's DNS from before the Category Blocker first changed
	// it, so turning it off restores that and not an earlier preset.
	`
	CREATE TABLE dns_original (
		id       INTEGER PRIMARY KEY CHECK (id = 1),
		config   TEXT NOT NULL,
		saved_at TEXT NOT NULL
	);
	`,

	// 3: speed tests, reachability checks, outages and app settings.
	`
	CREATE TABLE speedtests (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at    TEXT NOT NULL,
		download_mbps REAL NOT NULL,
		upload_mbps   REAL NOT NULL,
		latency_ms    REAL NOT NULL,
		server        TEXT NOT NULL DEFAULT '',
		link          TEXT NOT NULL DEFAULT ''
	);

	-- One row per background check. Kept for 7 days.
	CREATE TABLE pings (
		created_at TEXT NOT NULL,
		target     TEXT NOT NULL, -- router or internet
		ok         INTEGER NOT NULL,
		ms         REAL
	);
	CREATE INDEX pings_created ON pings (created_at);

	-- ended_at is NULL while the outage lasts. Kept forever for the ISP.
	CREATE TABLE outages (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		kind       TEXT NOT NULL, -- router or internet
		started_at TEXT NOT NULL,
		ended_at   TEXT
	);

	CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	`,

	// 4: router config backups. The file itself lives in the backups folder.
	`
	CREATE TABLE backups (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at TEXT NOT NULL,
		model      TEXT NOT NULL,
		firmware   TEXT NOT NULL,
		file       TEXT NOT NULL,
		size       INTEGER NOT NULL,
		sha256     TEXT NOT NULL,
		note       TEXT NOT NULL DEFAULT ''
	);
	`,

	// 5: block schedules per device group. Times are local "HH:MM", days a
	// comma list of weekday numbers (0 is Sunday) on which a window starts.
	// last_applied is the start of the last window Lanlord applied, so each
	// window blocks once and a manual unblock holds until the next one.
	`
	CREATE TABLE schedules (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		group_name   TEXT NOT NULL REFERENCES groups(name) ON UPDATE CASCADE ON DELETE CASCADE,
		days         TEXT NOT NULL,
		start_time   TEXT NOT NULL,
		end_time     TEXT NOT NULL,
		enabled      INTEGER NOT NULL DEFAULT 1,
		last_applied TEXT,
		created_at   TEXT NOT NULL
	);
	`,
}

// Store wraps the database handle.
type Store struct {
	DB *sql.DB
}

// Open opens (or creates) the database at path and brings its schema up to date.
func Open(path string) (*Store, error) {
	dsn := "file:" + path +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := migrate(db, migrations); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{DB: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.DB.Close()
}

// migrate runs every migration newer than the database's current version.
// Each migration runs in its own transaction together with its version row,
// so a failed migration leaves the database at the previous version.
func migrate(db *sql.DB, list []string) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current > len(list) {
		return fmt.Errorf("database schema version %d is newer than this build knows (%d), upgrade Lanlord", current, len(list))
	}

	for i := current; i < len(list); i++ {
		version := i + 1
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(list[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", version, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, time.Now().UTC().Format(time.RFC3339)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", version, err)
		}
	}
	return nil
}
