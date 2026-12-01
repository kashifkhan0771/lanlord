package luadriver

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// header is the smallest valid driver; tests append functions to it.
const header = `
meta = { id = "test", vendor = "Acme", models = {{ name = "A-1", status = "experimental" }},
         caps = { devices = { status = "supported" } } }
detect = {
  { title = "Acme Router", score = 0.7 },
  { form_fields = {"user", "pass"}, assets = {"acme.js"}, score = 0.2 },
  { mac_vendor = "acme", score = 0.5 },
}
function login(user, pass) if pass ~= "right" then fail("bad_login") end end
function logout() end
function info() return { vendor = "Acme", model = "A-1", firmware = "1.0" } end
function list_devices() return {} end
`

func load(t *testing.T, src string) *Router {
	t.Helper()
	r, err := Load("test.lua", header+src, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLoadChecks(t *testing.T) {
	for name, src := range map[string]string{
		"syntax error":     header + "function (",
		"no meta":          strings.Replace(header, "meta =", "nometa =", 1),
		"bad id":           strings.Replace(header, `id = "test"`, `id = "Test Router"`, 1),
		"bad status":       strings.Replace(header, `"experimental"`, `"great"`, 1),
		"unknown cap":      strings.Replace(header, "devices =", "teleport =", 1),
		"typo in meta":     strings.Replace(header, "vendor =", "vendr =", 1),
		"missing cap func": strings.Replace(header, "function list_devices", "function other", 1),
		"missing login":    strings.Replace(header, "function login", "function other", 1),
		"no detect":        strings.Replace(header, "detect =", "nodetect =", 1),
		"empty rule":       strings.Replace(header, `{ mac_vendor = "acme", score = 0.5 }`, `{ score = 0.5 }`, 1),
		"bad score":        strings.Replace(header, "score = 0.5", "score = 2", 1),
		"bad scheme":       header + `scheme = "ftp"`,
		"endless top":      header + "while true do end",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load("test.lua", src, nil); err == nil {
				t.Error("want a load error")
			}
		})
	}
}

func TestSandbox(t *testing.T) {
	for _, expr := range []string{
		`os.execute("true")`, `io.open("/etc/passwd")`, `require("os")`, `dofile("/etc/passwd")`,
		`loadstring("return 1")()`, `load(function() end)`, `debug.getinfo(1)`, `string.rep("x", 1e9)`,
	} {
		t.Run(expr, func(t *testing.T) {
			r := load(t, "function try() "+expr+" end")
			if err := r.Call(context.Background(), "try", nil); err == nil {
				t.Errorf("%s ran", expr)
			}
		})
	}
}

func TestEndlessCallIsStopped(t *testing.T) {
	r := load(t, "function spin() while true do end end")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := r.Call(ctx, "spin", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want a deadline error", err)
	}
}

func TestErrors(t *testing.T) {
	r := load(t, `
function full() fail("list_full", "only 16 entries") end
function plain() error("boom") end
function badcode() fail("nope") end`)
	ctx := context.Background()
	if err := r.Login(ctx, driver.Credentials{Password: "wrong"}); !errors.Is(err, driver.ErrBadLogin) {
		t.Errorf("Login = %v, want ErrBadLogin", err)
	}
	if err := r.Call(ctx, "full", nil); !errors.Is(err, driver.ErrListFull) || !strings.Contains(err.Error(), "only 16") {
		t.Errorf("full = %v", err)
	}
	if err := r.Call(ctx, "plain", nil); err == nil || !strings.Contains(err.Error(), "test.lua:") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("plain = %v, want the file, line and message", err)
	}
	if err := r.Call(ctx, "badcode", nil); err == nil || errors.Is(err, driver.ErrUnsupported) {
		t.Errorf("badcode = %v", err)
	}
	// A capability the script does not define.
	if _, err := r.GetWiFi(ctx); !errors.Is(err, driver.ErrUnsupported) {
		t.Errorf("GetWiFi = %v, want ErrUnsupported", err)
	}
}

func TestDetect(t *testing.T) {
	r := load(t, "")
	for _, tt := range []struct {
		name string
		fp   driver.Fingerprint
		want float64
	}{
		{"title", driver.Fingerprint{Web: driver.WebInfo{Title: "Acme Router"}}, 0.7},
		{"title must be exact", driver.Fingerprint{Web: driver.WebInfo{Title: "Acme Router 2"}}, 0},
		{"fields need assets too", driver.Fingerprint{Web: driver.WebInfo{FormFields: []string{"user", "pass"}}}, 0},
		{"fields and assets", driver.Fingerprint{Web: driver.WebInfo{FormFields: []string{"pass", "x", "user"}, Assets: []string{"acme.js"}}}, 0.2},
		{"all, capped", driver.Fingerprint{MACVendor: "ACME Corp", Web: driver.WebInfo{Title: "Acme Router"}}, 1},
	} {
		if got := r.Detect(tt.fp); got != tt.want {
			t.Errorf("%s: Detect = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestResultsAreChecked(t *testing.T) {
	for name, fn := range map[string]string{
		"bad mac":     `return {{ mac = "nope" }}`,
		"bad ip":      `return {{ mac = "aa:bb:cc:dd:ee:ff", ip = "999.1.1.1" }}`,
		"bad conn":    `return {{ mac = "aa:bb:cc:dd:ee:ff", conn = "carrier-pigeon" }}`,
		"typo":        `return {{ mac = "aa:bb:cc:dd:ee:ff", hostnme = "x" }}`,
		"not a list":  `return "devices"`,
		"has a func":  `return {{ mac = "aa:bb:cc:dd:ee:ff", hostname = print }}`,
		"mixed table": `return { { mac = "aa:bb:cc:dd:ee:ff" }, extra = 1 }`,
	} {
		t.Run(name, func(t *testing.T) {
			r := load(t, "function list_devices() "+fn+" end")
			if _, err := r.ListDevices(context.Background()); err == nil {
				t.Error("want an error")
			}
		})
	}

	r := load(t, `function list_devices() return {{ mac = "AA-BB-CC-DD-EE-FF", ip = "192.168.1.2", conn = "5ghz" }} end`)
	devs, err := r.ListDevices(context.Background())
	if err != nil || len(devs) != 1 || devs[0].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Errorf("ListDevices = %+v, %v, want the MAC in lower case with colons", devs, err)
	}
}

func TestRoundTrip(t *testing.T) {
	// A value goes into the script and comes back unchanged.
	r := load(t, `
function echo(v) return v end
function get_security() return config end`)
	ctx := context.Background()
	in := driver.WiFiNetwork{ID: "main", Band: "5ghz", SSID: "Home", Security: driver.SecurityWPA2, Channel: 36, Enabled: true}
	var out driver.WiFiNetwork
	if err := r.Call(ctx, "echo", &out, in); err != nil || out != in {
		t.Errorf("echo = %+v, %v", out, err)
	}
	var b []byte
	if err := r.Call(ctx, "echo", &b, []byte("\x00\xffbinary")); err != nil || string(b) != "\x00\xffbinary" {
		t.Errorf("bytes = %q, %v", b, err)
	}
}

func TestHTTPAndModules(t *testing.T) {
	var gotForm, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/login":
			b, _ := io.ReadAll(req.Body)
			gotForm, gotHeader = string(b), req.Header.Get("X-Test")
			_, _ = w.Write([]byte(`{"ok": true, "token": "abc"}`))
		case "/info.xml":
			_, _ = w.Write([]byte(`<root><model a="1">A-1</model><fw>1.2</fw></root>`))
		default:
			http.NotFound(w, req)
		}
	}))
	defer srv.Close()

	r := load(t, `
function try_login(pass)
  local res = json.decode(http.post("/login",
    {{"user", "admin"}, {"hash", crypto.sha256_hex(pass)}, {"b64", base64.encode("a b")}},
    { headers = { ["X-Test"] = http.base() } }))
  if not res.ok then fail("bad_login") end
  return res.token
end
function read_info()
  local root = xml.parse(http.get("/info.xml"))
  local out = {}
  for _, c in ipairs(root.children) do out[c.name] = c.text end
  out.attr = root.children[1].attrs.a
  return out
end
function missing() return http.get("/nope") end
function tokens()
  local all = re.find_all('t="1"; t="2";', 't="(\\d)"')
  return { all[#all][1], re.match("abc", "z") == nil, hex.encode("ab"), url.encode("a b&c"), crypto.md5_hex("") }
end`)
	r.SetHost(srv.Listener.Addr().String())
	ctx := context.Background()

	var token string
	if err := r.Call(ctx, "try_login", &token, "pw"); err != nil || token != "abc" {
		t.Fatalf("try_login = %q, %v", token, err)
	}
	if want := "user=admin&hash=30c952fab122c3f9759f02a6d95c3758b246b4fee239957b2d4fee46e26170c4&b64=YSBi"; gotForm != want {
		t.Errorf("form = %q, want %q (in the given order)", gotForm, want)
	}
	if gotHeader != srv.URL {
		t.Errorf("header = %q, want %q", gotHeader, srv.URL)
	}

	var info map[string]string
	if err := r.Call(ctx, "read_info", &info); err != nil || info["model"] != "A-1" || info["fw"] != "1.2" || info["attr"] != "1" {
		t.Errorf("read_info = %v, %v", info, err)
	}
	if err := r.Call(ctx, "missing", nil); err == nil || !strings.Contains(err.Error(), "status 404") {
		t.Errorf("missing = %v, want status 404", err)
	}
	var got []any
	if err := r.Call(ctx, "tokens", &got); err != nil {
		t.Fatal(err)
	}
	want := []any{"2", true, "6162", "a+b%26c", "d41d8cd98f00b204e9800998ecf8427e"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("tokens[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestHTTPStaysOnRouter(t *testing.T) {
	r := load(t, `
function abs() return http.get("http://example.com/") end
function at_load() return http.get("/") end`)
	if err := r.Call(context.Background(), "abs", nil); err == nil {
		t.Error("absolute URL allowed")
	}
	// No SetHost yet: there is no router to talk to.
	if err := r.Call(context.Background(), "at_load", nil); err == nil || !strings.Contains(err.Error(), "no router address") {
		t.Errorf("at_load = %v", err)
	}
	if _, err := Load("x.lua", header+`http.get("/")`, nil); err == nil {
		t.Error("http allowed at load time")
	}
}

func TestProbe(t *testing.T) {
	r := load(t, "")
	if caps, err := r.Probe(context.Background()); err != nil || len(caps) != 0 {
		t.Errorf("Probe without a probe function = %v, %v", caps, err)
	}
	r = load(t, `function probe() return { devices = { status = "partial", note = "x", limits = { max = 3 } } } end`)
	caps, err := r.Probe(context.Background())
	if err != nil || caps[driver.CapDevices].Status != driver.Partial || caps[driver.CapDevices].Limits["max"] != 3 {
		t.Errorf("Probe = %+v, %v", caps, err)
	}
	r = load(t, `function probe() return { devices = { status = "maybe" } } end`)
	if _, err := r.Probe(context.Background()); err == nil {
		t.Error("unknown status accepted")
	}
}

func TestRegisterGivesFreshState(t *testing.T) {
	Register("reg.lua", strings.Replace(header, `id = "test"`, `id = "luadriver-test"`, 1)+`
n = 0
function bump() n = n + 1; return n end`)
	var a, b *Router
	for _, d := range driver.All() {
		if d.Meta().ID == "luadriver-test" {
			if a == nil {
				a = d.(*Router)
			}
		}
	}
	for _, d := range driver.All() {
		if d.Meta().ID == "luadriver-test" {
			b = d.(*Router)
		}
	}
	if a == nil || b == nil {
		t.Fatal("driver not registered")
	}
	var n1, n2 int
	_ = a.Call(context.Background(), "bump", &n1)
	_ = b.Call(context.Background(), "bump", &n2)
	if n1 != 1 || n2 != 1 {
		t.Errorf("counters = %d, %d: instances share state", n1, n2)
	}
}
