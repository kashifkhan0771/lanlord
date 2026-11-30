package discovery

import (
	"context"
	"errors"
	"net"
	"time"
)

// Locate returns the gateway IP and, when the OS shows it, its MAC. It is the
// cheap check used on every start to see if we are on a known router.
func Locate(ctx context.Context) (ip, mac string, err error) {
	ip, err = Gateway()
	if err != nil {
		return "", "", err
	}
	// Send the gateway a packet first, the OS only lists it in the ARP
	// cache after recent traffic. Whether the port is open does not matter.
	d := net.Dialer{Timeout: time.Second}
	if conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "80")); err == nil {
		_ = conn.Close()
	}
	if entries, err := ARPTable(ctx); err == nil {
		mac = LookupMAC(entries, ip)
	}
	return ip, mac, nil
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
