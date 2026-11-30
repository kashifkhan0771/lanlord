package fake

import "github.com/kashifkhan0771/lanlord/driver"

// Preset sets what a fake router declares in Meta and what Probe finds live.
// Keeping the two apart lets us test that live results win.
type Preset struct {
	Declared map[driver.CapID]driver.Capability
	Probed   map[driver.CapID]driver.Capability
}

var (
	supported   = driver.Capability{Status: driver.Supported}
	unsupported = driver.Capability{Status: driver.Unsupported, Note: "This router has no such setting."}
)

var presets = map[string]Preset{
	// Everything works.
	"full": {
		Declared: allCaps(supported),
		Probed: map[driver.CapID]driver.Capability{
			driver.CapSiteFilter: {Status: driver.Supported, Limits: map[string]any{"max_entries": 64, "https_aware": true}},
			driver.CapMACFilter:  {Status: driver.Supported, Limits: map[string]any{"max_entries": 32, "modes": []string{"blocklist", "allowlist"}}},
		},
	},

	// A typical ISP box: small URL filter that misses HTTPS, DNS locked by
	// the ISP firmware, no bandwidth stats.
	"limited": {
		Declared: map[driver.CapID]driver.Capability{
			driver.CapDevices:      supported,
			driver.CapBlockDevice:  supported,
			driver.CapMACFilter:    {Status: driver.Supported, Limits: map[string]any{"max_entries": 16, "modes": []string{"blocklist"}}},
			driver.CapSiteFilter:   supported,
			driver.CapDNS:          supported,
			driver.CapConfigBackup: supported,
			driver.CapReboot:       supported,
			driver.CapWiFi:         supported,
			driver.CapGuestWiFi:    unsupported,
			driver.CapBandwidth:    unsupported,
		},
		Probed: map[driver.CapID]driver.Capability{
			driver.CapSiteFilter: {
				Status: driver.Partial,
				Limits: map[string]any{"max_entries": 12, "https_aware": false},
				Note:   "Only checks plain HTTP, so HTTPS sites may still load.",
			},
			driver.CapDNS: {Status: driver.Unsupported, Note: "DNS is locked by the ISP firmware."},
		},
	},

	// Can list devices and nothing else.
	"minimal": {
		Declared: map[driver.CapID]driver.Capability{driver.CapDevices: supported},
	},
}

func allCaps(c driver.Capability) map[driver.CapID]driver.Capability {
	out := make(map[driver.CapID]driver.Capability, len(driver.AllCaps))
	for _, id := range driver.AllCaps {
		out[id] = c
	}
	return out
}
