package fake

import (
	"context"
	"errors"
	"slices"

	"github.com/kashifkhan0771/lanlord/driver"
)

func seedWiFi() []driver.WiFiNetwork {
	return []driver.WiFiNetwork{
		{ID: "main-2g", Band: "2.4ghz", SSID: "FakeNet", Password: "fakenet-secret", Security: driver.SecurityWPAWPA2, Channel: 6, Enabled: true},
		{ID: "main-5g", Band: "5ghz", SSID: "FakeNet-5G", Password: "fakenet-secret", Security: driver.SecurityWPA2, Channel: 36, Enabled: true},
		{ID: "guest", Band: "2.4ghz", SSID: "FakeNet-Guest", Password: "", Security: driver.SecurityOpen, Channel: 6, Enabled: false, Guest: true},
	}
}

// GetWiFi implements driver.WiFiConfigurer.
func (r *Router) GetWiFi(_ context.Context) ([]driver.WiFiNetwork, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapWiFi); err != nil {
		return nil, err
	}
	return slices.Clone(r.wifi), nil
}

// SetWiFi implements driver.WiFiConfigurer.
func (r *Router) SetWiFi(_ context.Context, n driver.WiFiNetwork) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapWiFi); err != nil {
		return err
	}
	i := slices.IndexFunc(r.wifi, func(w driver.WiFiNetwork) bool { return w.ID == n.ID })
	if i < 0 {
		return errors.New("fake: no such Wi-Fi network")
	}
	if r.wifi[i].Guest {
		if err := r.check(driver.CapGuestWiFi); err != nil {
			return err
		}
	}
	// The ID, band and guest flag are fixed by the hardware.
	n.Band, n.Guest = r.wifi[i].Band, r.wifi[i].Guest
	r.wifi[i] = n
	return nil
}

// WiFiState returns the Wi-Fi networks without needing a login, for tests.
func (r *Router) WiFiState() []driver.WiFiNetwork {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.wifi)
}
