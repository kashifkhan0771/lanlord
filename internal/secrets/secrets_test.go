package secrets

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestRoundTrip(t *testing.T) {
	// Use the in-memory keyring so tests never touch the real keychain.
	keyring.MockInit()

	if _, err := Get("router"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get on empty keyring: err = %v, want ErrNotFound", err)
	}
	if err := Set("router", "hunter2"); err != nil {
		t.Fatal(err)
	}
	got, err := Get("router")
	if err != nil || got != "hunter2" {
		t.Fatalf("Get = %q, %v; want hunter2, nil", got, err)
	}
	if err := Delete("router"); err != nil {
		t.Fatal(err)
	}
	if err := Delete("router"); err != nil {
		t.Fatalf("second Delete should not fail: %v", err)
	}
	if _, err := Get("router"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete: err = %v, want ErrNotFound", err)
	}
}
