package core

import (
	"context"
	"testing"

	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/secrets"
)

// Moving to another network while Lanlord runs must not show the first
// router's devices, blocks, alerts or snapshots, and moving back brings
// them back.
func TestNetworkChangeKeepsRoutersApart(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	if err := m.RefreshDevices(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Block(ctx, "a4:83:e7:11:22:33", 0); err != nil {
		t.Fatal(err)
	}
	devsA, _ := m.storedDevices(ctx)
	if len(devsA) == 0 {
		t.Fatal("no devices recorded on the first router")
	}

	m.checkNetwork(ctx) // same network: nothing changes
	if m.Status().State != StateReady {
		t.Fatalf("state after a check on the same network = %s", m.Status().State)
	}

	e.gwMAC = "02:fa:ce:00:00:02"
	m.checkNetwork(ctx)
	if m.Status().State != StateSetup {
		t.Errorf("state on a new router = %s, want setup_needed", m.Status().State)
	}
	if d, _ := m.storedDevices(ctx); len(d) != 0 {
		t.Errorf("new router shows %d devices of the old one", len(d))
	}
	if b, _ := m.blockRows(ctx); len(b) != 0 {
		t.Errorf("new router shows blocks of the old one: %+v", b)
	}
	if s, _ := m.Snapshots(ctx); len(s) != 0 {
		t.Errorf("new router shows %d snapshots of the old one", len(s))
	}
	if a, _ := m.Alerts(ctx); len(a) != 0 {
		t.Errorf("new router shows alerts of the old one: %+v", a)
	}

	e.gwMAC = gwMAC
	m.checkNetwork(ctx)
	if m.Status().State != StateReady {
		t.Fatalf("state back on the first router = %s, want ready from the saved password", m.Status().State)
	}
	if d, _ := m.storedDevices(ctx); len(d) != len(devsA) {
		t.Errorf("back on the first router: %d devices, want %d", len(d), len(devsA))
	}
	if b, _ := m.blockRows(ctx); len(b) != 1 {
		t.Errorf("back on the first router: blocks = %+v, want the one block", b)
	}
}

// A router saved under its IP alone moves, with its data and password, to
// the IP plus login page id once that can be read.
func TestAdoptIPOnlyKey(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	e.gwMAC = ""
	m := e.ready()
	if err := m.RefreshDevices(ctx); err != nil {
		t.Fatal(err)
	}
	if got := m.routerKey(); got != "ip:192.168.1.1" {
		t.Fatalf("key without MAC or page = %q", got)
	}

	e.pageID, e.pageTitle = "abc123def456", fake.PageTitle
	m = e.manager() // restart
	if got := m.routerKey(); got != "ip:192.168.1.1#abc123def456" {
		t.Fatalf("key = %q", got)
	}
	if m.Status().State != StateReady {
		t.Errorf("state = %s, want ready with the moved password", m.Status().State)
	}
	if d, _ := m.storedDevices(ctx); len(d) == 0 {
		t.Error("devices did not move to the new key")
	}
	if n := e.count(`SELECT COUNT(*) FROM routers WHERE key = 'ip:192.168.1.1'`); n != 0 {
		t.Error("old router row left behind")
	}
	if _, err := secrets.Get("router:ip:192.168.1.1"); err == nil {
		t.Error("old keychain entry left behind")
	}
}

// A router saved under its IP alone is not taken over by a different router
// at the same address: its password must not be tried there.
func TestAdoptIPOnlyKeyNeedsSameDriver(t *testing.T) {
	e := newEnv(t, "full")
	e.gwMAC = ""
	e.ready()
	logins := e.router.LoginAttempts()

	e.pageID, e.pageTitle = "0123456789ab", "Some other router"
	m := e.manager()
	if m.Status().State == StateReady || e.router.LoginAttempts() != logins {
		t.Errorf("state = %s after %d logins: the old password was tried on another router",
			m.Status().State, e.router.LoginAttempts()-logins)
	}
	if n := e.count(`SELECT COUNT(*) FROM routers WHERE key = 'ip:192.168.1.1'`); n != 1 {
		t.Error("the other router's saved entry was moved")
	}
	if _, err := secrets.Get("router:ip:192.168.1.1"); err != nil {
		t.Errorf("the other router's password was moved: %v", err)
	}
}
