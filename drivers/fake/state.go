package fake

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
)

// HostMAC is the fake network's "this computer", the machine running Lanlord.
const HostMAC = "3c:22:fb:10:20:30"

// seedDevices is what every fake router starts with. Two use random
// (locally administered) MACs, like phones with private Wi-Fi addresses.
var seedDevices = []driver.Device{
	{MAC: HostMAC, IP: "192.168.1.10", Hostname: "my-laptop", Conn: driver.Conn5GHz},
	{MAC: "a4:83:e7:11:22:33", IP: "192.168.1.11", Hostname: "iPhone", Conn: driver.Conn5GHz},
	{MAC: "da:a1:19:44:55:66", IP: "192.168.1.12", Hostname: "Pixel-8", Conn: driver.Conn5GHz},
	{MAC: "fc:a6:67:01:02:03", IP: "192.168.1.13", Hostname: "echo-dot", Conn: driver.Conn24GHz},
	{MAC: "b8:27:eb:aa:bb:cc", IP: "192.168.1.14", Hostname: "raspberrypi", Conn: driver.ConnWired},
	{MAC: "00:1a:11:de:ad:01", IP: "192.168.1.15", Hostname: "chromecast", Conn: driver.Conn24GHz},
	{MAC: "4c:cc:6a:12:34:56", IP: "192.168.1.16", Hostname: "desktop-pc", Conn: driver.ConnWired},
	{MAC: "6e:0b:5f:77:88:99", IP: "192.168.1.17", Hostname: "", Conn: driver.Conn24GHz},
}

// Join adds a device to the fake network, so tests and demos can trigger a
// "new device" alert.
func (r *Router) Join(d driver.Device) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devices = append(r.devices, d)
}

// ListDevices implements driver.DeviceLister. Like most routers, it only
// shows devices that are connected, so blocked ones disappear.
func (r *Router) ListDevices(_ context.Context) ([]driver.Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapDevices); err != nil {
		return nil, err
	}
	var out []driver.Device
	for _, d := range r.devices {
		if r.allowedLocked(d.MAC) {
			out = append(out, d)
		}
	}
	return out, nil
}

// BlockMAC implements driver.DeviceBlocker with a MAC filter entry, the way
// ISP routers usually do it.
func (r *Router) BlockMAC(_ context.Context, mac string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapBlockDevice); err != nil {
		return err
	}
	mac = strings.ToLower(mac)
	switch r.filter.Mode {
	case driver.MACFilterAllowlist:
		r.filter.Entries = slices.DeleteFunc(r.filter.Entries, func(e string) bool { return e == mac })
		return nil
	case driver.MACFilterOff:
		r.filter = driver.MACFilter{Mode: driver.MACFilterBlocklist}
	}
	return r.addEntryLocked(mac)
}

// UnblockMAC implements driver.DeviceBlocker.
func (r *Router) UnblockMAC(_ context.Context, mac string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapBlockDevice); err != nil {
		return err
	}
	mac = strings.ToLower(mac)
	switch r.filter.Mode {
	case driver.MACFilterBlocklist:
		r.filter.Entries = slices.DeleteFunc(r.filter.Entries, func(e string) bool { return e == mac })
	case driver.MACFilterAllowlist:
		return r.addEntryLocked(mac)
	}
	return nil
}

// GetMACFilter implements driver.MACFilterer.
func (r *Router) GetMACFilter(_ context.Context) (driver.MACFilter, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapMACFilter); err != nil {
		return driver.MACFilter{}, err
	}
	return driver.MACFilter{Mode: r.filter.Mode, Entries: slices.Clone(r.filter.Entries)}, nil
}

// SetMACFilter implements driver.MACFilterer. It enforces the preset's
// modes and entry limit like a real router would.
func (r *Router) SetMACFilter(_ context.Context, f driver.MACFilter) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapMACFilter); err != nil {
		return err
	}
	if f.Mode != driver.MACFilterOff && !slices.Contains(r.modesLocked(), string(f.Mode)) {
		return fmt.Errorf("fake: mode %q not supported", f.Mode)
	}
	if limit := r.maxEntriesLocked(); limit > 0 && len(f.Entries) > limit {
		return driver.ErrListFull
	}
	entries := make([]string, len(f.Entries))
	for i, e := range f.Entries {
		entries[i] = strings.ToLower(e)
	}
	r.filter = driver.MACFilter{Mode: f.Mode, Entries: entries}
	return nil
}

// check fails when not logged in or when the preset does not support id.
// Callers hold r.mu.
func (r *Router) check(id driver.CapID) error {
	if !r.loggedIn {
		return ErrNotLoggedIn
	}
	switch r.capLocked(id).Status {
	case driver.Supported, driver.Partial:
		return nil
	}
	return driver.ErrUnsupported
}

func (r *Router) capLocked(id driver.CapID) driver.Capability {
	if c, ok := r.preset.Probed[id]; ok {
		return c
	}
	return r.preset.Declared[id]
}

func (r *Router) maxEntriesLocked() int {
	n, _ := r.capLocked(driver.CapMACFilter).Limits["max_entries"].(int)
	return n
}

func (r *Router) modesLocked() []string {
	modes, _ := r.capLocked(driver.CapMACFilter).Limits["modes"].([]string)
	return modes
}

func (r *Router) addEntryLocked(mac string) error {
	if slices.Contains(r.filter.Entries, mac) {
		return nil
	}
	if limit := r.maxEntriesLocked(); limit > 0 && len(r.filter.Entries) >= limit {
		return driver.ErrListFull
	}
	r.filter.Entries = append(r.filter.Entries, mac)
	return nil
}

func (r *Router) allowedLocked(mac string) bool {
	switch r.filter.Mode {
	case driver.MACFilterBlocklist:
		return !slices.Contains(r.filter.Entries, mac)
	case driver.MACFilterAllowlist:
		return slices.Contains(r.filter.Entries, mac)
	}
	return true
}
