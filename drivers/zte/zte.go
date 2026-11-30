// Package zte drives ZTE home gateways with the "F" series web UI, such as
// the F1611A that PTCL ships in Pakistan.
//
// The web UI talks to the router through one endpoint, "/", routed by query
// parameters: "_type=loginData" for the session, "_type=menuView" for page
// HTML and "_type=menuData" for the data a page shows, as XML. The driver
// sends the same requests in the same order as the router's own pages, as
// recorded in testdata/fixtures/zte.
package zte

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ID is the driver id.
const ID = "zte"

// maxBody caps how much of one answer is read. The largest page the driver
// loads is about 100 KB.
const maxBody = 4 << 20

// ErrNotLoggedIn is returned when a method needs a login first.
var ErrNotLoggedIn = errors.New("zte: not logged in")

func init() { driver.Register(ID, func() driver.Router { return New() }) }

// Router is a ZTE F-series gateway.
type Router struct {
	mu     sync.Mutex
	host   string // as given to SetHost, for example "192.168.1.1"
	base   string // for example "http://192.168.1.1"
	client *driver.Client
	// token is the page's _sessionTmpToken, which the router wants back on
	// logout. Empty when not logged in.
	token string
	// now makes the "_" cache buster deterministic in tests.
	now func() time.Time
}

// New returns a driver that is not yet pointed at a router.
func New() *Router { return &Router{now: time.Now} }

// SetHost implements driver.Router.
func (r *Router) SetHost(host string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if host == r.host {
		return
	}
	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}
	r.host, r.base, r.token = host, "http://"+host, ""
	r.client = driver.NewClient(hostname)
}

// Meta implements driver.Router.
func (r *Router) Meta() driver.Meta {
	return driver.Meta{
		ID:     ID,
		Vendor: "ZTE",
		Models: []driver.Model{{
			Name:      "F1611A",
			Firmware:  []string{"V1.0.11P2N10"},
			ISPs:      []string{"PTCL"},
			Status:    driver.Experimental,
			LastCheck: "2026-11-30",
		}},
		Caps: map[driver.CapID]driver.Capability{
			driver.CapDevices: {Status: driver.Supported},
		},
	}
}

// Detect implements driver.Router. The login form field names and the
// script names are the strongest clues, since the page title is the model
// name and differs per model.
func (r *Router) Detect(fp driver.Fingerprint) float64 {
	score := 0.0
	fields := map[string]bool{}
	for _, f := range fp.Web.FormFields {
		fields[f] = true
	}
	if fields["Frm_Username"] && fields["Frm_Password"] && fields["_sessionTOKEN"] {
		score += 0.6
	}
	assets := map[string]bool{}
	for _, a := range fp.Web.Assets {
		assets[a] = true
	}
	if assets["common_lib.js"] {
		score += 0.2
	}
	if assets["jsencrypt.min.js"] && assets["crypto-js.min.js"] {
		score += 0.1
	}
	if strings.Contains(strings.ToLower(fp.MACVendor), "zte") {
		score += 0.1
	}
	return min(score, 1)
}

// loginEntry is the JSON the login endpoint answers with.
type loginEntry struct {
	SessToken        string `json:"sess_token"`
	LockingTime      int    `json:"lockingTime"`
	LoginErrMsg      string `json:"loginErrMsg"`
	PromptMsg        string `json:"promptMsg"`
	LoginNeedRefresh bool   `json:"login_need_refresh"`
}

// tmpToken finds the session token the main page sets after login, written
// as a JavaScript string of \x escapes.
var tmpToken = regexp.MustCompile(`_sessionTmpToken\s*=\s*"((?:\\x[0-9a-fA-F]{2})+)"`)

// Login implements driver.Router. It does what the login page does: load the
// page for the cookies, read the session and login tokens, and post the
// password as SHA-256(password + login token).
func (r *Router) Login(ctx context.Context, creds driver.Credentials) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client == nil {
		return errors.New("zte: no router address set")
	}
	r.token = ""

	if _, err := r.get(ctx, "/"); err != nil {
		return err
	}
	var entry loginEntry
	if err := r.getJSON(ctx, "/?_type=loginData&_tag=login_entry", &entry); err != nil {
		return err
	}
	if entry.LockingTime > 0 {
		return fmt.Errorf("zte: the router has locked the login for %d seconds after failed attempts", entry.LockingTime)
	}
	body, err := r.get(ctx, "/?_type=loginData&_tag=login_token&_="+r.buster())
	if err != nil {
		return err
	}
	loginToken, err := xmlRootText(body)
	if err != nil {
		return fmt.Errorf("zte: read login token: %w", err)
	}

	sum := sha256.Sum256([]byte(creds.Password + loginToken))
	// Same field order as the login page posts them.
	form := orderedForm(
		"action", "login",
		"Password", hex.EncodeToString(sum[:]),
		"Username", creds.Username,
		"_sessionTOKEN", entry.SessToken,
	)
	var res loginEntry
	if err := r.postJSON(ctx, "/?_type=loginData&_tag=login_entry", form, &res); err != nil {
		return err
	}
	if !res.LoginNeedRefresh {
		msg := strings.TrimSpace(res.LoginErrMsg + " " + res.PromptMsg)
		if msg == "" {
			msg = "wrong username or password"
		}
		return fmt.Errorf("zte: login refused: %s", msg)
	}

	// The page reloads after login and carries the token used from then on.
	page, err := r.get(ctx, "/")
	if err != nil {
		return err
	}
	if !r.takeToken(page) {
		return errors.New("zte: logged in, but the page has no session token")
	}
	return nil
}

// view loads a page's HTML the way the menu does. Every page the router
// serves carries a new session token that replaces the last one, and the
// router only accepts the newest on logout.
func (r *Router) view(ctx context.Context, tag string) error {
	page, err := r.get(ctx, "/?_type=menuView&_tag="+tag+"&Menu3Location=0&_="+r.buster())
	if err != nil {
		return err
	}
	r.takeToken(page)
	return nil
}

// takeToken keeps the session token a page sets, if it sets one. A page
// can assign it more than once (the main page sets an initial value in its
// head and the real one further down), and the browser ends up with the
// last, so that is the one kept.
func (r *Router) takeToken(page []byte) bool {
	all := tmpToken.FindAllSubmatch(page, -1)
	if len(all) == 0 {
		return false
	}
	r.token = unescapeHex(string(all[len(all)-1][1]))
	return true
}

// Logout implements driver.Router.
func (r *Router) Logout(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token == "" {
		return nil
	}
	form := orderedForm("IF_LogOff", "1", "_sessionTOKEN", r.token)
	r.token = ""
	var res map[string]any
	if err := r.postJSON(ctx, "/?_type=loginData&_tag=logout_entry", form, &res); err != nil {
		return err
	}
	if res["need_refresh"] != true {
		// The page says "This page has expired" here: the token was stale.
		b, _ := json.Marshal(res)
		return fmt.Errorf("zte: the router did not confirm the logout (it answered %s)", b)
	}
	return nil
}

// Info implements driver.Router. It reads Management & Diagnosis > Status.
func (r *Router) Info(ctx context.Context) (driver.RouterInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token == "" {
		return driver.RouterInfo{}, ErrNotLoggedIn
	}
	if err := r.view(ctx, "statusMgr"); err != nil {
		return driver.RouterInfo{}, err
	}
	objs, err := r.menuData(ctx, "devmgr_statusmgr_lua.lua", "")
	if err != nil {
		return driver.RouterInfo{}, err
	}
	dev := first(objs["OBJ_DEVINFO_ID"])
	if dev["ModelName"] == "" {
		return driver.RouterInfo{}, errors.New("zte: the status page has no model name")
	}
	vendor := dev["ManuFacturer"]
	if vendor == "" {
		vendor = "ZTE"
	}
	return driver.RouterInfo{
		Vendor:   vendor,
		Model:    dev["ModelName"],
		Hardware: dev["HardwareVer"],
		Firmware: dev["SoftwareVer"],
	}, nil
}

// Probe implements driver.Router. Only the device list has been recorded so
// far, so it is the only capability checked.
func (r *Router) Probe(ctx context.Context) (map[driver.CapID]driver.Capability, error) {
	if _, err := r.ListDevices(ctx); err != nil {
		return map[driver.CapID]driver.Capability{
			driver.CapDevices: {Status: driver.Unsupported, Note: err.Error()},
		}, nil
	}
	return map[driver.CapID]driver.Capability{
		driver.CapDevices: {Status: driver.Supported},
	}, nil
}

// menuData loads one data request and checks the router's error fields.
// extra is added to the query before the cache buster, as the pages do.
func (r *Router) menuData(ctx context.Context, tag, extra string) (objects, error) {
	body, err := r.get(ctx, "/?_type=menuData&_tag="+tag+extra+"&_="+r.buster())
	if err != nil {
		return nil, err
	}
	objs, err := parseObjects(body)
	if err != nil {
		return nil, fmt.Errorf("zte: read %s: %w", tag, err)
	}
	return objs, nil
}

// buster is jQuery's "_" cache buster: the time in milliseconds.
func (r *Router) buster() string {
	return strconv.FormatInt(r.now().UnixMilli(), 10)
}

func (r *Router) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+path, nil)
	if err != nil {
		return nil, err
	}
	return r.do(req)
}

func (r *Router) getJSON(ctx context.Context, path string, v any) error {
	body, err := r.get(ctx, path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("zte: unexpected answer from %s: %w", path, err)
	}
	return nil
}

// orderedForm encodes name, value pairs in the given order. url.Values
// sorts by name, but the router's pages post their fields in a fixed order
// and an embedded web server may depend on it.
func orderedForm(pairs ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(pairs[i]) + "=" + url.QueryEscape(pairs[i+1]))
	}
	return b.String()
}

func (r *Router) postJSON(ctx context.Context, path, form string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+path, strings.NewReader(form))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	body, err := r.do(req)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("zte: unexpected answer from %s: %w", path, err)
	}
	return nil
}

// do sends req with the headers the router's pages send.
func (r *Router) do(req *http.Request) ([]byte, error) {
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", r.base+"/")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("zte: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("zte: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("zte: %s %s: status %d", req.Method, req.URL.RequestURI(), resp.StatusCode)
	}
	return body, nil
}

// unescapeHex turns `\x61\x62` into "ab". The regexp guarantees the shape.
func unescapeHex(s string) string {
	b := make([]byte, 0, len(s)/4)
	for i := 0; i+4 <= len(s); i += 4 {
		v, _ := strconv.ParseUint(s[i+2:i+4], 16, 8)
		b = append(b, byte(v))
	}
	return string(b)
}
