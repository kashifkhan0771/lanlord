package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/core"
	"github.com/kashifkhan0771/lanlord/internal/diagnostics"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/secrets"
	"github.com/kashifkhan0771/lanlord/internal/speedtest"
	"github.com/kashifkhan0771/lanlord/internal/store"
)

// client talks to the API like the web UI does.
type client struct {
	t    *testing.T
	h    http.Handler
	csrf string
	// The real Manager's database and password store, to check that the
	// demo never writes to them.
	db      *store.Store
	secrets *secrets.Memory
}

// testManager builds a Manager on a fake router with its own database.
func testManager(t *testing.T, preset string, sec secrets.Store) (*core.Manager, *store.Store, error) {
	t.Helper()
	r, err := fake.New(preset)
	if err != nil {
		return nil, nil, err
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	m := core.New(core.Options{
		DB:      db.DB,
		Drivers: []driver.Router{r},
		Locate: func(context.Context) (discovery.Router, error) {
			return discovery.Router{IP: "192.168.1.1", MAC: "02:fa:ce:00:00:01"}, nil
		},
		Fingerprint: func(context.Context) (driver.Fingerprint, error) {
			return driver.Fingerprint{Web: driver.WebInfo{Title: fake.PageTitle}}, nil
		},
		HostMAC:   func(string) (string, error) { return fake.HostMAC, nil },
		ARP:       func(context.Context) ([]discovery.ARPEntry, error) { return nil, nil },
		Secrets:   sec,
		Prober:    diagnostics.FakeProber{},
		SpeedTest: speedtest.Fake,
		BackupDir: t.TempDir(),
	})
	m.Start(context.Background())
	return m, db, nil
}

func newClient(t *testing.T, preset string) *client {
	t.Helper()
	sec := secrets.NewMemory()
	m, db, err := testManager(t, preset, sec)
	if err != nil {
		t.Fatal(err)
	}
	demo := func(p string) (*core.Manager, func(), error) {
		dm, _, err := testManager(t, p, secrets.NewMemory())
		return dm, func() {}, err
	}
	c := &client{t: t, db: db, secrets: sec,
		h: Handler(Config{Addr: "127.0.0.1:7171", Static: fstest.MapFS{}, Modes: NewModes(m, demo)})}
	var s struct{ CSRF string }
	c.call("GET", "/api/v1/session", nil, &s)
	c.csrf = s.CSRF
	return c
}

// call sends a request and returns the status. out, when not nil, gets the
// decoded JSON body.
func (c *client) call(method, path string, body, out any) int {
	c.t.Helper()
	var b strings.Builder
	if body != nil {
		_ = json.NewEncoder(&b).Encode(body)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(b.String()))
	req.Host = "127.0.0.1:7171"
	if c.csrf != "" {
		req.Header.Set(csrfHeader, c.csrf)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if out != nil {
		if err := json.NewDecoder(rec.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return rec.Code
}

type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (c *client) setup() {
	c.t.Helper()
	if code := c.call("POST", "/api/v1/setup", map[string]string{"username": fake.Username, "password": fake.Password}, nil); code != 200 {
		c.t.Fatalf("setup status %d", code)
	}
}

func TestCSRF(t *testing.T) {
	c := newClient(t, "full")
	good := c.csrf

	c.csrf = ""
	var e apiError
	if code := c.call("POST", "/api/v1/detect", nil, &e); code != 403 || e.Code != "csrf" {
		t.Errorf("no token: %d %+v", code, e)
	}
	c.csrf = "wrong"
	if code := c.call("POST", "/api/v1/detect", nil, nil); code != 403 {
		t.Errorf("wrong token: %d", code)
	}

	req := httptest.NewRequest("POST", "/api/v1/detect", nil)
	req.Host = "127.0.0.1:7171"
	req.Header.Set(csrfHeader, good)
	req.Header.Set("Origin", "http://evil.example.com")
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("foreign origin: %d", rec.Code)
	}

	c.csrf = good
	if code := c.call("POST", "/api/v1/detect", nil, nil); code != 200 {
		t.Errorf("good token: %d", code)
	}
}

func TestSetupFlow(t *testing.T) {
	c := newClient(t, "limited")
	var s core.Status
	c.call("GET", "/api/v1/status", nil, &s)
	if s.State != core.StateSetup {
		t.Fatalf("state = %s", s.State)
	}

	var e apiError
	code := c.call("POST", "/api/v1/setup", map[string]string{"username": fake.Username, "password": "nope"}, &e)
	if code != 409 || e.Code != "login_failed" {
		t.Errorf("bad password: %d %+v", code, e)
	}
	c.setup()
	c.call("GET", "/api/v1/status", nil, &s)
	if s.State != core.StateReady || s.Profile.Caps[driver.CapDNS].Status != driver.Unsupported {
		t.Errorf("status = %+v", s)
	}
}

func TestDevicesAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	mac := "a4:83:e7:11:22:33"

	var devs []core.Device
	if code := c.call("GET", "/api/v1/devices", nil, &devs); code != 200 || len(devs) == 0 {
		t.Fatalf("devices: %d, %d devices", code, len(devs))
	}
	if code := c.call("POST", "/api/v1/groups", map[string]string{"name": "Kids"}, nil); code != 204 {
		t.Errorf("add group: %d", code)
	}
	if code := c.call("PATCH", "/api/v1/devices/"+mac, map[string]string{"name": "Phone", "group": "Kids"}, nil); code != 204 {
		t.Errorf("rename: %d", code)
	}
	if code := c.call("POST", "/api/v1/devices/"+mac+"/block", map[string]int{"minutes": 30}, nil); code != 204 {
		t.Errorf("block: %d", code)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/devices/"+fake.HostMAC+"/block", map[string]int{"minutes": 0}, &e); code != 400 || e.Code != "self_block" {
		t.Errorf("self block: %d %+v", code, e)
	}

	c.call("GET", "/api/v1/devices", nil, &devs)
	for _, d := range devs {
		if d.MAC == mac && (d.Name != "Phone" || d.Group != "Kids" || !d.Blocked) {
			t.Errorf("device after changes = %+v", d)
		}
	}
	if code := c.call("DELETE", "/api/v1/devices/"+mac+"/block", nil, nil); code != 204 {
		t.Errorf("unblock: %d", code)
	}
}

func TestMACFilterAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()

	var e apiError
	allow := map[string]any{"mode": "allowlist", "entries": []string{fake.HostMAC}}
	if code := c.call("PUT", "/api/v1/macfilter", allow, &e); code != 409 || e.Code != "confirm_required" {
		t.Errorf("no confirm: %d %+v", code, e)
	}
	allow["confirm"] = true
	if code := c.call("PUT", "/api/v1/macfilter", allow, nil); code != 204 {
		t.Errorf("confirmed: %d", code)
	}
	var f driver.MACFilter
	c.call("GET", "/api/v1/macfilter", nil, &f)
	if f.Mode != driver.MACFilterAllowlist {
		t.Errorf("filter = %+v", f)
	}
}

func TestUnsupportedAPI(t *testing.T) {
	c := newClient(t, "minimal")
	c.setup()
	var e apiError
	if code := c.call("GET", "/api/v1/macfilter", nil, &e); code != 409 || e.Code != "not_supported" {
		t.Errorf("macfilter on minimal: %d %+v", code, e)
	}
}

func TestGuestAPI(t *testing.T) {
	c := newClient(t, "full")
	var s core.Status
	if code := c.call("POST", "/api/v1/guest", nil, &s); code != 200 || s.State != core.StateGuest {
		t.Fatalf("guest: %d %+v", code, s)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/devices/a4:83:e7:11:22:33/block", map[string]int{"minutes": 0}, &e); code != 403 || e.Code != "needs_admin" {
		t.Errorf("block as guest: %d %+v", code, e)
	}
	c.setup()
	c.call("GET", "/api/v1/status", nil, &s)
	if s.State != core.StateReady {
		t.Errorf("after unlock: %s", s.State)
	}
}

func TestSiteFilterAPI(t *testing.T) {
	c := newClient(t, "limited")
	c.setup()
	var v core.SiteFilterView
	if code := c.call("POST", "/api/v1/sitefilter", map[string]string{"domain": "https://www.tiktok.com/"}, &v); code != 200 || v.Used != 3 || v.Max != 12 {
		t.Fatalf("add: %d %+v", code, v)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/sitefilter", map[string]string{"domain": "not a site"}, &e); code != 400 || e.Code != "invalid" {
		t.Errorf("bad domain: %d %+v", code, e)
	}
	if code := c.call("DELETE", "/api/v1/sitefilter/tiktok.com", nil, &v); code != 200 || v.Used != 0 {
		t.Errorf("remove: %d %+v", code, v)
	}
}

func TestDNSAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	var st core.CategoryState
	if code := c.call("PUT", "/api/v1/dns", map[string]string{"preset": "adult"}, &st); code != 200 || st.Preset != "adult" {
		t.Fatalf("set: %d %+v", code, st)
	}
	var v struct{ Outcome string }
	if code := c.call("POST", "/api/v1/dns/verify", nil, &v); code != 200 || v.Outcome != "unverified" {
		t.Errorf("verify in fake mode: %d %+v", code, v)
	}
	if code := c.call("PUT", "/api/v1/dns", map[string]string{"preset": "off"}, &st); code != 200 || st.Router.Mode != driver.DNSAuto {
		t.Errorf("off: %d %+v", code, st)
	}

	locked := newClient(t, "limited")
	locked.setup()
	var e apiError
	if code := locked.call("GET", "/api/v1/dns", nil, &e); code != 409 || e.Code != "not_supported" {
		t.Errorf("locked DNS: %d %+v", code, e)
	}
}

type statusBody struct {
	core.Status
	Demo string `json:"demo"`
}

func TestDemoModeIsIsolated(t *testing.T) {
	c := newClient(t, "full")
	var s statusBody
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "demo", "preset": "limited"}, &s); code != 200 || s.Demo != "limited" {
		t.Fatalf("start demo: %d %+v", code, s)
	}
	c.setup() // logs in to the demo router
	c.call("GET", "/api/v1/status", nil, &s)
	if s.State != core.StateReady || s.Demo != "limited" {
		t.Fatalf("demo status = %+v", s)
	}
	if _, err := c.secrets.Get("router:02:fa:ce:00:00:01"); err == nil {
		t.Error("demo password was saved in the real password store")
	}
	var n int
	_ = c.db.DB.QueryRow(`SELECT COUNT(*) FROM routers`).Scan(&n)
	if n != 0 {
		t.Error("demo router was saved in the real database")
	}

	var back statusBody
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "real"}, &back); code != 200 || back.Demo != "" || back.State != core.StateSetup {
		t.Errorf("back to real: %d %+v", code, back)
	}

	var e apiError
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "demo", "preset": "nope"}, &e); code != 400 {
		t.Errorf("unknown preset: %d %+v", code, e)
	}
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "party"}, &e); code != 400 {
		t.Errorf("unknown mode: %d", code)
	}
}

func TestDemoNotAvailable(t *testing.T) {
	m, _, _ := testManager(t, "full", secrets.NewMemory())
	c := &client{t: t, h: Handler(Config{Addr: "127.0.0.1:7171", Static: fstest.MapFS{}, Modes: NewModes(m, nil)})}
	var s struct{ CSRF string }
	c.call("GET", "/api/v1/session", nil, &s)
	c.csrf = s.CSRF
	if code := c.call("POST", "/api/v1/mode", map[string]string{"mode": "demo", "preset": "full"}, nil); code != 409 {
		t.Errorf("no factory: %d", code)
	}
}

func TestForgetAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	var s statusBody
	if code := c.call("POST", "/api/v1/forget", nil, &s); code != 200 || s.State != core.StateGuest {
		t.Errorf("forget: %d %+v", code, s)
	}
	if _, err := c.secrets.Get("router:02:fa:ce:00:00:01"); err == nil {
		t.Error("password still saved after forget")
	}
}

func TestNetworkAPI(t *testing.T) {
	c := newClient(t, "full")
	var rep struct {
		Healthy bool
		Steps   []struct{ ID string }
	}
	if code := c.call("POST", "/api/v1/diagnostics", nil, &rep); code != 200 || !rep.Healthy || len(rep.Steps) != 5 {
		t.Errorf("diagnostics: %d %+v", code, rep)
	}
	var st core.SpeedState
	if code := c.call("POST", "/api/v1/speedtest", map[string]bool{"accept": true}, &st); code != 202 || !st.Running {
		t.Errorf("start speed test: %d %+v", code, st)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/speedtest", map[string]bool{}, &e); code != 409 || e.Code != "busy" {
		t.Errorf("second start: %d %+v", code, e)
	}
	if code := c.call("PUT", "/api/v1/settings/pinger", map[string]int{"seconds": 45}, &e); code != 400 {
		t.Errorf("bad interval: %d", code)
	}
	var h core.Health
	if code := c.call("GET", "/api/v1/uptime", nil, &h); code != 200 || len(h.Hours) != 24 {
		t.Errorf("uptime: %d %+v", code, h)
	}
}

func TestBackupsAndSnapshotsAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	var b core.Backup
	if code := c.call("POST", "/api/v1/backups", map[string]string{"note": "first"}, &b); code != 200 || b.ID == 0 {
		t.Fatalf("backup: %d %+v", code, b)
	}
	var e apiError
	if code := c.call("POST", fmt.Sprintf("/api/v1/backups/%d/restore", b.ID), map[string]bool{}, &e); code != 409 || e.Code != "confirm_required" {
		t.Errorf("restore without confirm: %d %+v", code, e)
	}
	if code := c.call("POST", fmt.Sprintf("/api/v1/backups/%d/restore", b.ID), map[string]bool{"confirm": true}, nil); code != 204 {
		t.Errorf("restore: %d", code)
	}

	req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/backups/%d/download", b.ID), nil)
	req.Host = "127.0.0.1:7171"
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "FAKECFG1") || !strings.Contains(rec.Header().Get("Content-Disposition"), b.File) {
		t.Errorf("download: %d %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}

	var saved map[string]int
	if code := c.call("POST", "/api/v1/snapshots", nil, &saved); code != 200 || saved["saved"] != 6 {
		t.Errorf("save snapshot: %d %v", code, saved)
	}
	var list []struct{ ID int64 }
	c.call("GET", "/api/v1/snapshots", nil, &list)
	if len(list) == 0 {
		t.Fatal("no snapshots listed")
	}
	if code := c.call("GET", fmt.Sprintf("/api/v1/snapshots/%d/diff", list[0].ID), nil, nil); code != 200 {
		t.Errorf("diff: %d", code)
	}
	if code := c.call("POST", fmt.Sprintf("/api/v1/snapshots/%d/rollback", list[0].ID), nil, nil); code != 204 {
		t.Errorf("rollback: %d", code)
	}
	if code := c.call("GET", "/api/v1/snapshots/abc/diff", nil, &e); code != 400 {
		t.Errorf("bad id: %d", code)
	}
}
