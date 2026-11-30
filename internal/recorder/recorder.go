// Package recorder records a router's own admin pages while the user
// browses them, so a driver can be written without developer tools.
//
// It runs a small proxy on its own loopback port. The browser talks to the
// proxy, the proxy talks only to the router (through driver.NewClient, which
// cannot connect anywhere else), and every request and answer is kept in
// memory, tagged with the checklist step the user is on. Finish cleans the
// capture with package har and writes only the cleaned file. Nothing raw,
// including the password the user types into the router page, ever reaches
// the disk or the logs.
//
// The proxy has its own origin on purpose: router pages use root paths like
// "/login.cgi" that work unchanged at the proxy's root, and the router's
// scripts cannot reach Lanlord's API on another port.
package recorder

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/har"
)

// Limits that keep a long recording from eating memory.
const (
	maxBody    = 2 << 20 // bytes kept per request or answer body
	maxEntries = 5000
	maxForward = 32 << 20 // largest answer passed to the browser (config exports)
)

// IdleTimeout stops a recording nobody is using.
var IdleTimeout = 15 * time.Minute

// ErrStopped is returned after Finish or Cancel.
var ErrStopped = errors.New("recording has stopped")

// Session is one recording.
type Session struct {
	target  *url.URL // the router, for example http://192.168.1.1
	addr    string   // the proxy, for example 127.0.0.1:53111
	srv     *http.Server
	ln      net.Listener
	client  *http.Client
	started time.Time

	mu      sync.Mutex
	step    string
	entries []har.Entry
	counts  map[string]int
	last    time.Time
	stopped bool
	stop    chan struct{}
}

// Start begins recording the router at routerURL (scheme and host only,
// for example "http://192.168.1.1"). The proxy listens on a free loopback
// port.
func Start(routerURL string) (*Session, error) {
	u, err := url.Parse(routerURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("recorder: bad router address %q", routerURL)
	}
	target := &url.URL{Scheme: u.Scheme, Host: u.Host}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	// A copy of the router client that leaves cookies and redirects to the
	// browser: the proxy must pass both through, not act on them.
	base := driver.NewClient(target.Hostname())
	c := *base.Client
	c.Jar = nil
	c.Timeout = 60 * time.Second
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	s := &Session{
		target:  target,
		addr:    ln.Addr().String(),
		ln:      ln,
		client:  &c,
		started: time.Now(),
		last:    time.Now(),
		counts:  map[string]int{},
		stop:    make(chan struct{}),
	}
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	go s.watchIdle()
	return s, nil
}

// URL is the address the user opens in the browser.
func (s *Session) URL() string { return "http://" + s.addr + "/" }

// Router is the router's address.
func (s *Session) Router() string { return s.target.String() }

// Started is when the recording began.
func (s *Session) Started() time.Time { return s.started }

// SetStep tags the following requests with step.
func (s *Session) SetStep(step string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step = step
}

// State returns the current step and the request count per step.
func (s *Session) State() (step string, counts map[string]int, stopped bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts = make(map[string]int, len(s.counts))
	for k, v := range s.counts {
		counts[k] = v
	}
	return s.step, counts, s.stopped
}

// Finish stops the proxy, cleans the capture and writes it into dir. It
// returns the file path and the cleaned capture.
func (s *Session) Finish(dir string) (string, *har.HAR, error) {
	entries, err := s.halt()
	if err != nil {
		return "", nil, err
	}
	raw := &har.HAR{Log: har.Log{Version: "1.2", Creator: har.Creator{Name: "lanlord recorder", Version: "1"}, Entries: entries}}
	clean := har.Clean(raw, s.target.Hostname())
	clean.Log.Creator = raw.Log.Creator

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	name := "router-" + s.started.Format("2006-01-02-150405") + ".redacted.har"
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600) //nolint:gosec // our own file name in the capture folder
	if err != nil {
		return "", nil, err
	}
	if err := har.Write(f, clean); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", nil, err
	}
	return path, clean, f.Close()
}

// Cancel stops the proxy and drops everything recorded.
func (s *Session) Cancel() {
	_, _ = s.halt()
}

// Done is closed when the recording stops for any reason.
func (s *Session) Done() <-chan struct{} { return s.stop }

// halt stops the proxy once and hands over the raw entries, which the
// session then forgets.
func (s *Session) halt() ([]har.Entry, error) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil, ErrStopped
	}
	s.stopped = true
	entries := s.entries
	s.entries = nil
	close(s.stop)
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	return entries, nil
}

func (s *Session) watchIdle() {
	t := time.NewTicker(min(15*time.Second, IdleTimeout/2))
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			s.mu.Lock()
			idle := time.Since(s.last) > IdleTimeout
			s.mu.Unlock()
			if idle {
				s.Cancel()
				return
			}
		}
	}
}

// Headers that describe one hop and must not be passed on.
var hopHeaders = []string{"Connection", "Keep-Alive", "Proxy-Connection", "Transfer-Encoding", "Te", "Trailer", "Upgrade"}

// ServeHTTP passes one browser request to the router and records it.
func (s *Session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Only our own address, so a web page cannot point a DNS name at the
	// proxy and drive the router through it.
	if r.Host != s.addr {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()

	reqBody, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		http.Error(w, "could not read request", http.StatusBadRequest)
		return
	}
	upURL := s.target.String() + r.URL.RequestURI()
	// The host is always the router's: only the path comes from the browser,
	// and the client cannot dial anything but the router anyway.
	up, err := http.NewRequestWithContext(r.Context(), r.Method, upURL, bytes.NewReader(reqBody)) //nolint:gosec // see above
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for k, vs := range r.Header {
		up.Header[k] = append([]string(nil), vs...)
	}
	for _, h := range hopHeaders {
		up.Header.Del(h)
	}
	up.Header.Set("Accept-Encoding", "identity") // so answers can be read and rewritten
	for _, h := range []string{"Origin", "Referer"} {
		if v := up.Header.Get(h); v != "" {
			up.Header.Set(h, strings.Replace(v, "http://"+s.addr, s.target.String(), 1))
		}
	}

	resp, err := s.client.Do(up) //nolint:gosec // router-only client, see above
	if err != nil {
		http.Error(w, "Lanlord could not reach the router: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxForward))
	if err != nil {
		http.Error(w, "the router stopped answering", http.StatusBadGateway)
		return
	}

	s.record(up, reqBody, resp, body)

	if rewritable(resp.Header) {
		body = s.rewriteBody(body)
	}
	for k, vs := range resp.Header {
		if skipResponseHeader(k) {
			continue
		}
		for _, v := range vs {
			switch http.CanonicalHeaderKey(k) {
			case "Location":
				v = string(s.rewriteBody([]byte(v)))
			case "Set-Cookie":
				v = localCookie(v)
			}
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body) //nolint:gosec // the router's own page, served on its own loopback origin
}

func skipResponseHeader(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Content-Length", // the body may change size when rewritten
		"Strict-Transport-Security", // would force HTTPS on 127.0.0.1, Lanlord included
		"Alt-Svc":
		return true
	}
	for _, h := range hopHeaders {
		if strings.EqualFold(k, h) {
			return true
		}
	}
	return false
}

// rewritable reports whether an answer is uncompressed text that can hold
// links to the router.
func rewritable(h http.Header) bool {
	if enc := h.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return false
	}
	ct := strings.ToLower(h.Get("Content-Type"))
	if ct == "" {
		return true // many routers send pages without a type
	}
	for _, t := range []string{"text/", "javascript", "json", "xml", "ecmascript"} {
		if strings.Contains(ct, t) {
			return true
		}
	}
	return false
}

// rewriteBody points links that name the router directly at the proxy.
func (s *Session) rewriteBody(b []byte) []byte {
	host := s.target.Host
	out := b
	for _, old := range []string{"https://" + host, "http://" + host, "//" + host} {
		repl := "http://" + s.addr
		if old == "//"+host {
			repl = "//" + s.addr
		}
		out = bytes.ReplaceAll(out, []byte(old), []byte(repl))
	}
	return out
}

var (
	cookieDomain   = regexp.MustCompile(`(?i);\s*domain=[^;]*`)
	cookieSecure   = regexp.MustCompile(`(?i);\s*secure\s*(;|$)`)
	cookieSameNone = regexp.MustCompile(`(?i);\s*samesite=none\s*(;|$)`)
)

// localCookie makes a router cookie stick on the plain HTTP loopback proxy:
// no Domain (it named the router), no Secure (the proxy is not HTTPS), and
// no SameSite=None (browsers refuse it without Secure).
func localCookie(v string) string {
	v = cookieDomain.ReplaceAllString(v, "")
	v = cookieSecure.ReplaceAllString(v, "$1")
	v = cookieSameNone.ReplaceAllString(v, "$1")
	return v
}

// record keeps one exchange, tagged with the current step. Bodies are
// kept raw here and cleaned in Finish.
func (s *Session) record(req *http.Request, reqBody []byte, resp *http.Response, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || len(s.entries) >= maxEntries {
		return
	}
	e := har.Entry{
		StartedDateTime: time.Now().UTC().Format(time.RFC3339Nano),
		Request: har.Request{
			Method:  req.Method,
			URL:     req.URL.String(),
			Headers: harHeaders(req.Header),
		},
		Response: har.Response{
			Status:  resp.StatusCode,
			Headers: harHeaders(resp.Header),
			Content: content(resp.Header.Get("Content-Type"), body),
		},
	}
	if len(reqBody) > 0 {
		e.Request.PostData = &har.PostData{MimeType: req.Header.Get("Content-Type"), Text: string(cut(reqBody))}
	}
	if s.step != "" {
		e.Comment = "step: " + s.step
	}
	s.entries = append(s.entries, e)
	s.counts[s.step]++
}

func harHeaders(h http.Header) []har.Header {
	out := []har.Header{}
	for k, vs := range h {
		for _, v := range vs {
			out = append(out, har.Header{Name: k, Value: v})
		}
	}
	return out
}

// content stores text as text and anything else as base64, which har.Clean
// then drops unless it is text after all.
func content(mime string, b []byte) har.Content {
	b = cut(b)
	if rewritable(http.Header{"Content-Type": {mime}}) && !bytes.ContainsRune(b, 0) {
		return har.Content{MimeType: mime, Text: string(b)}
	}
	return har.Content{MimeType: mime, Text: base64.StdEncoding.EncodeToString(b), Encoding: "base64"}
}

func cut(b []byte) []byte {
	if len(b) > maxBody {
		return b[:maxBody]
	}
	return b
}
