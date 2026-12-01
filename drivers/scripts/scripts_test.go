package scripts

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/driver/drivertest"
	"github.com/kashifkhan0771/lanlord/driver/luadriver"
)

var update = flag.Bool("update", false, "rewrite the .expected.json files next to the captures")

// TestCaptures runs every driver against every capture of its routers, in
// testdata/fixtures/<id>/<model>/<firmware>/*.har, and compares what it reads
// with the .expected.json file next to the capture. It only calls reads, in
// the same order every time: login, info, probe, the read function of each
// capability the meta supports, logout.
//
// A new driver needs no Go test: add a capture, run
// `go test ./drivers/scripts -run TestCaptures -update`, check the
// .expected.json it writes, and commit both.
func TestCaptures(t *testing.T) {
	names, err := fs.Glob(files, "*.lua")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		src, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		r, err := luadriver.Load(name, string(src), nil)
		if err != nil {
			t.Fatal(err)
		}
		id := r.Meta().ID
		hars, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "fixtures", id, "*", "*", "*.har"))
		if len(hars) == 0 {
			t.Run(id, func(t *testing.T) {
				t.Skipf("%s: no capture in testdata/fixtures/%s/<model>/<firmware>/ yet", name, id)
			})
			continue
		}
		for _, har := range hars {
			t.Run(strings.TrimPrefix(har, filepath.Join("..", "..", "testdata", "fixtures")+string(filepath.Separator)), func(t *testing.T) {
				checkCapture(t, name, string(src), har)
			})
		}
	}
}

// reads maps each capability to the call that reads it.
var reads = []struct {
	cap  driver.CapID
	name string
	read func(context.Context, *luadriver.Router) (any, error)
}{
	{driver.CapDevices, "list_devices", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.ListDevices(ctx) }},
	{driver.CapMACFilter, "get_mac_filter", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.GetMACFilter(ctx) }},
	{driver.CapSiteFilter, "get_site_filter", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.GetSiteFilter(ctx) }},
	{driver.CapDNS, "get_dns", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.GetDNS(ctx) }},
	{driver.CapWiFi, "get_wifi", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.GetWiFi(ctx) }},
	{driver.CapSecurity, "get_security", func(ctx context.Context, r *luadriver.Router) (any, error) { return r.GetSecurity(ctx) }},
}

func checkCapture(t *testing.T, name, src, har string) {
	srv := drivertest.Replay(t, har)
	u, _ := url.Parse(srv.URL)
	r, err := luadriver.Load(name, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.SetHost(u.Host)
	ctx := context.Background()

	// The replay matches requests without their bodies, so any password works.
	if err := r.Login(ctx, driver.Credentials{Username: "admin", Password: "password"}); err != nil {
		t.Fatalf("login: %v", err)
	}
	got := map[string]any{}
	info, err := r.Info(ctx)
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	got["info"] = info
	probe, err := r.Probe(ctx)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	got["probe"] = probe
	caps := r.Meta().Caps
	for _, rd := range reads {
		if s := caps[rd.cap].Status; s != driver.Supported && s != driver.Partial {
			continue
		}
		v, err := rd.read(ctx, r)
		if err != nil {
			t.Fatalf("%s: %v", rd.name, err)
		}
		got[rd.name] = v
	}
	if err := r.Logout(ctx); err != nil {
		t.Fatalf("logout: %v", err)
	}

	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	path := strings.TrimSuffix(har, ".har") + ".expected.json"
	if *update {
		if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // test fixture, meant to be readable
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // path comes from the fixtures folder
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(data, want) {
		t.Errorf("%s differs from what the driver read now:\n%s\n(run with -update if the change is intended)", path, data)
	}
}
