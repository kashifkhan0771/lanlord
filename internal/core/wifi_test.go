package core

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/wifiscan"
)

func ptr[T any](v T) *T { return &v }

func TestWiFiListHidesPasswords(t *testing.T) {
	m := newEnv(t, "full").ready()
	ctx := context.Background()
	nets, err := m.WiFi(ctx)
	if err != nil || len(nets) != 3 {
		t.Fatalf("WiFi = %+v, %v", nets, err)
	}
	for _, n := range nets {
		if n.Password != "" {
			t.Errorf("%s: password leaked in the list", n.ID)
		}
	}
	if !nets[0].HasPassword || nets[2].HasPassword {
		t.Errorf("has_password = %v %v", nets[0].HasPassword, nets[2].HasPassword)
	}
	pw, err := m.WiFiPassword(ctx, "main-2g")
	if err != nil || pw != "fakenet-secret" {
		t.Errorf("password = %q, %v", pw, err)
	}
	png, err := m.WiFiQR(ctx, "main-2g")
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("QR = %d bytes, %v", len(png), err)
	}
	if _, err := m.WiFiPassword(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

func TestJoinText(t *testing.T) {
	got := joinText(driver.WiFiNetwork{SSID: `My;Net`, Password: `p:a"ss`, Security: driver.SecurityWPA2, Hidden: true})
	if got != `WIFI:T:WPA;S:My\;Net;P:p\:a\"ss;H:true;;` {
		t.Errorf("joinText = %s", got)
	}
	if got := joinText(driver.WiFiNetwork{SSID: "Guest", Security: driver.SecurityOpen}); got != "WIFI:T:nopass;S:Guest;;" {
		t.Errorf("open = %s", got)
	}
}

func TestUpdateWiFiRules(t *testing.T) {
	m := newEnv(t, "full").ready()
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		u    WiFiUpdate
	}{
		{"short password", WiFiUpdate{Password: ptr("short")}},
		{"long name", WiFiUpdate{SSID: ptr(strings.Repeat("x", 33))}},
		{"5 GHz channel on 2.4", WiFiUpdate{Channel: ptr(36)}},
		{"WEP", WiFiUpdate{Security: ptr(driver.SecurityWEP)}},
	} {
		if _, err := m.UpdateWiFi(ctx, "main-2g", tc.u); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", tc.name, err)
		}
	}
	v, err := m.UpdateWiFi(ctx, "main-2g", WiFiUpdate{SSID: ptr("Home"), Password: ptr("new-password-1"), Channel: ptr(11)})
	if err != nil || v.SSID != "Home" || v.Channel != 11 || v.Password != "" {
		t.Fatalf("update = %+v, %v", v, err)
	}
	// Opening a network drops its password.
	v, err = m.UpdateWiFi(ctx, "main-5g", WiFiUpdate{Security: ptr(driver.SecurityOpen)})
	if err != nil || v.HasPassword {
		t.Errorf("open = %+v, %v", v, err)
	}
}

func TestGuestWiFiNeedsCap(t *testing.T) {
	m := newEnv(t, "limited").ready() // guest_wifi unsupported
	if _, err := m.UpdateWiFi(context.Background(), "guest", WiFiUpdate{Enabled: ptr(true)}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("guest on limited: %v, want ErrUnsupported", err)
	}
}

func TestWiFiSnapshotHasNoPasswordAndRollsBack(t *testing.T) {
	e := newEnv(t, "full")
	m := e.ready()
	ctx := context.Background()
	before := e.router.WiFiState()

	if _, err := m.UpdateWiFi(ctx, "main-2g", WiFiUpdate{SSID: ptr("Changed"), Password: ptr("changed-pass"), Channel: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT COUNT(*) FROM snapshots WHERE data LIKE '%fakenet-secret%' OR data LIKE '%changed-pass%'`); n != 0 {
		t.Fatalf("%d snapshots hold a Wi-Fi password", n)
	}
	snaps, err := m.Snapshots(ctx)
	if err != nil || len(snaps) == 0 || snaps[0].Cap != driver.CapWiFi {
		t.Fatalf("snapshots = %+v, %v", snaps, err)
	}
	if err := m.Rollback(ctx, snaps[0].ID); err != nil {
		t.Fatal(err)
	}
	after := e.router.WiFiState()
	got := after[0]
	want := before[0]
	want.Password = "changed-pass" // rollback keeps the current password
	if got != want {
		t.Errorf("after rollback\n got %+v\nwant %+v", got, want)
	}
	if after[1] != before[1] {
		t.Errorf("untouched network changed: %+v", after[1])
	}
}

func TestScanChannels(t *testing.T) {
	e := newEnv(t, "full")
	m := e.manager()
	ctx := context.Background()
	if _, err := m.ScanChannels(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("no scanner: %v", err)
	}
	m.opts.WiFiScan = func(context.Context) (wifiscan.Result, error) {
		return wifiscan.Result{Networks: []wifiscan.Network{{Channel: 6, Band: "2.4ghz"}, {Channel: 1, Band: "2.4ghz"}}}, nil
	}
	rep, err := m.ScanChannels(ctx) // not signed in: scan only
	if err != nil || rep.Heard != 2 || rep.CanApply || rep.Advice[0].Suggest != 11 {
		t.Errorf("guest scan = %+v, %v", rep, err)
	}
	if err := m.Setup(ctx, goodCreds); err != nil {
		t.Fatal(err)
	}
	rep, err = m.ScanChannels(ctx)
	if err != nil || !rep.CanApply || len(rep.Router) != 3 {
		t.Errorf("admin scan = %+v, %v", rep, err)
	}
}
