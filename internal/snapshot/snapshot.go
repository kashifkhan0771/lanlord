// Package snapshot records router settings before Lanlord changes them, so
// every change can be rolled back (ground rule 3).
package snapshot

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Save stores data as the state of capability c on router routerKey before
// the change described by reason. Callers must not change the router if
// Save fails.
func Save(ctx context.Context, db *sql.DB, routerKey string, now time.Time, c driver.CapID, reason string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO snapshots (router_key, created_at, reason, cap, data) VALUES (?, ?, ?, ?, ?)`,
		routerKey, now.UTC().Format(time.RFC3339), reason, string(c), string(b))
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	return nil
}

// Snapshot is one saved state.
type Snapshot struct {
	ID        int64           `json:"id"`
	CreatedAt time.Time       `json:"created_at"`
	Reason    string          `json:"reason"`
	Cap       driver.CapID    `json:"cap"`
	Data      json.RawMessage `json:"data"`
}

// List returns the newest snapshots of router routerKey first.
func List(ctx context.Context, db *sql.DB, routerKey string, limit int) ([]Snapshot, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, created_at, reason, cap, data FROM snapshots WHERE router_key = ? ORDER BY id DESC LIMIT ?`,
		routerKey, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Snapshot{}
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get returns one snapshot of router routerKey, or sql.ErrNoRows, so a
// snapshot of one router can never be restored onto another.
func Get(ctx context.Context, db *sql.DB, routerKey string, id int64) (Snapshot, error) {
	return scan(db.QueryRowContext(ctx,
		`SELECT id, created_at, reason, cap, data FROM snapshots WHERE router_key = ? AND id = ?`, routerKey, id))
}

type scanner interface{ Scan(dest ...any) error }

func scan(r scanner) (Snapshot, error) {
	var s Snapshot
	var created, c, data string
	if err := r.Scan(&s.ID, &created, &s.Reason, &c, &data); err != nil {
		return s, err
	}
	s.CreatedAt, _ = time.Parse(time.RFC3339, created)
	s.Cap = driver.CapID(c)
	s.Data = json.RawMessage(data)
	return s, nil
}
