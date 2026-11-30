package redact

import (
	"fmt"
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

// Replace masks every MAC address in s.
func (m *MACMasker) Replace(s string) string {
	return macRe.ReplaceAllStringFunc(s, func(mac string) string {
		sep := mac[2:3]
		key := strings.ToLower(strings.ReplaceAll(mac, sep, ":"))
		masked, ok := m.seen[key]
		if !ok {
			n := len(m.seen) + 1
			masked = fmt.Sprintf("%s:%02x:%02x:%02x", key[:8], 0xfe, n>>8&0xff, n&0xff)
			m.seen[key] = masked
		}
		if mac != strings.ToLower(mac) {
			masked = strings.ToUpper(masked)
		}
		return strings.ReplaceAll(masked, ":", sep)
	})
}
