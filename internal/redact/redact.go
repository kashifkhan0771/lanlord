// Package redact hides secrets before text goes into logs, fixtures or reports.
//
// It removes values of secret looking fields (passwords, tokens, session ids,
// cookies, Wi-Fi keys, serial numbers) and public IP addresses. Private, loopback
// and link-local addresses are kept because they help debugging and do not
// identify the user.
package redact

import (
	"net/http"
	"net/netip"
	"regexp"
	"strings"
)

// Mask replaces every redacted value.
const Mask = "REDACTED"

// PublicIPMask replaces every public IP address.
const PublicIPMask = "[public-ip]"

var (
	// key=value pairs in query strings, form bodies and cookies.
	pairRe = regexp.MustCompile(`([A-Za-z0-9_.\-]+)=([^&\s;"',]*)`)
	// "key": "value" pairs in JSON or JS objects.
	jsonStringRe = regexp.MustCompile(`"([^"\\]+)"(\s*:\s*)"((?:[^"\\]|\\.)*)"`)
	// "key": 12345 pairs, since some routers send serials or pins as numbers.
	jsonNumberRe = regexp.MustCompile(`"([^"\\]+)"(\s*:\s*)(-?[0-9][0-9.]*)`)
	// name = "value" assignments in JavaScript, such as
	// var _sessionTmpToken = "\x61\x62...". The value may be hex escaped.
	jsAssignRe = regexp.MustCompile(`\b([A-Za-z_$][A-Za-z0-9_$]*)(\s*=\s*)(["'])((?:\\.|[^"'\\\n])*)(["'])`)
	// TR-069 style XML pairs, as ZTE and others send them:
	// <ParaName>KeyPassphrase</ParaName><ParaValue>...</ParaValue>.
	paraRe = regexp.MustCompile(`(<ParaName>([^<]*)</ParaName>\s*<ParaValue>)([^<]*)(</ParaValue>)`)
	// <Name>value</Name> XML elements without children.
	xmlElemRe = regexp.MustCompile(`<([A-Za-z_][A-Za-z0-9_.\-]*)>([^<]+)</([A-Za-z_][A-Za-z0-9_.\-]*)>`)
	// HTML input tags, whose value attribute often holds a CSRF or session
	// token named by the name or id attribute.
	inputRe     = regexp.MustCompile(`(?i)<input\b[^>]*>`)
	inputNameRe = regexp.MustCompile(`(?i)\b(?:name|id)\s*=\s*["']([^"']*)["']`)
	inputValRe  = regexp.MustCompile(`(?i)(\bvalue\s*=\s*)(["'])([^"']*)(["'])`)
	ipv4Re      = regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)
	ipv6Re      = regexp.MustCompile(`[0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){2,7}`)
)

// Parts of a field name that mean the value is secret. Matched against the
// lower cased name with "_", "-" and "." removed, so "X_HW_Token" and
// "wlan-pre-shared-key" both match.
var secretParts = []string{
	"pass", "pwd", "psk", "presharedkey", "wpakey", "wepkey", "wlankey",
	"token", "session", "sessid", "cookie", "secret", "auth", "csrf",
	"serial", "apikey", "privatekey",
}

// Field names that are only secret as a whole word. As parts they would match
// too much ("key" is in "monkey", "sn" is in "ssnname").
var secretNames = map[string]bool{
	"key": true, "sn": true, "sid": true, "pin": true, "wpspin": true,
}

// IsSecretKey reports whether a field or header name holds a secret value.
func IsSecretKey(name string) bool {
	n := strings.ToLower(name)
	n = strings.NewReplacer("_", "", "-", "", ".", "").Replace(n)
	if secretNames[n] {
		return true
	}
	for _, p := range secretParts {
		if strings.Contains(n, p) {
			return true
		}
	}
	return false
}

// String redacts secret field values and public IP addresses in s.
func String(s string) string {
	s = paraRe.ReplaceAllStringFunc(s, func(m string) string {
		g := paraRe.FindStringSubmatch(m)
		if !IsSecretKey(g[2]) || g[3] == "" {
			return m
		}
		return g[1] + Mask + g[4]
	})
	s = xmlElemRe.ReplaceAllStringFunc(s, func(m string) string {
		g := xmlElemRe.FindStringSubmatch(m)
		if g[1] != g[3] || !IsSecretKey(g[1]) {
			return m
		}
		return "<" + g[1] + ">" + Mask + "</" + g[3] + ">"
	})
	s = inputRe.ReplaceAllStringFunc(s, func(tag string) string {
		secret := false
		for _, g := range inputNameRe.FindAllStringSubmatch(tag, -1) {
			secret = secret || IsSecretKey(g[1])
		}
		if !secret {
			return tag
		}
		return inputValRe.ReplaceAllStringFunc(tag, func(v string) string {
			g := inputValRe.FindStringSubmatch(v)
			if g[3] == "" {
				return v
			}
			return g[1] + g[2] + Mask + g[4]
		})
	})
	s = jsAssignRe.ReplaceAllStringFunc(s, func(m string) string {
		g := jsAssignRe.FindStringSubmatch(m)
		if g[3] != g[5] || g[4] == "" || !IsSecretKey(g[1]) {
			return m
		}
		return g[1] + g[2] + g[3] + Mask + g[5]
	})
	s = jsonStringRe.ReplaceAllStringFunc(s, func(m string) string {
		g := jsonStringRe.FindStringSubmatch(m)
		if !IsSecretKey(g[1]) {
			return m
		}
		return `"` + g[1] + `"` + g[2] + `"` + Mask + `"`
	})
	s = jsonNumberRe.ReplaceAllStringFunc(s, func(m string) string {
		g := jsonNumberRe.FindStringSubmatch(m)
		if !IsSecretKey(g[1]) {
			return m
		}
		return `"` + g[1] + `"` + g[2] + `"` + Mask + `"`
	})
	s = pairRe.ReplaceAllStringFunc(s, func(m string) string {
		g := pairRe.FindStringSubmatch(m)
		if !IsSecretKey(g[1]) || g[2] == "" {
			return m
		}
		return g[1] + "=" + Mask
	})
	s = ipv4Re.ReplaceAllStringFunc(s, maskPublicIP)
	s = ipv6Re.ReplaceAllStringFunc(s, maskPublicIP)
	return s
}

// Header returns a copy of h with secret headers masked and the rest passed
// through String.
func Header(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for name, values := range h {
		masked := make([]string, len(values))
		for i, v := range values {
			if isSecretHeader(name) {
				masked[i] = Mask
			} else {
				masked[i] = String(v)
			}
		}
		out[name] = masked
	}
	return out
}

func isSecretHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie":
		return true
	}
	return IsSecretKey(name)
}

func maskPublicIP(s string) string {
	addr, err := netip.ParseAddr(s)
	if err != nil || !isPublic(addr) {
		return s
	}
	return PublicIPMask
}

func isPublic(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && !isNetmask(a)
}

// isNetmask reports whether a is an IPv4 subnet mask such as 255.255.255.0.
// Those look like public addresses but identify nobody.
func isNetmask(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	b := a.As4()
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	inv := ^v
	return v != 0 && inv&(inv+1) == 0
}
