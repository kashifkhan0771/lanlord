package server

import (
	"net/http"
	"os"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

// The recorder records the real router, so it is off in demo mode.
func (a *api) realOnly(w http.ResponseWriter) (*core.Manager, bool) {
	m, demo := a.modes.Current()
	if demo != "" {
		writeError(w, http.StatusConflict, "demo", "recording works on your real router, so it is off in demo mode")
		return nil, false
	}
	return m, true
}

func (a *api) recording(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.mgr().Recording())
}

func (a *api) startRecording(w http.ResponseWriter, r *http.Request) {
	m, ok := a.realOnly(w)
	if !ok {
		return
	}
	rec, err := m.StartRecording(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (a *api) setRecordStep(w http.ResponseWriter, r *http.Request) {
	m, ok := a.realOnly(w)
	if !ok {
		return
	}
	var body struct {
		Step string `json:"step"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := m.SetRecordStep(body.Step); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m.Recording())
}

func (a *api) finishRecording(w http.ResponseWriter, _ *http.Request) {
	m, ok := a.realOnly(w)
	if !ok {
		return
	}
	c, err := m.FinishRecording()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *api) cancelRecording(w http.ResponseWriter, _ *http.Request) {
	m, ok := a.realOnly(w)
	if !ok {
		return
	}
	m.CancelRecording()
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) downloadCapture(w http.ResponseWriter, r *http.Request) {
	m, ok := a.realOnly(w)
	if !ok {
		return
	}
	name := r.PathValue("name")
	path, err := m.CaptureFile(name)
	if err != nil {
		fail(w, err)
		return
	}
	data, err := os.ReadFile(path) //nolint:gosec // CaptureFile only accepts recorder file names in the capture folder
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data) //nolint:gosec // a cleaned capture file, sent as a download with nosniff
}
