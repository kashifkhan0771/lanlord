package server

import "net/http"

func (a *api) securityCheck(w http.ResponseWriter, r *http.Request) {
	rep, err := a.mgr().SecurityCheck(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (a *api) fixSecurity(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().FixSecurity(r.Context(), r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	a.securityCheck(w, r)
}

func (a *api) defaultPasswordAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StillDefault bool `json:"still_default"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().SetDefaultPasswordAnswer(r.Context(), body.StillDefault); err != nil {
		fail(w, err)
		return
	}
	a.securityCheck(w, r)
}
