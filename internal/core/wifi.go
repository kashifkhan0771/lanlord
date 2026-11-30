package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
	"github.com/kashifkhan0771/lanlord/internal/wifiscan"
)

// WiFiView is a network as the UI sees it. The password is never in it; it
// is only sent on its own request (Show, QR code).
type WiFiView struct {
	driver.WiFiNetwork
	HasPassword bool `json:"has_password"`
}

// WiFi lists the router's Wi-Fi networks without passwords.
func (m *Manager) WiFi(ctx context.Context) ([]WiFiView, error) {
	var out []WiFiView
	err := m.withWiFi(ctx, func(wc driver.WiFiConfigurer) error {
		nets, err := wc.GetWiFi(ctx)
		if err != nil {
			return err
		}
		for _, n := range nets {
			has := n.Password != ""
			n.Password = ""
			out = append(out, WiFiView{WiFiNetwork: n, HasPassword: has})
		}
		return nil
	})
	return out, err
}

// WiFiPassword returns one network's password, for the Show button.
func (m *Manager) WiFiPassword(ctx context.Context, id string) (string, error) {
	n, err := m.wifiNetwork(ctx, id)
	return n.Password, err
}

// WiFiQR returns a PNG QR code that phones scan to join the network. It
// holds the password, so the server must not let it be cached.
func (m *Manager) WiFiQR(ctx context.Context, id string) ([]byte, error) {
	n, err := m.wifiNetwork(ctx, id)
	if err != nil {
		return nil, err
	}
	code, err := qr.Encode(joinText(n), qr.M)
	if err != nil {
		return nil, err
	}
	code.Scale = 8
	return code.PNG(), nil
}

// joinText is the standard Wi-Fi join string phone cameras understand.
func joinText(n driver.WiFiNetwork) string {
	esc := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	kind := "WPA"
	switch n.Security {
	case driver.SecurityOpen:
		kind = "nopass"
	case driver.SecurityWEP:
		kind = "WEP"
	}
	s := "WIFI:T:" + kind + ";S:" + esc.Replace(n.SSID) + ";"
	if kind != "nopass" {
		s += "P:" + esc.Replace(n.Password) + ";"
	}
	if n.Hidden {
		s += "H:true;"
	}
	return s + ";"
}

// WiFiUpdate changes some fields of one network. Nil fields stay as they are.
type WiFiUpdate struct {
	SSID     *string              `json:"ssid"`
	Password *string              `json:"password"`
	Security *driver.WiFiSecurity `json:"security"`
	Channel  *int                 `json:"channel"`
	Enabled  *bool                `json:"enabled"`
	Hidden   *bool                `json:"hidden"`
}

var securityModes = []driver.WiFiSecurity{
	driver.SecurityOpen, driver.SecurityWEP, driver.SecurityWPA, driver.SecurityWPAWPA2,
	driver.SecurityWPA2, driver.SecurityWPA2WPA3, driver.SecurityWPA3,
}

// UpdateWiFi changes one network, after a snapshot. The snapshot leaves out
// Wi-Fi passwords, because Lanlord keeps no secrets in its database, so a
// rollback restores everything but the password.
func (m *Manager) UpdateWiFi(ctx context.Context, id string, u WiFiUpdate) (WiFiView, error) {
	var view WiFiView
	err := m.withWiFi(ctx, func(wc driver.WiFiConfigurer) error {
		nets, err := wc.GetWiFi(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(nets, func(n driver.WiFiNetwork) bool { return n.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		if nets[i].Guest && !m.can(driver.CapGuestWiFi) {
			return fmt.Errorf("%w: this router does not let Lanlord change the guest network", ErrUnsupported)
		}
		next, err := applyWiFi(nets[i], u)
		if err != nil {
			return err
		}
		if next == nets[i] {
			view = viewOf(next)
			return nil
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapWiFi, "change Wi-Fi "+nets[i].SSID, withoutPasswords(nets)); err != nil {
			return err
		}
		if err := wc.SetWiFi(ctx, next); err != nil {
			return err
		}
		view = viewOf(next)
		return nil
	})
	return view, err
}

func viewOf(n driver.WiFiNetwork) WiFiView {
	has := n.Password != ""
	n.Password = ""
	return WiFiView{WiFiNetwork: n, HasPassword: has}
}

// applyWiFi checks an update against the rules routers enforce, so the user
// gets a clear message instead of a router error.
func applyWiFi(n driver.WiFiNetwork, u WiFiUpdate) (driver.WiFiNetwork, error) {
	if u.SSID != nil {
		s := strings.TrimSpace(*u.SSID)
		if len(s) < 1 || len(s) > 32 {
			return n, fmt.Errorf("%w: a network name is 1 to 32 characters", ErrInvalid)
		}
		n.SSID = s
	}
	if u.Security != nil && *u.Security != n.Security {
		switch {
		case !slices.Contains(securityModes, *u.Security):
			return n, fmt.Errorf("%w: unknown security mode %q", ErrInvalid, *u.Security)
		case *u.Security == driver.SecurityWEP || *u.Security == driver.SecurityWPA:
			return n, fmt.Errorf("%w: %s can be cracked in minutes, pick WPA2 or WPA3", ErrInvalid, strings.ToUpper(string(*u.Security)))
		}
		n.Security = *u.Security
	}
	if u.Password != nil {
		n.Password = *u.Password
	}
	// Only check the password when it or the security changes, so turning
	// on a network with an old style key still works.
	if u.Password != nil || u.Security != nil {
		if n.Security == driver.SecurityOpen {
			n.Password = ""
		} else if !validPassword(n.Password) {
			return n, fmt.Errorf("%w: a Wi-Fi password is 8 to 63 plain characters (letters, numbers, symbols)", ErrInvalid)
		}
	}
	if u.Channel != nil {
		if !validChannel(n.Band, *u.Channel) {
			return n, fmt.Errorf("%w: channel %d is not a %s channel", ErrInvalid, *u.Channel, bandName(n.Band))
		}
		n.Channel = *u.Channel
	}
	if u.Enabled != nil {
		n.Enabled = *u.Enabled
	}
	if u.Hidden != nil {
		n.Hidden = *u.Hidden
	}
	return n, nil
}

func validPassword(p string) bool {
	if len(p) < 8 || len(p) > 63 {
		return false
	}
	for _, c := range p {
		if c < 32 || c > 126 {
			return false
		}
	}
	return true
}

func validChannel(band string, ch int) bool {
	if ch == 0 {
		return true // automatic
	}
	switch band {
	case "2.4ghz":
		return ch >= 1 && ch <= 14
	case "5ghz":
		return ch >= 36 && ch <= 177
	case "6ghz":
		return ch >= 1 && ch <= 233
	}
	return false
}

func bandName(b string) string {
	return map[string]string{"2.4ghz": "2.4 GHz", "5ghz": "5 GHz", "6ghz": "6 GHz"}[b]
}

func withoutPasswords(nets []driver.WiFiNetwork) []driver.WiFiNetwork {
	out := slices.Clone(nets)
	for i := range out {
		out[i].Password = ""
	}
	return out
}

func (m *Manager) wifiNetwork(ctx context.Context, id string) (driver.WiFiNetwork, error) {
	var found driver.WiFiNetwork
	err := m.withWiFi(ctx, func(wc driver.WiFiConfigurer) error {
		nets, err := wc.GetWiFi(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(nets, func(n driver.WiFiNetwork) bool { return n.ID == id })
		if i < 0 {
			return ErrNotFound
		}
		found = nets[i]
		return nil
	})
	return found, err
}

func (m *Manager) withWiFi(ctx context.Context, fn func(driver.WiFiConfigurer) error) error {
	if !m.can(driver.CapWiFi) {
		return ErrUnsupported
	}
	return m.withRouter(ctx, func(r driver.Router) error {
		wc, ok := r.(driver.WiFiConfigurer)
		if !ok {
			return ErrUnsupported
		}
		return fn(wc)
	})
}

// restoreWiFi puts back a Wi-Fi snapshot. Snapshots have no passwords, so
// each network keeps its current one.
func (m *Manager) restoreWiFi(ctx context.Context, r driver.Router, want []driver.WiFiNetwork) error {
	wc, ok := r.(driver.WiFiConfigurer)
	if !ok {
		return ErrUnsupported
	}
	have, err := wc.GetWiFi(ctx)
	if err != nil {
		return err
	}
	for _, w := range want {
		i := slices.IndexFunc(have, func(n driver.WiFiNetwork) bool { return n.ID == w.ID })
		if i < 0 {
			continue // the network no longer exists
		}
		w.Password = have[i].Password
		if w == have[i] {
			continue
		}
		if w.Security != driver.SecurityOpen && w.Password == "" {
			return fmt.Errorf("%w: %s has no password now, so it cannot go back to %s. Set a password first", ErrInvalid, w.SSID, w.Security)
		}
		if w.Guest && !m.can(driver.CapGuestWiFi) {
			continue
		}
		if err := wc.SetWiFi(ctx, w); err != nil {
			return err
		}
	}
	return nil
}

// ChannelReport is a channel scan from this computer, plus the router's
// current channels when Lanlord can read them.
type ChannelReport struct {
	ScannedAt time.Time         `json:"scanned_at"`
	Heard     int               `json:"heard"`
	Advice    []wifiscan.Advice `json:"advice"`
	Router    []WiFiView        `json:"router,omitempty"`
	CanApply  bool              `json:"can_apply"`
}

// ScanChannels listens for nearby networks from this computer. It works on
// any router; reading and changing the router's channel needs the wifi
// capability and the admin password.
func (m *Manager) ScanChannels(ctx context.Context) (ChannelReport, error) {
	if m.opts.WiFiScan == nil {
		return ChannelReport{}, ErrUnsupported
	}
	res, err := m.opts.WiFiScan(ctx)
	if errors.Is(err, wifiscan.ErrUnsupported) {
		return ChannelReport{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if err != nil {
		return ChannelReport{}, fmt.Errorf("Wi-Fi scan failed: %w", err)
	}
	rep := ChannelReport{ScannedAt: m.now(), Heard: len(res.Networks), Advice: wifiscan.Advise(res)}
	if m.can(driver.CapWiFi) && m.Status().State == StateReady {
		if nets, err := m.WiFi(ctx); err == nil {
			rep.Router, rep.CanApply = nets, true
		}
	}
	return rep, nil
}
