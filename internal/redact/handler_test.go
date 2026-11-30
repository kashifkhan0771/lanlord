package redact

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(NewHandler(slog.NewTextHandler(&buf, nil))).With("session", "abc123")
	log.Warn("login failed for aa:bb:cc:dd:ee:ff at 203.0.113.7",
		"err", errors.New("GET http://192.168.1.1/x?token=s3cret: 401"),
		"password", "hunter2",
		"router", slog.GroupValue(slog.String("wan", "198.51.100.2"), slog.Int("port", 80)),
		"count", 3)
	out := buf.String()
	for _, leak := range []string{"abc123", "dd:ee:ff", "203.0.113.7", "s3cret", "hunter2", "198.51.100.2"} {
		if strings.Contains(out, leak) {
			t.Errorf("log leaks %q: %s", leak, out)
		}
	}
	for _, keep := range []string{"aa:bb:cc:xx:xx:xx", "192.168.1.1", "count=3", "router.port=80"} {
		if !strings.Contains(out, keep) {
			t.Errorf("log lost %q: %s", keep, out)
		}
	}
}
