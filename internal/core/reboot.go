package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

const (
	settingRebootSchedule = "reboot_schedule"
	settingRebootLast     = "reboot_last" // local date of the last scheduled reboot
)

// RebootSchedule is a weekly reboot at a set hour, in local time. Lanlord
// runs it itself, so it only happens while Lanlord is running.
type RebootSchedule struct {
	Enabled bool `json:"enabled"`
	Day     int  `json:"day"`  // 0 is Sunday
	Hour    int  `json:"hour"` // 0 to 23
}

// Firmware is the router's firmware and whether its driver lists it as old.
type Firmware struct {
	Version string `json:"version"`
	Old     bool   `json:"old"`
}

// RouterTools is what the Router card shows.
type RouterTools struct {
	CanReboot bool           `json:"can_reboot"`
	Schedule  RebootSchedule `json:"schedule"`
	LastRun   string         `json:"last_run,omitempty"`
	Firmware  Firmware       `json:"firmware"`
}

// RouterTools returns reboot and firmware details. It reads only Lanlord's
// database and the saved profile, never the router.
func (m *Manager) RouterTools(ctx context.Context) (RouterTools, error) {
	s, err := m.rebootSchedule(ctx)
	if err != nil {
		return RouterTools{}, err
	}
	last, err := m.setting(ctx, settingRebootLast)
	if err != nil {
		return RouterTools{}, err
	}
	return RouterTools{CanReboot: m.can(driver.CapReboot), Schedule: s, LastRun: last, Firmware: m.firmware()}, nil
}

// firmware flags the router's firmware when its driver's Meta lists that
// version as old for this model.
func (m *Manager) firmware() Firmware {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profile == nil {
		return Firmware{}
	}
	f := Firmware{Version: m.profile.Info.Firmware}
	if m.router == nil || f.Version == "" {
		return f
	}
	for _, md := range m.router.Meta().Models {
		if strings.EqualFold(md.Name, m.profile.Info.Model) && slices.Contains(md.OldFirmware, f.Version) {
			f.Old = true
		}
	}
	return f
}

// Reboot restarts the router now. Nothing is changed on the router, so no
// snapshot is taken.
func (m *Manager) Reboot(ctx context.Context) error {
	if !m.can(driver.CapReboot) {
		return ErrUnsupported
	}
	err := m.withRouter(ctx, func(r driver.Router) error {
		rb, ok := r.(driver.Rebooter)
		if !ok {
			return ErrUnsupported
		}
		return rb.Reboot(ctx)
	})
	if err != nil {
		return err
	}
	m.markStale()
	_, err = m.opts.DB.ExecContext(ctx, `INSERT INTO alerts (router_key, kind, mac, message, created_at) VALUES (?, 'reboot', '', ?, ?)`,
		m.routerKey(), "Router restarted by Lanlord", m.now().Format(time.RFC3339))
	return err
}

// SetRebootSchedule saves the weekly reboot. It needs the admin password,
// since the reboot itself will.
func (m *Manager) SetRebootSchedule(ctx context.Context, s RebootSchedule) error {
	if s.Day < 0 || s.Day > 6 || s.Hour < 0 || s.Hour > 23 {
		return fmt.Errorf("%w: day must be 0 to 6 and hour 0 to 23", ErrInvalid)
	}
	if !m.can(driver.CapReboot) {
		return ErrUnsupported
	}
	if m.Status().State != StateReady {
		return ErrNeedsAdmin
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return m.setSetting(ctx, settingRebootSchedule, string(b))
}

func (m *Manager) rebootSchedule(ctx context.Context) (RebootSchedule, error) {
	s := RebootSchedule{Day: 0, Hour: 4}
	v, err := m.setting(ctx, settingRebootSchedule)
	if err != nil || v == "" {
		return s, err
	}
	if err := json.Unmarshal([]byte(v), &s); err != nil {
		return RebootSchedule{Day: 0, Hour: 4}, nil // damaged setting counts as off
	}
	return s, nil
}

// checkRebootSchedule reboots when the schedule's hour has come and it has
// not run today. If Lanlord was off at that hour, the reboot is skipped
// until next week rather than run late at a busy time.
func (m *Manager) checkRebootSchedule(ctx context.Context) {
	s, err := m.rebootSchedule(ctx)
	if err != nil || !s.Enabled {
		return
	}
	now := m.opts.Now()
	if int(now.Weekday()) != s.Day || now.Hour() != s.Hour {
		return
	}
	today := now.Format("2006-01-02")
	if last, _ := m.setting(ctx, settingRebootLast); last == today {
		return
	}
	// Mark first, so a failing reboot is not retried every minute.
	if err := m.setSetting(ctx, settingRebootLast, today); err != nil {
		slog.Warn("scheduled reboot: could not save", "err", err)
		return
	}
	if err := m.Reboot(ctx); err != nil {
		slog.Warn("scheduled reboot failed", "err", err)
	}
}
