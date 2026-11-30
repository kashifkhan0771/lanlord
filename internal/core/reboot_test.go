package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/drivers/fake"
)

func TestRebootNow(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	if err := m.Reboot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.router.Boots() != 1 {
		t.Errorf("boots = %d, want 1", e.router.Boots())
	}
	if n := e.count(`SELECT COUNT(*) FROM alerts WHERE kind = 'reboot'`); n != 1 {
		t.Errorf("reboot alerts = %d", n)
	}
	// The router dropped the session; the next call logs in again and works.
	if _, err := m.Devices(context.Background()); err != nil {
		t.Errorf("devices after reboot: %v", err)
	}
}

func TestRebootUnsupportedAndGuest(t *testing.T) {
	m := newEnv(t, "minimal").ready()
	if err := m.Reboot(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("minimal preset: %v, want ErrUnsupported", err)
	}

	g := newEnv(t, "full").manager()
	if err := g.Guest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := g.SetRebootSchedule(context.Background(), RebootSchedule{Enabled: true, Day: 1, Hour: 4}); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("guest schedule: %v, want ErrNeedsAdmin", err)
	}
}

func TestScheduledRebootRunsOncePerWindow(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	ctx := context.Background()

	day := int(e.clock.Weekday())
	if err := m.SetRebootSchedule(ctx, RebootSchedule{Enabled: true, Day: day, Hour: 4}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetRebootSchedule(ctx, RebootSchedule{Day: 7, Hour: 4}); !errors.Is(err, ErrInvalid) {
		t.Errorf("day 7: %v, want ErrInvalid", err)
	}

	base := time.Date(e.clock.Year(), e.clock.Month(), e.clock.Day(), 3, 59, 0, 0, e.clock.Location())
	for _, tc := range []struct {
		at   time.Time
		want int
	}{
		{base, 0},                                          // a minute early
		{base.Add(time.Minute), 1},                         // 04:00, reboots
		{base.Add(2 * time.Minute), 1},                     // 04:01, already done today
		{base.Add(62 * time.Minute), 1},                    // 05:01, window over
		{base.Add(7 * 24 * time.Hour).Add(time.Minute), 2}, // a week later
	} {
		e.clock = tc.at
		m.checkRebootSchedule(ctx)
		if got := e.router.Boots(); got != tc.want {
			t.Errorf("at %s: boots = %d, want %d", tc.at.Format("Mon 15:04"), got, tc.want)
		}
	}

	tools, err := m.RouterTools(ctx)
	if err != nil || !tools.CanReboot || !tools.Schedule.Enabled || tools.LastRun == "" || tools.Firmware.Version != fake.Firmware {
		t.Errorf("tools = %+v, %v", tools, err)
	}
}
