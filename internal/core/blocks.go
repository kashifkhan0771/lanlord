package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// ErrSelfBlock stops the user from blocking the computer running Lanlord,
// which would cut Lanlord off and leave no way to unblock it.
var ErrSelfBlock = errors.New("this is the computer running Lanlord, blocking it would cut Lanlord off from the router")

// Block blocks mac. A zero duration blocks until Unblock, otherwise the
// block ends by itself after d (see ExpireBlocks).
func (m *Manager) Block(ctx context.Context, mac string, d time.Duration) error {
	mac = discovery.NormalizeMAC(mac)
	if mac == "" {
		return fmt.Errorf("%w: bad MAC address", ErrInvalid)
	}
	if d < 0 {
		return fmt.Errorf("%w: negative duration", ErrInvalid)
	}
	if mac == m.Status().HostMAC {
		return ErrSelfBlock
	}
	if !m.can(driver.CapBlockDevice) {
		return ErrUnsupported
	}
	err := m.withRouter(ctx, func(r driver.Router) error {
		b, ok := r.(driver.DeviceBlocker)
		if !ok {
			return ErrUnsupported
		}
		if err := m.snapshotBlocks(ctx, r, "block "+mac); err != nil {
			return err
		}
		return b.BlockMAC(ctx, mac)
	})
	if err != nil {
		return err
	}

	var until any // NULL for a permanent block
	if d > 0 {
		until = m.now().Add(d).Format(time.RFC3339)
	}
	_, err = m.opts.DB.ExecContext(ctx, `
		INSERT INTO blocks (router_key, mac, until, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(router_key, mac) DO UPDATE SET until = excluded.until`,
		m.routerKey(), mac, until, m.now().Format(time.RFC3339))
	m.markStale()
	return err
}

// Unblock lets mac back on the network.
func (m *Manager) Unblock(ctx context.Context, mac string) error {
	mac = discovery.NormalizeMAC(mac)
	if mac == "" {
		return fmt.Errorf("%w: bad MAC address", ErrInvalid)
	}
	if !m.can(driver.CapBlockDevice) {
		return ErrUnsupported
	}
	err := m.withRouter(ctx, func(r driver.Router) error {
		b, ok := r.(driver.DeviceBlocker)
		if !ok {
			return ErrUnsupported
		}
		if err := m.snapshotBlocks(ctx, r, "unblock "+mac); err != nil {
			return err
		}
		return b.UnblockMAC(ctx, mac)
	})
	if err != nil {
		return err
	}
	_, err = m.opts.DB.ExecContext(ctx, `DELETE FROM blocks WHERE router_key = ? AND mac = ?`, m.routerKey(), mac)
	m.markStale()
	return err
}

// ExpireBlocks ends the current router's timed blocks whose time is up.
// Blocks live in the database, so they still end after Lanlord restarts,
// or once this computer is back on the router that has them. A block that
// fails to end is tried again on the next call.
func (m *Manager) ExpireBlocks(ctx context.Context) error {
	rows, err := m.opts.DB.QueryContext(ctx,
		`SELECT mac FROM blocks WHERE router_key = ? AND until IS NOT NULL AND until <= ?`,
		m.routerKey(), m.now().Format(time.RFC3339))
	if err != nil {
		return err
	}
	var due []string
	for rows.Next() {
		var mac string
		if err := rows.Scan(&mac); err != nil {
			_ = rows.Close()
			return err
		}
		due = append(due, mac)
	}
	_ = rows.Close()

	for _, mac := range due {
		if err := m.Unblock(ctx, mac); err != nil {
			// A login problem will fail every other one too.
			return fmt.Errorf("end block for %s: %w", mac, err)
		}
	}
	return nil
}

// snapshotBlocks saves the state that a block or unblock changes: the
// router's MAC filter when we can read it, and our own block list.
// Runs inside withRouter.
func (m *Manager) snapshotBlocks(ctx context.Context, r driver.Router, reason string) error {
	data := map[string]any{}
	if f, ok := r.(driver.MACFilterer); ok && m.can(driver.CapMACFilter) {
		cur, err := f.GetMACFilter(ctx)
		if err != nil {
			return fmt.Errorf("read MAC filter for snapshot: %w", err)
		}
		data["mac_filter"] = cur
	}
	blocks, err := m.blockRows(ctx)
	if err != nil {
		return err
	}
	data["blocks"] = blocks
	return snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapBlockDevice, reason, data)
}

type blockRow struct {
	MAC   string  `json:"mac"`
	Until *string `json:"until,omitempty"`
}

func (m *Manager) blockRows(ctx context.Context) ([]blockRow, error) {
	rows, err := m.opts.DB.QueryContext(ctx, `SELECT mac, until FROM blocks WHERE router_key = ? ORDER BY mac`, m.routerKey())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []blockRow{}
	for rows.Next() {
		var b blockRow
		var until sql.NullString
		if err := rows.Scan(&b.MAC, &until); err != nil {
			return nil, err
		}
		if until.Valid {
			b.Until = &until.String
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// markStale makes the next Devices call refresh, so a blocked device drops
// off the online list right away.
func (m *Manager) markStale() {
	m.mu.Lock()
	m.refreshed = time.Time{}
	m.mu.Unlock()
}
