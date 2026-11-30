package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// routerState is everything the fake router stores, read straight from it.
type routerState struct {
	Filter driver.MACFilter
	Sites  []string
	DNS    driver.DNSConfig
}

func (e *env) state() routerState {
	e.t.Helper()
	ctx := context.Background()
	_ = e.router.Login(ctx, goodCreds)
	f, _ := e.router.GetMACFilter(ctx)
	s, _ := e.router.GetSiteFilter(ctx)
	d, _ := e.router.GetDNS(ctx)
	return routerState{f, s, d}
}

// latest returns the newest snapshot for capability c.
func latest(t *testing.T, m *Manager, c driver.CapID) snapshot.Snapshot {
	t.Helper()
	list, err := m.Snapshots(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Cap == c {
			return s
		}
	}
	t.Fatalf("no snapshot for %s", c)
	return snapshot.Snapshot{}
}

// TestRollbackRestoresExactly is the Phase 4 acceptance test: change each
// setting, roll it back, and the fake router must equal the state before.
func TestRollbackRestoresExactly(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	_, _ = m.AddSite(ctx, "a.com")
	_ = m.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterBlocklist, Entries: []string{"00:11:22:33:44:55"}}, false)
	before := e.state()

	steps := []struct {
		c      driver.CapID
		change func()
	}{
		{driver.CapSiteFilter, func() { _, _ = m.AddSite(ctx, "tiktok.com") }},
		{driver.CapMACFilter, func() {
			_ = m.SetMACFilter(ctx, driver.MACFilter{Mode: driver.MACFilterAllowlist, Entries: []string{fake.HostMAC}}, true)
		}},
		{driver.CapDNS, func() { _, _ = m.SetPreset(ctx, "family") }},
	}
	for _, s := range steps {
		s.change()
		if reflect.DeepEqual(e.state(), before) {
			t.Fatalf("%s change did nothing", s.c)
		}
		snap := latest(t, m, s.c)

		d, err := m.DiffSnapshot(ctx, snap.ID)
		if err != nil || len(d.Restore)+len(d.Remove) == 0 {
			t.Errorf("%s diff = %+v, %v; want changes", s.c, d, err)
		}
		if err := m.Rollback(ctx, snap.ID); err != nil {
			t.Fatalf("%s rollback: %v", s.c, err)
		}
		if got := e.state(); !reflect.DeepEqual(got, before) {
			t.Fatalf("after %s rollback:\n got %+v\nwant %+v", s.c, got, before)
		}
	}
	if st, _ := m.CategoryBlocker(ctx); st.HasOriginal {
		t.Error("DNS rolled back to ISP auto but the saved original was kept")
	}
}

func TestRollbackOfRollback(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	_, _ = m.AddSite(ctx, "a.com")
	after := e.state()

	_ = m.Rollback(ctx, latest(t, m, driver.CapSiteFilter).ID) // back to empty
	if len(e.state().Sites) != 0 {
		t.Fatal("first rollback failed")
	}
	undo := latest(t, m, driver.CapSiteFilter) // "before rollback to #1"
	if err := m.Rollback(ctx, undo.ID); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.state(), after) {
		t.Errorf("undoing the rollback gave %+v, want %+v", e.state(), after)
	}
}

func TestRollbackBlocksWithoutMACFilter(t *testing.T) {
	ctx := context.Background()
	preset := fake.Preset{Declared: map[driver.CapID]driver.Capability{
		driver.CapDevices:     {Status: driver.Supported},
		driver.CapBlockDevice: {Status: driver.Supported},
	}}
	e := newEnvWith(t, fake.NewCustom(preset))
	m := e.ready()
	a, b := "a4:83:e7:11:22:33", "fc:a6:67:01:02:03"
	_, _ = m.Devices(ctx)

	_ = m.Block(ctx, a, 0)
	snap := latest(t, m, driver.CapBlockDevice) // before blocking a: nothing blocked
	_ = m.Block(ctx, b, 0)

	if err := m.Rollback(ctx, snap.ID); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT COUNT(*) FROM blocks`); n != 0 {
		t.Errorf("blocks after rollback = %d, want 0", n)
	}
	if d := findDevice(t, m, a); !d.Online || d.Blocked {
		t.Errorf("device a after rollback = %+v", d)
	}
	if d := findDevice(t, m, b); !d.Online || d.Blocked {
		t.Errorf("device b after rollback = %+v", d)
	}
}

func TestRollbackKeepsLockoutProtection(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	// A snapshot of an allowlist without this computer, e.g. set on the
	// router by hand before Lanlord saw it.
	_ = snapshot.Save(ctx, e.db.DB, m.routerKey(), e.clock, driver.CapMACFilter, "test",
		driver.MACFilter{Mode: driver.MACFilterAllowlist, Entries: []string{"00:11:22:33:44:55"}})
	if err := m.Rollback(ctx, latest(t, m, driver.CapMACFilter).ID); !errors.Is(err, ErrLockout) {
		t.Errorf("err = %v, want ErrLockout", err)
	}
	if _, err := m.DiffSnapshot(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing snapshot: err = %v", err)
	}
}

func TestSaveSnapshotManual(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	n, err := m.SaveSnapshot(context.Background())
	if err != nil || n != 6 {
		t.Errorf("saved %d, %v; want 6 (MAC filter, sites, DNS, blocks, Wi-Fi, security)", n, err)
	}
	e2 := newEnv(t, "minimal")
	if _, err := e2.ready().SaveSnapshot(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("minimal: err = %v", err)
	}
}

func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	m.opts.BackupDir = t.TempDir()

	_, _ = m.AddSite(ctx, "a.com")
	saved := e.state()
	b, err := m.BackupNow(ctx, "test")
	if err != nil || b.Model != fake.Model || b.Size == 0 {
		t.Fatalf("backup = %+v, %v", b, err)
	}
	_, _ = m.AddSite(ctx, "b.com")
	_, _ = m.SetPreset(ctx, "adult")

	if err := m.Restore(ctx, b.ID, false); !errors.Is(err, ErrConfirm) {
		t.Fatalf("restore without confirm: err = %v", err)
	}
	if err := m.Restore(ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.state(), saved) {
		t.Errorf("after restore %+v, want %+v", e.state(), saved)
	}
	list, _ := m.Backups(ctx)
	if len(list) != 2 || list[0].Note != "automatic, before restoring backup #1" {
		t.Errorf("backups = %+v, want the automatic one first", list)
	}

	// A changed file is refused.
	if err := os.WriteFile(filepath.Join(m.opts.BackupDir, b.File), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.Restore(ctx, b.ID, true); !errors.Is(err, ErrDamaged) {
		t.Errorf("tampered file: err = %v", err)
	}

	// A backup from another model is refused.
	if _, err := e.db.DB.Exec(`UPDATE backups SET model = 'Other' WHERE id = ?`, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Restore(ctx, list[0].ID, true); !errors.Is(err, ErrOtherRouter) {
		t.Errorf("other model: err = %v", err)
	}
}

func TestBackupNeedsAdmin(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.manager()
	m.opts.BackupDir = t.TempDir()
	_ = m.Guest(ctx)
	if _, err := m.BackupNow(ctx, ""); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("guest backup: err = %v", err)
	}
	if _, err := m.SaveSnapshot(ctx); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("guest snapshot: err = %v", err)
	}
}
