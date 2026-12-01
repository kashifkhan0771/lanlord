package scripts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/driver/drivertest"
	"github.com/kashifkhan0771/lanlord/driver/luadriver"
)

// zteFixture is where a real redacted capture of an F1611A goes. Until one is
// recorded, the session test skips.
const zteFixture = "../../testdata/fixtures/zte/f1611a/V1.0.11P2N10/session.har"

// recorder sits in front of the replay server and keeps every form the
// driver posts, since the replay matches requests without their bodies.
type recorder struct {
	mu    sync.Mutex
	posts map[string]string // raw body, by _tag
}

func (rec *recorder) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			rec.mu.Lock()
			rec.posts[r.URL.Query().Get("_tag")] = string(body)
			rec.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

// loadZTE loads zte.lua with extra appended, so tests can reach the
// file's local functions.
func loadZTE(t *testing.T, extra string) *luadriver.Router {
	t.Helper()
	src, err := files.ReadFile("zte.lua")
	if err != nil {
		t.Fatal(err)
	}
	r, err := luadriver.Load("zte.lua", string(src)+"\n"+extra, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestZTESession(t *testing.T) {
	if _, err := os.Stat(zteFixture); errors.Is(err, os.ErrNotExist) {
		t.Skip("no ZTE capture yet: record the router to run this test")
	}
	replay := drivertest.Replay(t, zteFixture)
	target, _ := url.Parse(replay.URL)
	rec := &recorder{posts: map[string]string{}}
	srv := httptest.NewServer(rec.wrap(httputil.NewSingleHostReverseProxy(target)))
	t.Cleanup(srv.Close)

	r := loadZTE(t, "")
	r.SetClock(func() time.Time { return time.UnixMilli(1796057889426) })
	r.SetHost(srv.Listener.Addr().String())
	ctx := context.Background()

	if err := r.Login(ctx, driver.Credentials{Username: "user", Password: "s3cret"}); err != nil {
		t.Fatal(err)
	}
	// The login token in the capture is 10592528. The fields go in the
	// order the login page posts them.
	sum := sha256.Sum256([]byte("s3cret10592528"))
	if got, want := rec.posts["login_entry"], "action=login&Password="+hex.EncodeToString(sum[:])+"&Username=user&_sessionTOKEN=sessTok1"; got != want {
		t.Errorf("login form =\n%s\nwant\n%s", got, want)
	}

	info, err := r.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (driver.RouterInfo{Vendor: "ZTE", Model: "F1611A", Hardware: "V1.0.10", Firmware: "V1.0.11P2N10"}); info != want {
		t.Errorf("Info = %+v, want %+v", info, want)
	}

	devs, err := r.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantDevs := []driver.Device{
		{MAC: "02:00:00:fe:00:01", IP: "192.168.1.6", Hostname: "laptop-1", Conn: driver.Conn24GHz},
		{MAC: "02:00:00:fe:00:02", IP: "192.168.1.5", Hostname: "phone-2", Conn: driver.Conn5GHz},
		{MAC: "02:00:00:fe:00:03", IP: "192.168.1.4", Hostname: "phone-1", Conn: driver.Conn5GHz},
		{MAC: "02:00:00:fe:00:04", IP: "192.168.1.7", Hostname: "laptop-2", Conn: driver.Conn24GHz},
		{MAC: "02:00:00:fe:00:05", IP: "192.168.1.8", Hostname: "nas", Conn: driver.ConnWired},
	}
	if !slices.Equal(devs, wantDevs) {
		t.Errorf("ListDevices =\n%+v\nwant\n%+v", devs, wantDevs)
	}

	caps, err := r.Probe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if caps[driver.CapDevices].Status != driver.Supported {
		t.Errorf("Probe devices = %+v", caps[driver.CapDevices])
	}

	if err := r.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	// The main page sets the token twice; the browser keeps the last.
	if got, want := rec.posts["logout_entry"], "IF_LogOff=1&_sessionTOKEN=lanlordTestToken00000000"; got != want {
		t.Errorf("logout form = %q, want %q", got, want)
	}
	if _, err := r.Info(ctx); !errors.Is(err, driver.ErrNotLoggedIn) {
		t.Errorf("Info after logout = %v, want ErrNotLoggedIn", err)
	}
}

func TestZTEDetect(t *testing.T) {
	r := loadZTE(t, "")
	// Collected from an F1611A with `lanlord detect --json`.
	zte := driver.Fingerprint{Web: driver.WebInfo{
		Title:      "F1611A",
		Assets:     []string{"common_lib.js", "crypto-js.min.js", "jquery.min.js", "jsencrypt.min.js", "login.css"},
		FormFields: []string{"Frm_Password", "Frm_Username", "LoginId", "_sessionTOKEN", "confirmCancel", "confirmOK", "confirmStop"},
	}}
	if s := r.Detect(zte); s < 0.85 {
		t.Errorf("Detect(F1611A) = %v, want a strong match", s)
	}
	other := driver.Fingerprint{Web: driver.WebInfo{Title: "Login", FormFields: []string{"username", "password"}}}
	if s := r.Detect(other); s != 0 {
		t.Errorf("Detect(other router) = %v, want 0", s)
	}
}

func TestZTERouterError(t *testing.T) {
	r := loadZTE(t, `function test_objects(b) return objects(b, "x") end`)
	body := `<ajax_response_xml_root><IF_ERRORSTR>SessionTimeout</IF_ERRORSTR></ajax_response_xml_root>`
	if err := r.Call(context.Background(), "test_objects", nil, body); err == nil {
		t.Error("want an error for a non-SUCC IF_ERRORSTR")
	}
}

func TestZTEEmptyTokenDoesNotCount(t *testing.T) {
	r := loadZTE(t, `function test_take(p) return take_token(p) end`)
	var ok bool
	if err := r.Call(context.Background(), "test_take", &ok, `var _sessionTmpToken = "";`); err != nil || ok {
		t.Errorf("take_token(empty) = %v, %v, want false", ok, err)
	}
}
