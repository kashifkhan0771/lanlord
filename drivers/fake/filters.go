package fake

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ispDNS is what the fake ISP hands out, from the documentation IP range.
func ispDNS() driver.DNSConfig {
	return driver.DNSConfig{Mode: driver.DNSAuto, Servers: []string{"203.0.113.53", "203.0.113.54"}}
}

// GetSiteFilter implements driver.SiteFilterer.
func (r *Router) GetSiteFilter(_ context.Context) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapSiteFilter); err != nil {
		return nil, err
	}
	return slices.Clone(r.sites), nil
}

// SetSiteFilter implements driver.SiteFilterer.
func (r *Router) SetSiteFilter(_ context.Context, domains []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapSiteFilter); err != nil {
		return err
	}
	limit, _ := r.capLocked(driver.CapSiteFilter).Limits["max_entries"].(int)
	if limit > 0 && len(domains) > limit {
		return driver.ErrListFull
	}
	out := make([]string, len(domains))
	for i, d := range domains {
		out[i] = strings.ToLower(d)
	}
	r.sites = out
	return nil
}

// GetDNS implements driver.DNSConfigurer.
func (r *Router) GetDNS(_ context.Context) (driver.DNSConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapDNS); err != nil {
		return driver.DNSConfig{}, err
	}
	return driver.DNSConfig{Mode: r.dns.Mode, Servers: slices.Clone(r.dns.Servers)}, nil
}

// SetDNS implements driver.DNSConfigurer. Like most routers it takes one or
// two IPv4 servers in manual mode.
func (r *Router) SetDNS(_ context.Context, c driver.DNSConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapDNS); err != nil {
		return err
	}
	switch c.Mode {
	case driver.DNSAuto:
		r.dns = ispDNS()
		return nil
	case driver.DNSManual:
	default:
		return fmt.Errorf("fake: unknown DNS mode %q", c.Mode)
	}
	if len(c.Servers) == 0 || len(c.Servers) > 2 {
		return fmt.Errorf("fake: need 1 or 2 DNS servers, got %d", len(c.Servers))
	}
	for _, s := range c.Servers {
		if a, err := netip.ParseAddr(s); err != nil || !a.Is4() {
			return fmt.Errorf("fake: %q is not an IPv4 address", s)
		}
	}
	r.dns = driver.DNSConfig{Mode: driver.DNSManual, Servers: slices.Clone(c.Servers)}
	return nil
}
