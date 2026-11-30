// Package supported builds the list of supported routers from every
// driver's Meta. The same list feeds SUPPORTED_ROUTERS.md, routers.json and
// the in-app page, so the three can never disagree.
package supported

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
)

// Entry is one router model.
type Entry struct {
	Driver    string                            `json:"driver"`
	Vendor    string                            `json:"vendor"`
	Model     string                            `json:"model"`
	Firmware  []string                          `json:"firmware"`
	ISPs      []string                          `json:"isps"`
	Status    driver.Verification               `json:"status"`
	TestedBy  string                            `json:"tested_by,omitempty"`
	LastCheck string                            `json:"last_check,omitempty"`
	Caps      map[driver.CapID]driver.CapStatus `json:"caps"`
	// Example marks the built-in demo router. It shows what an entry looks
	// like and is not a real router; tools reading routers.json should skip it.
	Example bool `json:"example,omitempty"`
}

// List is every supported model, sorted by vendor, model and driver.
type List struct {
	Routers []Entry `json:"routers"`
}

// Build turns driver metadata into a List. Capability states come from each
// driver's declared Caps; one not declared is unsupported. Examples are
// added after the real routers and marked as such.
func Build(metas []driver.Meta, examples ...driver.Meta) List {
	l := List{Routers: entries(metas, false)}
	sortEntries(l.Routers)
	l.Routers = append(l.Routers, entries(examples, true)...)
	return l
}

func entries(metas []driver.Meta, example bool) []Entry {
	out := []Entry{}
	for _, m := range metas {
		caps := map[driver.CapID]driver.CapStatus{}
		for _, id := range driver.AllCaps {
			s := m.Caps[id].Status
			if s == driver.Unknown {
				s = driver.Unsupported
			}
			caps[id] = s
		}
		for _, md := range m.Models {
			out = append(out, Entry{
				Driver:    m.ID,
				Vendor:    m.Vendor,
				Model:     md.Name,
				Firmware:  nonNil(md.Firmware),
				ISPs:      nonNil(md.ISPs),
				Status:    md.Status,
				TestedBy:  md.TestedBy,
				LastCheck: md.LastCheck,
				Caps:      caps,
				Example:   example,
			})
		}
	}
	return out
}

func sortEntries(es []Entry) {
	sort.Slice(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if !strings.EqualFold(a.Vendor, b.Vendor) {
			return strings.ToLower(a.Vendor) < strings.ToLower(b.Vendor)
		}
		if !strings.EqualFold(a.Model, b.Model) {
			return strings.ToLower(a.Model) < strings.ToLower(b.Model)
		}
		return a.Driver < b.Driver
	})
}

// FromDrivers builds the List for registered drivers, plus the built-in
// demo router as the example.
func FromDrivers(rs []driver.Router) List {
	metas := make([]driver.Meta, 0, len(rs))
	for _, r := range rs {
		metas = append(metas, r.Meta())
	}
	return Build(metas, demoMeta())
}

// built lists the features Lanlord has screens for. The demo router can
// fake more, but the example must not promise features the app lacks.
var built = []driver.CapID{
	driver.CapDevices, driver.CapBlockDevice, driver.CapMACFilter,
	driver.CapSiteFilter, driver.CapDNS, driver.CapConfigBackup,
	driver.CapReboot, driver.CapWiFi, driver.CapGuestWiFi, driver.CapSecurity,
}

// demoMeta describes the demo router as Demo mode's "Everything works"
// preset runs it, limited to features Lanlord has built.
func demoMeta() driver.Meta {
	r, err := fake.New("full")
	if err != nil {
		panic(err) // "full" is a fixed preset name
	}
	m := r.Meta()
	caps := map[driver.CapID]driver.Capability{}
	for _, id := range built {
		caps[id] = m.Caps[id]
	}
	m.Caps = caps
	return m
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// JSON returns the list as indented JSON with a trailing newline.
func JSON(l List) ([]byte, error) {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Badges for each verification level.
var badges = map[driver.Verification]string{
	driver.Verified:        "✅ Verified",
	driver.CommunityTested: "🟢 Community tested",
	driver.Experimental:    "🧪 Experimental",
	driver.DetectedOnly:    "🔍 Detected only",
}

// Badge returns the label for a verification level.
func Badge(v driver.Verification) string {
	if b, ok := badges[v]; ok {
		return b
	}
	return "🔍 Detected only"
}

// Short column names for the capability table.
var capNames = map[driver.CapID]string{
	driver.CapDevices:      "Device list",
	driver.CapBlockDevice:  "Block devices",
	driver.CapMACFilter:    "MAC filter",
	driver.CapSiteFilter:   "Site filter",
	driver.CapDNS:          "Category blocker (DNS)",
	driver.CapConfigBackup: "Config backup",
	driver.CapReboot:       "Reboot",
	driver.CapWiFi:         "Wi-Fi",
	driver.CapGuestWiFi:    "Guest Wi-Fi",
	driver.CapSecurity:     "Security settings",
	driver.CapBandwidth:    "Bandwidth",
}

// Markdown renders the list as SUPPORTED_ROUTERS.md.
func Markdown(l List) []byte {
	var b bytes.Buffer
	b.WriteString("# Supported routers\n\n")
	b.WriteString("<!-- Generated by tools/gen-supported from each driver's Meta. Do not edit by hand, run `go generate ./...` instead. -->\n\n")
	b.WriteString("Badges: ✅ Verified (tested by a maintainer on real hardware) · 🟢 Community tested · 🧪 Experimental · 🔍 Detected only.\n")
	b.WriteString("\n")

	var routers, examples []Entry
	for _, e := range l.Routers {
		if e.Example {
			examples = append(examples, e)
		} else {
			routers = append(routers, e)
		}
	}

	if len(routers) == 0 {
		b.WriteString("No routers are supported yet. Lanlord's first drivers are being built.\n\n")
		b.WriteString("Want yours added? See [Capturing your router's web UI](docs/capturing-a-har.md), or open Lanlord and follow \"Learn how to add yours\" on the start page.\n")
	} else {
		table(&b, routers, Badge)
		b.WriteString("\nWorks on a router not listed here, or on a different firmware? Use \"Works on my router\" in Lanlord to send a report.\n")
	}

	if len(examples) > 0 {
		b.WriteString("\n## Example\n\n")
		b.WriteString("Lanlord's built-in demo router. It is not a real router: it shows what a complete entry looks like. Try it with Demo mode on the start page.\n\n")
		table(&b, examples, func(driver.Verification) string { return "🎭 Demo" })
	}
	return b.Bytes()
}

// table writes a short summary table, then one feature list per router.
// A column per feature made the table too wide to read.
func table(b *bytes.Buffer, es []Entry, badge func(driver.Verification) string) {
	b.WriteString("| Router | Firmware | ISPs | Status | Last verified |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, e := range es {
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n",
			cell(e.Vendor+" "+e.Model), cell(strings.Join(e.Firmware, ", ")),
			cell(strings.Join(e.ISPs, ", ")), badge(e.Status), cell(e.LastCheck))
	}
	for _, e := range es {
		fmt.Fprintf(b, "\n**%s %s**\n\n", e.Vendor, e.Model)
		for _, g := range []struct {
			status driver.CapStatus
			label  string
		}{
			{driver.Supported, "✅ Works"},
			{driver.Partial, "⚠️ Partly works"},
			{driver.Unsupported, "❌ Not supported"},
		} {
			var names []string
			for _, id := range driver.AllCaps {
				if e.Caps[id] == g.status {
					names = append(names, capNames[id])
				}
			}
			if len(names) > 0 {
				fmt.Fprintf(b, "- %s: %s\n", g.label, strings.Join(names, ", "))
			}
		}
	}
}

// cell makes a value safe inside a Markdown table cell.
func cell(s string) string {
	if s == "" {
		return "-"
	}
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}
