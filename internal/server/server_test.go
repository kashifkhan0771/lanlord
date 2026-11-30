package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func newHandler() http.Handler {
	return Handler(Config{
		Addr:    "127.0.0.1:7171",
		Version: "1.2.3",
		Static:  fstest.MapFS{"index.html": {Data: []byte("<h1>hi</h1>")}},
	})
}

func do(h http.Handler, host, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHostCheck(t *testing.T) {
	h := newHandler()
	tests := []struct {
		host string
		want int
	}{
		{"127.0.0.1:7171", http.StatusOK},
		{"localhost:7171", http.StatusOK},
		{"[::1]:7171", http.StatusOK},
		{"evil.example.com:7171", http.StatusForbidden},
		{"evil.example.com", http.StatusForbidden},
		{"127.0.0.1:8080", http.StatusForbidden},
		{"192.168.1.10:7171", http.StatusForbidden},
	}
	for _, tt := range tests {
		if got := do(h, tt.host, "/api/v1/health").Code; got != tt.want {
			t.Errorf("Host %q: status %d, want %d", tt.host, got, tt.want)
		}
	}
}

func TestHealth(t *testing.T) {
	rec := do(newHandler(), "127.0.0.1:7171", "/api/v1/health")
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["version"] != "1.2.3" {
		t.Errorf("body = %v", body)
	}
}

func TestServesStatic(t *testing.T) {
	rec := do(newHandler(), "127.0.0.1:7171", "/")
	if rec.Code != http.StatusOK || rec.Body.String() != "<h1>hi</h1>" {
		t.Errorf("GET / = %d %q", rec.Code, rec.Body.String())
	}
}
