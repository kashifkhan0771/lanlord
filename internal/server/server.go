// Package server serves the JSON API and the embedded web UI.
package server

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

// Config holds what the handler needs to serve requests.
type Config struct {
	// Addr is the listen address, for example "127.0.0.1:7171".
	Addr    string
	Version string
	// Static holds the web UI files, served at "/".
	Static fs.FS
	Core   *core.Manager
}

// Handler returns the HTTP handler for the whole app.
func Handler(cfg Config) http.Handler {
	token := newToken()
	a := &api{m: cfg.Core, csrf: token}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": cfg.Version})
	})
	mux.HandleFunc("GET /api/v1/session", a.session)
	mux.HandleFunc("GET /api/v1/status", a.status)
	mux.HandleFunc("POST /api/v1/setup", a.setup)
	mux.HandleFunc("POST /api/v1/guest", a.guest)
	mux.HandleFunc("POST /api/v1/detect", a.detect)
	mux.HandleFunc("GET /api/v1/devices", a.devices)
	mux.HandleFunc("PATCH /api/v1/devices/{mac}", a.updateDevice)
	mux.HandleFunc("POST /api/v1/devices/{mac}/block", a.block)
	mux.HandleFunc("DELETE /api/v1/devices/{mac}/block", a.unblock)
	mux.HandleFunc("GET /api/v1/groups", a.groups)
	mux.HandleFunc("POST /api/v1/groups", a.addGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{name}", a.deleteGroup)
	mux.HandleFunc("GET /api/v1/macfilter", a.macFilter)
	mux.HandleFunc("PUT /api/v1/macfilter", a.setMACFilter)
	mux.HandleFunc("GET /api/v1/sitefilter", a.siteFilter)
	mux.HandleFunc("POST /api/v1/sitefilter", a.addSite)
	mux.HandleFunc("DELETE /api/v1/sitefilter/{domain}", a.removeSite)
	mux.HandleFunc("GET /api/v1/dns", a.categoryBlocker)
	mux.HandleFunc("PUT /api/v1/dns", a.setPreset)
	mux.HandleFunc("POST /api/v1/dns/verify", a.verifyDNS)
	mux.HandleFunc("GET /api/v1/alerts", a.alerts)
	mux.HandleFunc("POST /api/v1/alerts/read", a.readAlerts)
	mux.Handle("GET /", http.FileServerFS(cfg.Static))

	return checkHost(cfg.Addr, checkCSRF(token, mux))
}

// checkHost rejects requests whose Host header is not our own loopback address.
// Without this, a web page on any site could point its own DNS name at
// 127.0.0.1 (DNS rebinding) and call our API from the user's browser.
func checkHost(addr string, next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(addr)
	allowed := map[string]bool{
		net.JoinHostPort("127.0.0.1", port): true,
		net.JoinHostPort("localhost", port): true,
		net.JoinHostPort("::1", port):       true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
