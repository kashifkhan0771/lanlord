package server

import (
	"net/http"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

func (a *api) schedules(w http.ResponseWriter, r *http.Request) {
	list, err := a.mgr().Schedules(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *api) saveSchedule(w http.ResponseWriter, r *http.Request) {
	var s core.Schedule
	if !decode(w, r, &s) {
		return
	}
	s.ID = 0
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		s.ID = id
	}
	if _, err := a.mgr().SaveSchedule(r.Context(), s); err != nil {
		fail(w, err)
		return
	}
	a.schedules(w, r)
}

func (a *api) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.mgr().DeleteSchedule(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	a.schedules(w, r)
}
