// Package core ties drivers, storage and rules together. The HTTP server and
// background loops only talk to the router through a Manager.
package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/detect"
	"github.com/kashifkhan0771/lanlord/internal/diagnostics"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/recorder"
	"github.com/kashifkhan0771/lanlord/internal/secrets"
	"github.com/kashifkhan0771/lanlord/internal/speedtest"
	"github.com/kashifkhan0771/lanlord/internal/upnp"
	"github.com/kashifkhan0771/lanlord/internal/wifiscan"
)

// State is where the Manager is in connecting to the router.
type State string

// Manager states.
const (
	StateStarting    State = "starting"
	StateNoGateway   State = "no_gateway"   // could not find a gateway
	StateGeneric     State = "generic"      // no driver matched, ARP only
	StateSetup       State = "setup_needed" // driver matched, need the password
	StateLoginFailed State = "login_failed" // saved password stopped working
	StateGuest       State = "guest"        // driver matched, user has no admin password
	StateReady       State = "ready"
)

// Errors returned to the API.
var (
	ErrNotReady    = errors.New("the router is not connected yet")
	ErrLoginFailed = errors.New("router login failed, enter the password again")
	ErrNeedsAdmin  = errors.New("this needs the router admin password, unlock to use it")
	ErrUnsupported = driver.ErrUnsupported
	ErrNotFound    = errors.New("not found")
	ErrInvalid     = errors.New("invalid input")
)

// Options are the Manager's dependencies. Tests swap them for fakes.
type Options struct {
	DB *sql.DB
	// Drivers are the candidates for detection.
	Drivers []driver.Router
	// Locate finds the router cheaply, without full fingerprinting. Its Key
	// files the router's data, so one network's data never shows on another.
	Locate func(ctx context.Context) (discovery.Router, error)
	// Fingerprint collects every clue about the router (slow, a few seconds).
	Fingerprint func(ctx context.Context) (driver.Fingerprint, error)
	// HostMAC returns this computer's MAC on the gateway's subnet.
	HostMAC func(gatewayIP string) (string, error)
	// ARP reads the OS ARP table, used for devices in generic mode.
	ARP func(ctx context.Context) ([]discovery.ARPEntry, error)
	// DNSLookup checks that the Category Blocker works. Nil skips the check,
	// which is what fake mode does since a fake router cannot change real DNS.
	DNSLookup filter.Lookup
	// Secrets stores the router password. Nil means the OS keychain.
	Secrets secrets.Store
	// Prober runs connection checks and the background pinger. Nil turns
	// both off.
	Prober diagnostics.Prober
	// SpeedTest runs a speed test. Nil means not available.
	SpeedTest speedtest.Func
	// SpeedTestPublic is true when results are published (M-Lab), so the
	// user must agree once before the first test.
	SpeedTestPublic bool
	// WiFiScan lists nearby Wi-Fi networks from this computer. Nil means
	// not available.
	WiFiScan func(ctx context.Context) (wifiscan.Result, error)
	// UPnP reads router information over UPnP IGD from the description at
	// location. Nil turns it off.
	UPnP func(ctx context.Context, gatewayIP, location string) (upnp.Info, error)
	// CaptureDir holds cleaned router recordings. Empty turns the
	// recorder off.
	CaptureDir string
	// BackupDir holds router config backup files.
	BackupDir string
	Now       func() time.Time
}

// Status is what the UI needs to know about the connection.
type Status struct {
	State      State           `json:"state"`
	Error      string          `json:"error,omitempty"`
	GatewayIP  string          `json:"gateway_ip,omitempty"`
	GatewayMAC string          `json:"gateway_mac,omitempty"`
	HostMAC    string          `json:"host_mac,omitempty"`
	DriverID   string          `json:"driver_id,omitempty"`
	Profile    *driver.Profile `json:"profile,omitempty"`
}

// Manager owns the connection to the router.
type Manager struct {
	opts Options

	// session serializes router sessions. Many routers allow only one admin
	// login at a time, so we never run two.
	session sync.Mutex

	mu          sync.Mutex // guards everything below
	state       State
	err         string
	key         string // routers table key
	gatewayIP   string
	gatewayMAC  string
	hostMAC     string
	certHash    string
	fp          *driver.Fingerprint // last fingerprint, nil until one is taken
	rec         *recorder.Session   // the running recording, if any
	lastCapture *Capture
	router      driver.Router
	profile     *driver.Profile
	vendor      func(mac string) string
	live        map[string]driver.Device // last device list, by MAC
	refreshed   time.Time
	speed       SpeedState
}

// New returns a Manager. Call Start before using it.
func New(opts Options) *Manager {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Secrets == nil {
		opts.Secrets = secrets.Keychain{}
	}
	return &Manager{opts: opts, state: StateStarting}
}

// SetVendorLookup sets the MAC vendor lookup, which may load after start.
func (m *Manager) SetVendorLookup(f func(mac string) string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.vendor = f
}

// Status returns the current connection status.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Status{
		State:      m.state,
		Error:      m.err,
		GatewayIP:  m.gatewayIP,
		GatewayMAC: m.gatewayMAC,
		HostMAC:    m.hostMAC,
		Profile:    m.profile,
	}
	if m.profile != nil {
		s.DriverID = m.profile.DriverID
	}
	return s
}

// Start finds the router. A router we set up before is reused without
// fingerprinting, and its saved password is tried once to refresh the
// profile. Anything else goes through full detection.
//
// It is also called again when the network changes, so it forgets
// everything it held about the previous router first.
func (m *Manager) Start(ctx context.Context) {
	r, err := m.opts.Locate(ctx)
	if err != nil {
		m.setState(StateNoGateway, err)
		return
	}
	host, _ := m.opts.HostMAC(r.IP)

	m.mu.Lock()
	m.router, m.profile, m.fp, m.certHash = nil, nil, nil, ""
	m.live, m.refreshed, m.lastCapture = nil, time.Time{}, nil
	m.speed.Last, m.speed.Error = nil, ""
	m.gatewayIP, m.gatewayMAC, m.hostMAC = r.IP, r.MAC, host
	m.key = r.Key()
	m.mu.Unlock()

	if err := m.adoptKey(ctx, "ip:"+r.IP, r); err != nil {
		slog.Warn("could not move the saved router to its new id", "err", err)
	}
	if m.startSaved(ctx) {
		return
	}
	m.Detect(ctx)
}

// startSaved uses the saved profile for this router, if there is one.
func (m *Manager) startSaved(ctx context.Context) bool {
	saved, ok, err := m.loadRouter(ctx)
	if err != nil || !ok {
		return false
	}
	r := m.findDriver(saved.DriverID)
	if r == nil {
		return false // driver was removed, detect again
	}
	m.mu.Lock()
	r.SetHost(m.gatewayIP)
	m.router, m.profile = r, &saved
	m.mu.Unlock()

	creds, err := m.loadCreds()
	if err != nil {
		// Saved without a password: the user chose guest mode before.
		m.setState(StateGuest, nil)
		return true
	}
	// One login to catch firmware updates that change the capabilities.
	// On failure identify has already set the state.
	if err := m.identify(ctx, creds); err == nil {
		_ = m.saveRouter(ctx)
	}
	return true
}

// Detect fingerprints the router and picks a driver, forgetting any current
// connection. It never logs in.
func (m *Manager) Detect(ctx context.Context) {
	fp, err := m.opts.Fingerprint(ctx)
	if err != nil {
		m.setState(StateNoGateway, err)
		return
	}
	best, score := detect.Best(fp, m.opts.Drivers)

	m.mu.Lock()
	m.fp = &fp
	m.certHash = fp.Web.TLSCertHash
	m.router = best
	if best == nil {
		p := genericProfile()
		m.profile = &p
		m.state, m.err = StateGeneric, ""
	} else {
		best.SetHost(m.gatewayIP)
		meta := best.Meta()
		m.profile = &driver.Profile{
			DriverID:   meta.ID,
			Confidence: score,
			// Best guess until login reads the real info.
			Info: driver.RouterInfo{Vendor: meta.Vendor, Model: fp.SSDP.ModelName},
		}
		m.state, m.err = StateSetup, ""
	}
	m.mu.Unlock()
}

// Fingerprint returns the clues about the router, for reports. A router
// that was set up before skips fingerprinting at start, so the first call
// collects them then. It never logs in.
func (m *Manager) Fingerprint(ctx context.Context) (driver.Fingerprint, error) {
	m.mu.Lock()
	fp := m.fp
	m.mu.Unlock()
	if fp != nil {
		return *fp, nil
	}
	if m.opts.Fingerprint == nil {
		return driver.Fingerprint{}, ErrNotReady
	}
	got, err := m.opts.Fingerprint(ctx)
	if err != nil {
		return driver.Fingerprint{}, err
	}
	m.mu.Lock()
	m.fp = &got
	m.mu.Unlock()
	return got, nil
}

// Guest continues without the admin password. Lanlord shows what it can
// read without logging in and saves the router, so the next start goes
// straight to guest mode. Setup unlocks the rest later.
func (m *Manager) Guest(ctx context.Context) error {
	m.mu.Lock()
	r := m.router
	if r == nil || m.profile == nil {
		m.mu.Unlock()
		return ErrNotReady
	}
	p := guestProfile(r.Meta(), m.profile)
	m.profile = &p
	m.state, m.err = StateGuest, ""
	m.mu.Unlock()
	return m.saveRouter(ctx)
}

// Setup logs in with creds, once. On success the password goes to the OS
// keychain and the profile to the database.
func (m *Manager) Setup(ctx context.Context, creds driver.Credentials) error {
	m.mu.Lock()
	r := m.router
	m.mu.Unlock()
	if r == nil {
		return ErrNotReady
	}
	if err := m.identify(ctx, creds); err != nil {
		return err
	}
	if err := m.saveCreds(creds); err != nil {
		return fmt.Errorf("save password to keychain: %w", err)
	}
	return m.saveRouter(ctx)
}

// identify logs in once and refreshes the profile.
func (m *Manager) identify(ctx context.Context, creds driver.Credentials) error {
	m.session.Lock()
	defer m.session.Unlock()

	m.mu.Lock()
	r := m.router
	score := 1.0
	if m.profile != nil && m.profile.Confidence > 0 {
		score = m.profile.Confidence
	}
	m.mu.Unlock()

	p, err := detect.Identify(ctx, r, score, creds)
	if errors.Is(err, detect.ErrLogin) {
		m.setState(StateLoginFailed, err)
		return ErrLoginFailed
	}
	if err != nil {
		m.setState(StateLoginFailed, err)
		return err
	}
	m.mu.Lock()
	m.profile = &p
	m.state, m.err = StateReady, ""
	m.mu.Unlock()
	return nil
}

// withRouter logs in, runs fn and logs out. If the login fails, the state
// becomes StateLoginFailed and every later call fails fast until the user
// enters the password again. There is no automatic retry, because repeated
// bad logins lock many routers.
func (m *Manager) withRouter(ctx context.Context, fn func(r driver.Router) error) error {
	m.session.Lock()
	defer m.session.Unlock()

	m.mu.Lock()
	state, r := m.state, m.router
	m.mu.Unlock()
	switch state {
	case StateReady:
	case StateLoginFailed:
		return ErrLoginFailed
	case StateGuest:
		return ErrNeedsAdmin
	default:
		return ErrNotReady
	}

	creds, err := m.loadCreds()
	if err != nil {
		m.setState(StateSetup, err)
		return ErrNotReady
	}
	if err := r.Login(ctx, creds); err != nil {
		m.setState(StateLoginFailed, err)
		return ErrLoginFailed
	}
	defer func() { _ = r.Logout(ctx) }()
	return fn(r)
}

// can reports whether the profile says capability id works.
func (m *Manager) can(id driver.CapID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profile == nil {
		return false
	}
	switch m.profile.Caps[id].Status {
	case driver.Supported, driver.Partial:
		return true
	}
	return false
}

// limit returns an int limit of capability id, or 0 when there is none.
func (m *Manager) limit(id driver.CapID, key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profile == nil {
		return 0
	}
	switch v := m.profile.Caps[id].Limits[key].(type) {
	case int:
		return v
	case float64: // limits read back from the saved JSON profile
		return int(v)
	}
	return 0
}

func (m *Manager) setState(s State, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = s
	m.err = ""
	if err != nil {
		m.err = err.Error()
	}
}

func (m *Manager) findDriver(id string) driver.Router {
	for _, d := range m.opts.Drivers {
		if d.Meta().ID == id {
			return d
		}
	}
	return nil
}

func (m *Manager) now() time.Time { return m.opts.Now().UTC() }

// guestProfile shows what the driver could do once unlocked, but lists
// devices from the ARP table, the only thing readable without a login.
func guestProfile(meta driver.Meta, cur *driver.Profile) driver.Profile {
	caps := make(map[driver.CapID]driver.Capability, len(driver.AllCaps))
	for _, id := range driver.AllCaps {
		c, ok := meta.Caps[id]
		if !ok || c.Status == driver.Unknown {
			c = driver.Capability{Status: driver.Unsupported, Note: "Lanlord cannot do this on your router yet."}
		}
		caps[id] = c
	}
	caps[driver.CapDevices] = driver.Capability{
		Status: driver.Partial,
		Note:   "Guest mode reads this computer's ARP table, so idle devices may be missing. Unlock for the router's own list.",
	}
	return driver.Profile{Info: cur.Info, DriverID: meta.ID, Confidence: cur.Confidence, Caps: caps}
}

func genericProfile() driver.Profile {
	caps := make(map[driver.CapID]driver.Capability, len(driver.AllCaps))
	for _, id := range driver.AllCaps {
		caps[id] = driver.Capability{Status: driver.Unsupported, Note: "Needs a driver for your router."}
	}
	caps[driver.CapDevices] = driver.Capability{
		Status: driver.Partial,
		Note:   "Read from this computer's ARP table, so idle devices may be missing.",
	}
	return driver.Profile{DriverID: "generic", Caps: caps}
}

// moveRouterKey moves the rows of every table with a router_key column,
// which names the router a row belongs to, from one key to another.
var moveRouterKey = []string{
	`UPDATE devices SET router_key = ? WHERE router_key = ?`,
	`UPDATE blocks SET router_key = ? WHERE router_key = ?`,
	`UPDATE alerts SET router_key = ? WHERE router_key = ?`,
	`UPDATE snapshots SET router_key = ? WHERE router_key = ?`,
	`UPDATE backups SET router_key = ? WHERE router_key = ?`,
	`UPDATE dns_original SET router_key = ? WHERE router_key = ?`,
	`UPDATE speedtests SET router_key = ? WHERE router_key = ?`,
	`UPDATE pings SET router_key = ? WHERE router_key = ?`,
	`UPDATE outages SET router_key = ? WHERE router_key = ?`,
}

// adoptKey moves a router saved under old, an id from before routers were
// told apart by their login page, to the current key: its profile, its
// data and its keychain password. It does nothing when the current key is
// already saved, nothing is saved under old, or the saved router used a
// different driver than this login page matches, since then old was some
// other router at the same address and its password must not be tried here.
func (m *Manager) adoptKey(ctx context.Context, old string, r discovery.Router) error {
	key := m.routerKey()
	if key == old {
		return nil
	}
	var savedDriver string
	err := m.opts.DB.QueryRowContext(ctx, `SELECT driver_id FROM routers WHERE key = ?`, old).Scan(&savedDriver)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	best, _ := detect.Best(driver.Fingerprint{GatewayIP: r.IP, Web: r.Web}, m.opts.Drivers)
	if best == nil || best.Meta().ID != savedDriver {
		return nil
	}
	tx, err := m.opts.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM routers WHERE key = ?`, key).Scan(&n); err != nil || n > 0 {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE routers SET key = ? WHERE key = ?`, key, old)
	if err != nil {
		return err
	}
	if moved, _ := res.RowsAffected(); moved == 0 {
		return nil
	}
	for _, q := range moveRouterKey {
		if _, err := tx.ExecContext(ctx, q, key, old); err != nil {
			return err
		}
	}
	if secret, err := m.opts.Secrets.Get("router:" + old); err == nil {
		if err := m.opts.Secrets.Set("router:"+key, secret); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = m.opts.Secrets.Delete("router:" + old)
	return nil
}

// routerKey returns the key of the router this computer is connected to.
func (m *Manager) routerKey() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.key
}

// Credentials are stored in the keychain under the router key.
func (m *Manager) credAccount() string {
	return "router:" + m.routerKey()
}

func (m *Manager) loadCreds() (driver.Credentials, error) {
	var c driver.Credentials
	s, err := m.opts.Secrets.Get(m.credAccount())
	if err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(s), &c)
	return c, err
}

func (m *Manager) saveCreds(c driver.Credentials) error {
	b, err := json.Marshal(c) //nolint:gosec // goes only to the OS keychain
	if err != nil {
		return err
	}
	return m.opts.Secrets.Set(m.credAccount(), string(b))
}

// Forget deletes the saved router password and drops to guest mode. The
// router stays saved, so the next start opens in guest mode.
func (m *Manager) Forget(ctx context.Context) error {
	m.mu.Lock()
	r := m.router
	m.mu.Unlock()
	if r == nil {
		return ErrNotReady
	}
	if err := m.opts.Secrets.Delete(m.credAccount()); err != nil {
		return err
	}
	return m.Guest(ctx)
}

func (m *Manager) loadRouter(ctx context.Context) (driver.Profile, bool, error) {
	m.mu.Lock()
	key := m.key
	m.mu.Unlock()

	var p driver.Profile
	var data string
	err := m.opts.DB.QueryRowContext(ctx, `SELECT profile_json FROM routers WHERE key = ?`, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		return p, false, err
	}
	return p, true, nil
}

func (m *Manager) saveRouter(ctx context.Context) error {
	m.mu.Lock()
	key, cert, p := m.key, m.certHash, m.profile
	m.mu.Unlock()
	if p == nil {
		return ErrNotReady
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = m.opts.DB.ExecContext(ctx, `
		INSERT INTO routers (key, driver_id, profile_json, cert_hash, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET driver_id = excluded.driver_id, profile_json = excluded.profile_json,
			cert_hash = CASE WHEN excluded.cert_hash != '' THEN excluded.cert_hash ELSE routers.cert_hash END,
			updated_at = excluded.updated_at`,
		key, p.DriverID, string(data), cert, m.now().Format(time.RFC3339))
	return err
}
