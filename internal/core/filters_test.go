package core

import (
	"context"
	"errors"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/filter"
)

func TestSiteFilterVariantsAndLimit(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "limited") // 12 entries, HTTP only
	m := e.ready()

	v, err := m.AddSite(ctx, "https://www.TikTok.com/foryou")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Sites) != 1 || v.Sites[0].Domain != "tiktok.com" || len(v.Sites[0].Entries) != 3 || v.Max != 12 {
		t.Fatalf("after add = %+v", v)
	}
	// Adding the same site again changes nothing.
	if v, _ = m.AddSite(ctx, "tiktok.com"); v.Used != 3 {
		t.Errorf("re-add used = %d, want 3", v.Used)
	}

	// Fill to 11 used, so only the base domain of the next site fits.
	for _, s := range []string{"a.com", "b.com"} {
		if _, err := m.AddSite(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if v, _ = m.SiteFilter(ctx); v.Used != 9 {
		t.Fatalf("used = %d, want 9", v.Used)
	}
	if _, err := m.AddSite(ctx, "c.com"); err != nil { // 3 more, 12 used
		t.Fatal(err)
	}
	if _, err := m.AddSite(ctx, "d.com"); !errors.Is(err, driver.ErrListFull) {
		t.Errorf("full list: err = %v, want ErrListFull", err)
	}

	if v, err = m.RemoveSite(ctx, "www.tiktok.com"); err != nil || v.Used != 9 {
		t.Errorf("remove: used %d, err %v", v.Used, err)
	}
	if _, err := m.RemoveSite(ctx, "nothere.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove missing: err = %v", err)
	}
	if _, err := m.AddSite(ctx, "not a site"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad input: err = %v", err)
	}
	if n := e.count(`SELECT COUNT(*) FROM snapshots WHERE cap = 'site_filter'`); n != 5 {
		t.Errorf("site filter snapshots = %d, want 5 (one per change)", n)
	}
}

func TestSiteFilterPartialFit(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "limited") // 12 entries
	m := e.ready()

	// Put 11 entries on the router directly, leaving one free slot.
	var eleven []string
	for _, c := range "abcdefghijk" {
		eleven = append(eleven, string(c)+".com")
	}
	_ = e.router.Login(ctx, goodCreds)
	if err := e.router.SetSiteFilter(ctx, eleven); err != nil {
		t.Fatal(err)
	}

	v, err := m.AddSite(ctx, "tiktok.com")
	if err != nil {
		t.Fatal(err)
	}
	last := v.Sites[len(v.Sites)-1]
	if v.Used != 12 || last.Domain != "tiktok.com" || len(last.Entries) != 1 {
		t.Errorf("with one slot left: used %d, last site %+v; want only the base domain", v.Used, last)
	}
}

func TestCategoryBlockerRestoresOriginal(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	st, err := m.CategoryBlocker(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Preset != PresetOff || st.Router.Mode != driver.DNSAuto || len(st.Presets) != len(filter.Presets) {
		t.Fatalf("start = %+v", st)
	}

	if st, err = m.SetPreset(ctx, "adult"); err != nil || st.Preset != "adult" || !st.HasOriginal {
		t.Fatalf("adult: %+v, %v", st, err)
	}
	if st, err = m.SetPreset(ctx, "family"); err != nil || st.Preset != "family" {
		t.Fatalf("family: %+v, %v", st, err)
	}
	if st, err = m.SetPreset(ctx, PresetOff); err != nil {
		t.Fatal(err)
	}
	// Back to the ISP's automatic DNS, not the adult preset.
	if st.Preset != PresetOff || st.Router.Mode != driver.DNSAuto || st.HasOriginal {
		t.Errorf("after off = %+v", st)
	}
	if n := e.count(`SELECT COUNT(*) FROM snapshots WHERE cap = 'dns'`); n != 3 {
		t.Errorf("dns snapshots = %d, want 3", n)
	}
}

func TestCategoryBlockerCustomAndManualOriginal(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()

	// The user had their own DNS before Lanlord.
	own := driver.DNSConfig{Mode: driver.DNSManual, Servers: []string{"9.9.9.9"}}
	_ = e.router.Login(ctx, goodCreds)
	_ = e.router.SetDNS(ctx, own)

	if st, _ := m.CategoryBlocker(ctx); st.Preset != PresetOff {
		t.Errorf("own DNS before any preset = %s, want off", st.Preset)
	}
	if _, err := m.SetPreset(ctx, "ads"); err != nil {
		t.Fatal(err)
	}
	// Someone changes DNS on the router itself.
	_ = e.router.Login(ctx, goodCreds)
	_ = e.router.SetDNS(ctx, driver.DNSConfig{Mode: driver.DNSManual, Servers: []string{"8.8.8.8"}})
	if st, _ := m.CategoryBlocker(ctx); st.Preset != PresetCustom {
		t.Errorf("changed outside Lanlord = %s, want custom", st.Preset)
	}
	st, err := m.SetPreset(ctx, PresetOff)
	if err != nil {
		t.Fatal(err)
	}
	if st.Router.Mode != driver.DNSManual || len(st.Router.Servers) != 1 || st.Router.Servers[0] != "9.9.9.9" {
		t.Errorf("off restored %+v, want the user's own 9.9.9.9", st.Router)
	}
}

func TestCategoryBlockerLockedAndVerify(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "limited")
	m := e.ready()
	if _, err := m.SetPreset(ctx, "adult"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("locked DNS: err = %v, want ErrUnsupported", err)
	}

	e2 := newEnv(t, "full")
	m2 := e2.ready()
	if _, err := m2.VerifyDNS(ctx); !errors.Is(err, ErrInvalid) {
		t.Errorf("verify with blocker off: err = %v", err)
	}
	_, _ = m2.SetPreset(ctx, "adult")
	v, err := m2.VerifyDNS(ctx)
	if err != nil || v.Outcome != filter.Unverified {
		t.Errorf("verify without lookup = %+v, %v", v, err)
	}
	if _, err := m2.SetPreset(ctx, "nope"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown preset: err = %v", err)
	}
}

func TestFiltersNeedAdmin(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.manager()
	_ = m.Guest(ctx)
	if _, err := m.AddSite(ctx, "a.com"); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("AddSite as guest: %v", err)
	}
	if _, err := m.SetPreset(ctx, "adult"); !errors.Is(err, ErrNeedsAdmin) {
		t.Errorf("SetPreset as guest: %v", err)
	}
	if e.router.LoginAttempts() != 0 {
		t.Error("guest calls logged in")
	}
}
