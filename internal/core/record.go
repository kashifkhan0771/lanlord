package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/recorder"
)

// RecordSteps are the checklist steps, in order. The UI holds the wording.
var RecordSteps = []string{"login", "info", "devices", "block", "mac_filter", "url_filter", "dns", "wifi", "backup", "logout"}

// Recording is the state of the recorder for the UI.
type Recording struct {
	Active    bool           `json:"active"`
	ProxyURL  string         `json:"proxy_url,omitempty"`
	Router    string         `json:"router,omitempty"`
	Step      string         `json:"step,omitempty"`
	Counts    map[string]int `json:"counts,omitempty"`
	StartedAt time.Time      `json:"started_at,omitempty"`
	Last      *Capture       `json:"last,omitempty"` // the most recent finished capture
}

// Capture is a finished, cleaned recording on disk.
type Capture struct {
	File     string         `json:"file"`
	Path     string         `json:"path"`
	Requests int            `json:"requests"`
	Steps    map[string]int `json:"steps"`
}

// StartRecording starts the recording proxy for the router, or returns the
// one already running. It needs no driver and no password: the user signs
// in on the router's own page, through the proxy.
func (m *Manager) StartRecording(ctx context.Context) (Recording, error) {
	if m.opts.CaptureDir == "" {
		return Recording{}, ErrUnsupported
	}
	m.mu.Lock()
	rec, gw := m.rec, m.gatewayIP
	m.mu.Unlock()
	if rec != nil {
		return m.Recording(), nil
	}
	if gw == "" {
		return Recording{}, fmt.Errorf("%w: no router found on this network", ErrNotReady)
	}

	routerURL := "http://" + gw
	if fp, err := m.Fingerprint(ctx); err == nil && fp.Web.URL != "" {
		if u, err := url.Parse(fp.Web.URL); err == nil && u.Hostname() == gw {
			routerURL = u.Scheme + "://" + u.Host
		}
	}
	s, err := recorder.Start(routerURL)
	if err != nil {
		return Recording{}, err
	}
	s.SetStep(RecordSteps[0])

	m.mu.Lock()
	if m.rec != nil { // lost a race with another start
		m.mu.Unlock()
		s.Cancel()
		return m.Recording(), nil
	}
	m.rec = s
	m.mu.Unlock()
	go func() {
		<-s.Done() // forget it when it stops, including after the idle timeout
		m.mu.Lock()
		if m.rec == s {
			m.rec = nil
		}
		m.mu.Unlock()
	}()
	return m.Recording(), nil
}

// Recording returns the recorder state.
func (m *Manager) Recording() Recording {
	m.mu.Lock()
	s, last := m.rec, m.lastCapture
	m.mu.Unlock()
	r := Recording{Last: last}
	if s == nil {
		return r
	}
	step, counts, stopped := s.State()
	if stopped {
		return r
	}
	r.Active, r.ProxyURL, r.Router, r.Step, r.Counts, r.StartedAt = true, s.URL(), s.Router(), step, counts, s.Started()
	return r
}

// SetRecordStep moves the checklist to step.
func (m *Manager) SetRecordStep(step string) error {
	if !slices.Contains(RecordSteps, step) {
		return fmt.Errorf("%w: unknown step %q", ErrInvalid, step)
	}
	s := m.activeRecording()
	if s == nil {
		return ErrNotFound
	}
	s.SetStep(step)
	return nil
}

// FinishRecording stops the proxy and saves the cleaned capture.
func (m *Manager) FinishRecording() (Capture, error) {
	s := m.takeRecording()
	if s == nil {
		return Capture{}, ErrNotFound
	}
	path, clean, err := s.Finish(m.opts.CaptureDir)
	if errors.Is(err, recorder.ErrStopped) {
		return Capture{}, ErrNotFound // it timed out while idle
	}
	if err != nil {
		return Capture{}, err
	}
	c := Capture{File: filepath.Base(path), Path: path, Requests: len(clean.Log.Entries), Steps: map[string]int{}}
	for _, e := range clean.Log.Entries {
		c.Steps[strings.TrimPrefix(e.Comment, "step: ")]++
	}
	m.mu.Lock()
	m.lastCapture = &c
	m.mu.Unlock()
	return c, nil
}

// CancelRecording stops the proxy and drops everything recorded.
func (m *Manager) CancelRecording() {
	if s := m.takeRecording(); s != nil {
		s.Cancel()
	}
}

// takeRecording removes the running recording from the Manager, so a
// finish or cancel can never be applied twice.
func (m *Manager) takeRecording() *recorder.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.rec
	m.rec = nil
	return s
}

func (m *Manager) activeRecording() *recorder.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rec
}

// LastCapture is the most recent finished capture, or nil.
func (m *Manager) LastCapture() *Capture {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastCapture
}

var captureName = regexp.MustCompile(`^router-[0-9-]+\.redacted\.har$`)

// CaptureFile returns the path of a saved capture by its file name. Only
// names the recorder writes are accepted, so it cannot reach other files.
func (m *Manager) CaptureFile(name string) (string, error) {
	if m.opts.CaptureDir == "" || !captureName.MatchString(name) {
		return "", ErrNotFound
	}
	p := filepath.Join(m.opts.CaptureDir, name)
	if _, err := os.Stat(p); err != nil {
		return "", ErrNotFound
	}
	return p, nil
}
