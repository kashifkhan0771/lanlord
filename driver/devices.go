package driver

import (
	"context"
	"errors"
)

// ErrUnsupported is returned by a capability method the router cannot do.
var ErrUnsupported = errors.New("not supported on this router")

// ErrBadLogin is returned by Login when the router refuses the username or
// password.
var ErrBadLogin = errors.New("wrong username or password")

// ErrNotLoggedIn is returned by a method that needs a login first.
var ErrNotLoggedIn = errors.New("not logged in")

// ErrListFull is returned when a router list (MAC filter, URL filter) has
// no free entries left.
var ErrListFull = errors.New("the router's list is full")

// Device is one client the router knows about.
type Device struct {
	MAC      string `json:"mac"` // lower case, colon separated
	IP       string `json:"ip,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Conn     Conn   `json:"conn,omitempty"`
}

// Conn is how a device is connected. Empty when the router does not say.
type Conn string

// Connection types.
const (
	ConnWired Conn = "wired"
	Conn24GHz Conn = "2.4ghz"
	Conn5GHz  Conn = "5ghz"
	Conn6GHz  Conn = "6ghz"
)

// DeviceLister lists the devices connected right now. Capability: devices.
type DeviceLister interface {
	ListDevices(ctx context.Context) ([]Device, error)
}

// DeviceBlocker stops a device from using the network. Capability: block_device.
// Most routers do this with a MAC filter blocklist entry.
type DeviceBlocker interface {
	BlockMAC(ctx context.Context, mac string) error
	UnblockMAC(ctx context.Context, mac string) error
}

// MACFilterMode is how the router's MAC filter works.
type MACFilterMode string

// MAC filter modes.
const (
	MACFilterOff       MACFilterMode = "off"
	MACFilterBlocklist MACFilterMode = "blocklist"
	MACFilterAllowlist MACFilterMode = "allowlist"
)

// MACFilter is the router's MAC filter setting.
type MACFilter struct {
	Mode    MACFilterMode `json:"mode"`
	Entries []string      `json:"entries"`
}

// MACFilterer reads and writes the MAC filter. Capability: mac_filter.
// Limits: "max_entries" (int) and "modes" ([]string).
type MACFilterer interface {
	GetMACFilter(ctx context.Context) (MACFilter, error)
	SetMACFilter(ctx context.Context, f MACFilter) error
}
