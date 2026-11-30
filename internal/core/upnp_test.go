package core

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/upnp"
)

func TestUPnPNeedsDiscovery(t *testing.T) {
	m := newEnv(t, "full").manager()
	ctx := context.Background()
	if _, err := m.UPnP(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("no reader: %v", err)
	}
	m.opts.UPnP = upnp.Fake
	if _, err := m.UPnP(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("no SSDP location: %v, want ErrUnsupported", err)
	}
}

func TestUPnPNamesDevicesAndFeedsSecurity(t *testing.T) {
	e := newEnv(t, "minimal")
	m := e.manager()
	ctx := context.Background()
	m.opts.Fingerprint = func(context.Context) (driver.Fingerprint, error) {
		return driver.Fingerprint{GatewayIP: "192.168.1.1", SSDP: driver.SSDPInfo{Location: "http://192.168.1.1:5000/d.xml"}}, nil
	}
	var gotGW, gotLoc string
	m.opts.UPnP = func(_ context.Context, gw, loc string) (upnp.Info, error) {
		gotGW, gotLoc = gw, loc
		return upnp.Fake(ctx, gw, loc)
	}
	m.mu.Lock()
	m.fp = nil // take the fingerprint above
	m.mu.Unlock()
	if _, err := e.db.DB.Exec(`INSERT INTO devices (router_key, mac, name, ip, hostname, conn, first_seen, last_seen) VALUES (?, 'aa:bb:cc:00:00:01', 'Living room Xbox', '192.168.1.17', '', '', '2026-11-30T00:00:00Z', '2026-11-30T00:00:00Z')`, m.routerKey()); err != nil {
		t.Fatal(err)
	}

	u, err := m.UPnP(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if gotGW != "192.168.1.1" || gotLoc != "http://192.168.1.1:5000/d.xml" {
		t.Errorf("reader called with %q %q", gotGW, gotLoc)
	}
	if len(u.Ports) != 2 || u.Ports[0].Device != "Living room Xbox" || u.Ports[1].Device != "" || u.Connection != "Connected" {
		t.Errorf("upnp = %+v", u)
	}

	if err := m.Setup(ctx, goodCreds); err != nil {
		t.Fatal(err)
	}
	rep, err := m.SecurityCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c := checkByID(t, rep, "upnp")
	if c.Status != CheckWarn || !strings.Contains(c.Detail, "3074/UDP to Living room Xbox (192.168.1.17)") {
		t.Errorf("upnp check = %+v", c)
	}
}
