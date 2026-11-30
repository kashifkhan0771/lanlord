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

// Save stores data as the state of capability c before the change described
// by reason. Callers must not change the router if Save fails.
func Save(ctx context.Context, db *sql.DB, now time.Time, c driver.CapID, reason string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO snapshots (created_at, reason, cap, data) VALUES (?, ?, ?, ?)`,
		now.UTC().Format(time.RFC3339), reason, string(c), string(b))
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	return nil
}
