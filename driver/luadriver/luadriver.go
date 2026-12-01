// Package luadriver runs router drivers written in Lua.
//
// A driver is one Lua file. It sets two tables, meta and detect, and
// defines functions such as login, info and list_devices. Router wraps the
// file so it works like any Go driver: it implements driver.Router and every
// optional capability interface. A capability function the file does not
// define returns driver.ErrUnsupported.
//
// Scripts run in a sandbox. They cannot read files, run programs or load
// other code, and can only reach the router through the http module, which
// uses driver.Client. See docs/writing-a-driver.md for the full API.
package luadriver

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/kashifkhan0771/lanlord/driver"
)

// loadTimeout bounds running a file's top level, which only sets tables
// and functions.
const loadTimeout = 5 * time.Second

// callTimeout bounds one call into the script, HTTP requests included.
const callTimeout = 2 * time.Minute

// required are the functions every driver defines.
var required = []string{"login", "logout", "info"}

// capFuncs lists the functions a driver must define when it declares a
// capability as supported or partial.
var capFuncs = map[driver.CapID][]string{
	driver.CapDevices:      {"list_devices"},
	driver.CapBlockDevice:  {"block_mac", "unblock_mac"},
	driver.CapMACFilter:    {"get_mac_filter", "set_mac_filter"},
	driver.CapSiteFilter:   {"get_site_filter", "set_site_filter"},
	driver.CapDNS:          {"get_dns", "set_dns"},
	driver.CapConfigBackup: {"export_config", "import_config"},
	driver.CapReboot:       {"reboot"},
	driver.CapWiFi:         {"get_wifi", "set_wifi"},
	driver.CapGuestWiFi:    {"get_wifi", "set_wifi"},
	driver.CapSecurity:     {"get_security", "set_security"},
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Router is one driver file loaded into its own Lua state.
type Router struct {
	name   string // file name, used in errors
	meta   driver.Meta
	rules  []rule
	scheme string // "http" or "https"

	mu     sync.Mutex // guards everything below; a Lua state is single threaded
	L      *lua.LState
	ctx    context.Context // the context of the call in progress
	host   string
	base   string // for example "http://192.168.1.1"
	client *driver.Client
	now    func() time.Time
}

// Register loads src and adds it to the driver registry under its meta.id.
// Every driver.All call gets a fresh Router with its own Lua state. A file
// that fails to load panics, like a duplicate driver id: both are mistakes
// in the build, not in the user's network.
func Register(name, src string) {
	r, err := Load(name, src, nil)
	if err != nil {
		panic(err)
	}
	driver.Register(r.meta.ID, func() driver.Router {
		r, err := Load(name, src, nil)
		if err != nil {
			panic(err) // loaded fine above, so this cannot happen
		}
		return r
	})
}

// Load runs src and checks what it defines. config is made available to the
// script as the global "config", for drivers such as the fake router whose
// behavior depends on how they were created. It may be nil.
func Load(name, src string, config any) (*Router, error) {
	r := &Router{name: name, scheme: "http", now: time.Now}
	r.L = newState(r)

	cfg, err := toLua(r.L, config)
	if err != nil {
		return nil, fmt.Errorf("%s: config: %w", name, err)
	}
	r.L.SetGlobal("config", cfg)

	ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
	defer cancel()
	r.L.SetContext(ctx)
	fn, err := r.L.Load(strings.NewReader(src), name)
	if err == nil {
		r.L.Push(fn)
		err = r.L.PCall(0, 0, nil)
	}
	r.L.RemoveContext()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, scriptError(err))
	}

	if err := r.readMeta(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return r, nil
}

// readMeta reads and checks the meta, detect and scheme globals and the
// functions the meta promises.
func (r *Router) readMeta() error {
	if err := fromLua(r.L.GetGlobal("meta"), &r.meta); err != nil {
		return fmt.Errorf("meta: %w", err)
	}
	if err := checkMeta(r.meta); err != nil {
		return fmt.Errorf("meta: %w", err)
	}
	if err := fromLua(r.L.GetGlobal("detect"), &r.rules); err != nil {
		return fmt.Errorf("detect: %w", err)
	}
	if err := checkRules(r.rules); err != nil {
		return fmt.Errorf("detect: %w", err)
	}
	switch s := r.L.GetGlobal("scheme"); s {
	case lua.LNil:
	case lua.LString("http"), lua.LString("https"):
		r.scheme = string(s.(lua.LString))
	default:
		return fmt.Errorf(`scheme must be "http" or "https", got %s`, s)
	}

	for _, fn := range required {
		if !r.defines(fn) {
			return fmt.Errorf("missing function %s", fn)
		}
	}
	for id, c := range r.meta.Caps {
		if c.Status != driver.Supported && c.Status != driver.Partial {
			continue
		}
		for _, fn := range capFuncs[id] {
			if !r.defines(fn) {
				return fmt.Errorf("meta says %s is %s, but function %s is missing", id, c.Status, fn)
			}
		}
	}
	return nil
}

func checkMeta(m driver.Meta) error {
	if !validID.MatchString(m.ID) {
		return fmt.Errorf("id %q must be lower case letters, digits and dashes", m.ID)
	}
	if m.Vendor == "" {
		return errors.New("vendor is empty")
	}
	if len(m.Models) == 0 {
		return errors.New("no models")
	}
	for _, md := range m.Models {
		if md.Name == "" {
			return errors.New("a model has no name")
		}
		switch md.Status {
		case driver.Verified, driver.CommunityTested, driver.Experimental, driver.DetectedOnly:
		default:
			return fmt.Errorf("model %s: unknown status %q", md.Name, md.Status)
		}
	}
	return checkCaps(m.Caps)
}

// checkCaps checks a meta or probe capability map. It also turns whole
// numbers in Limits into ints, as a Go driver would write them, since every
// Lua number arrives as a float64.
func checkCaps(caps map[driver.CapID]driver.Capability) error {
	for id, c := range caps {
		for k, v := range c.Limits {
			if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
				c.Limits[k] = int(f)
			}
		}
		if _, ok := capFuncs[id]; !ok && id != driver.CapBandwidth {
			return fmt.Errorf("unknown capability %q", id)
		}
		switch c.Status {
		case driver.Supported, driver.Partial, driver.Unsupported:
		default:
			return fmt.Errorf("capability %s: unknown status %q", id, c.Status)
		}
	}
	return nil
}

func (r *Router) defines(fn string) bool {
	return r.L.GetGlobal(fn).Type() == lua.LTFunction
}

// Call runs the script function fn with args and stores its result in out,
// which may be nil. Drivers use the typed methods; Call is for extra
// functions a script offers, such as the fake router's test hooks.
func (r *Router) Call(ctx context.Context, fn string, out any, args ...any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.callLocked(ctx, fn, out, args...)
}

func (r *Router) callLocked(ctx context.Context, fn string, out any, args ...any) error {
	f := r.L.GetGlobal(fn)
	if f.Type() != lua.LTFunction {
		return driver.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	largs := make([]lua.LValue, len(args))
	for i, a := range args {
		v, err := toLua(r.L, a)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", r.name, fn, err)
		}
		largs[i] = v
	}

	r.ctx = ctx
	r.L.SetContext(ctx)
	err := r.L.CallByParam(lua.P{Fn: f, NRet: 1, Protect: true}, largs...)
	r.L.RemoveContext()
	r.ctx = nil
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %s: %w", r.name, fn, ctx.Err())
		}
		return scriptError(err)
	}
	ret := r.L.Get(-1)
	r.L.Pop(1)
	if out == nil {
		return nil
	}
	if err := fromLua(ret, out); err != nil {
		return fmt.Errorf("%s: %s returned %w", r.name, fn, err)
	}
	return nil
}

// Meta implements driver.Router.
func (r *Router) Meta() driver.Meta {
	m := r.meta
	m.Caps = maps.Clone(r.meta.Caps)
	return m
}

// Detect implements driver.Router.
func (r *Router) Detect(fp driver.Fingerprint) float64 {
	return score(r.rules, fp)
}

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
	r.host, r.base = host, r.scheme+"://"+host
	r.client = driver.NewClient(hostname)
}

// SetClock replaces the clock behind time.now_ms, for tests that replay a
// capture with cache busters in its URLs.
func (r *Router) SetClock(now func() time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.now = now
}

// Login implements driver.Router.
func (r *Router) Login(ctx context.Context, creds driver.Credentials) error {
	return r.Call(ctx, "login", nil, creds.Username, creds.Password)
}

// Logout implements driver.Router.
func (r *Router) Logout(ctx context.Context) error {
	return r.Call(ctx, "logout", nil)
}

// Info implements driver.Router.
func (r *Router) Info(ctx context.Context) (driver.RouterInfo, error) {
	var info driver.RouterInfo
	err := r.Call(ctx, "info", &info)
	return info, err
}

// Probe implements driver.Router. A script without a probe function has
// nothing to add to its meta, so it returns an empty map.
func (r *Router) Probe(ctx context.Context) (map[driver.CapID]driver.Capability, error) {
	caps := map[driver.CapID]driver.Capability{}
	if !r.definesLocked("probe") {
		return caps, nil
	}
	if err := r.Call(ctx, "probe", &caps); err != nil {
		return nil, err
	}
	if caps == nil { // the script returned an empty table
		caps = map[driver.CapID]driver.Capability{}
	}
	if err := checkCaps(caps); err != nil {
		return nil, fmt.Errorf("%s: probe returned %w", r.name, err)
	}
	return caps, nil
}

func (r *Router) definesLocked(fn string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.defines(fn)
}
