package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Router says which router this computer is connected to.
type Router struct {
	IP  string
	MAC string // empty when the OS does not show it
	// PageID identifies the router's login page. It is only read when the
	// MAC is unknown, so two routers at the same IP can still be told apart.
	PageID string
	// Web is the login page PageID was made from.
	Web driver.WebInfo
}

// Key is the stable id Lanlord files the router's data under: the MAC when
// known, else the IP plus the login page id, else the IP alone.
func (r Router) Key() string {
	switch {
	case r.MAC != "":
		return r.MAC
	case r.PageID != "":
		return "ip:" + r.IP + "#" + r.PageID
	}
	return "ip:" + r.IP
}

// Locate finds the router: the gateway IP, its MAC when the OS shows it
// and, without a MAC, its login page id. It is cheap enough to run every
// minute to notice a move to another network.
func Locate(ctx context.Context) (Router, error) {
	ip, err := Gateway()
	if err != nil {
		return Router{}, err
	}
	r := Router{IP: ip}
	// Send the gateway a packet first, the OS only lists it in the ARP
	// cache after recent traffic. Whether the port is open does not matter.
	d := net.Dialer{Timeout: time.Second}
	if conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "80")); err == nil {
		_ = conn.Close()
	}
	if entries, err := ARPTable(ctx); err == nil {
		r.MAC = LookupMAC(entries, ip)
	}
	if r.MAC == "" {
		client := driver.NewClient(ip)
		for _, base := range []string{"http://" + ip, "https://" + ip} {
			if info, err := Web(ctx, client, base); err == nil {
				r.PageID, r.Web = PageID(info), info
				break
			}
		}
	}
	return r, nil
}

// PageID hashes the parts of a login page that stay the same between
// visits and differ between router models: title, script and style names,
// form fields and favicon.
func PageID(w driver.WebInfo) string {
	h := sha256.New()
	for _, part := range [][]string{{w.Title}, w.Assets, w.FormFields, {w.FaviconHash}} {
		for _, s := range part {
			_, _ = h.Write([]byte(s))
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte{1})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// HostMAC returns the MAC of this computer's network interface on the same
// subnet as gatewayIP.
func HostMAC(gatewayIP string) (string, error) {
	iface, err := InterfaceFor(gatewayIP)
	if err != nil {
		return "", err
	}
	if mac := NormalizeMAC(iface.HardwareAddr.String()); mac != "" {
		return mac, nil
	}
	return "", errors.New("the interface to the gateway has no MAC address")
}

// InterfaceFor returns this computer's network interface that is up and on
// the same subnet as gatewayIP.
func InterfaceFor(gatewayIP string) (net.Interface, error) {
	gw := net.ParseIP(gatewayIP)
	if gw == nil {
		return net.Interface{}, errors.New("bad gateway IP")
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return net.Interface{}, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.Contains(gw) {
				return iface, nil
			}
		}
	}
	return net.Interface{}, errors.New("no network interface on the gateway's subnet")
}
