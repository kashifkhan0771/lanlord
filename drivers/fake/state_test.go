package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

var (
	_ driver.DeviceLister  = (*Router)(nil)
	_ driver.DeviceBlocker = (*Router)(nil)
	_ driver.MACFilterer   = (*Router)(nil)
)

func loggedIn(t *testing.T, preset string) *Router {
	t.Helper()
	r, err := New(preset)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Login(context.Background(), driver.Credentials{Username: Username, Password: Password}); err != nil {
		t.Fatal(err)
	}
	return r
}

func online(t *testing.T, r *Router, mac string) bool {
	t.Helper()
	devs, err := r.ListDevices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devs {
		if d.MAC == mac {
			return true
		}
	}
	return false
}

func TestBlockUnblock(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "full")
	mac := "a4:83:e7:11:22:33"

	if err := r.BlockMAC(ctx, mac); err != nil {
		t.Fatal(err)
	}
	if online(t, r, mac) {
		t.Error("blocked device still listed")
	}
	f, _ := r.GetMACFilter(ctx)
	if f.Mode != driver.MACFilterBlocklist || len(f.Entries) != 1 {
		t.Errorf("filter after block = %+v", f)
	}
	if err := r.UnblockMAC(ctx, mac); err != nil {
		t.Fatal(err)
	}
	if !online(t, r, mac) {
		t.Error("unblocked device not listed")
	}
}

func TestMACFilterLimitsAndModes(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "limited") // 16 entries, blocklist only

	if err := r.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterAllowlist}); err == nil {
		t.Error("allowlist accepted on a blocklist-only router")
	}
	many := make([]string, 17)
	for i := range many {
		many[i] = "00:00:00:00:00:00"
	}
	if err := r.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterBlocklist, Entries: many}); !errors.Is(err, driver.ErrListFull) {
		t.Errorf("17 entries: err = %v, want ErrListFull", err)
	}
	if err := r.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterBlocklist, Entries: many[:16]}); err != nil {
		t.Errorf("16 entries: %v", err)
	}
	if err := r.BlockMAC(ctx, "a4:83:e7:11:22:33"); !errors.Is(err, driver.ErrListFull) {
		t.Errorf("block on full list: err = %v, want ErrListFull", err)
	}
}

func TestAllowlistHidesOthers(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "full")
	if err := r.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterAllowlist, Entries: []string{HostMAC}}); err != nil {
		t.Fatal(err)
	}
	devs, _ := r.ListDevices(ctx)
	if len(devs) != 1 || devs[0].MAC != HostMAC {
		t.Errorf("devices under allowlist = %v", devs)
	}
}

func TestMinimalCannotBlock(t *testing.T) {
	ctx := context.Background()
	r := loggedIn(t, "minimal")
	if _, err := r.ListDevices(ctx); err != nil {
		t.Errorf("minimal should list devices: %v", err)
	}
	if err := r.BlockMAC(ctx, HostMAC); !errors.Is(err, driver.ErrUnsupported) {
		t.Errorf("BlockMAC err = %v, want ErrUnsupported", err)
	}
	if _, err := r.GetMACFilter(ctx); !errors.Is(err, driver.ErrUnsupported) {
		t.Errorf("GetMACFilter err = %v, want ErrUnsupported", err)
	}
}

func TestNeedsLogin(t *testing.T) {
	r, _ := New("full")
	if _, err := r.ListDevices(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("err = %v, want ErrNotLoggedIn", err)
	}
}
