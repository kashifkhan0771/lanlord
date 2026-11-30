package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/secrets"
	"github.com/kashifkhan0771/lanlord/internal/store"
)

const gwMAC = "02:fa:ce:00:00:01"

var goodCreds = driver.Credentials{Username: fake.Username, Password: fake.Password}

// env is one test network: a fake router, a database and a clock. Calling
// manager() again simulates a Lanlord restart on the same network.
type env struct {
	t         *testing.T
	router    *fake.Router
	db        *store.Store
	clock     time.Time
	gwMAC     string
	pageID    string // login page id, used when gwMAC is empty
	pageTitle string // title of the login page Locate reads with pageID
	// fingerprints counts full detections.
	fingerprints int
	arp          []discovery.ARPEntry
}

func newEnv(t *testing.T, preset string) *env {
	t.Helper()
	r, err := fake.New(preset)
	if err != nil {
		t.Fatal(err)
	}
	return newEnvWith(t, r)
}

func newEnvWith(t *testing.T, r *fake.Router) *env {
	t.Helper()
	keyring.MockInit()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &env{t: t, router: r, db: db, clock: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC), gwMAC: gwMAC}
}

func (e *env) manager() *Manager {
	m := New(Options{
		DB:      e.db.DB,
		Drivers: []driver.Router{e.router},
		Locate: func(context.Context) (discovery.Router, error) {
			return discovery.Router{IP: "192.168.1.1", MAC: e.gwMAC, PageID: e.pageID,
				Web: driver.WebInfo{Title: e.pageTitle}}, nil
		},
		Fingerprint: func(context.Context) (driver.Fingerprint, error) {
			e.fingerprints++
			return driver.Fingerprint{GatewayIP: "192.168.1.1", Web: driver.WebInfo{Title: fake.PageTitle}}, nil
		},
		HostMAC: func(string) (string, error) { return fake.HostMAC, nil },
		ARP:     func(context.Context) ([]discovery.ARPEntry, error) { return e.arp, nil },
		Now:     func() time.Time { return e.clock },
	})
	m.Start(context.Background())
	return m
}

// ready returns a Manager that is set up and logged in once.
func (e *env) ready() *Manager {
	e.t.Helper()
	m := e.manager()
	if err := m.Setup(context.Background(), goodCreds); err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) count(query string) int {
	e.t.Helper()
	var n int
	if err := e.db.DB.QueryRow(query).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func findDevice(t *testing.T, m *Manager, mac string) Device {
	t.Helper()
	devs, err := m.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devs {
		if d.MAC == mac {
			return d
		}
	}
	t.Fatalf("device %s not found", mac)
	return Device{}
}

func TestSetupOnceThenReuseSavedProfile(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "limited")
	m := e.manager()
	if s := m.Status().State; s != StateSetup {
		t.Fatalf("state = %s, want setup_needed", s)
	}

	err := m.Setup(ctx, driver.Credentials{Username: fake.Username, Password: "wrong"})
	if !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("bad password: err = %v", err)
	}
	if n := e.router.LoginAttempts(); n != 1 {
		t.Fatalf("login attempts = %d, want 1", n)
	}
	if err := m.Setup(ctx, goodCreds); err != nil {
		t.Fatal(err)
	}
	if s := m.Status(); s.State != StateReady || s.Profile.Info.Model != fake.Model {
		t.Fatalf("status = %+v", s)
	}
	if e.count(`SELECT COUNT(*) FROM routers`) != 1 {
		t.Fatal("profile not saved")
	}

	// Restart on the same router: no fingerprinting, one login.
	before, logins := e.fingerprints, e.router.LoginAttempts()
	m2 := e.manager()
	if m2.Status().State != StateReady {
		t.Fatalf("after restart state = %s, error = %s", m2.Status().State, m2.Status().Error)
	}
	if e.fingerprints != before {
		t.Error("restart on a known router ran full detection")
	}
	if got := e.router.LoginAttempts() - logins; got != 1 {
		t.Errorf("restart used %d logins, want 1", got)
	}
}

func TestNewGatewayRunsDetection(t *testing.T) {
	e := newEnv(t, "full")
	e.ready()
	before := e.fingerprints
	e.gwMAC = "02:fa:ce:00:00:02" // a different router
	m := e.manager()
	if e.fingerprints != before+1 {
		t.Error("new gateway did not run detection")
	}
	if m.Status().State != StateSetup {
		t.Errorf("state = %s, want setup_needed for an unknown router", m.Status().State)
	}
}

func TestFailedLoginStopsAllRouterCalls(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	// The router password changed behind our back.
	b, _ := json.Marshal(driver.Credentials{Username: fake.Username, Password: "old"}) //nolint:gosec // test keychain
	if err := secrets.Set("router:"+gwMAC, string(b)); err != nil {
		t.Fatal(err)
	}
	logins := e.router.LoginAttempts()
	if err := m.RefreshDevices(ctx); !errors.Is(err, ErrLoginFailed) {
		t.Fatalf("err = %v, want ErrLoginFailed", err)
	}
	if m.Status().State != StateLoginFailed {
		t.Fatalf("state = %s", m.Status().State)
	}

	// Nothing may try to log in again until the user does.
	_ = m.RefreshDevices(ctx)
	_ = m.Block(ctx, "a4:83:e7:11:22:33", 0)
	_ = m.ExpireBlocks(ctx)
	_, _ = m.MACFilter(ctx)
	if got := e.router.LoginAttempts() - logins; got != 1 {
		t.Fatalf("login attempts after failure = %d, want exactly 1", got)
	}

	if err := m.Setup(ctx, goodCreds); err != nil {
		t.Fatal(err)
	}
	if m.Status().State != StateReady {
		t.Error("re-entering the password did not recover")
	}
}

func TestNewDeviceAlert(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	if err := m.RefreshDevices(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT COUNT(*) FROM alerts`); n != 0 {
		t.Fatalf("first refresh made %d alerts, want 0", n)
	}
	e.router.Join(driver.Device{MAC: "00:11:22:33:44:55", Hostname: "stranger"})
	if err := m.RefreshDevices(ctx); err != nil {
		t.Fatal(err)
	}
	alerts, _ := m.Alerts(ctx)
	if len(alerts) != 1 || alerts[0].MAC != "00:11:22:33:44:55" {
		t.Fatalf("alerts = %+v", alerts)
	}
}

func TestDevicesLabels(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	m.SetVendorLookup(func(string) string { return "Acme" })

	host := findDevice(t, m, fake.HostMAC)
	if !host.ThisComputer || !host.Online || host.Vendor != "Acme" {
		t.Errorf("host device = %+v", host)
	}
	private := findDevice(t, m, "da:a1:19:44:55:66")
	if !private.Private || private.Vendor != "" {
		t.Errorf("random MAC device = %+v", private)
	}
}

func TestTimedBlockEndsAfterRestart(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	mac := "a4:83:e7:11:22:33"
	findDevice(t, m, mac) // the user blocks from the device list

	if err := m.Block(ctx, mac, 30*time.Minute); err != nil {
		t.Fatal(err)
	}
	d := findDevice(t, m, mac)
	if !d.Blocked || d.Online || d.BlockedUntil == nil {
		t.Fatalf("after block: %+v", d)
	}

	// Lanlord restarts, and the block time passes.
	e.clock = e.clock.Add(31 * time.Minute)
	m2 := e.manager()
	if err := m2.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	d = findDevice(t, m2, mac)
	if d.Blocked || !d.Online {
		t.Errorf("after expiry: %+v", d)
	}
}

func TestPermanentBlockDoesNotExpire(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	if err := m.Block(ctx, "a4:83:e7:11:22:33", 0); err != nil {
		t.Fatal(err)
	}
	e.clock = e.clock.Add(365 * 24 * time.Hour)
	_ = m.ExpireBlocks(ctx)
	if e.count(`SELECT COUNT(*) FROM blocks`) != 1 {
		t.Error("permanent block was removed")
	}
}

func TestCannotBlockThisComputer(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	if err := m.Block(context.Background(), fake.HostMAC, 0); !errors.Is(err, ErrSelfBlock) {
		t.Errorf("err = %v, want ErrSelfBlock", err)
	}
}

func TestAllowlistLockoutProtection(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	allow := func(entries []string, confirm bool) error {
		return m.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterAllowlist, Entries: entries}, confirm)
	}

	if err := allow([]string{"a4:83:e7:11:22:33"}, true); !errors.Is(err, ErrLockout) {
		t.Errorf("without this computer: err = %v, want ErrLockout", err)
	}
	if err := allow([]string{fake.HostMAC}, false); !errors.Is(err, ErrConfirm) {
		t.Errorf("without confirm: err = %v, want ErrConfirm", err)
	}
	if err := allow([]string{strings.ToUpper(fake.HostMAC)}, true); err != nil {
		t.Errorf("valid allowlist: %v", err)
	}
	// Already in allowlist mode, editing the list needs no confirm.
	if err := allow([]string{fake.HostMAC, "a4:83:e7:11:22:33"}, false); err != nil {
		t.Errorf("edit allowlist: %v", err)
	}
}

func TestSnapshotHoldsStateBeforeWrite(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	blocklist := driver.MACFilter{Mode: driver.MACFilterBlocklist, Entries: []string{"00:11:22:33:44:55"}}
	if err := m.SetMACFilter(ctx, blocklist, false); err != nil {
		t.Fatal(err)
	}
	if err := m.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterOff}, false); err != nil {
		t.Fatal(err)
	}

	rows, err := e.db.DB.Query(`SELECT cap, data FROM snapshots ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []driver.MACFilter
	for rows.Next() {
		var c, data string
		_ = rows.Scan(&c, &data)
		var f driver.MACFilter
		_ = json.Unmarshal([]byte(data), &f)
		got = append(got, f)
	}
	if len(got) != 2 || got[0].Mode != driver.MACFilterOff || got[1].Mode != driver.MACFilterBlocklist {
		t.Fatalf("snapshots = %+v, want [off, blocklist]", got)
	}

	if err := m.Block(ctx, "a4:83:e7:11:22:33", 0); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT COUNT(*) FROM snapshots WHERE cap = 'block_device'`); n != 1 {
		t.Errorf("block snapshots = %d, want 1", n)
	}
}

func TestUnsupportedFeatures(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "minimal")
	m := e.ready()
	logins := e.router.LoginAttempts()

	if err := m.Block(ctx, "a4:83:e7:11:22:33", 0); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Block err = %v", err)
	}
	if _, err := m.MACFilter(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("MACFilter err = %v", err)
	}
	if e.router.LoginAttempts() != logins {
		t.Error("unsupported calls should not log in at all")
	}
	if _, err := m.Devices(ctx); err != nil {
		t.Errorf("Devices on minimal: %v", err)
	}
}

func TestGenericMode(t *testing.T) {
	e := newEnv(t, "full")
	e.arp = []discovery.ARPEntry{
		{IP: "192.168.1.1", MAC: gwMAC},
		{IP: "192.168.1.50", MAC: "a4:83:e7:11:22:33"},
	}
	m := New(Options{
		DB:      e.db.DB,
		Drivers: nil, // nothing can match
		Locate: func(context.Context) (discovery.Router, error) {
			return discovery.Router{IP: "192.168.1.1", MAC: gwMAC}, nil
		},
		Fingerprint: func(context.Context) (driver.Fingerprint, error) { return driver.Fingerprint{}, nil },
		HostMAC:     func(string) (string, error) { return "", errors.New("none") },
		ARP:         func(context.Context) ([]discovery.ARPEntry, error) { return e.arp, nil },
		Now:         func() time.Time { return e.clock },
	})
	m.Start(context.Background())

	s := m.Status()
	if s.State != StateGeneric || s.Profile.Caps[driver.CapDevices].Status != driver.Partial {
		t.Fatalf("status = %+v", s)
	}
	devs, _ := m.Devices(context.Background())
	if len(devs) != 1 || devs[0].MAC != "a4:83:e7:11:22:33" {
		t.Errorf("devices = %+v, want only the non-gateway entry", devs)
	}
	if err := m.Block(context.Background(), "a4:83:e7:11:22:33", 0); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Block in generic mode: %v", err)
	}
}

func TestRenameAndGroups(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	mac := "a4:83:e7:11:22:33"
	_, _ = m.Devices(ctx)

	name, group := "Ali's phone", "Kids"
	if err := m.UpdateDevice(ctx, mac, DeviceUpdate{Group: &group}); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown group: err = %v", err)
	}
	if err := m.AddGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdateDevice(ctx, mac, DeviceUpdate{Name: &name, Group: &group}); err != nil {
		t.Fatal(err)
	}
	d := findDevice(t, m, mac)
	if d.Name != name || d.Group != group {
		t.Errorf("device = %+v", d)
	}
	if err := m.DeleteGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	if d := findDevice(t, m, mac); d.Group != "" {
		t.Errorf("group after delete = %q", d.Group)
	}
	if err := m.UpdateDevice(ctx, "00:00:00:00:00:99", DeviceUpdate{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown device: err = %v", err)
	}
}

func TestGuestMode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	e.arp = []discovery.ARPEntry{{IP: "192.168.1.50", MAC: "a4:83:e7:11:22:33"}}
	m := e.manager()

	if err := m.Guest(ctx); err != nil {
		t.Fatal(err)
	}
	s := m.Status()
	if s.State != StateGuest || s.Profile.DriverID != fake.ID {
		t.Fatalf("status = %+v", s)
	}
	// Shows what unlocking would give, but nothing logs in.
	if s.Profile.Caps[driver.CapBlockDevice].Status != driver.Supported {
		t.Errorf("guest profile should show block_device as available after unlock")
	}
	if err := m.Block(ctx, "a4:83:e7:11:22:33", 0); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("Block as guest: err = %v, want ErrNeedsAdmin", err)
	}
	if _, err := m.MACFilter(ctx); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("MACFilter as guest: err = %v, want ErrNeedsAdmin", err)
	}
	devs, _ := m.Devices(ctx)
	if len(devs) != 1 {
		t.Errorf("guest devices = %+v, want the ARP entry", devs)
	}
	if e.router.LoginAttempts() != 0 {
		t.Fatalf("guest mode logged in %d times", e.router.LoginAttempts())
	}

	// Restart: straight back to guest, no detection, no login.
	before := e.fingerprints
	m2 := e.manager()
	if m2.Status().State != StateGuest || e.fingerprints != before || e.router.LoginAttempts() != 0 {
		t.Fatalf("restart: state %s, fingerprints %d->%d, logins %d",
			m2.Status().State, before, e.fingerprints, e.router.LoginAttempts())
	}

	// Unlock.
	if err := m2.Setup(ctx, goodCreds); err != nil {
		t.Fatal(err)
	}
	if m2.Status().State != StateReady {
		t.Errorf("after unlock state = %s", m2.Status().State)
	}
}

func TestForgetDropsToGuest(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	if err := m.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	if m.Status().State != StateGuest {
		t.Fatalf("state = %s", m.Status().State)
	}
	logins := e.router.LoginAttempts()
	if m2 := e.manager(); m2.Status().State != StateGuest || e.router.LoginAttempts() != logins {
		t.Errorf("restart after forget: %s, logins +%d", m2.Status().State, e.router.LoginAttempts()-logins)
	}
}
