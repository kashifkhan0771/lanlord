// Package fake is a simulated router for development and tests. It keeps all
// state in memory and never touches a real network device.
//
// It is not in the driver registry, so it can never match a real router.
// Use it with `lanlord detect --fake <preset>` or directly in tests.
package fake

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"sync"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ID is the fake driver's id.
const ID = "fake"

// Credentials accepted by every fake router.
const (
	Username = "admin"
	Password = "lanlord"
)

// Fake router identity.
const (
	Model    = "Fake Router FR-1"
	Firmware = "1.0.0"
)

// ErrBadLogin is returned for wrong credentials.
var ErrBadLogin = errors.New("fake: wrong username or password")

// ErrNotLoggedIn is returned when a method needs a login first.
var ErrNotLoggedIn = errors.New("fake: not logged in")

// Router is an in-memory router.
type Router struct {
	preset Preset

	mu            sync.Mutex
	loggedIn      bool
	loginAttempts int
	devices       []driver.Device
	filter        driver.MACFilter
	sites         []string
	dns           driver.DNSConfig
	boots         int
	wifi          []driver.WiFiNetwork
	security      driver.SecuritySettings
}

// New returns a fake router using the named preset.
func New(preset string) (*Router, error) {
	p, ok := presets[preset]
	if !ok {
		return nil, fmt.Errorf("unknown fake preset %q, choose one of %v", preset, PresetNames())
	}
	return NewCustom(p), nil
}

// NewCustom returns a fake router with a preset built by the caller, for
// tests that need a combination the named presets do not have.
func NewCustom(p Preset) *Router {
	return &Router{
		preset:   p,
		devices:  slices.Clone(seedDevices),
		filter:   driver.MACFilter{Mode: driver.MACFilterOff},
		dns:      ispDNS(),
		wifi:     seedWiFi(),
		security: seedSecurity(),
	}
}

// PresetNames lists the available presets, sorted.
func PresetNames() []string {
	names := make([]string, 0, len(presets))
	for n := range presets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LoginAttempts returns how many times Login was called. Tests use it to
// check that detection never retries a login.
func (r *Router) LoginAttempts() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loginAttempts
}

// SetHost implements driver.Router. The fake router keeps its state in
// memory, so it has no address to use.
func (r *Router) SetHost(string) {}

// Meta implements driver.Router.
func (r *Router) Meta() driver.Meta {
	return driver.Meta{
		ID:     ID,
		Vendor: "Lanlord",
		Models: []driver.Model{{
			Name:     Model,
			Firmware: []string{Firmware},
			Status:   driver.Experimental,
		}},
		Caps: maps.Clone(r.preset.Declared),
	}
}

// Detect implements driver.Router. It matches only the fake login page.
func (r *Router) Detect(fp driver.Fingerprint) float64 {
	if fp.Web.Title == PageTitle {
		return 1
	}
	return 0
}

// Login implements driver.Router.
func (r *Router) Login(_ context.Context, creds driver.Credentials) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loginAttempts++
	if creds.Username != Username || creds.Password != Password {
		return ErrBadLogin
	}
	r.loggedIn = true
	return nil
}

// Logout implements driver.Router.
func (r *Router) Logout(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loggedIn = false
	return nil
}

// Info implements driver.Router.
func (r *Router) Info(_ context.Context) (driver.RouterInfo, error) {
	if !r.isLoggedIn() {
		return driver.RouterInfo{}, ErrNotLoggedIn
	}
	return driver.RouterInfo{
		Vendor:   "Lanlord",
		Model:    Model,
		Hardware: "rev A",
		Firmware: Firmware,
		ISP:      "Example ISP",
	}, nil
}

// Probe implements driver.Router.
func (r *Router) Probe(_ context.Context) (map[driver.CapID]driver.Capability, error) {
	if !r.isLoggedIn() {
		return nil, ErrNotLoggedIn
	}
	return maps.Clone(r.preset.Probed), nil
}

func (r *Router) isLoggedIn() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loggedIn
}
