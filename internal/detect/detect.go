// Package detect picks the driver for a router and builds its Profile.
package detect

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
)

// MinScore is the lowest Detect score that counts as a match. Below it the
// router runs in generic mode.
const MinScore = 0.5

// Best returns the driver with the highest score for fp, or nil when no
// driver reaches MinScore. On a tie the first driver in the list wins.
func Best(fp driver.Fingerprint, drivers []driver.Router) (driver.Router, float64) {
	var best driver.Router
	var bestScore float64
	for _, d := range drivers {
		if s := d.Detect(fp); s > bestScore {
			best, bestScore = d, s
		}
	}
	if bestScore < MinScore {
		return nil, bestScore
	}
	return best, bestScore
}

// ErrLogin wraps a failed login, so callers can tell a bad password (or a
// locked account) from other failures.
var ErrLogin = errors.New("login failed")

// Identify logs in to r exactly once, reads its info and live capabilities,
// and logs out. A failed login is returned as is and never retried, because
// many routers lock the admin account after a few bad attempts.
func Identify(ctx context.Context, r driver.Router, score float64, creds driver.Credentials) (driver.Profile, error) {
	if err := r.Login(ctx, creds); err != nil {
		return driver.Profile{}, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	profile, err := identify(ctx, r, score)
	// Log out even on error, some routers allow only one admin session.
	if logoutErr := r.Logout(ctx); logoutErr != nil && err == nil {
		err = fmt.Errorf("logout: %w", logoutErr)
	}
	return profile, err
}

func identify(ctx context.Context, r driver.Router, score float64) (driver.Profile, error) {
	info, err := r.Info(ctx)
	if err != nil {
		return driver.Profile{}, fmt.Errorf("read router info: %w", err)
	}
	probed, err := r.Probe(ctx)
	if err != nil {
		return driver.Profile{}, fmt.Errorf("probe capabilities: %w", err)
	}
	meta := r.Meta()
	return driver.Profile{
		Info:       info,
		DriverID:   meta.ID,
		Confidence: score,
		Caps:       mergeCaps(meta.Caps, probed),
		Untested:   !knownModel(meta.Models, info),
	}, nil
}

// mergeCaps fills in every capability. A live probe result wins over the
// declared one. Anything neither declared nor probed is unsupported, so the
// UI never shows a feature we cannot back up.
func mergeCaps(declared, probed map[driver.CapID]driver.Capability) map[driver.CapID]driver.Capability {
	out := make(map[driver.CapID]driver.Capability, len(driver.AllCaps))
	for _, id := range driver.AllCaps {
		c, ok := probed[id]
		if !ok {
			c, ok = declared[id]
		}
		if !ok || c.Status == driver.Unknown {
			c = driver.Capability{Status: driver.Unsupported, Note: "Lanlord cannot do this on your router yet."}
		}
		out[id] = c
	}
	return out
}

// knownModel reports whether info's model and firmware are listed in models.
func knownModel(models []driver.Model, info driver.RouterInfo) bool {
	for _, m := range models {
		if strings.EqualFold(m.Name, info.Model) {
			return slices.Contains(m.Firmware, info.Firmware)
		}
	}
	return false
}
