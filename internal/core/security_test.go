package core

import (
	"context"
	"errors"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/wifiscan"
)

func checkByID(t *testing.T, rep SecurityReport, id string) SecurityCheck {
	t.Helper()
	for _, c := range rep.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no check %q in %+v", id, rep.Checks)
	return SecurityCheck{}
}

func TestSecurityCheckAdmin(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	ctx := context.Background()
	if _, err := m.UpdateWiFi(ctx, "guest", WiFiUpdate{Enabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	rep, err := m.SecurityCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]CheckStatus{
		"default_password": CheckBad,  // the fake says so
		"remote_admin":     CheckGood, // off
		"wps":              CheckBad,
		"wifi_encryption":  CheckWarn, // FakeNet is WPA/WPA2
		"guest_open":       CheckBad,  // turned on above, no password
		"upnp":             CheckWarn,
	}
	for id, st := range want {
		if c := checkByID(t, rep, id); c.Status != st {
			t.Errorf("%s = %s (%s), want %s", id, c.Status, c.Detail, st)
		}
	}
	if rep.Problems != 5 {
		t.Errorf("problems = %d, want 5", rep.Problems)
	}

	for _, id := range []string{"wps", "upnp", "wifi_encryption", "guest_open"} {
		if err := m.FixSecurity(ctx, id); err != nil {
			t.Fatalf("fix %s: %v", id, err)
		}
	}
	if err := m.FixSecurity(ctx, "default_password"); !errors.Is(err, ErrInvalid) {
		t.Errorf("default password has no one-click fix: %v", err)
	}
	rep, _ = m.SecurityCheck(ctx)
	if rep.Problems != 1 || checkByID(t, rep, "default_password").Status != CheckBad {
		t.Errorf("after fixes: %d problems, %+v", rep.Problems, rep.Checks)
	}

	// The WPS fix snapshotted first, so it can be rolled back.
	var id int64
	if err := e.db.DB.QueryRow(`SELECT id FROM snapshots WHERE cap = 'security' AND reason = 'turn off WPS'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := m.Rollback(ctx, id); err != nil {
		t.Fatal(err)
	}
	// A rollback restores the whole snapshot, taken before any fix: both on.
	if s := e.router.SecurityState(); !*s.WPS || !*s.UPnP {
		t.Errorf("after rollback WPS=%v UPnP=%v, want both back on", *s.WPS, *s.UPnP)
	}
	if e.router.WiFiState()[0].Security != driver.SecurityWPA2 {
		t.Error("Wi-Fi fix did not switch FakeNet to WPA2")
	}
}

func TestSecurityCheckWithoutDriver(t *testing.T) {
	e := newEnv(t, "minimal") // no security or Wi-Fi capability
	m := e.ready()
	ctx := context.Background()
	m.opts.WiFiScan = func(context.Context) (wifiscan.Result, error) {
		return wifiscan.Result{Networks: []wifiscan.Network{{Channel: 6, Band: "2.4ghz", Current: true, Security: "WPA/WPA2 Personal"}}}, nil
	}
	rep, err := m.SecurityCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c := checkByID(t, rep, "wifi_encryption"); c.Status != CheckWarn || c.Fix != "" {
		t.Errorf("scan based Wi-Fi check = %+v", c)
	}
	if c := checkByID(t, rep, "wps"); c.Status != CheckUnknown {
		t.Errorf("wps = %+v, want unknown", c)
	}
	if c := checkByID(t, rep, "upnp"); c.Status != CheckUnknown {
		t.Errorf("upnp with no SSDP reply = %+v, want unknown", c)
	}
	c := checkByID(t, rep, "default_password")
	if c.Status != CheckUnknown || !c.Ask {
		t.Errorf("default password = %+v", c)
	}
	if err := m.SetDefaultPasswordAnswer(ctx, false); err != nil {
		t.Fatal(err)
	}
	rep, _ = m.SecurityCheck(ctx)
	if c := checkByID(t, rep, "default_password"); c.Status != CheckGood {
		t.Errorf("after answering no = %+v", c)
	}
	if err := m.FixSecurity(ctx, "wps"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("fix without capability: %v", err)
	}
}
