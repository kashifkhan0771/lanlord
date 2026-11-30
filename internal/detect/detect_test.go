package detect

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
)

// scoreDriver is a driver that only returns a fixed score.
type scoreDriver struct {
	driver.Router
	id    string
	score float64
}

func (d scoreDriver) Detect(driver.Fingerprint) float64 { return d.score }
func (d scoreDriver) Meta() driver.Meta                 { return driver.Meta{ID: d.id} }

func TestBest(t *testing.T) {
	a := scoreDriver{id: "a", score: 0.6}
	b := scoreDriver{id: "b", score: 0.9}
	c := scoreDriver{id: "c", score: 0.9}

	got, score := Best(driver.Fingerprint{}, []driver.Router{a, b, c})
	if got == nil || got.Meta().ID != "b" || score != 0.9 {
		t.Errorf("Best = %v %v, want b 0.9 (first of a tie)", got, score)
	}

	low := scoreDriver{id: "low", score: 0.49}
	if got, _ := Best(driver.Fingerprint{}, []driver.Router{low}); got != nil {
		t.Errorf("Best below MinScore = %v, want nil", got.Meta().ID)
	}
	if got, _ := Best(driver.Fingerprint{}, nil); got != nil {
		t.Error("Best with no drivers should be nil")
	}
}

func TestIdentifyBadPasswordLogsInOnce(t *testing.T) {
	r, _ := fake.New("full")
	_, err := Identify(context.Background(), r, 1, driver.Credentials{Username: fake.Username, Password: "wrong"})
	if !errors.Is(err, fake.ErrBadLogin) {
		t.Fatalf("err = %v, want ErrBadLogin", err)
	}
	if n := r.LoginAttempts(); n != 1 {
		t.Fatalf("LoginAttempts = %d, want exactly 1", n)
	}
}

// TestFullFlow runs the whole path a real router takes: fingerprint the login
// page over HTTP, match the driver, log in once and build the profile.
func TestFullFlow(t *testing.T) {
	tests := []struct {
		preset string
		check  func(t *testing.T, caps map[driver.CapID]driver.Capability)
	}{
		{"full", func(t *testing.T, caps map[driver.CapID]driver.Capability) {
			for _, id := range driver.AllCaps {
				if caps[id].Status != driver.Supported {
					t.Errorf("%s = %s, want supported", id, caps[id].Status)
				}
			}
			if caps[driver.CapSiteFilter].Limits["max_entries"] != 64 {
				t.Errorf("site_filter limits = %v", caps[driver.CapSiteFilter].Limits)
			}
		}},
		{"limited", func(t *testing.T, caps map[driver.CapID]driver.Capability) {
			sf := caps[driver.CapSiteFilter]
			if sf.Status != driver.Partial || sf.Limits["max_entries"] != 12 || sf.Limits["https_aware"] != false {
				t.Errorf("site_filter = %+v, want partial with 12 entries, not HTTPS aware", sf)
			}
			// Declared supported, but the live probe found it locked.
			if dns := caps[driver.CapDNS]; dns.Status != driver.Unsupported || !strings.Contains(dns.Note, "locked") {
				t.Errorf("dns = %+v, want unsupported and locked", dns)
			}
			if caps[driver.CapDevices].Status != driver.Supported {
				t.Errorf("devices = %s", caps[driver.CapDevices].Status)
			}
		}},
		{"minimal", func(t *testing.T, caps map[driver.CapID]driver.Capability) {
			for _, id := range driver.AllCaps {
				want := driver.Unsupported
				if id == driver.CapDevices {
					want = driver.Supported
				}
				if caps[id].Status != want {
					t.Errorf("%s = %s, want %s", id, caps[id].Status, want)
				}
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.preset, func(t *testing.T) {
			ctx := context.Background()
			r, err := fake.New(tt.preset)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(r.Handler())
			defer srv.Close()

			fp, err := discovery.Collect(ctx, discovery.Options{Target: strings.TrimPrefix(srv.URL, "http://")})
			if err != nil {
				t.Fatal(err)
			}
			if len(fp.Errors) > 0 {
				t.Fatalf("fingerprint errors: %v", fp.Errors)
			}

			// A driver that does not know this router must lose to the fake.
			other := scoreDriver{id: "other", score: 0.1}
			best, score := Best(fp, []driver.Router{other, r})
			if best != r {
				t.Fatalf("Best picked %v, want fake", best)
			}

			p, err := Identify(ctx, best, score, driver.Credentials{Username: fake.Username, Password: fake.Password})
			if err != nil {
				t.Fatal(err)
			}
			if p.DriverID != fake.ID || p.Info.Model != fake.Model || p.Untested {
				t.Errorf("profile = %+v", p)
			}
			if len(p.Caps) != len(driver.AllCaps) {
				t.Errorf("profile has %d caps, want %d", len(p.Caps), len(driver.AllCaps))
			}
			if r.LoginAttempts() != 1 {
				t.Errorf("LoginAttempts = %d, want 1", r.LoginAttempts())
			}
			tt.check(t, p.Caps)
		})
	}
}

func TestKnownModel(t *testing.T) {
	models := []driver.Model{{Name: "FR-1", Firmware: []string{"1.0.0"}}}
	tests := []struct {
		info driver.RouterInfo
		want bool
	}{
		{driver.RouterInfo{Model: "fr-1", Firmware: "1.0.0"}, true},
		{driver.RouterInfo{Model: "FR-1", Firmware: "2.0.0"}, false},
		{driver.RouterInfo{Model: "FR-2", Firmware: "1.0.0"}, false},
	}
	for _, tt := range tests {
		if got := knownModel(models, tt.info); got != tt.want {
			t.Errorf("knownModel(%+v) = %v, want %v", tt.info, got, tt.want)
		}
	}
}
