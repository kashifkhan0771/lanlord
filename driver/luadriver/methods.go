package luadriver

import (
	"context"
	"fmt"
	"net"
	"net/netip"

	"github.com/kashifkhan0771/lanlord/driver"
)

// The capability interfaces. Each method calls the script function of the
// same name in snake case, and checks what comes back: a script's answer is
// untrusted, like anything else read from the router.

var (
	_ driver.Router             = (*Router)(nil)
	_ driver.DeviceLister       = (*Router)(nil)
	_ driver.DeviceBlocker      = (*Router)(nil)
	_ driver.MACFilterer        = (*Router)(nil)
	_ driver.SiteFilterer       = (*Router)(nil)
	_ driver.DNSConfigurer      = (*Router)(nil)
	_ driver.ConfigBackuper     = (*Router)(nil)
	_ driver.Rebooter           = (*Router)(nil)
	_ driver.WiFiConfigurer     = (*Router)(nil)
	_ driver.SecurityConfigurer = (*Router)(nil)
)

// ListDevices implements driver.DeviceLister.
func (r *Router) ListDevices(ctx context.Context) ([]driver.Device, error) {
	var devs []driver.Device
	if err := r.Call(ctx, "list_devices", &devs); err != nil {
		return nil, err
	}
	for i := range devs {
		mac, err := normMAC(devs[i].MAC)
		if err != nil {
			return nil, r.badResult("list_devices", err)
		}
		devs[i].MAC = mac
		if ip := devs[i].IP; ip != "" {
			if _, err := netip.ParseAddr(ip); err != nil {
				return nil, r.badResult("list_devices", fmt.Errorf("device %s: bad IP %q", mac, ip))
			}
		}
		switch devs[i].Conn {
		case "", driver.ConnWired, driver.Conn24GHz, driver.Conn5GHz, driver.Conn6GHz:
		default:
			return nil, r.badResult("list_devices", fmt.Errorf("device %s: unknown conn %q", mac, devs[i].Conn))
		}
	}
	return devs, nil
}

// BlockMAC implements driver.DeviceBlocker.
func (r *Router) BlockMAC(ctx context.Context, mac string) error {
	return r.Call(ctx, "block_mac", nil, mac)
}

// UnblockMAC implements driver.DeviceBlocker.
func (r *Router) UnblockMAC(ctx context.Context, mac string) error {
	return r.Call(ctx, "unblock_mac", nil, mac)
}

// GetMACFilter implements driver.MACFilterer.
func (r *Router) GetMACFilter(ctx context.Context) (driver.MACFilter, error) {
	var f driver.MACFilter
	if err := r.Call(ctx, "get_mac_filter", &f); err != nil {
		return driver.MACFilter{}, err
	}
	switch f.Mode {
	case driver.MACFilterOff, driver.MACFilterBlocklist, driver.MACFilterAllowlist:
	default:
		return driver.MACFilter{}, r.badResult("get_mac_filter", fmt.Errorf("unknown mode %q", f.Mode))
	}
	for i, e := range f.Entries {
		mac, err := normMAC(e)
		if err != nil {
			return driver.MACFilter{}, r.badResult("get_mac_filter", err)
		}
		f.Entries[i] = mac
	}
	if f.Entries == nil {
		f.Entries = []string{}
	}
	return f, nil
}

// SetMACFilter implements driver.MACFilterer.
func (r *Router) SetMACFilter(ctx context.Context, f driver.MACFilter) error {
	return r.Call(ctx, "set_mac_filter", nil, f)
}

// GetSiteFilter implements driver.SiteFilterer.
func (r *Router) GetSiteFilter(ctx context.Context) ([]string, error) {
	var sites []string
	if err := r.Call(ctx, "get_site_filter", &sites); err != nil {
		return nil, err
	}
	for _, s := range sites {
		if s == "" {
			return nil, r.badResult("get_site_filter", fmt.Errorf("an empty domain"))
		}
	}
	return sites, nil
}

// SetSiteFilter implements driver.SiteFilterer.
func (r *Router) SetSiteFilter(ctx context.Context, domains []string) error {
	return r.Call(ctx, "set_site_filter", nil, domains)
}

// GetDNS implements driver.DNSConfigurer.
func (r *Router) GetDNS(ctx context.Context) (driver.DNSConfig, error) {
	var c driver.DNSConfig
	if err := r.Call(ctx, "get_dns", &c); err != nil {
		return driver.DNSConfig{}, err
	}
	if c.Mode != driver.DNSAuto && c.Mode != driver.DNSManual {
		return driver.DNSConfig{}, r.badResult("get_dns", fmt.Errorf("unknown mode %q", c.Mode))
	}
	for _, s := range c.Servers {
		if _, err := netip.ParseAddr(s); err != nil {
			return driver.DNSConfig{}, r.badResult("get_dns", fmt.Errorf("bad server %q", s))
		}
	}
	return c, nil
}

// SetDNS implements driver.DNSConfigurer.
func (r *Router) SetDNS(ctx context.Context, c driver.DNSConfig) error {
	return r.Call(ctx, "set_dns", nil, c)
}

// ExportConfig implements driver.ConfigBackuper. The script returns the
// file as a Lua string.
func (r *Router) ExportConfig(ctx context.Context) ([]byte, error) {
	var data []byte
	if err := r.Call(ctx, "export_config", &data); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, r.badResult("export_config", fmt.Errorf("an empty file"))
	}
	return data, nil
}

// ImportConfig implements driver.ConfigBackuper.
func (r *Router) ImportConfig(ctx context.Context, data []byte) error {
	return r.Call(ctx, "import_config", nil, data)
}

// Reboot implements driver.Rebooter.
func (r *Router) Reboot(ctx context.Context) error {
	return r.Call(ctx, "reboot", nil)
}

// GetWiFi implements driver.WiFiConfigurer.
func (r *Router) GetWiFi(ctx context.Context) ([]driver.WiFiNetwork, error) {
	var nets []driver.WiFiNetwork
	if err := r.Call(ctx, "get_wifi", &nets); err != nil {
		return nil, err
	}
	for _, n := range nets {
		if err := checkWiFi(n); err != nil {
			return nil, r.badResult("get_wifi", err)
		}
	}
	return nets, nil
}

// SetWiFi implements driver.WiFiConfigurer.
func (r *Router) SetWiFi(ctx context.Context, n driver.WiFiNetwork) error {
	return r.Call(ctx, "set_wifi", nil, n)
}

// GetSecurity implements driver.SecurityConfigurer.
func (r *Router) GetSecurity(ctx context.Context) (driver.SecuritySettings, error) {
	var s driver.SecuritySettings
	err := r.Call(ctx, "get_security", &s)
	return s, err
}

// SetSecurity implements driver.SecurityConfigurer.
func (r *Router) SetSecurity(ctx context.Context, s driver.SecuritySettings) error {
	return r.Call(ctx, "set_security", nil, s)
}

func (r *Router) badResult(fn string, err error) error {
	return fmt.Errorf("%s: %s returned %w", r.name, fn, err)
}

// normMAC returns mac in lower case with colons, the form the core uses.
func normMAC(mac string) (string, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil || len(hw) != 6 {
		return "", fmt.Errorf("bad MAC %q", mac)
	}
	return hw.String(), nil
}

func checkWiFi(n driver.WiFiNetwork) error {
	if n.ID == "" {
		return fmt.Errorf("a Wi-Fi network without an id")
	}
	switch n.Band {
	case "2.4ghz", "5ghz", "6ghz":
	default:
		return fmt.Errorf("network %s: unknown band %q", n.ID, n.Band)
	}
	switch n.Security {
	case driver.SecurityOpen, driver.SecurityWEP, driver.SecurityWPA, driver.SecurityWPAWPA2,
		driver.SecurityWPA2, driver.SecurityWPA2WPA3, driver.SecurityWPA3:
	default:
		return fmt.Errorf("network %s: unknown security %q", n.ID, n.Security)
	}
	return nil
}
