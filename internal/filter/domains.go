package filter

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// ErrBadDomain is returned for input that is not a website name.
var ErrBadDomain = errors.New("not a valid website name")

// NormalizeDomain turns what a user types into the site's base domain:
// "https://WWW.TikTok.com/foo" becomes "tiktok.com". Unicode names are
// converted to their ASCII form, since that is what routers match on.
func NormalizeDomain(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", ErrBadDomain
		}
		s = u.Host
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "*."), ".")
	s = baseDomain(s)

	ascii, err := idna.Lookup.ToASCII(s)
	if err != nil || !validDomain(ascii) {
		return "", ErrBadDomain
	}
	return ascii, nil
}

// Variants returns the entries to block for a site: the base domain first,
// then the common "www." and "m." hosts. Callers add as many as fit.
func Variants(base string) []string {
	return []string{base, "www." + base, "m." + base}
}

// Site is a base domain with the router entries that belong to it.
type Site struct {
	Domain  string   `json:"domain"`
	Entries []string `json:"entries"`
}

// Group groups router entries by site, keeping the router's order.
func Group(entries []string) []Site {
	var out []Site
	index := map[string]int{}
	for _, e := range entries {
		base := baseDomain(strings.ToLower(e))
		i, ok := index[base]
		if !ok {
			i = len(out)
			index[base] = i
			out = append(out, Site{Domain: base})
		}
		out[i].Entries = append(out[i].Entries, e)
	}
	return out
}

func baseDomain(d string) string {
	for _, prefix := range []string{"www.", "m."} {
		if rest, ok := strings.CutPrefix(d, prefix); ok && strings.Contains(rest, ".") {
			return rest
		}
	}
	return d
}

func validDomain(d string) bool {
	if len(d) > 253 || !strings.Contains(d, ".") {
		return false
	}
	if _, err := netip.ParseAddr(d); err == nil {
		return false // an IP, not a site
	}
	for _, label := range strings.Split(d, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}
