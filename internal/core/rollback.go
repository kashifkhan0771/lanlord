package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// Snapshots lists saved states, newest first. It does not need the router.
func (m *Manager) Snapshots(ctx context.Context) ([]snapshot.Snapshot, error) {
	return snapshot.List(ctx, m.opts.DB, m.routerKey(), 200)
}

// SnapshotDiff is what rolling back a snapshot would change.
type SnapshotDiff struct {
	Snapshot snapshot.Snapshot `json:"snapshot"`
	// Restore are lines in the snapshot that are not on the router now.
	Restore []string `json:"restore"`
	// Remove are lines on the router now that the snapshot does not have.
	Remove []string `json:"remove"`
}

// DiffSnapshot compares a snapshot with the router's current state.
func (m *Manager) DiffSnapshot(ctx context.Context, id int64) (SnapshotDiff, error) {
	s, err := m.getSnapshot(ctx, id)
	if err != nil {
		return SnapshotDiff{}, err
	}
	var d SnapshotDiff
	err = m.withRouter(ctx, func(r driver.Router) error {
		cur, err := m.currentState(ctx, r, s.Cap)
		if err != nil {
			return err
		}
		restore, remove, err := snapshot.Diff(s.Data, cur)
		d = SnapshotDiff{Snapshot: s, Restore: restore, Remove: remove}
		return err
	})
	return d, err
}

// SaveSnapshot snapshots every setting Lanlord can read, for a manual
// "save before I try something". It returns how many were saved.
func (m *Manager) SaveSnapshot(ctx context.Context) (int, error) {
	caps := []driver.CapID{driver.CapMACFilter, driver.CapSiteFilter, driver.CapDNS, driver.CapBlockDevice, driver.CapWiFi, driver.CapSecurity}
	n := 0
	err := m.withRouter(ctx, func(r driver.Router) error {
		for _, c := range caps {
			if !m.can(c) {
				continue
			}
			cur, err := m.currentState(ctx, r, c)
			if errors.Is(err, ErrUnsupported) {
				continue
			}
			if err != nil {
				return err
			}
			if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), c, "saved by you", cur); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err == nil && n == 0 {
		return 0, ErrUnsupported
	}
	return n, err
}

// Rollback puts the router back to a snapshot. The current state is
// snapshotted first, so a rollback can itself be rolled back.
func (m *Manager) Rollback(ctx context.Context, id int64) error {
	s, err := m.getSnapshot(ctx, id)
	if err != nil {
		return err
	}
	if !m.can(s.Cap) {
		return ErrUnsupported
	}
	reason := fmt.Sprintf("before rollback to #%d", s.ID)

	err = m.withRouter(ctx, func(r driver.Router) error {
		cur, err := m.currentState(ctx, r, s.Cap)
		if err != nil {
			return err
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), s.Cap, reason, cur); err != nil {
			return err
		}

		switch s.Cap {
		case driver.CapMACFilter:
			var f driver.MACFilter
			if err := json.Unmarshal(s.Data, &f); err != nil {
				return err
			}
			return m.restoreMACFilter(ctx, r, f)

		case driver.CapSiteFilter:
			var sites []string
			if err := json.Unmarshal(s.Data, &sites); err != nil {
				return err
			}
			sf, ok := r.(driver.SiteFilterer)
			if !ok {
				return ErrUnsupported
			}
			return sf.SetSiteFilter(ctx, sites)

		case driver.CapDNS:
			var c driver.DNSConfig
			if err := json.Unmarshal(s.Data, &c); err != nil {
				return err
			}
			dc, ok := r.(driver.DNSConfigurer)
			if !ok {
				return ErrUnsupported
			}
			if err := dc.SetDNS(ctx, c); err != nil {
				return err
			}
			// Back to a non-preset DNS means the Category Blocker is off,
			// so the saved original no longer applies.
			if _, isPreset := filter.MatchPreset(c.Servers); c.Mode == driver.DNSAuto || !isPreset {
				_, err := m.opts.DB.ExecContext(ctx, `DELETE FROM dns_original WHERE router_key = ?`, m.routerKey())
				return err
			}
			return nil

		case driver.CapBlockDevice:
			return m.restoreBlocks(ctx, r, s.Data)

		case driver.CapWiFi:
			var nets []driver.WiFiNetwork
			if err := json.Unmarshal(s.Data, &nets); err != nil {
				return err
			}
			return m.restoreWiFi(ctx, r, nets)

		case driver.CapSecurity:
			var sec driver.SecuritySettings
			if err := json.Unmarshal(s.Data, &sec); err != nil {
				return err
			}
			return m.restoreSecurity(ctx, r, sec)
		}
		return fmt.Errorf("%w: cannot roll back %s", ErrUnsupported, s.Cap)
	})
	m.markStale()
	return err
}

// blockState is what a block or unblock snapshot holds.
type blockState struct {
	MACFilter *driver.MACFilter `json:"mac_filter,omitempty"`
	Blocks    []blockRow        `json:"blocks"`
}

// restoreBlocks puts back the MAC filter when the snapshot has it, or else
// blocks and unblocks devices one by one. Then our block list follows.
func (m *Manager) restoreBlocks(ctx context.Context, r driver.Router, data json.RawMessage) error {
	var want blockState
	if err := json.Unmarshal(data, &want); err != nil {
		return err
	}
	if want.MACFilter != nil && m.can(driver.CapMACFilter) {
		if err := m.restoreMACFilter(ctx, r, *want.MACFilter); err != nil {
			return err
		}
	} else {
		b, ok := r.(driver.DeviceBlocker)
		if !ok {
			return ErrUnsupported
		}
		have, err := m.blockRows(ctx)
		if err != nil {
			return err
		}
		for _, h := range have {
			if !slices.ContainsFunc(want.Blocks, func(w blockRow) bool { return w.MAC == h.MAC }) {
				if err := b.UnblockMAC(ctx, h.MAC); err != nil {
					return err
				}
			}
		}
		for _, w := range want.Blocks {
			if !slices.ContainsFunc(have, func(h blockRow) bool { return h.MAC == w.MAC }) {
				if err := b.BlockMAC(ctx, w.MAC); err != nil {
					return err
				}
			}
		}
	}

	tx, err := m.opts.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	key := m.routerKey()
	if _, err := tx.ExecContext(ctx, `DELETE FROM blocks WHERE router_key = ?`, key); err != nil {
		return err
	}
	for _, w := range want.Blocks {
		var until any
		if w.Until != nil {
			until = *w.Until
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO blocks (router_key, mac, until, created_at) VALUES (?, ?, ?, ?)`,
			key, w.MAC, until, m.now().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// restoreMACFilter keeps the allowlist lockout protection on rollbacks too.
func (m *Manager) restoreMACFilter(ctx context.Context, r driver.Router, f driver.MACFilter) error {
	mf, ok := r.(driver.MACFilterer)
	if !ok {
		return ErrUnsupported
	}
	if f.Mode == driver.MACFilterAllowlist {
		if host := m.Status().HostMAC; host == "" || !slices.Contains(f.Entries, host) {
			return ErrLockout
		}
	}
	return mf.SetMACFilter(ctx, f)
}

// currentState reads the router's state for one capability, in the same
// shape the snapshots use. Runs inside withRouter.
func (m *Manager) currentState(ctx context.Context, r driver.Router, c driver.CapID) (any, error) {
	switch c {
	case driver.CapMACFilter:
		if mf, ok := r.(driver.MACFilterer); ok {
			return mf.GetMACFilter(ctx)
		}
	case driver.CapSiteFilter:
		if sf, ok := r.(driver.SiteFilterer); ok {
			return sf.GetSiteFilter(ctx)
		}
	case driver.CapDNS:
		if dc, ok := r.(driver.DNSConfigurer); ok {
			return dc.GetDNS(ctx)
		}
	case driver.CapBlockDevice:
		st := blockState{}
		if mf, ok := r.(driver.MACFilterer); ok && m.can(driver.CapMACFilter) {
			f, err := mf.GetMACFilter(ctx)
			if err != nil {
				return nil, err
			}
			st.MACFilter = &f
		}
		rows, err := m.blockRows(ctx)
		st.Blocks = rows
		return st, err
	case driver.CapWiFi:
		if wc, ok := r.(driver.WiFiConfigurer); ok {
			nets, err := wc.GetWiFi(ctx)
			return withoutPasswords(nets), err
		}
	case driver.CapSecurity:
		if sc, ok := r.(driver.SecurityConfigurer); ok {
			return sc.GetSecurity(ctx)
		}
	}
	return nil, ErrUnsupported
}

func (m *Manager) getSnapshot(ctx context.Context, id int64) (snapshot.Snapshot, error) {
	s, err := snapshot.Get(ctx, m.opts.DB, m.routerKey(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}
