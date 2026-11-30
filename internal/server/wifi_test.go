package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWiFiAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()

	var nets []map[string]any
	if code := c.call("GET", "/api/v1/wifi", nil, &nets); code != 200 || len(nets) != 3 {
		t.Fatalf("list = %d %v", code, nets)
	}
	if _, ok := nets[0]["password"]; ok {
		t.Error("list must not carry passwords")
	}

	req := httptest.NewRequest("GET", "/api/v1/wifi/main-2g/password", nil)
	req.Host = "127.0.0.1:7171"
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), "fakenet-secret") {
		t.Errorf("password = %d %q %q", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}

	req = httptest.NewRequest("GET", "/api/v1/wifi/main-2g/qr.png", nil)
	req.Host = "127.0.0.1:7171"
	rec = httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("qr = %d %v", rec.Code, rec.Header())
	}

	var e apiError
	if code := c.call("PATCH", "/api/v1/wifi/main-2g", map[string]string{"password": "short"}, &e); code != http.StatusBadRequest {
		t.Errorf("short password = %d %+v", code, e)
	}
	var v map[string]any
	if code := c.call("PATCH", "/api/v1/wifi/main-2g", map[string]any{"ssid": "Home", "channel": 11}, &v); code != 200 || v["ssid"] != "Home" {
		t.Errorf("update = %d %v", code, v)
	}
}

func TestSecurityAPI(t *testing.T) {
	c := newClient(t, "full")
	c.setup()
	var rep struct {
		Problems int
		Checks   []struct{ ID, Status, Fix string }
	}
	if code := c.call("POST", "/api/v1/security/check", nil, &rep); code != 200 || rep.Problems == 0 {
		t.Fatalf("check = %d %+v", code, rep)
	}
	before := rep.Problems
	if code := c.call("POST", "/api/v1/security/fix/wps", nil, &rep); code != 200 || rep.Problems != before-1 {
		t.Errorf("fix wps = %d, problems %d -> %d", code, before, rep.Problems)
	}
	var e apiError
	if code := c.call("POST", "/api/v1/security/fix/nope", nil, &e); code != http.StatusBadRequest {
		t.Errorf("unknown fix = %d %+v", code, e)
	}
	if code := c.call("PUT", "/api/v1/security/default-password", map[string]bool{"still_default": true}, &rep); code != 200 {
		t.Errorf("answer = %d", code)
	}
}
