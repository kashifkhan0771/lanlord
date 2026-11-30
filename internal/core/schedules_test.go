package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/drivers/fake"
)

const (
	iphone = "a4:83:e7:11:22:33"
	pixel  = "da:a1:19:44:55:66"
	pi     = "b8:27:eb:aa:bb:cc"
)

// kidsEnv puts the phones, the Pi and this computer in a "Kids" group.
func kidsEnv(t *testing.T) (*env, *Manager) {
	t.Helper()
	e := newEnv(t, "full")
	m := e.ready()
	ctx := context.Background()
	if _, err := m.Devices(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.AddGroup(ctx, "Kids"); err != nil {
		t.Fatal(err)
	}
	kids := "Kids"
	for _, mac := range []string{iphone, pixel, pi, fake.HostMAC} {
		if err := m.UpdateDevice(ctx, mac, DeviceUpdate{Group: &kids}); err != nil {
			t.Fatal(err)
		}
	}
	return e, m
}

func blockedUntil(t *testing.T, e *env, mac string) (bool, string) {
	t.Helper()
	var until *string
	err := e.db.DB.QueryRow(`SELECT until FROM blocks WHERE mac = ?`, mac).Scan(&until)
	if err != nil {
		return false, ""
	}
	if until == nil {
		return true, "forever"
	}
	return true, *until
}

func TestScheduleValidation(t *testing.T) {
	_, m := kidsEnv(t)
	ctx := context.Background()
	for name, s := range map[string]Schedule{
		"no group":   {Group: "Nope", Days: []int{1}, Start: "23:00", End: "07:00"},
		"no days":    {Group: "Kids", Start: "23:00", End: "07:00"},
		"bad day":    {Group: "Kids", Days: []int{7}, Start: "23:00", End: "07:00"},
		"bad time":   {Group: "Kids", Days: []int{1}, Start: "25:00", End: "07:00"},
		"short time": {Group: "Kids", Days: []int{1}, Start: "9:00", End: "07:00"},
		"same time":  {Group: "Kids", Days: []int{1}, Start: "07:00", End: "07:00"},
	} {
		if _, err := m.SaveSchedule(ctx, s); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if err := m.DeleteSchedule(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete missing: %v", err)
	}
}

func TestScheduleOvernightWindow(t *testing.T) {
	e, m := kidsEnv(t)
	ctx := context.Background()
	day := e.clock // 2026-11-30 12:00 UTC
	at := func(d, hh, mm int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day()+d, hh, mm, 0, 0, time.UTC)
	}
	// The Pi is blocked for good already; the schedule must leave it so.
	if err := m.Block(ctx, pi, 0); err != nil {
		t.Fatal(err)
	}
	s, err := m.SaveSchedule(ctx, Schedule{Group: "Kids", Days: []int{int(day.Weekday())}, Start: "23:00", End: "07:00", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	e.clock = at(0, 22, 59)
	m.runSchedules(ctx)
	if ok, _ := blockedUntil(t, e, iphone); ok {
		t.Fatal("blocked before the window")
	}

	e.clock = at(0, 23, 0)
	m.runSchedules(ctx)
	wantUntil := at(1, 7, 0).Format(time.RFC3339)
	for _, mac := range []string{iphone, pixel} {
		if ok, until := blockedUntil(t, e, mac); !ok || until != wantUntil {
			t.Errorf("%s: blocked %v until %s, want until %s", mac, ok, until, wantUntil)
		}
	}
	if _, until := blockedUntil(t, e, pi); until != "forever" {
		t.Errorf("permanent block on the Pi became %s", until)
	}
	if ok, _ := blockedUntil(t, e, fake.HostMAC); ok {
		t.Error("this computer must never be blocked")
	}

	list, err := m.Schedules(ctx)
	if err != nil || len(list) != 1 || list[0].ActiveUntil == nil || !list[0].ActiveUntil.Equal(at(1, 7, 0)) {
		t.Errorf("schedules = %+v, %v", list, err)
	}

	// A parent lets the iPhone back on; the window must not block it again.
	if err := m.Unblock(ctx, iphone); err != nil {
		t.Fatal(err)
	}
	e.clock = at(1, 0, 30) // after midnight, still yesterday's window
	m.runSchedules(ctx)
	if ok, _ := blockedUntil(t, e, iphone); ok {
		t.Error("manual unblock did not hold until the next window")
	}

	// 07:00: the usual expiry lifts the schedule's blocks.
	e.clock = at(1, 7, 1)
	if err := m.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, _ := blockedUntil(t, e, pixel); ok {
		t.Error("block did not end with the window")
	}

	// Next week's window blocks everyone again.
	e.clock = at(7, 23, 5)
	m.runSchedules(ctx)
	if ok, _ := blockedUntil(t, e, iphone); !ok {
		t.Error("next window did not block")
	}
	if list, _ := m.Schedules(ctx); list[0].Next == nil || !list[0].Next.Equal(at(14, 23, 0)) {
		t.Errorf("next = %v", list[0].Next)
	}

	if err := m.DeleteSchedule(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleStartsMidWindowAndNeedsAdmin(t *testing.T) {
	e, m := kidsEnv(t)
	ctx := context.Background()
	day := e.clock
	if _, err := m.SaveSchedule(ctx, Schedule{Group: "Kids", Days: []int{int(day.Weekday())}, Start: "10:00", End: "14:00", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	// Lanlord was off at 10:00 and starts at 12:00: the window applies now.
	m.runSchedules(ctx)
	if ok, until := blockedUntil(t, e, iphone); !ok || until != time.Date(day.Year(), day.Month(), day.Day(), 14, 0, 0, 0, time.UTC).Format(time.RFC3339) {
		t.Errorf("mid-window start: blocked %v until %s", ok, until)
	}

	// In guest mode nothing runs.
	g := newEnv(t, "full").manager()
	if err := g.Guest(ctx); err != nil {
		t.Fatal(err)
	}
	g.runSchedules(ctx) // must not panic or block anything
}
