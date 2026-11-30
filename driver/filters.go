package driver

import "context"

// SiteFilterer reads and writes the router's URL filter, a list of domains.
// Capability: site_filter. Limits: "max_entries" (int) and "https_aware"
// (bool, false when the router only checks plain HTTP).
type SiteFilterer interface {
	GetSiteFilter(ctx context.Context) ([]string, error)
	SetSiteFilter(ctx context.Context, domains []string) error
}

// DNSMode says where the router gets its DNS servers from.
type DNSMode string

// DNS modes.
const (
	// DNSAuto uses the servers the ISP hands out. Servers then shows them
	// when the router reports them.
	DNSAuto DNSMode = "auto"
	// DNSManual uses the servers in DNSConfig.Servers.
	DNSManual DNSMode = "manual"
)

// DNSConfig is the router's upstream DNS setting.
type DNSConfig struct {
	Mode    DNSMode  `json:"mode"`
	Servers []string `json:"servers"`
}

// DNSConfigurer reads and writes the router's DNS servers. Capability: dns.
type DNSConfigurer interface {
	GetDNS(ctx context.Context) (DNSConfig, error)
	SetDNS(ctx context.Context, c DNSConfig) error
}
