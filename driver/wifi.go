package driver

import "context"

// WiFiSecurity is how a Wi-Fi network is protected.
type WiFiSecurity string

// Wi-Fi security modes, weakest first.
const (
	SecurityOpen     WiFiSecurity = "open"
	SecurityWEP      WiFiSecurity = "wep"
	SecurityWPA      WiFiSecurity = "wpa"       // WPA with TKIP
	SecurityWPAWPA2  WiFiSecurity = "wpa/wpa2"  // mixed mode, still allows TKIP
	SecurityWPA2     WiFiSecurity = "wpa2"      // WPA2 with AES
	SecurityWPA2WPA3 WiFiSecurity = "wpa2/wpa3" // transition mode
	SecurityWPA3     WiFiSecurity = "wpa3"
)

// WiFiNetwork is one network the router broadcasts.
type WiFiNetwork struct {
	// ID is the driver's own name for the network, for example "main-5ghz".
	ID       string       `json:"id"`
	Band     string       `json:"band"` // "2.4ghz", "5ghz" or "6ghz"
	SSID     string       `json:"ssid"`
	Password string       `json:"password,omitempty"`
	Security WiFiSecurity `json:"security"`
	Channel  int          `json:"channel"` // 0 means the router picks
	Enabled  bool         `json:"enabled"`
	Hidden   bool         `json:"hidden"`
	Guest    bool         `json:"guest"`
}

// WiFiConfigurer reads and changes Wi-Fi networks. Capability: wifi, and
// guest_wifi for networks with Guest set. SetWiFi replaces the network with
// the same ID.
type WiFiConfigurer interface {
	GetWiFi(ctx context.Context) ([]WiFiNetwork, error)
	SetWiFi(ctx context.Context, n WiFiNetwork) error
}
