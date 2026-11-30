package core

import (
	"context"
	"errors"
	"testing"
)

func TestRecordingLifecycle(t *testing.T) {
	e := newEnv(t, "full")
	m := e.manager()
	ctx := context.Background()
	if _, err := m.StartRecording(ctx); !errors.Is(err, ErrUnsupported) {
		t.Errorf("no capture dir: %v", err)
	}
	m.opts.CaptureDir = t.TempDir()

	r, err := m.StartRecording(ctx)
	if err != nil || !r.Active || r.Router != "http://192.168.1.1" || r.Step != "login" || r.ProxyURL == "" {
		t.Fatalf("start = %+v, %v", r, err)
	}
	again, _ := m.StartRecording(ctx)
	if again.ProxyURL != r.ProxyURL {
		t.Error("a second start must return the running recording")
	}
	if err := m.SetRecordStep("nope"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad step: %v", err)
	}
	if err := m.SetRecordStep("devices"); err != nil || m.Recording().Step != "devices" {
		t.Errorf("step = %v %+v", err, m.Recording())
	}

	c, err := m.FinishRecording()
	if err != nil || c.Requests != 0 || c.File == "" {
		t.Fatalf("finish = %+v, %v", c, err)
	}
	if m.Recording().Active || m.LastCapture() == nil {
		t.Errorf("after finish = %+v", m.Recording())
	}
	if _, err := m.CaptureFile(c.File); err != nil {
		t.Errorf("capture file: %v", err)
	}
	for _, bad := range []string{"../lanlord.db", "router-1.har", "x/router-1.redacted.har"} {
		if _, err := m.CaptureFile(bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("CaptureFile(%q) = %v, want ErrNotFound", bad, err)
		}
	}

	if _, err := m.StartRecording(ctx); err != nil {
		t.Fatal(err)
	}
	m.CancelRecording()
	if _, err := m.FinishRecording(); !errors.Is(err, ErrNotFound) {
		t.Errorf("finish after cancel: %v", err)
	}
}
