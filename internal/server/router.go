package server

import (
	"net/http"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

func (a *api) routerTools(w http.ResponseWriter, r *http.Request) {
	t, err := a.mgr().RouterTools(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *api) reboot(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().Reboot(r.Context()); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) setRebootSchedule(w http.ResponseWriter, r *http.Request) {
	var s core.RebootSchedule
	if !decode(w, r, &s) {
		return
	}
	if err := a.mgr().SetRebootSchedule(r.Context(), s); err != nil {
		fail(w, err)
		return
	}
	a.routerTools(w, r)
}

func (a *api) upnpInfo(w http.ResponseWriter, r *http.Request) {
	u, err := a.mgr().UPnP(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}
