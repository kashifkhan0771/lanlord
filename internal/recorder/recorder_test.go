package recorder

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/har"
)

// testRouter acts like a fussy router web UI: absolute links to its own
// address, a login that sets a Domain/Secure cookie and redirects to its own
// IP, a page that checks the cookie and the Referer, and HSTS.
func testRouter(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		_, _ = io.WriteString(w, `<a href="`+srv.URL+`/devices.asp">Devices</a><script>var u="//`+srv.Listener.Addr().String()+`/x";</script>`)
	})
	mux.HandleFunc("POST /login.cgi", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("UserName") != "admin" || r.Form.Get("PassWord") != "s3cret-pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		host, _, _ := strings.Cut(srv.Listener.Addr().String(), ":")
		w.Header().Add("Set-Cookie", "SID=sess-token-123; Domain="+host+"; Path=/; Secure; SameSite=None; HttpOnly")
		http.Redirect(w, r, srv.URL+"/index.asp", http.StatusFound)
	})
	mux.HandleFunc("GET /index.asp", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("SID")
		if err != nil || c.Value != "sess-token-123" {
			http.Error(w, "no session", http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(r.Referer(), srv.URL) {
			http.Error(w, "bad referer "+r.Referer(), http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `devices: <script>new USERDevice("aa:bb:cc:dd:ee:ff","phone")</script>`)
	})
	mux.HandleFunc("GET /cfg.bin", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte{0, 1, 2, 3, 's', 'e', 'c', 'r', 'e', 't'})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// browser is an HTTP client that behaves like a browser on the proxy page:
// it keeps cookies for the proxy, follows redirects, and sends a Referer.
func browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func TestRecordThroughProxy(t *testing.T) {
	router := testRouter(t)
	s, err := Start(router.URL)
	if err != nil {
		t.Fatal(err)
	}
	b := browser()
	get := func(path string, referer string) (http.Header, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", s.URL()+strings.TrimPrefix(path, "/"), nil)
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := b.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp.Header, string(body)
	}

	s.SetStep("login")
	hdr, page := get("/", "")
	if hdr.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must not reach the browser, it would lock 127.0.0.1 to HTTPS")
	}
	proxyHost := strings.TrimSuffix(strings.TrimPrefix(s.URL(), "http://"), "/")
	if strings.Contains(page, router.Listener.Addr().String()) || !strings.Contains(page, "http://"+proxyHost+"/devices.asp") || !strings.Contains(page, `"//`+proxyHost+`/x"`) {
		t.Errorf("links not rewritten: %s", page)
	}

	form := url.Values{"UserName": {"admin"}, "PassWord": {"s3cret-pass"}}
	req, _ := http.NewRequest("POST", s.URL()+"login.cgi", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", s.URL())
	b.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		r.Header.Set("Referer", s.URL()) // browsers send the page as Referer
		return nil
	}
	resp, err := b.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "USERDevice") {
		t.Fatalf("login through proxy: %d %s (redirect, cookie or referer not passed)", resp.StatusCode, body)
	}

	s.SetStep("backup")
	get("/cfg.bin", s.URL())

	step, counts, _ := s.State()
	if step != "backup" || counts["login"] != 3 || counts["backup"] != 1 {
		t.Errorf("state = %s %v", step, counts)
	}

	dir := t.TempDir()
	path, clean, err := s.Finish(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // a file this test wrote
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, leak := range []string{"s3cret-pass", "sess-token-123", "dd:ee:ff", "secret"} {
		if strings.Contains(out, leak) {
			t.Errorf("saved capture contains %q", leak)
		}
	}
	if !strings.Contains(out, `"comment": "step: login"`) || !strings.Contains(out, har.BinaryRemoved) {
		t.Errorf("capture lacks step tags or binary note:\n%s", out)
	}
	if len(clean.Log.Entries) != 4 || clean.Log.Creator.Name != "lanlord recorder" {
		t.Errorf("entries = %d, creator %q", len(clean.Log.Entries), clean.Log.Creator.Name)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode())
	}
	if resp, err := http.Get(s.URL()); err == nil {
		_ = resp.Body.Close()
		t.Error("proxy still answers after Finish")
	}
	if _, _, err := s.Finish(dir); !errors.Is(err, ErrStopped) {
		t.Errorf("second Finish: %v", err)
	}
}

func TestProxyRefusesOtherHosts(t *testing.T) {
	s, err := Start(testRouter(t).URL)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cancel()
	req, _ := http.NewRequest("GET", s.URL(), nil)
	req.Host = "evil.example.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status %d, want 403", resp.StatusCode)
	}
}

func TestCancelAndIdle(t *testing.T) {
	router := testRouter(t)
	s, err := Start(router.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL())
	if err == nil {
		_ = resp.Body.Close()
	}
	s.Cancel()
	if _, _, err := s.Finish(t.TempDir()); !errors.Is(err, ErrStopped) {
		t.Errorf("Finish after Cancel: %v", err)
	}

	old := IdleTimeout
	IdleTimeout = 10 * time.Millisecond
	defer func() { IdleTimeout = old }()
	s2, err := Start(router.URL)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s2.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("idle recording did not stop")
	}
}

func TestStartRejectsBadAddress(t *testing.T) {
	for _, u := range []string{"", "ftp://192.168.1.1", "192.168.1.1"} {
		if _, err := Start(u); err == nil {
			t.Errorf("Start(%q) should fail", u)
		}
	}
}
