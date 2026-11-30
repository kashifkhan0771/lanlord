package server

import (
	"net/http"
)

func (a *api) siteFilter(w http.ResponseWriter, r *http.Request) {
	v, err := a.mgr().SiteFilter(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) addSite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Domain string `json:"domain"`
	}
	if !decode(w, r, &body) {
		return
	}
	v, err := a.mgr().AddSite(r.Context(), body.Domain)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) removeSite(w http.ResponseWriter, r *http.Request) {
	v, err := a.mgr().RemoveSite(r.Context(), r.PathValue("domain"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *api) categoryBlocker(w http.ResponseWriter, r *http.Request) {
	st, err := a.mgr().CategoryBlocker(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *api) setPreset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Preset string `json:"preset"`
	}
	if !decode(w, r, &body) {
		return
	}
	st, err := a.mgr().SetPreset(r.Context(), body.Preset)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *api) verifyDNS(w http.ResponseWriter, r *http.Request) {
	v, err := a.mgr().VerifyDNS(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
