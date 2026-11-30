package driver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientAcceptsSelfSignedTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewClient("127.0.0.1")
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	subject, hash := c.Cert()
	if subject == "" || len(hash) != 64 {
		t.Errorf("Cert() = %q, %q; want subject and 64 char hash", subject, hash)
	}
}

func TestClientRefusesOtherHosts(t *testing.T) {
	c := NewClient("192.0.2.1")
	resp, err := c.Get("http://127.0.0.1:1/")
	if err == nil {
		_ = resp.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "refuses to connect") {
		t.Fatalf("err = %v, want refusal", err)
	}
}

func TestClientRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login.html", http.StatusFound)
	})
	mux.HandleFunc("/login.html", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("login"))
	})
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient("127.0.0.1")
	resp, err := c.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.Request.URL.Path != "/login.html" {
		t.Errorf("same host redirect ended at %s", resp.Request.URL.Path)
	}

	if resp, err := c.Get(srv.URL + "/away"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("redirect to another host was followed")
	}
}
