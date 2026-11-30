package drivertest

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

func TestReplay(t *testing.T) {
	srv := Replay(t, "testdata/sample.har")
	// The real router client must accept the replay server, since drivers
	// are tested with the same client they use on hardware.
	c := driver.NewClient("127.0.0.1")

	get := func(method, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(""))
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	if _, body := get("POST", "/login.cgi"); body != "0" {
		t.Errorf("login body = %q", body)
	}
	if len(c.Jar.Cookies(mustURL(t, srv.URL))) != 1 {
		t.Error("session cookie from the capture was not kept")
	}
	if _, body := get("GET", "/count.asp?n=2"); body != "second" {
		t.Errorf("exact query match = %q", body)
	}
	// Unknown query falls back to the path; answers come in order, the last repeats.
	for _, want := range []string{"first", "second", "second"} {
		if _, body := get("GET", "/count.asp?_=123"); body != want {
			t.Errorf("loose match = %q, want %q", body, want)
		}
	}
	// A new cache buster still matches on the rest of the query, not just "/".
	if _, body := get("GET", "/?_tag=b&_type=menuData&_=999"); body != "tag b" {
		t.Errorf("cache buster match = %q, want %q", body, "tag b")
	}
	if code, body := get("GET", "/info.json"); code != 200 || body != `{"model":"HG8145"}` {
		t.Errorf("base64 body = %d %q", code, body)
	}
}

func TestReplayUnknownFails(t *testing.T) {
	ft := &fakeT{TB: t}
	srv := Replay(ft, "testdata/sample.har")
	resp, err := http.Get(srv.URL + "/nope")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !ft.failed {
		t.Errorf("status %d, failed %v; want 404 and a test failure", resp.StatusCode, ft.failed)
	}
}

// fakeT records Errorf instead of failing the real test.
type fakeT struct {
	testing.TB
	failed bool
}

func (f *fakeT) Errorf(string, ...any) { f.failed = true }

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
