package driver

// Fingerprint holds the clues collected about a router without logging in.
// Any field can be empty when its source failed or does not exist.
type Fingerprint struct {
	GatewayIP  string `json:"gateway_ip"`
	GatewayMAC string `json:"gateway_mac,omitempty"`
	// MACVendor is the IEEE OUI vendor of GatewayMAC.
	MACVendor string      `json:"mac_vendor,omitempty"`
	SSDP      SSDPInfo    `json:"ssdp"`
	Web       WebInfo     `json:"web"`
	Errors    []ClueError `json:"errors,omitempty"`
}

// SSDPInfo comes from the router's UPnP device description.
type SSDPInfo struct {
	Server       string `json:"server,omitempty"`
	FriendlyName string `json:"friendly_name,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	ModelName    string `json:"model_name,omitempty"`
	ModelNumber  string `json:"model_number,omitempty"`
	// Location is the URL of the UPnP device description, on the router.
	Location string `json:"location,omitempty"`
}

// WebInfo comes from the router's login page.
type WebInfo struct {
	URL         string   `json:"url,omitempty"`
	Status      int      `json:"status,omitempty"`
	Server      string   `json:"server,omitempty"`
	Title       string   `json:"title,omitempty"`
	Assets      []string `json:"assets,omitempty"`      // JS and CSS file names
	FormFields  []string `json:"form_fields,omitempty"` // input names and ids
	FaviconHash string   `json:"favicon_hash,omitempty"`
	TLSSubject  string   `json:"tls_subject,omitempty"`
	TLSCertHash string   `json:"tls_cert_hash,omitempty"`
}

// ClueError records a clue source that failed, so the user can see why a
// field is empty.
type ClueError struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}
