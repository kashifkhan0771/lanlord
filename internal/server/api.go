package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/core"
)

// maxBody caps request bodies, nothing we accept is large.
const maxBody = 64 << 10

type api struct {
	modes   *Modes
	csrf    string
	version string
}

func (a *api) mgr() *core.Manager {
	m, _ := a.modes.Current()
	return m
}

// statusBody is the status of the active Manager plus the demo preset.
func (a *api) statusBody() any {
	m, demo := a.modes.Current()
	return struct {
		core.Status
		Demo string `json:"demo,omitempty"`
	}{m.Status(), demo}
}

func (a *api) mode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode   string `json:"mode"` // "demo" or "real"
		Preset string `json:"preset"`
	}
	if !decode(w, r, &body) {
		return
	}
	switch body.Mode {
	case "real":
		a.modes.StopDemo()
	case "demo":
		if err := a.modes.StartDemo(body.Preset); err != nil {
			if errors.Is(err, errNoDemo) {
				writeError(w, http.StatusConflict, "not_supported", err.Error())
			} else {
				writeError(w, http.StatusBadRequest, "invalid", err.Error())
			}
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "invalid", `mode must be "demo" or "real"`)
		return
	}
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) forget(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().Forget(r.Context()); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) session(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"csrf": a.csrf})
}

func (a *api) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) setup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().Setup(r.Context(), driver.Credentials{Username: body.Username, Password: body.Password}); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) guest(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().Guest(r.Context()); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) detect(w http.ResponseWriter, r *http.Request) {
	a.mgr().Detect(r.Context())
	writeJSON(w, http.StatusOK, a.statusBody())
}

func (a *api) devices(w http.ResponseWriter, r *http.Request) {
	devs, err := a.mgr().Devices(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if devs == nil {
		devs = []core.Device{}
	}
	writeJSON(w, http.StatusOK, devs)
}

func (a *api) updateDevice(w http.ResponseWriter, r *http.Request) {
	var u core.DeviceUpdate
	if !decode(w, r, &u) {
		return
	}
	if err := a.mgr().UpdateDevice(r.Context(), r.PathValue("mac"), u); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) block(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Minutes int `json:"minutes"` // 0 blocks until unblocked
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Minutes < 0 || body.Minutes > 7*24*60 {
		fail(w, fmt.Errorf("%w: minutes must be 0 to 10080", core.ErrInvalid))
		return
	}
	if err := a.mgr().Block(r.Context(), r.PathValue("mac"), time.Duration(body.Minutes)*time.Minute); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) unblock(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().Unblock(r.Context(), r.PathValue("mac")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) groups(w http.ResponseWriter, r *http.Request) {
	g, err := a.mgr().Groups(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (a *api) addGroup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().AddGroup(r.Context(), body.Name); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().DeleteGroup(r.Context(), r.PathValue("name")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) macFilter(w http.ResponseWriter, r *http.Request) {
	f, err := a.mgr().MACFilter(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (a *api) setMACFilter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		driver.MACFilter
		Confirm bool `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := a.mgr().SetMACFilter(r.Context(), body.MACFilter, body.Confirm); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) alerts(w http.ResponseWriter, r *http.Request) {
	al, err := a.mgr().Alerts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, al)
}

func (a *api) readAlerts(w http.ResponseWriter, r *http.Request) {
	if err := a.mgr().MarkAlertsRead(r.Context()); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "bad request body: "+err.Error())
		return false
	}
	return true
}

// errorCodes maps core errors to an HTTP status and a stable code the UI
// can switch on.
var errorCodes = []struct {
	err    error
	status int
	code   string
}{
	{core.ErrInvalid, http.StatusBadRequest, "invalid"},
	{core.ErrNotFound, http.StatusNotFound, "not_found"},
	{core.ErrUnsupported, http.StatusConflict, "not_supported"},
	{core.ErrNotReady, http.StatusConflict, "not_ready"},
	{core.ErrLoginFailed, http.StatusConflict, "login_failed"},
	{core.ErrNeedsAdmin, http.StatusForbidden, "needs_admin"},
	{core.ErrSelfBlock, http.StatusBadRequest, "self_block"},
	{core.ErrLockout, http.StatusBadRequest, "lockout"},
	{core.ErrNoHost, http.StatusConflict, "no_host_mac"},
	{core.ErrConfirm, http.StatusConflict, "confirm_required"},
	{driver.ErrListFull, http.StatusConflict, "list_full"},
	{core.ErrConsent, http.StatusConflict, "consent_required"},
	{core.ErrBusy, http.StatusConflict, "busy"},
	{core.ErrDamaged, http.StatusConflict, "damaged"},
	{core.ErrOtherRouter, http.StatusConflict, "other_router"},
}

func fail(w http.ResponseWriter, err error) {
	for _, e := range errorCodes {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code, err.Error())
			return
		}
	}
	// Anything else came from the router or the database.
	writeError(w, http.StatusBadGateway, "router_error", err.Error())
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}
