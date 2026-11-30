// Package drivertest helps test drivers without a router. Replay starts a
// local HTTP server that answers from a HAR capture cleaned by
// `lanlord report`, so a driver's login and reads run against the router's
// real recorded responses.
//
// Fixtures live in testdata/fixtures/<driver>/<model>/<firmware>/ at the
// repository root.
package drivertest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/kashifkhan0771/lanlord/internal/har"
)

// Replay serves the entries of the HAR file at path until the test ends.
//
// A request is matched by method and path plus query. If no entry has the
// same query, it is matched again without jQuery's "_" cache buster
// parameter, which routers that route on the query (for example
// "/?_type=menuData&_tag=...&_=1700000000000") need. Failing that, it is
// matched by method and path alone. When the same request was recorded more than once,
// the answers come back in recorded order and the last one repeats. A
// request that matches nothing gets 404 and fails the test, since a driver
// must never call an endpoint that was not captured.
func Replay(t testing.TB, path string) *httptest.Server {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // path is a fixture named by the test
	if err != nil {
		t.Fatal(err)
	}
	h, err := har.Read(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}

	r := &replayer{t: t, exact: map[string][]har.Entry{}, noBuster: map[string][]har.Entry{}, loose: map[string][]har.Entry{}}
	for _, e := range h.Log.Entries {
		u, err := url.Parse(e.Request.URL)
		if err != nil {
			t.Fatalf("bad URL in %s: %v", path, err)
		}
		r.exact[exactKey(e.Request.Method, u)] = append(r.exact[exactKey(e.Request.Method, u)], e)
		r.noBuster[noBusterKey(e.Request.Method, u)] = append(r.noBuster[noBusterKey(e.Request.Method, u)], e)
		r.loose[looseKey(e.Request.Method, u)] = append(r.loose[looseKey(e.Request.Method, u)], e)
	}
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

type replayer struct {
	t        testing.TB
	mu       sync.Mutex
	exact    map[string][]har.Entry
	noBuster map[string][]har.Entry
	loose    map[string][]har.Entry
}

func exactKey(method string, u *url.URL) string { return method + " " + u.RequestURI() }
func looseKey(method string, u *url.URL) string { return method + " " + u.Path }

// noBusterKey is the path and query without the "_" parameter. Encode sorts
// the parameters, so their order does not matter either.
func noBusterKey(method string, u *url.URL) string {
	q := u.Query()
	q.Del("_")
	return method + " " + u.Path + "?" + q.Encode()
}

func (r *replayer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	e, ok := r.next(req)
	if !ok {
		r.t.Errorf("drivertest: no recorded answer for %s %s", req.Method, req.URL.RequestURI())
		http.NotFound(w, req)
		return
	}
	body, err := har.Body(e)
	if err != nil {
		r.t.Errorf("drivertest: bad body for %s %s: %v", req.Method, req.URL.RequestURI(), err)
	}
	for _, h := range e.Response.Headers {
		switch strings.ToLower(h.Name) {
		case "content-length", "content-encoding", "transfer-encoding", "connection":
			continue // describe the original bytes, not ours
		}
		w.Header().Add(h.Name, h.Value)
	}
	if w.Header().Get("Content-Type") == "" && e.Response.Content.MimeType != "" {
		w.Header().Set("Content-Type", e.Response.Content.MimeType)
	}
	status := e.Response.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// next pops the next recorded answer for req, keeping the last one.
func (r *replayer) next(req *http.Request) (har.Entry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range []struct {
		set map[string][]har.Entry
		key string
	}{
		{r.exact, exactKey(req.Method, req.URL)},
		{r.noBuster, noBusterKey(req.Method, req.URL)},
		{r.loose, looseKey(req.Method, req.URL)},
	} {
		list := m.set[m.key]
		if len(list) == 0 {
			continue
		}
		if len(list) > 1 {
			m.set[m.key] = list[1:]
		}
		return list[0], true
	}
	return har.Entry{}, false
}
