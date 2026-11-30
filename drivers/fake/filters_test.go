package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

var (
	_ driver.SiteFilterer  = (*Router)(nil)
	_ driver.DNSConfigurer = (*Router)(nil)
)

func TestSiteFilterLimit(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "limited") // 12 entries
	list := make([]string, 13)
	for i := range list {
		list[i] = "example.com"
	}
	if err := r.SetSiteFilter(ctx, list); !errors.Is(err, driver.ErrListFull) {
		t.Errorf("13 entries: err = %v", err)
	}
	if err := r.SetSiteFilter(ctx, list[:12]); err != nil {
		t.Errorf("12 entries: %v", err)
	}
}

func TestDNS(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "full")
	c, _ := r.GetDNS(ctx)
	if c.Mode != driver.DNSAuto || len(c.Servers) != 2 {
		t.Fatalf("start DNS = %+v", c)
	}
	if err := r.SetDNS(ctx, driver.DNSConfig{Mode: driver.DNSManual, Servers: []string{"1.1.1.3", "1.0.0.3"}}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetDNS(ctx, driver.DNSConfig{Mode: driver.DNSManual, Servers: []string{"::1"}}); err == nil {
		t.Error("IPv6 server accepted")
	}
	if err := r.SetDNS(ctx, driver.DNSConfig{Mode: driver.DNSAuto}); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.GetDNS(ctx); c.Mode != driver.DNSAuto || c.Servers[0] != "203.0.113.53" {
		t.Errorf("back to auto = %+v", c)
	}

	locked := loggedIn(t, "limited")
	if _, err := locked.GetDNS(ctx); !errors.Is(err, driver.ErrUnsupported) {
		t.Errorf("limited DNS: err = %v, want ErrUnsupported", err)
	}
}

var _ driver.ConfigBackuper = (*Router)(nil)

func TestConfigRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "full")
	_ = r.SetSiteFilter(ctx, []string{"a.com"})
	data, err := r.ExportConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.SetSiteFilter(ctx, nil)
	if err := r.ImportConfig(ctx, data); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.GetSiteFilter(ctx); len(s) != 1 {
		t.Errorf("sites after import = %v", s)
	}
	if err := r.ImportConfig(ctx, []byte("junk")); err == nil {
		t.Error("junk config accepted")
	}
}
