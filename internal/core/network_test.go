package core

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/diagnostics"
	"github.com/kashifkhan0771/lanlord/internal/speedtest"
)

func waitSpeed(t *testing.T, m *Manager) SpeedState {
	t.Helper()
	for i := 0; i < 200; i++ {
		if s := m.SpeedTestState(); !s.Running {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("speed test did not finish")
	return SpeedState{}
}

func TestSpeedTestConsentAndHistory(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.ready()
	release := make(chan struct{})
	m.opts.SpeedTest = func(_ context.Context, progress func(speedtest.Progress)) (speedtest.Result, error) {
		progress(speedtest.Progress{Phase: "download", Mbps: 50})
		<-release
		return speedtest.Result{DownloadMbps: 100, UploadMbps: 20, LatencyMS: 9, Server: "test"}, nil
	}
	m.opts.SpeedTestPublic = true
	m.opts.Prober = diagnostics.FakeProber{}

	if err := m.StartSpeedTest(ctx, false); !errors.Is(err, ErrConsent) {
		t.Fatalf("without consent: err = %v", err)
	}
	if err := m.StartSpeedTest(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSpeedTest(ctx, false); !errors.Is(err, ErrBusy) {
		t.Errorf("second test while running: err = %v", err)
	}
	close(release)
	s := waitSpeed(t, m)
	if s.Error != "" || s.Last == nil || s.Last.DownloadMbps != 100 || s.Last.Link != diagnostics.LinkWiFi {
		t.Fatalf("state = %+v", s)
	}

	// Consent is remembered.
	m.opts.SpeedTest = func(context.Context, func(speedtest.Progress)) (speedtest.Result, error) {
		return speedtest.Result{}, errors.New("no server")
	}
	if err := m.StartSpeedTest(ctx, false); err != nil {
		t.Fatalf("second run should not ask again: %v", err)
	}
	if s := waitSpeed(t, m); s.Error != "no server" || s.Last == nil {
		t.Errorf("failed run state = %+v, want the error and the previous result kept", s)
	}
	h, _ := m.SpeedHistory(ctx, 10)
	if len(h) != 1 {
		t.Errorf("history = %+v, want only the good run", h)
	}

	// Another router's tests, and old ones from before tests had a router,
	// do not show.
	for _, key := range []string{"aa:bb:cc:dd:ee:ff", ""} {
		if _, err := m.opts.DB.Exec(`INSERT INTO speedtests (router_key, created_at, download_mbps, upload_mbps, latency_ms)
			VALUES (?, '2026-11-30T08:00:00Z', 5, 5, 5)`, key); err != nil {
			t.Fatal(err)
		}
	}
	if h, _ := m.SpeedHistory(ctx, 10); len(h) != 1 || h[0].DownloadMbps != 100 {
		t.Errorf("history = %+v, want only this router's run", h)
	}
}

func TestSpeedTestUnavailable(t *testing.T) {
	e := newEnv(t, "full")
	m := e.manager()
	if err := m.StartSpeedTest(context.Background(), true); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestDiagnoseAndHealthAsGuest(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, "full")
	m := e.manager()
	m.opts.Prober = diagnostics.FakeProber{}
	_ = m.Guest(ctx)

	r, err := m.Diagnose(ctx)
	if err != nil || !r.Healthy {
		t.Fatalf("diagnose as guest = %+v, %v", r, err)
	}
	if e.router.LoginAttempts() != 0 {
		t.Error("diagnostics logged in to the router")
	}

	if err := m.SetPingerSeconds(ctx, 7); !errors.Is(err, ErrInvalid) {
		t.Errorf("odd interval: err = %v", err)
	}
	if err := m.SetPingerSeconds(ctx, 300); err != nil {
		t.Fatal(err)
	}
	h, err := m.Health(ctx)
	if err != nil || h.PingerSeconds != 300 || len(h.Hours) != 24 || h.Day.Router != nil {
		t.Errorf("health = %+v, %v", h, err)
	}

	var buf bytes.Buffer
	if err := m.OutagesCSV(ctx, &buf); err != nil || !strings.HasPrefix(buf.String(), "start,end") {
		t.Errorf("csv = %q, %v", buf.String(), err)
	}
}
