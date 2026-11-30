package redact

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"
)

// macRe matches MAC addresses written with ":" or "-" separators.
var macRe = regexp.MustCompile(`\b[0-9A-Fa-f]{2}([:-])[0-9A-Fa-f]{2}(?:[:-][0-9A-Fa-f]{2}){4}\b`)

// MACMasker hides the device part of MAC addresses. It keeps the first three
// bytes (the vendor prefix, which only names the maker) and replaces the rest
// with a counter, so the same MAC always gets the same mask within one
// masker. That keeps captures consistent: a device blocked in one request
// still matches the device list in another.
type MACMasker struct {
	seen map[string]string
}

// NewMACMasker returns an empty MACMasker.
func NewMACMasker() *MACMasker { return &MACMasker{seen: map[string]string{}} }

// Replace masks every MAC address in s, including MACs embedded in IPv6
// addresses (see maskEUI64).
func (m *MACMasker) Replace(s string) string {
	s = macRe.ReplaceAllStringFunc(s, func(mac string) string {
		sep := mac[2:3]
		masked := m.mask(strings.ToLower(strings.ReplaceAll(mac, sep, ":")))
		if mac != strings.ToLower(mac) {
			masked = strings.ToUpper(masked)
		}
		return strings.ReplaceAll(masked, ":", sep)
	})
	return ipv6Re.ReplaceAllStringFunc(s, m.maskEUI64)
}

// mask returns the mask of a lower case, colon separated MAC.
func (m *MACMasker) mask(key string) string {
	masked, ok := m.seen[key]
	if !ok {
		n := len(m.seen) + 1
		masked = fmt.Sprintf("%s:%02x:%02x:%02x", key[:8], 0xfe, n>>8&0xff, n&0xff)
		m.seen[key] = masked
	}
	return masked
}

// maskEUI64 masks the MAC inside an IPv6 address whose interface ID was
// made from it (bytes 11 and 12 are ff:fe, and bit 0x02 of the first byte is
// flipped), as in fe80::a8bb:ccff:fe11:2233 for aa:bb:cc:11:22:33. Other
// text is returned unchanged.
func (m *MACMasker) maskEUI64(s string) string {
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is6() || a.Is4In6() {
		return s
	}
	b := a.As16()
	if b[11] != 0xff || b[12] != 0xfe {
		return s
	}
	mac := net.HardwareAddr{b[8] ^ 0x02, b[9], b[10], b[13], b[14], b[15]}
	masked, err := net.ParseMAC(m.mask(mac.String()))
	if err != nil {
		return s
	}
	b[8], b[9], b[10] = masked[0]^0x02, masked[1], masked[2]
	b[13], b[14], b[15] = masked[3], masked[4], masked[5]
	return netip.AddrFrom16(b).String()
}
