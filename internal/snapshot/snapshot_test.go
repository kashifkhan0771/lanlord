package snapshot

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/store"
)

func TestDiffMACFilter(t *testing.T) {
	before := driver.MACFilter{Mode: driver.MACFilterBlocklist, Entries: []string{"aa", "bb"}}
	after := driver.MACFilter{Mode: driver.MACFilterAllowlist, Entries: []string{"bb", "cc"}}
	gone, added, err := Diff(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gone, []string{"entries: aa", "mode = blocklist"}) ||
		!reflect.DeepEqual(added, []string{"entries: cc", "mode = allowlist"}) {
		t.Errorf("gone %v, added %v", gone, added)
	}
}

func TestDiffListOrderDoesNotMatter(t *testing.T) {
	gone, added, _ := Diff([]string{"a.com", "b.com"}, []string{"b.com", "a.com"})
	if len(gone) != 0 || len(added) != 0 {
		t.Errorf("gone %v, added %v", gone, added)
	}
}

func TestDiffRawAndNil(t *testing.T) {
	raw := json.RawMessage(`{"mode":"auto","servers":null}`)
	gone, added, err := Diff(raw, driver.DNSConfig{Mode: driver.DNSManual, Servers: []string{"1.1.1.3"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gone, []string{"mode = auto"}) || !reflect.DeepEqual(added, []string{"mode = manual", "servers: 1.1.1.3"}) {
		t.Errorf("gone %v, added %v", gone, added)
	}
}

func TestSaveListGet(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	_ = Save(ctx, db.DB, "r1", now, driver.CapSiteFilter, "first", []string{"a.com"})
	_ = Save(ctx, db.DB, "r1", now, driver.CapDNS, "second", driver.DNSConfig{Mode: driver.DNSAuto})
	_ = Save(ctx, db.DB, "r2", now, driver.CapDNS, "other router", driver.DNSConfig{Mode: driver.DNSAuto})

	list, err := List(ctx, db.DB, "r1", 10)
	if err != nil || len(list) != 2 || list[0].Reason != "second" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	s, err := Get(ctx, db.DB, "r1", list[1].ID)
	if err != nil || s.Cap != driver.CapSiteFilter || string(s.Data) != `["a.com"]` {
		t.Errorf("get = %+v, %v", s, err)
	}
	// A snapshot of one router can never be read for, or restored onto, another.
	if _, err := Get(ctx, db.DB, "r2", list[1].ID); err == nil {
		t.Error("got r1's snapshot through r2")
	}
}
