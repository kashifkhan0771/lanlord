package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/snapshot"
)

// CheckStatus is the result of one security check.
type CheckStatus string

// Check results. Unknown means Lanlord could not tell, never "fine".
const (
	CheckGood    CheckStatus = "good"
	CheckWarn    CheckStatus = "warn"
	CheckBad     CheckStatus = "bad"
	CheckUnknown CheckStatus = "unknown"
)

// SecurityCheck is one line of the security report.
type SecurityCheck struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Status CheckStatus `json:"status"`
	Detail string      `json:"detail"`
	// Fix is the label of a one-click fix, empty when there is none.
	Fix string `json:"fix,omitempty"`
	// Link points to the screen where the user can fix it by hand.
	Link string `json:"link,omitempty"`
	// Ask is true when the user can answer the check themselves.
	Ask bool `json:"ask,omitempty"`
}

// SecurityReport is the whole check.
type SecurityReport struct {
	CheckedAt time.Time       `json:"checked_at"`
	Checks    []SecurityCheck `json:"checks"`
	Problems  int             `json:"problems"`
}

const settingDefaultPassword = "default_password_answer" // "yes", "no" or empty

// securityFacts is everything the checks look at. Any part can be missing.
type securityFacts struct {
	admin      bool
	noDriver   bool
	settings   *driver.SecuritySettings
	wifi       []driver.WiFiNetwork
	canGuest   bool
	ssdpReply  bool
	ssdpKnown  bool
	scanSecure string // this computer's network security, as the OS words it
	upnpPorts  []PortView
	upnpRead   bool // the router answered UPnP control requests
	answer     string
}

// SecurityCheck runs every check it can. It reads the router only when
// signed in, and falls back to what this computer can see: the UPnP reply
// from discovery and the security of the Wi-Fi this computer is on.
func (m *Manager) SecurityCheck(ctx context.Context) (SecurityReport, error) {
	st := m.Status().State
	f := securityFacts{admin: st == StateReady, noDriver: st == StateGeneric || st == StateNoGateway, canGuest: m.can(driver.CapGuestWiFi)}
	var err error
	if f.answer, err = m.setting(ctx, settingDefaultPassword); err != nil {
		return SecurityReport{}, err
	}

	if f.admin && (m.can(driver.CapSecurity) || m.can(driver.CapWiFi)) {
		err := m.withRouter(ctx, func(r driver.Router) error {
			if sc, ok := r.(driver.SecurityConfigurer); ok && m.can(driver.CapSecurity) {
				s, err := sc.GetSecurity(ctx)
				if err != nil {
					return err
				}
				f.settings = &s
			}
			if wc, ok := r.(driver.WiFiConfigurer); ok && m.can(driver.CapWiFi) {
				nets, err := wc.GetWiFi(ctx)
				if err != nil {
					return err
				}
				f.wifi = nets
			}
			return nil
		})
		if err != nil {
			return SecurityReport{}, err
		}
	}

	if fp, err := m.Fingerprint(ctx); err == nil {
		f.ssdpKnown = true
		f.ssdpReply = fp.SSDP != (driver.SSDPInfo{})
	}
	if u, err := m.UPnP(ctx); err == nil {
		f.upnpRead, f.upnpPorts = true, u.Ports
	}
	if f.wifi == nil && m.opts.WiFiScan != nil {
		if res, err := m.opts.WiFiScan(ctx); err == nil {
			for _, n := range res.Networks {
				if n.Current && n.Security != "" {
					f.scanSecure = n.Security
				}
			}
		}
	}

	rep := SecurityReport{CheckedAt: m.now(), Checks: buildChecks(f)}
	for _, c := range rep.Checks {
		if c.Status == CheckBad || c.Status == CheckWarn {
			rep.Problems++
		}
	}
	return rep, nil
}

// buildChecks turns the facts into the report, in order of how much each
// problem matters.
func buildChecks(f securityFacts) []SecurityCheck {
	needs := "Lanlord cannot read this setting on your router."
	switch {
	case f.noDriver:
		needs = "Checking this needs a driver for your router."
	case !f.admin:
		needs = "Sign in to let Lanlord check this."
	}
	var s driver.SecuritySettings
	if f.settings != nil {
		s = *f.settings
	}
	checks := []SecurityCheck{defaultPasswordCheck(s.DefaultPassword, f.answer)}

	checks = append(checks, onOffCheck("remote_admin", "Remote management", s.RemoteAdmin, needs,
		"The router's admin page can be reached from the internet. Attackers scan for this all day. Turn it off unless your ISP needs it.",
		"Turn off remote management", "Only your home network can reach the admin page."))

	checks = append(checks, onOffCheck("wps", "WPS (push button and PIN pairing)", s.WPS, needs,
		"WPS lets devices join without the password. Its PIN can be guessed in a few hours on many routers.",
		"Turn off WPS", "WPS is off."))

	checks = append(checks, wifiCheck(f), guestCheck(f))

	up := onOffCheck("upnp", "UPnP (automatic port opening)", s.UPnP, needs,
		"Apps on your network can open ports to the internet without asking. Some games and video calls want it, but malware can use it too.",
		"Turn off UPnP", "UPnP is off.")
	if up.Status == CheckBad {
		up.Status = CheckWarn // a trade-off, not a hole
	}
	if s.UPnP == nil && f.ssdpKnown {
		if f.ssdpReply {
			up.Status = CheckWarn
			up.Detail = "Your router answered a UPnP search from this computer, so UPnP is on. Apps on your network can open ports to the internet without asking."
		} else {
			up.Detail = "Your router did not answer a UPnP search from this computer, so UPnP is probably off."
		}
	}
	if s.UPnP == nil && f.upnpRead {
		up.Status = CheckWarn
		up.Detail = "Your router answers UPnP requests from this computer, so UPnP is on. Apps on your network can open ports to the internet without asking."
	}
	if len(f.upnpPorts) > 0 {
		up.Status = CheckWarn
		var open []string
		for _, p := range f.upnpPorts {
			who := p.InternalClient
			if p.Device != "" {
				who = p.Device + " (" + p.InternalClient + ")"
			}
			open = append(open, fmt.Sprintf("%d/%s to %s", p.ExternalPort, p.Protocol, who))
		}
		up.Detail += " Open right now: " + strings.Join(open, ", ") + "."
	} else if f.upnpRead {
		up.Detail += " No ports are open through it right now."
	}
	return append(checks, up)
}

func defaultPasswordCheck(router *bool, answer string) SecurityCheck {
	c := SecurityCheck{ID: "default_password", Title: "Admin password changed from the default"}
	bad := "Anyone on your network who looks up the default for this model can change your router's settings. Change it in the router's own admin page, then sign in to Lanlord with the new one."
	switch {
	case router != nil && *router:
		c.Status, c.Detail = CheckBad, "Your router says its admin password was never changed. "+bad
	case router != nil:
		c.Status, c.Detail = CheckGood, "Your router says the admin password was changed."
	case answer == "yes":
		c.Status, c.Detail, c.Ask = CheckBad, "You said you still use the password from the sticker. "+bad, true
	case answer == "no":
		c.Status, c.Detail, c.Ask = CheckGood, "You said you changed the password from the sticker.", true
	default:
		c.Status, c.Detail, c.Ask = CheckUnknown, "Lanlord cannot tell. Do you still use the admin password printed on the router or given by your ISP?", true
	}
	return c
}

func onOffCheck(id, title string, on *bool, needs, risk, fix, good string) SecurityCheck {
	c := SecurityCheck{ID: id, Title: title}
	switch {
	case on == nil:
		c.Status, c.Detail = CheckUnknown, needs
	case *on:
		c.Status, c.Detail, c.Fix = CheckBad, risk, fix
	default:
		c.Status, c.Detail = CheckGood, good
	}
	return c
}

var weakModes = map[driver.WiFiSecurity]CheckStatus{
	driver.SecurityOpen:    CheckBad,
	driver.SecurityWEP:     CheckBad,
	driver.SecurityWPA:     CheckBad,
	driver.SecurityWPAWPA2: CheckWarn,
}

func wifiCheck(f securityFacts) SecurityCheck {
	c := SecurityCheck{ID: "wifi_encryption", Title: "Wi-Fi encryption", Link: "#/wifi"}
	if f.wifi != nil {
		c.Status, c.Detail = CheckGood, "Your Wi-Fi uses WPA2 or newer."
		var weak []string
		fixable := false
		for _, n := range f.wifi {
			st, isWeak := weakModes[n.Security]
			if n.Guest || !n.Enabled || !isWeak {
				continue
			}
			weak = append(weak, n.SSID+" ("+strings.ToUpper(string(n.Security))+")")
			if st == CheckBad || c.Status == CheckGood {
				c.Status = st
			}
			if n.Security != driver.SecurityOpen && n.Security != driver.SecurityWEP && validPassword(n.Password) {
				fixable = true
			}
		}
		if len(weak) > 0 {
			c.Detail = "Weak security on " + strings.Join(weak, ", ") + ". WEP and WPA can be cracked in minutes, and mixed WPA/WPA2 still allows the old WPA. Most devices from the last ten years support WPA2."
			if fixable {
				c.Fix = "Switch to WPA2"
			}
		}
		return c
	}
	sec := strings.ToUpper(f.scanSecure)
	switch {
	case sec == "":
		c.Status, c.Detail = CheckUnknown, "Lanlord cannot read your Wi-Fi settings. Sign in, or connect this computer to your Wi-Fi so it can see the network's security."
	case strings.Contains(sec, "WEP") || sec == "NONE" || strings.Contains(sec, "OPEN"):
		c.Status, c.Detail = CheckBad, "The Wi-Fi this computer is on uses "+f.scanSecure+". Anyone nearby can join or read the traffic. Switch it to WPA2 in the router's settings."
	case strings.Contains(sec, "WPA/WPA2") || (strings.Contains(sec, "WPA") && !strings.Contains(sec, "WPA2") && !strings.Contains(sec, "WPA3")):
		c.Status, c.Detail = CheckWarn, "The Wi-Fi this computer is on uses "+f.scanSecure+", which still allows the old WPA. Switch it to WPA2 in the router's settings."
	default:
		c.Status, c.Detail = CheckGood, "The Wi-Fi this computer is on uses "+f.scanSecure+". Lanlord checked only this network."
	}
	return c
}

func guestCheck(f securityFacts) SecurityCheck {
	c := SecurityCheck{ID: "guest_open", Title: "Guest network", Link: "#/wifi"}
	if f.wifi == nil {
		c.Status, c.Detail = CheckUnknown, "Sign in to let Lanlord check the guest network."
		if f.noDriver {
			c.Detail = "Checking the guest network needs a driver for your router."
		}
		return c
	}
	c.Status, c.Detail = CheckGood, "The guest network is off or has a password."
	for _, n := range f.wifi {
		if n.Guest && n.Enabled && n.Security == driver.SecurityOpen {
			c.Status = CheckBad
			c.Detail = n.SSID + " is on with no password. Anyone nearby can use your internet, and what they do traces back to you."
			if f.canGuest {
				c.Fix = "Turn off the guest network"
			}
		}
	}
	return c
}

// SetDefaultPasswordAnswer stores the user's own answer to the default
// password question.
func (m *Manager) SetDefaultPasswordAnswer(ctx context.Context, stillDefault bool) error {
	v := "no"
	if stillDefault {
		v = "yes"
	}
	return m.setSetting(ctx, settingDefaultPassword, v)
}

// FixSecurity applies one check's one-click fix. Router settings are
// snapshotted first; Wi-Fi fixes go through UpdateWiFi, which snapshots too.
func (m *Manager) FixSecurity(ctx context.Context, id string) error {
	off := false
	switch id {
	case "wps":
		return m.setSecurity(ctx, "turn off WPS", driver.SecuritySettings{WPS: &off})
	case "remote_admin":
		return m.setSecurity(ctx, "turn off remote management", driver.SecuritySettings{RemoteAdmin: &off})
	case "upnp":
		return m.setSecurity(ctx, "turn off UPnP", driver.SecuritySettings{UPnP: &off})
	case "wifi_encryption":
		return m.fixWiFiEncryption(ctx)
	case "guest_open":
		nets, err := m.WiFi(ctx)
		if err != nil {
			return err
		}
		for _, n := range nets {
			if n.Guest && n.Enabled && n.Security == driver.SecurityOpen {
				if _, err := m.UpdateWiFi(ctx, n.ID, WiFiUpdate{Enabled: &off}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return fmt.Errorf("%w: %q has no one-click fix", ErrInvalid, id)
}

func (m *Manager) setSecurity(ctx context.Context, reason string, s driver.SecuritySettings) error {
	if !m.can(driver.CapSecurity) {
		return ErrUnsupported
	}
	return m.withRouter(ctx, func(r driver.Router) error {
		sc, ok := r.(driver.SecurityConfigurer)
		if !ok {
			return ErrUnsupported
		}
		cur, err := sc.GetSecurity(ctx)
		if err != nil {
			return err
		}
		if err := snapshot.Save(ctx, m.opts.DB, m.routerKey(), m.now(), driver.CapSecurity, reason, cur); err != nil {
			return err
		}
		return sc.SetSecurity(ctx, s)
	})
}

// fixWiFiEncryption moves WPA and mixed WPA/WPA2 networks to WPA2. Open and
// WEP networks need a new password, so they are left to the Wi-Fi page.
func (m *Manager) fixWiFiEncryption(ctx context.Context) error {
	var targets []string
	err := m.withWiFi(ctx, func(wc driver.WiFiConfigurer) error {
		nets, err := wc.GetWiFi(ctx)
		if err != nil {
			return err
		}
		for _, n := range nets {
			if !n.Guest && n.Enabled && slices.Contains([]driver.WiFiSecurity{driver.SecurityWPA, driver.SecurityWPAWPA2}, n.Security) && validPassword(n.Password) {
				targets = append(targets, n.ID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return fmt.Errorf("%w: nothing to switch automatically. Open or WEP networks need a new password on the Wi-Fi page", ErrInvalid)
	}
	wpa2 := driver.SecurityWPA2
	for _, id := range targets {
		if _, err := m.UpdateWiFi(ctx, id, WiFiUpdate{Security: &wpa2}); err != nil {
			return err
		}
	}
	return nil
}

// restoreSecurity puts back a security snapshot.
func (m *Manager) restoreSecurity(ctx context.Context, r driver.Router, s driver.SecuritySettings) error {
	sc, ok := r.(driver.SecurityConfigurer)
	if !ok {
		return ErrUnsupported
	}
	s.DefaultPassword = nil
	return sc.SetSecurity(ctx, s)
}
