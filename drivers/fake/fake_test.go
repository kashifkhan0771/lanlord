package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Compile time check that the fake is a full driver.
var _ driver.Router = (*Router)(nil)

func TestPresetsCoverEveryCap(t *testing.T) {
	for _, name := range PresetNames() {
		r, err := New(name)
		if err != nil {
			t.Fatal(err)
		}
		for id := range r.preset.Probed {
			if _, ok := r.preset.Declared[id]; !ok {
				t.Errorf("preset %s probes %s but does not declare it", name, id)
			}
		}
	}
}

func TestNewUnknownPreset(t *testing.T) {
	if _, err := New("nope"); err == nil {
		t.Fatal("want error for unknown preset")
	}
}

func TestLoginGatesReads(t *testing.T) {
	ctx := context.Background()
	r, _ := New("full")

	if _, err := r.Info(ctx); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("Info before login: %v", err)
	}
	if err := r.Login(ctx, driver.Credentials{Username: Username, Password: "wrong"}); !errors.Is(err, ErrBadLogin) {
		t.Fatalf("bad login: %v", err)
	}
	if err := r.Login(ctx, driver.Credentials{Username: Username, Password: Password}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Info(ctx); err != nil {
		t.Fatal(err)
	}
	if r.LoginAttempts() != 2 {
		t.Errorf("LoginAttempts = %d, want 2", r.LoginAttempts())
	}
	_ = r.Logout(ctx)
	if _, err := r.Probe(ctx); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("Probe after logout: %v", err)
	}
}
