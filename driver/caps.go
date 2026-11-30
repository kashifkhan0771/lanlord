package driver

// CapID names one feature a router may support.
type CapID string

// Capability IDs.
const (
	CapDevices      CapID = "devices"
	CapBlockDevice  CapID = "block_device"
	CapMACFilter    CapID = "mac_filter"
	CapSiteFilter   CapID = "site_filter"
	CapDNS          CapID = "dns"
	CapConfigBackup CapID = "config_backup"
	CapReboot       CapID = "reboot"
	CapWiFi         CapID = "wifi"
	CapGuestWiFi    CapID = "guest_wifi"
	CapBandwidth    CapID = "bandwidth"
	CapSecurity     CapID = "security"
)

// AllCaps lists every capability in display order.
var AllCaps = []CapID{
	CapDevices, CapBlockDevice, CapMACFilter, CapSiteFilter, CapDNS,
	CapConfigBackup, CapReboot, CapWiFi, CapGuestWiFi, CapSecurity, CapBandwidth,
}

// CapStatus is how well a capability works on a router.
type CapStatus string

// Capability states. Unknown is the zero value on purpose, so a capability
// nobody declared or probed is never shown as working.
const (
	Unknown     CapStatus = ""
	Supported   CapStatus = "supported"
	Partial     CapStatus = "partial"
	Unsupported CapStatus = "unsupported"
)

// Capability is the declared or probed state of one feature.
type Capability struct {
	Status CapStatus `json:"status"`
	// Limits holds feature specific limits, for example
	// {"max_entries": 20, "https_aware": false}.
	Limits map[string]any `json:"limits,omitempty"`
	// Note explains a Partial or Unsupported status to the user.
	Note string `json:"note,omitempty"`
}

// Profile is everything Lanlord knows about the user's router after detection.
type Profile struct {
	Info       RouterInfo           `json:"info"`
	DriverID   string               `json:"driver_id"`
	Confidence float64              `json:"confidence"`
	Caps       map[CapID]Capability `json:"caps"`
	// Untested is true when the model or firmware is not listed in the
	// driver's Meta, so features may differ from what is declared.
	Untested bool `json:"untested"`
}
