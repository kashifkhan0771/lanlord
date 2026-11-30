// Package diagnostics answers "is it my Wi-Fi, my router or my ISP?". It
// never needs the router password, so it works in every mode.
package diagnostics

import (
	"bufio"
	"io"
	"strings"
)

// Link types.
const (
	LinkWiFi     = "wifi"
	LinkEthernet = "ethernet"
	LinkUnknown  = "unknown"
)

// LinkInfo is this computer's connection to the router.
type LinkInfo struct {
	Interface string `json:"interface"`
	Type      string `json:"type"`
}

// parseHardwarePorts reads macOS `networksetup -listallhardwareports`
// and maps each device (en0) to its port name (Wi-Fi):
//
//	Hardware Port: Wi-Fi
//	Device: en0
//	Ethernet Address: aa:bb:cc:dd:ee:ff
func parseHardwarePorts(r io.Reader) map[string]string {
	out := map[string]string{}
	var port string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(line, "Hardware Port: "); ok {
			port = v
		} else if v, ok := strings.CutPrefix(line, "Device: "); ok && port != "" {
			out[v] = port
			port = ""
		}
	}
	return out
}

// typeFromName guesses the link type from a port or interface name, for
// example "Wi-Fi", "AirPort", "Wireless LAN", "Ethernet" or "USB 10/100 LAN".
func typeFromName(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "wi-fi"), strings.Contains(n, "wifi"), strings.Contains(n, "wireless"),
		strings.Contains(n, "wlan"), strings.Contains(n, "airport"):
		return LinkWiFi
	case strings.Contains(n, "ethernet"), strings.Contains(n, "lan"), strings.Contains(n, "thunderbolt"):
		return LinkEthernet
	}
	return LinkUnknown
}
