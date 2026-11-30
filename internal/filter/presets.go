// Package filter holds website blocking logic that does not depend on a
// router: Category Blocker presets, domain clean-up and DNS verification.
package filter

import "slices"

// Preset is a public filtering DNS resolver the Category Blocker can set on
// the router. Kept as data so presets are easy to review and update.
type Preset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Provider    string   `json:"provider"`
	Description string   `json:"description"`
	Servers     []string `json:"servers"`
	// TestDomain is a domain this preset blocks, used to check the filter
	// is live. Empty when we know of no stable one.
	TestDomain string `json:"-"`
}

// Presets in display order. Off is not a preset: it restores the router's
// original DNS.
var Presets = []Preset{
	{
		ID:          "malware",
		Name:        "Malware only",
		Provider:    "Cloudflare for Families",
		Description: "Blocks known malware and phishing sites.",
		Servers:     []string{"1.1.1.2", "1.0.0.2"},
	},
	{
		ID:          "adult",
		Name:        "Adult + malware",
		Provider:    "Cloudflare for Families",
		Description: "Blocks adult sites, malware and phishing.",
		Servers:     []string{"1.1.1.3", "1.0.0.3"},
		TestDomain:  "pornhub.com",
	},
	{
		ID:          "family",
		Name:        "Strict family",
		Provider:    "CleanBrowsing Family",
		Description: "Blocks adult sites, proxies and VPNs, and turns on safe search.",
		Servers:     []string{"185.228.168.168", "185.228.169.168"},
		TestDomain:  "pornhub.com",
	},
	{
		ID:          "ads",
		Name:        "Family + ads",
		Provider:    "AdGuard DNS Family",
		Description: "Blocks adult sites, ads and trackers, and turns on safe search.",
		Servers:     []string{"94.140.14.15", "94.140.15.16"},
		TestDomain:  "pornhub.com",
	},
}

// PresetByID returns the preset with id.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// MatchPreset returns the preset whose servers are exactly servers, in any
// order. It tells us which preset is on, even after a restart.
func MatchPreset(servers []string) (Preset, bool) {
	got := slices.Clone(servers)
	slices.Sort(got)
	for _, p := range Presets {
		want := slices.Clone(p.Servers)
		slices.Sort(want)
		if slices.Equal(got, want) {
			return p, true
		}
	}
	return Preset{}, false
}
