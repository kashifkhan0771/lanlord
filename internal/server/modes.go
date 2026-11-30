package server

import (
	"errors"
	"sync"

	"github.com/kashifkhan0771/lanlord/internal/core"
)

// DemoFactory starts a demo Manager on a fake router with the given preset.
// stop shuts it down and releases its database.
type DemoFactory func(preset string) (m *core.Manager, stop func(), err error)

// errNoDemo means the server was started without a demo factory.
var errNoDemo = errors.New("demo mode is not available")

// Modes holds the real router's Manager and, while the user tries the demo,
// a second Manager on a fake router. API calls go to whichever is active.
// The real one keeps running in the background the whole time.
type Modes struct {
	real    *core.Manager
	newDemo DemoFactory

	mu         sync.Mutex
	demo       *core.Manager
	demoPreset string
	stopDemo   func()
}

// NewModes returns Modes for the real Manager. newDemo may be nil.
func NewModes(realMgr *core.Manager, newDemo DemoFactory) *Modes {
	return &Modes{real: realMgr, newDemo: newDemo}
}

// Current returns the active Manager and the demo preset ("" when real).
func (ms *Modes) Current() (*core.Manager, string) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.demo != nil {
		return ms.demo, ms.demoPreset
	}
	return ms.real, ""
}

// StartDemo switches to a fresh demo with preset, replacing any running one.
func (ms *Modes) StartDemo(preset string) error {
	if ms.newDemo == nil {
		return errNoDemo
	}
	m, stop, err := ms.newDemo(preset)
	if err != nil {
		return err
	}
	ms.mu.Lock()
	old := ms.stopDemo
	ms.demo, ms.demoPreset, ms.stopDemo = m, preset, stop
	ms.mu.Unlock()
	if old != nil {
		old()
	}
	return nil
}

// StopDemo switches back to the real router.
func (ms *Modes) StopDemo() {
	ms.mu.Lock()
	stop := ms.stopDemo
	ms.demo, ms.demoPreset, ms.stopDemo = nil, "", nil
	ms.mu.Unlock()
	if stop != nil {
		stop()
	}
}
