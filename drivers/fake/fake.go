// Package fake is a simulated router for development and tests. It keeps all
// state in memory and never touches a real network device.
//
// The router itself is fake.lua, run by the same Lua engine as real drivers,
// so demo mode and the core tests exercise that engine too. This file loads
// it and adds the Go names tests use.
//
// It is not in the driver registry, so it can never match a real router.
// Use it with `lanlord detect --fake <preset>` or directly in tests.
package fake

import (
	"context"
	_ "embed"
	"fmt"
	"sort"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/driver/luadriver"
)

//go:embed fake.lua
var script string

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

// HostMAC is the fake network's "this computer", the machine running Lanlord.
const HostMAC = "3c:22:fb:10:20:30"

// The errors the fake returns, shared with every driver.
var (
	ErrBadLogin    = driver.ErrBadLogin
	ErrNotLoggedIn = driver.ErrNotLoggedIn
)

// Router is a fake router running fake.lua.
type Router struct {
	*luadriver.Router
	preset Preset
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
	lr, err := luadriver.Load("fake.lua", script, map[string]any{
		"declared": p.Declared,
		"probed":   p.Probed,
		"host_mac": HostMAC,
	})
	if err != nil {
		panic(err) // fake.lua is part of the build, so this is a programming mistake
	}
	return &Router{Router: lr, preset: p}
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

// The rest are test hooks. They read the script's state without a login.

// LoginAttempts returns how many times Login was called. Tests use it to
// check that detection never retries a login.
func (r *Router) LoginAttempts() int {
	var n int
	r.hook("test_login_attempts", &n)
	return n
}

// Boots returns how many times the router was rebooted.
func (r *Router) Boots() int {
	var n int
	r.hook("test_boots", &n)
	return n
}

// WiFiState returns the Wi-Fi networks.
func (r *Router) WiFiState() []driver.WiFiNetwork {
	var nets []driver.WiFiNetwork
	r.hook("test_wifi_state", &nets)
	return nets
}

// SecurityState returns the security settings.
func (r *Router) SecurityState() driver.SecuritySettings {
	var s driver.SecuritySettings
	r.hook("test_security_state", &s)
	return s
}

// Join adds a device to the fake network, so tests and demos can trigger a
// "new device" alert.
func (r *Router) Join(d driver.Device) {
	r.hook("test_join", nil, d)
}

func (r *Router) hook(fn string, out any, args ...any) {
	if err := r.Call(context.Background(), fn, out, args...); err != nil {
		panic(err) // the hooks cannot fail unless fake.lua is broken
	}
}
