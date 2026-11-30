package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// Category Blocker states besides a preset id.
const (
	PresetOff    = "off"
	PresetCustom = "custom" // router DNS was changed outside Lanlord
)

// CategoryState is what the Category Blocker screen shows.
type CategoryState struct {
	// Preset is "off", "custom" or a preset id.
	Preset  string           `json:"preset"`
	Router  driver.DNSConfig `json:"router"`
	Presets []filter.Preset  `json:"presets"`
	// HasOriginal is false when Lanlord never saw the router's DNS before a
	// preset was on. Off then falls back to the ISP's automatic DNS.
	HasOriginal bool `json:"has_original"`
}

// CategoryBlocker reads the router DNS and works out which preset is on.
func (m *Manager) CategoryBlocker(ctx context.Context) (CategoryState, error) {
	var st CategoryState
	err := m.withDNS(ctx, func(dc driver.DNSConfigurer) error {
		cur, err := dc.GetDNS(ctx)
		if err != nil {
			return err
		}
		st, err = m.categoryState(ctx, cur)
		return err
	})
	return st, err
}

// SetPreset turns on preset id, or turns the blocker off with "off".
// The first time a preset goes on, the router's DNS is saved so "off" can
// put it back exactly, however many presets were tried in between.
func (m *Manager) SetPreset(ctx context.Context, id string) (CategoryState, error) {
	var preset filter.Preset
	if id != PresetOff {
		p, ok := filter.PresetByID(id)
		if !ok {
			return CategoryState{}, fmt.Errorf("%w: unknown preset %q", ErrInvalid, id)
		}
		preset = p
	}

	var st CategoryState
	err := m.withDNS(ctx, func(dc driver.DNSConfigurer) error {
		cur, err := dc.GetDNS(ctx)
		if err != nil {
			return err
		}
		orig, hasOrig, err := m.loadOriginalDNS(ctx)
		if err != nil {
			return err
		}

		var target driver.DNSConfig
		if id == PresetOff {
			target = driver.DNSConfig{Mode: driver.DNSAuto}
			if hasOrig {
				target = orig
			}
		} else {
			target = driver.DNSConfig{Mode: driver.DNSManual, Servers: preset.Servers}
			// Only save a setting that is the user's own. If a preset is
			// already on and we have no record, the original is unknown.
			if _, isPreset := filter.MatchPreset(cur.Servers); !hasOrig && (cur.Mode == driver.DNSAuto || !isPreset) {
				if err := m.saveOriginalDNS(ctx, cur); err != nil {
					return err
				}
			}
		}

		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapDNS, "category blocker "+id, cur); err != nil {
			return err
		}
		if err := dc.SetDNS(ctx, target); err != nil {
			return err
		}
		if id == PresetOff {
			if _, err := m.opts.DB.ExecContext(ctx, `DELETE FROM dns_original WHERE router_key = ?`, m.routerKey()); err != nil {
				return err
			}
		}
		after, err := dc.GetDNS(ctx)
		if err != nil {
			return err
		}
		st, err = m.categoryState(ctx, after)
		return err
	})
	return st, err
}

// VerifyDNS checks that the preset that is on actually filters this
// computer's DNS.
func (m *Manager) VerifyDNS(ctx context.Context) (filter.Verification, error) {
	st, err := m.CategoryBlocker(ctx)
	if err != nil {
		return filter.Verification{}, err
	}
	p, ok := filter.PresetByID(st.Preset)
	if !ok {
		return filter.Verification{}, fmt.Errorf("%w: no preset is on", ErrInvalid)
	}
	if m.opts.DNSLookup == nil {
		return filter.Verification{Outcome: filter.Unverified, Detail: "Verification is skipped in fake mode."}, nil
	}
	return filter.Verify(ctx, p, m.opts.DNSLookup), nil
}

func (m *Manager) withDNS(ctx context.Context, fn func(driver.DNSConfigurer) error) error {
	if !m.can(driver.CapDNS) {
		return ErrUnsupported
	}
	return m.withRouter(ctx, func(r driver.Router) error {
		dc, ok := r.(driver.DNSConfigurer)
		if !ok {
			return ErrUnsupported
		}
		return fn(dc)
	})
}

func (m *Manager) categoryState(ctx context.Context, cur driver.DNSConfig) (CategoryState, error) {
	_, hasOrig, err := m.loadOriginalDNS(ctx)
	if err != nil {
		return CategoryState{}, err
	}
	st := CategoryState{Router: cur, Presets: filter.Presets, HasOriginal: hasOrig, Preset: PresetOff}
	if st.Router.Servers == nil {
		st.Router.Servers = []string{}
	}
	if cur.Mode == driver.DNSManual {
		if p, ok := filter.MatchPreset(cur.Servers); ok {
			st.Preset = p.ID
		} else if hasOrig {
			// We turned a preset on, then someone changed DNS on the router.
			st.Preset = PresetCustom
		}
	}
	return st, nil
}

func (m *Manager) loadOriginalDNS(ctx context.Context) (driver.DNSConfig, bool, error) {
	var c driver.DNSConfig
	var data string
	err := m.opts.DB.QueryRowContext(ctx, `SELECT config FROM dns_original WHERE router_key = ?`, m.routerKey()).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	err = json.Unmarshal([]byte(data), &c)
	return c, err == nil, err
}

func (m *Manager) saveOriginalDNS(ctx context.Context, c driver.DNSConfig) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = m.opts.DB.ExecContext(ctx, `INSERT INTO dns_original (router_key, config, saved_at) VALUES (?, ?, ?)`,
		m.routerKey(), string(b), m.now().Format(time.RFC3339))
	return err
}
