package zte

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
)

const fixture = "../../testdata/fixtures/zte/f1611a/V1.0.11P2N10/session.har"

// recorder sits in front of the replay server and keeps every form the
// driver posts, since the replay matches requests without their bodies.
type recorder struct {
	mu    sync.Mutex
	posts map[string]url.Values // by _tag
}

func (rec *recorder) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			form, _ := url.ParseQuery(string(body))
			rec.mu.Lock()
			rec.posts[r.URL.Query().Get("_tag")] = form
			rec.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

func newTestRouter(t *testing.T) (*Router, *recorder) {
	t.Helper()
	if _, err := os.Stat(fixture); errors.Is(err, os.ErrNotExist) {
		// The first capture leaked secrets and was deleted. Re-record the
		// router with the fixed redactor to bring this test back.
		t.Skip("no ZTE fixture yet: re-record the router to run this test")
	}
	replay := drivertest.Replay(t, fixture)
	target, _ := url.Parse(replay.URL)
	rec := &recorder{posts: map[string]url.Values{}}
	srv := httptest.NewServer(rec.wrap(httputil.NewSingleHostReverseProxy(target)))
	t.Cleanup(srv.Close)

	r := New()
	r.now = func() time.Time { return time.UnixMilli(1796057889426) }
	r.SetHost(srv.Listener.Addr().String())
	return r, rec
}

func TestSession(t *testing.T) {
	ctx := context.Background()
	r, rec := newTestRouter(t)

	if err := r.Login(ctx, driver.Credentials{Username: "user", Password: "s3cret"}); err != nil {
		t.Fatal(err)
	}
	login := rec.posts["login_entry"]
	// The login token in the capture is 10592528.
	sum := sha256.Sum256([]byte("s3cret10592528"))
	if got, want := login.Get("Password"), hex.EncodeToString(sum[:]); got != want {
		t.Errorf("posted password hash = %q, want %q", got, want)
	}
	if login.Get("Username") != "user" || login.Get("action") != "login" {
		t.Errorf("login form = %v", login)
	}

	info, err := r.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := driver.RouterInfo{Vendor: "ZTE", Model: "F1611A", Hardware: "V1.0.10", Firmware: "V1.0.11P2N10"}
	if info != want {
		t.Errorf("Info = %+v, want %+v", info, want)
	}

	devs, err := r.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantDevs := []driver.Device{
		// Fill in from the new fixture once it is recorded.
		{MAC: "02:00:00:fe:00:01", IP: "192.168.1.6", Hostname: "laptop-1", Conn: driver.Conn24GHz},
		{MAC: "02:00:00:fe:00:02", IP: "192.168.1.5", Hostname: "phone-2", Conn: driver.Conn5GHz},
		{MAC: "02:00:00:fe:00:03", IP: "192.168.1.4", Hostname: "phone-1", Conn: driver.Conn5GHz},
		{MAC: "02:00:00:fe:00:04", IP: "192.168.1.7", Hostname: "laptop-2", Conn: driver.Conn24GHz},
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
	logout := rec.posts["logout_entry"]
	if logout.Get("IF_LogOff") != "1" || logout.Get("_sessionTOKEN") != "lanlordTestToken00000000" {
		t.Errorf("logout form = %v", logout)
	}
	if _, err := r.Info(ctx); err != ErrNotLoggedIn {
		t.Errorf("Info after logout = %v, want ErrNotLoggedIn", err)
	}
}

func TestDetect(t *testing.T) {
	r := New()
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

func TestParseObjectsRouterError(t *testing.T) {
	body := []byte(`<ajax_response_xml_root><IF_ERRORSTR>SessionTimeout</IF_ERRORSTR></ajax_response_xml_root>`)
	if _, err := parseObjects(body); err == nil {
		t.Error("want an error for a non-SUCC IF_ERRORSTR")
	}
}

func TestOrderedForm(t *testing.T) {
	// The login page posts these fields in this order, url.Values would sort them.
	got := orderedForm("action", "login", "Password", "ab", "Username", "a b&c", "_sessionTOKEN", "t")
	if want := "action=login&Password=ab&Username=a+b%26c&_sessionTOKEN=t"; got != want {
		t.Errorf("orderedForm = %q, want %q", got, want)
	}
}

func TestTakeTokenKeepsLast(t *testing.T) {
	// The main page after login sets the token twice; the browser keeps the last.
	page := []byte(`var _sessionTmpToken = "\x61\x62"; ... _sessionTmpToken = "\x63\x64";`)
	r := New()
	if !r.takeToken(page) || r.token != "cd" {
		t.Errorf("token = %q, want the last assignment %q", r.token, "cd")
	}
	if New().takeToken([]byte(`var _sessionTmpToken = "";`)) {
		t.Error("an empty token must not count")
	}
}
