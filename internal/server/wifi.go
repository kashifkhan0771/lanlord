package server

import (
	"net/http"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

func (a *api) wifi(w http.ResponseWriter, r *http.Request) {
	nets, err := a.mgr().WiFi(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, nets)
}

// noStore keeps responses that hold a Wi-Fi password out of the browser cache.
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func (a *api) wifiPassword(w http.ResponseWriter, r *http.Request) {
	pw, err := a.mgr().WiFiPassword(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}

func (a *api) wifiQR(w http.ResponseWriter, r *http.Request) {
	png, err := a.mgr().WiFiQR(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	noStore(w)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(png) //nolint:gosec // a PNG we generated, served as image/png with nosniff
}

func (a *api) updateWiFi(w http.ResponseWriter, r *http.Request) {
	var u core.WiFiUpdate
	if !decode(w, r, &u) {
		return
	}
	v, err := a.mgr().UpdateWiFi(r.Context(), r.PathValue("id"), u)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) scanChannels(w http.ResponseWriter, r *http.Request) {
	rep, err := a.mgr().ScanChannels(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
