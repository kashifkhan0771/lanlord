// Package server serves the JSON API and the embedded web UI.
package server

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
)

// Config holds what the handler needs to serve requests.
type Config struct {
	// Addr is the listen address, for example "127.0.0.1:7171".
	Addr    string
	Version string
	// Static holds the web UI files, served at "/".
	Static fs.FS
	Modes  *Modes
}

// Handler returns the HTTP handler for the whole app.
func Handler(cfg Config) http.Handler {
	token := newToken()
	a := &api{modes: cfg.Modes, csrf: token, version: cfg.Version}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": cfg.Version})
	})
	mux.HandleFunc("GET /api/v1/session", a.session)
	mux.HandleFunc("GET /api/v1/status", a.status)
	mux.HandleFunc("POST /api/v1/setup", a.setup)
	mux.HandleFunc("POST /api/v1/guest", a.guest)
	mux.HandleFunc("POST /api/v1/forget", a.forget)
	mux.HandleFunc("POST /api/v1/mode", a.mode)
	mux.HandleFunc("POST /api/v1/detect", a.detect)
	mux.HandleFunc("GET /api/v1/devices", a.devices)
	mux.HandleFunc("PATCH /api/v1/devices/{mac}", a.updateDevice)
	mux.HandleFunc("POST /api/v1/devices/{mac}/block", a.block)
	mux.HandleFunc("DELETE /api/v1/devices/{mac}/block", a.unblock)
	mux.HandleFunc("GET /api/v1/groups", a.groups)
	mux.HandleFunc("POST /api/v1/groups", a.addGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{name}", a.deleteGroup)
	mux.HandleFunc("GET /api/v1/schedules", a.schedules)
	mux.HandleFunc("POST /api/v1/schedules", a.saveSchedule)
	mux.HandleFunc("PUT /api/v1/schedules/{id}", a.saveSchedule)
	mux.HandleFunc("DELETE /api/v1/schedules/{id}", a.deleteSchedule)
	mux.HandleFunc("GET /api/v1/macfilter", a.macFilter)
	mux.HandleFunc("PUT /api/v1/macfilter", a.setMACFilter)
	mux.HandleFunc("GET /api/v1/sitefilter", a.siteFilter)
	mux.HandleFunc("POST /api/v1/sitefilter", a.addSite)
	mux.HandleFunc("DELETE /api/v1/sitefilter/{domain}", a.removeSite)
	mux.HandleFunc("GET /api/v1/dns", a.categoryBlocker)
	mux.HandleFunc("PUT /api/v1/dns", a.setPreset)
	mux.HandleFunc("POST /api/v1/dns/verify", a.verifyDNS)
	mux.HandleFunc("POST /api/v1/speedtest", a.startSpeedTest)
	mux.HandleFunc("GET /api/v1/speedtest", a.speedTestState)
	mux.HandleFunc("GET /api/v1/speedtest/history", a.speedHistory)
	mux.HandleFunc("POST /api/v1/diagnostics", a.diagnose)
	mux.HandleFunc("GET /api/v1/uptime", a.uptime)
	mux.HandleFunc("GET /api/v1/outages.csv", a.outagesCSV)
	mux.HandleFunc("PUT /api/v1/settings/pinger", a.setPinger)
	mux.HandleFunc("GET /api/v1/snapshots", a.snapshots)
	mux.HandleFunc("POST /api/v1/snapshots", a.saveSnapshot)
	mux.HandleFunc("GET /api/v1/snapshots/{id}/diff", a.snapshotDiff)
	mux.HandleFunc("POST /api/v1/snapshots/{id}/rollback", a.rollback)
	mux.HandleFunc("GET /api/v1/backups", a.backups)
	mux.HandleFunc("POST /api/v1/backups", a.backupNow)
	mux.HandleFunc("POST /api/v1/backups/{id}/restore", a.restore)
	mux.HandleFunc("GET /api/v1/backups/{id}/download", a.downloadBackup)
	mux.HandleFunc("GET /api/v1/wifi", a.wifi)
	mux.HandleFunc("GET /api/v1/wifi/{id}/password", a.wifiPassword)
	mux.HandleFunc("GET /api/v1/wifi/{id}/qr.png", a.wifiQR)
	mux.HandleFunc("PATCH /api/v1/wifi/{id}", a.updateWiFi)
	mux.HandleFunc("POST /api/v1/wifi/scan", a.scanChannels)
	mux.HandleFunc("POST /api/v1/security/check", a.securityCheck)
	mux.HandleFunc("POST /api/v1/security/fix/{id}", a.fixSecurity)
	mux.HandleFunc("PUT /api/v1/security/default-password", a.defaultPasswordAnswer)
	mux.HandleFunc("GET /api/v1/record", a.recording)
	mux.HandleFunc("POST /api/v1/record/start", a.startRecording)
	mux.HandleFunc("PUT /api/v1/record/step", a.setRecordStep)
	mux.HandleFunc("POST /api/v1/record/finish", a.finishRecording)
	mux.HandleFunc("POST /api/v1/record/cancel", a.cancelRecording)
	mux.HandleFunc("GET /api/v1/captures/{name}", a.downloadCapture)
	mux.HandleFunc("GET /api/v1/router", a.routerTools)
	mux.HandleFunc("GET /api/v1/upnp", a.upnpInfo)
	mux.HandleFunc("POST /api/v1/router/reboot", a.reboot)
	mux.HandleFunc("PUT /api/v1/router/reboot-schedule", a.setRebootSchedule)
	mux.HandleFunc("GET /api/v1/supported", a.supportedList)
	mux.HandleFunc("GET /api/v1/report", a.report)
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
