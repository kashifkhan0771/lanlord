package discovery

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// ARPEntry is one IP to MAC mapping from the OS ARP table.
type ARPEntry struct {
	IP  string
	MAC string
}

// LookupMAC returns the MAC for ip, or "" when it is not in entries.
func LookupMAC(entries []ARPEntry, ip string) string {
	for _, e := range entries {
		if e.IP == ip {
			return e.MAC
		}
	}
	return ""
}

// "? (192.168.1.1) at a4:2b:b0:1:2:3 on en0 ifscope [ethernet]"
var bsdARPRe = regexp.MustCompile(`\(([0-9.]+)\) at ([0-9A-Fa-f:]+)`)

// parseARPBSD parses `arp -an` output from macOS and the BSDs.
func parseARPBSD(r io.Reader) []ARPEntry {
	var out []ARPEntry
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		m := bsdARPRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		if mac := NormalizeMAC(m[2]); mac != "" {
			out = append(out, ARPEntry{IP: m[1], MAC: mac})
		}
	}
	return out
}

// parseProcNetARP parses /proc/net/arp on Linux:
//
//	IP address       HW type     Flags       HW address            Mask     Device
//	192.168.1.1      0x1         0x2         a4:2b:b0:12:34:56     *        wlan0
func parseProcNetARP(r io.Reader) []ARPEntry {
	var out []ARPEntry
	sc := bufio.NewScanner(r)
	sc.Scan() // header
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		// Flags 0x0 means the entry is incomplete.
		if f[2] == "0x0" {
			continue
		}
		if mac := NormalizeMAC(f[3]); mac != "" {
			out = append(out, ARPEntry{IP: f[0], MAC: mac})
		}
	}
	return out
}

// parseARPWindows parses `arp -a` output on Windows:
//
//	192.168.1.1           a4-2b-b0-12-34-56     dynamic
func parseARPWindows(r io.Reader) []ARPEntry {
	var out []ARPEntry
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 || strings.Count(f[0], ".") != 3 {
			continue
		}
		if mac := NormalizeMAC(f[1]); mac != "" {
			out = append(out, ARPEntry{IP: f[0], MAC: mac})
		}
	}
	return out
}

// NormalizeMAC turns "A4-2B-B0-1-2-3" or "a4:2b:b0:01:02:03" into
// "a4:2b:b0:01:02:03". It returns "" for anything that is not a usable
// unicast MAC, including all zeros, broadcast and multicast.
func NormalizeMAC(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ':' || r == '-' })
	if len(parts) != 6 {
		return ""
	}
	var b strings.Builder
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 16, 8)
		if err != nil {
			return ""
		}
		if i > 0 {
			b.WriteByte(':')
		}
		if n < 0x10 {
			b.WriteByte('0')
		}
		b.WriteString(strconv.FormatUint(n, 16))
	}
	mac := b.String()
	first, _ := strconv.ParseUint(parts[0], 16, 8)
	// The low bit of the first octet marks multicast, which covers broadcast too.
	if mac == "00:00:00:00:00:00" || first&1 == 1 {
		return ""
	}
	return mac
}
