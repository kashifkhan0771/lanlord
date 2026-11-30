package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Schedule blocks every device in a group during a daily window, for
// example "Kids" from 23:00 to 07:00 on school nights. Lanlord runs it
// itself with timed blocks, so it works on any router that can block a
// device, but only while Lanlord is running.
type Schedule struct {
	ID      int64  `json:"id"`
	Group   string `json:"group"`
	Days    []int  `json:"days"`  // weekdays a window starts on, 0 is Sunday
	Start   string `json:"start"` // "HH:MM", local time
	End     string `json:"end"`   // "HH:MM"; earlier than Start means the next day
	Enabled bool   `json:"enabled"`
	// Filled in for the UI.
	ActiveUntil *time.Time `json:"active_until,omitempty"`
	Next        *time.Time `json:"next,omitempty"`
}

// window is one run of a schedule.
type window struct{ start, end time.Time }

// Schedules lists the schedules with their current and next window.
func (m *Manager) Schedules(ctx context.Context) ([]Schedule, error) {
	rows, err := m.loadSchedules(ctx, false)
	if err != nil {
		return nil, err
	}
	now := m.opts.Now()
	out := make([]Schedule, 0, len(rows))
	for _, r := range rows {
		s := r.Schedule
		if w, ok := s.activeAt(now); ok && s.Enabled {
			end := w.end
			s.ActiveUntil = &end
		}
		if n, ok := s.nextStart(now); ok && s.Enabled {
			s.Next = &n
		}
		out = append(out, s)
	}
	return out, nil
}

// SaveSchedule adds a schedule (ID 0) or replaces one.
func (m *Manager) SaveSchedule(ctx context.Context, s Schedule) (Schedule, error) {
	if err := m.validSchedule(ctx, &s); err != nil {
		return Schedule{}, err
	}
	days := joinDays(s.Days)
	if s.ID == 0 {
		res, err := m.opts.DB.ExecContext(ctx,
			`INSERT INTO schedules (group_name, days, start_time, end_time, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			s.Group, days, s.Start, s.End, s.Enabled, m.now().Format(time.RFC3339))
		if err != nil {
			return Schedule{}, err
		}
		s.ID, err = res.LastInsertId()
		return s, err
	}
	// A changed schedule starts fresh, so its current window applies.
	res, err := m.opts.DB.ExecContext(ctx,
		`UPDATE schedules SET group_name = ?, days = ?, start_time = ?, end_time = ?, enabled = ?, last_applied = NULL WHERE id = ?`,
		s.Group, days, s.Start, s.End, s.Enabled, s.ID)
	if err != nil {
		return Schedule{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Schedule{}, ErrNotFound
	}
	return s, nil
}

// DeleteSchedule removes a schedule. Blocks it already made end on time.
func (m *Manager) DeleteSchedule(ctx context.Context, id int64) error {
	res, err := m.opts.DB.ExecContext(ctx, `DELETE FROM schedules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (m *Manager) validSchedule(ctx context.Context, s *Schedule) error {
	s.Group = strings.TrimSpace(s.Group)
	var exists int
	if err := m.opts.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM groups WHERE name = ?`, s.Group).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("%w: pick one of your device groups", ErrInvalid)
	}
	if len(s.Days) == 0 {
		return fmt.Errorf("%w: pick at least one day", ErrInvalid)
	}
	seen := map[int]bool{}
	for _, d := range s.Days {
		if d < 0 || d > 6 || seen[d] {
			return fmt.Errorf("%w: days are 0 (Sunday) to 6, each once", ErrInvalid)
		}
		seen[d] = true
	}
	slices.Sort(s.Days)
	start, err1 := parseClock(s.Start)
	end, err2 := parseClock(s.End)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("%w: times are HH:MM, for example 23:00", ErrInvalid)
	}
	if start == end {
		return fmt.Errorf("%w: start and end must differ", ErrInvalid)
	}
	return nil
}

// parseClock returns minutes after midnight for "HH:MM".
func parseClock(v string) (int, error) {
	h, mm, ok := strings.Cut(v, ":")
	hour, err1 := strconv.Atoi(h)
	minute, err2 := strconv.Atoi(mm)
	if !ok || len(h) != 2 || len(mm) != 2 || err1 != nil || err2 != nil || hour > 23 || minute > 59 || hour < 0 || minute < 0 {
		return 0, errors.New("bad time")
	}
	return hour*60 + minute, nil
}

// windowFrom returns the window that starts on the day of t, in t's zone.
func (s Schedule) windowFrom(day time.Time) window {
	start, _ := parseClock(s.Start)
	end, _ := parseClock(s.End)
	d0 := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	w := window{start: d0.Add(time.Duration(start) * time.Minute), end: d0.Add(time.Duration(end) * time.Minute)}
	if end <= start {
		w.end = w.end.AddDate(0, 0, 1) // runs past midnight
	}
	return w
}

// activeAt returns the window now falls in, if any. A window that runs past
// midnight belongs to the day it started, so yesterday's is checked too.
func (s Schedule) activeAt(now time.Time) (window, bool) {
	for _, back := range []int{0, -1} {
		day := now.AddDate(0, 0, back)
		if !slices.Contains(s.Days, int(day.Weekday())) {
			continue
		}
		w := s.windowFrom(day)
		if !now.Before(w.start) && now.Before(w.end) {
			return w, true
		}
	}
	return window{}, false
}

// nextStart returns when the next window after now starts.
func (s Schedule) nextStart(now time.Time) (time.Time, bool) {
	for i := 0; i <= 7; i++ {
		day := now.AddDate(0, 0, i)
		if !slices.Contains(s.Days, int(day.Weekday())) {
			continue
		}
		if w := s.windowFrom(day); w.start.After(now) {
			return w.start, true
		}
	}
	return time.Time{}, false
}

type scheduleRow struct {
	Schedule
	lastApplied string
}

func (m *Manager) loadSchedules(ctx context.Context, enabledOnly bool) ([]scheduleRow, error) {
	q := `SELECT id, group_name, days, start_time, end_time, enabled, COALESCE(last_applied, '') FROM schedules`
	if enabledOnly {
		q += ` WHERE enabled = 1`
	}
	rows, err := m.opts.DB.QueryContext(ctx, q+` ORDER BY group_name, start_time, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []scheduleRow
	for rows.Next() {
		var r scheduleRow
		var days string
		if err := rows.Scan(&r.ID, &r.Group, &days, &r.Start, &r.End, &r.Enabled, &r.lastApplied); err != nil {
			return nil, err
		}
		r.Days = splitDays(days)
		out = append(out, r)
	}
	return out, rows.Err()
}

func joinDays(days []int) string {
	parts := make([]string, len(days))
	for i, d := range days {
		parts[i] = strconv.Itoa(d)
	}
	return strings.Join(parts, ",")
}

func splitDays(v string) []int {
	var out []int
	for _, p := range strings.Split(v, ",") {
		if d, err := strconv.Atoi(p); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// runSchedules applies every schedule whose window has started and was not
// applied yet. Each device in the group gets a timed block that ends with
// the window, and the usual expiry lifts it. A window is applied once, so a
// device unblocked by hand stays unblocked until the next window, and a
// window already running when Lanlord starts is applied right away.
func (m *Manager) runSchedules(ctx context.Context) {
	if m.Status().State != StateReady || !m.can(driver.CapBlockDevice) {
		return // tried again next minute, while the window lasts
	}
	scheds, err := m.loadSchedules(ctx, true)
	if err != nil {
		slog.Warn("schedules: could not read", "err", err)
		return
	}
	now := m.opts.Now()
	for _, s := range scheds {
		w, ok := s.activeAt(now)
		if !ok {
			continue
		}
		key := w.start.UTC().Format(time.RFC3339)
		if s.lastApplied == key {
			continue
		}
		if err := m.applyWindow(ctx, s.Schedule, w, now); err != nil {
			slog.Warn("schedule failed, will try again", "group", s.Group, "err", err)
			continue
		}
		if _, err := m.opts.DB.ExecContext(ctx, `UPDATE schedules SET last_applied = ? WHERE id = ?`, key, s.ID); err != nil {
			slog.Warn("schedules: could not save", "err", err)
		}
	}
}

// applyWindow blocks the group's devices until the window ends. Devices
// already blocked for good, or until later, are left alone, and this
// computer is never blocked.
func (m *Manager) applyWindow(ctx context.Context, s Schedule, w window, now time.Time) error {
	rows, err := m.opts.DB.QueryContext(ctx, `
		SELECT d.mac, b.mac IS NOT NULL, b.until
		FROM devices d LEFT JOIN blocks b ON b.router_key = d.router_key AND b.mac = d.mac
		WHERE d.router_key = ? AND d.group_name = ?`, m.routerKey(), s.Group)
	if err != nil {
		return err
	}
	type target struct {
		mac     string
		blocked bool
		until   sql.NullString
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.mac, &t.blocked, &t.until); err != nil {
			_ = rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	_ = rows.Close()

	host := m.Status().HostMAC
	var firstErr error
	for _, t := range targets {
		if t.mac == host {
			continue
		}
		if t.blocked && !t.until.Valid {
			continue // blocked for good already
		}
		if t.blocked && t.until.Valid {
			if until, err := time.Parse(time.RFC3339, t.until.String); err == nil && !until.Before(w.end) {
				continue // already blocked at least as long
			}
		}
		if err := m.Block(ctx, t.mac, w.end.Sub(now)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
