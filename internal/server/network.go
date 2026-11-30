package server

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

func (a *api) startSpeedTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Accept bool `json:"accept"` // the user agreed to M-Lab publishing the result
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().StartSpeedTest(r.Context(), body.Accept); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, a.mgr().SpeedTestState())
}

func (a *api) speedTestState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.mgr().SpeedTestState())
}

func (a *api) speedHistory(w http.ResponseWriter, r *http.Request) {
	h, err := a.mgr().SpeedHistory(r.Context(), 30)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (a *api) diagnose(w http.ResponseWriter, r *http.Request) {
	rep, err := a.mgr().Diagnose(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (a *api) uptime(w http.ResponseWriter, r *http.Request) {
	h, err := a.mgr().Health(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (a *api) outagesCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="lanlord-outages.csv"`)
	if err := a.mgr().OutagesCSV(r.Context(), w); err != nil {
		fail(w, err)
	}
}

func (a *api) setPinger(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Seconds int `json:"seconds"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().SetPingerSeconds(r.Context(), body.Seconds); err != nil {
		fail(w, fmt.Errorf("%w: choose 0, 30, 60 or 300 seconds", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) snapshots(w http.ResponseWriter, r *http.Request) {
	s, err := a.mgr().Snapshots(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *api) saveSnapshot(w http.ResponseWriter, r *http.Request) {
	n, err := a.mgr().SaveSnapshot(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"saved": n})
}

func (a *api) snapshotDiff(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := a.mgr().DiffSnapshot(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) rollback(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.mgr().Rollback(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) backups(w http.ResponseWriter, r *http.Request) {
	b, err := a.mgr().Backups(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *api) backupNow(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Note) > 200 {
		fail(w, fmt.Errorf("%w: note is longer than 200 characters", core.ErrInvalid))
		return
	}
	b, err := a.mgr().BackupNow(r.Context(), body.Note)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *api) restore(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().Restore(r.Context(), id, body.Confirm); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) downloadBackup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	b, data, err := a.mgr().BackupFile(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	// The file comes from the router. Sent as a download that the browser
	// must not sniff, so it is never rendered as a page.
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, b.File))
	_, _ = w.Write(data) //nolint:gosec // attachment with nosniff, see above
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid", "bad id")
		return 0, false
	}
	return id, true
}
