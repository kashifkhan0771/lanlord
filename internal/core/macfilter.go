package core

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// Lockout protection errors.
var (
	ErrLockout = errors.New("the allowlist must include this computer, or it will lose access to the router")
	ErrConfirm = errors.New("turning on the allowlist blocks every device not on it, confirm to continue")
	ErrNoHost  = errors.New("cannot find this computer's MAC address, so the allowlist is disabled to avoid locking you out")
)

// MACFilter reads the router's MAC filter.
func (m *Manager) MACFilter(ctx context.Context) (driver.MACFilter, error) {
	if !m.can(driver.CapMACFilter) {
		return driver.MACFilter{}, ErrUnsupported
	}
	var out driver.MACFilter
	err := m.withRouter(ctx, func(r driver.Router) error {
		f, ok := r.(driver.MACFilterer)
		if !ok {
			return ErrUnsupported
		}
		var err error
		out, err = f.GetMACFilter(ctx)
		return err
	})
	if out.Entries == nil {
		out.Entries = []string{}
	}
	return out, err
}

// SetMACFilter writes the router's MAC filter. In allowlist mode this
// computer must be on the list, and switching to allowlist needs confirm.
func (m *Manager) SetMACFilter(ctx context.Context, f driver.MACFilter, confirm bool) error {
	switch f.Mode {
	case driver.MACFilterOff, driver.MACFilterBlocklist, driver.MACFilterAllowlist:
	default:
		return fmt.Errorf("%w: unknown mode %q", ErrInvalid, f.Mode)
	}
	entries := make([]string, 0, len(f.Entries))
	for _, e := range f.Entries {
		mac := discovery.NormalizeMAC(e)
		if mac == "" {
			return fmt.Errorf("%w: %q is not a MAC address", ErrInvalid, e)
		}
		if !slices.Contains(entries, mac) {
			entries = append(entries, mac)
		}
	}
	f.Entries = entries

	if f.Mode == driver.MACFilterAllowlist {
		host := m.Status().HostMAC
		if host == "" {
			return ErrNoHost
		}
		if !slices.Contains(f.Entries, host) {
			return ErrLockout
		}
	}
	if !m.can(driver.CapMACFilter) {
		return ErrUnsupported
	}

	err := m.withRouter(ctx, func(r driver.Router) error {
		mf, ok := r.(driver.MACFilterer)
		if !ok {
			return ErrUnsupported
		}
		cur, err := mf.GetMACFilter(ctx)
		if err != nil {
			return err
		}
		if f.Mode == driver.MACFilterAllowlist && cur.Mode != driver.MACFilterAllowlist && !confirm {
			return ErrConfirm
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.now(), driver.CapMACFilter, "set MAC filter", cur); err != nil {
			return err
		}
		return mf.SetMACFilter(ctx, f)
	})
	m.markStale()
	return err
}
