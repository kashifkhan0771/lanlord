// Package driver is the public API that router drivers implement.
//
// A driver talks to one family of routers by replaying the HTTP requests the
// router's own web UI makes. Every driver implements Router. Optional
// features are separate interfaces (added as each feature is built), and the
// core checks both the interface and the declared capability before using one.
package driver

import "context"

// Router is the interface every driver implements.
type Router interface {
	// Meta describes the driver and the models it supports.
	Meta() Meta
	// Detect scores how well fp matches this driver, from 0 to 1.
	// It must not log in or send anything to the router.
	Detect(fp Fingerprint) float64
	// SetHost gives the driver the router's address (an IP or hostname,
	// optionally with a port). The core calls it after picking the driver
	// and before Login, and again whenever the address changes.
	SetHost(host string)
	// Login authenticates once. Callers never retry on failure, because many
	// routers lock the admin account after a few bad attempts.
	Login(ctx context.Context, creds Credentials) error
	Logout(ctx context.Context) error
	// Info reads the exact model and firmware. Requires Login.
	Info(ctx context.Context) (RouterInfo, error)
	// Probe checks capabilities live, read-only. Requires Login.
	Probe(ctx context.Context) (map[CapID]Capability, error)
}

// Credentials are the router admin login.
type Credentials struct {
	Username string
	Password string
}

// RouterInfo is what a driver reads from the router after login.
// Fields the router does not expose stay empty.
type RouterInfo struct {
	Vendor   string `json:"vendor"`
	Model    string `json:"model"`
	Hardware string `json:"hardware,omitempty"`
	Firmware string `json:"firmware"`
	ISP      string `json:"isp,omitempty"`
}

// Meta describes a driver. It is the source of truth for the supported
// routers list.
type Meta struct {
	ID     string  `json:"id"`
	Vendor string  `json:"vendor"`
	Models []Model `json:"models"`
	// Caps is the declared support for each capability. Probe results
	// override it per router.
	Caps map[CapID]Capability `json:"caps"`
}

// Model is one router model a driver knows about.
type Model struct {
	Name      string       `json:"name"`
	Firmware  []string     `json:"firmware"`
	ISPs      []string     `json:"isps"`
	Status    Verification `json:"status"`
	TestedBy  string       `json:"tested_by"`
	LastCheck string       `json:"last_check"` // YYYY-MM-DD
	// OldFirmware lists versions known to be outdated, for example because
	// a newer one fixes a security problem. Lanlord flags them.
	OldFirmware []string `json:"old_firmware"`
}

// Verification says how well a model has been tested.
type Verification string

// Verification levels, from strongest to weakest.
const (
	Verified        Verification = "verified"
	CommunityTested Verification = "community_tested"
	Experimental    Verification = "experimental"
	DetectedOnly    Verification = "detected_only"
)
