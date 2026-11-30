package supported

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kashifkhan0771/lanlord/driver"
)

func sampleMetas() []driver.Meta {
	return []driver.Meta{
		{
			ID:     "zyx",
			Vendor: "Zyx",
			Models: []driver.Model{{Name: "Z-100", Firmware: []string{"2.0"}, Status: driver.Experimental}},
		},
		{
			ID:     "acme",
			Vendor: "Acme",
			Models: []driver.Model{
				{Name: "B|200", Firmware: []string{"1.0", "1.1"}, ISPs: []string{"Example ISP"}, Status: driver.Verified, TestedBy: "maintainer", LastCheck: "2026-11-30"},
				{Name: "A-100", Status: driver.CommunityTested},
			},
			Caps: map[driver.CapID]driver.Capability{
				driver.CapDevices:    {Status: driver.Supported},
				driver.CapSiteFilter: {Status: driver.Partial},
			},
		},
	}
}

func TestBuildSortsAndFills(t *testing.T) {
	l := Build(sampleMetas())
	var got []string
	for _, e := range l.Routers {
		got = append(got, e.Vendor+" "+e.Model)
	}
	if strings.Join(got, ",") != "Acme A-100,Acme B|200,Zyx Z-100" {
		t.Errorf("order = %v", got)
	}
	a := l.Routers[0]
	if a.Caps[driver.CapDevices] != driver.Supported || a.Caps[driver.CapSiteFilter] != driver.Partial || a.Caps[driver.CapReboot] != driver.Unsupported {
		t.Errorf("caps = %v", a.Caps)
	}
	if a.Firmware == nil || a.ISPs == nil {
		t.Error("empty lists must be [] in JSON, not null")
	}
}

func TestJSON(t *testing.T) {
	b, err := JSON(Build(sampleMetas()))
	if err != nil {
		t.Fatal(err)
	}
	var back List
	if err := json.Unmarshal(b, &back); err != nil || len(back.Routers) != 3 || back.Routers[1].Status != driver.Verified {
		t.Errorf("round trip = %+v, %v", back, err)
	}
	if !strings.HasSuffix(string(b), "}\n") {
		t.Error("want a trailing newline")
	}
}

func TestMarkdown(t *testing.T) {
	md := string(Markdown(Build(sampleMetas())))
	for _, want := range []string{
		"| Acme B\\|200 | 1.0, 1.1 | Example ISP | ✅ Verified | 2026-11-30 |",
		"| Zyx Z-100 | 2.0 | - | 🧪 Experimental | - |",
		"- ✅ Works: Device list\n- ⚠️ Partly works: Site filter\n- ❌ Not supported: Block devices,",
		"Do not edit by hand",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q\n%s", want, md)
		}
	}
	empty := string(Markdown(Build(nil)))
	if !strings.Contains(empty, "No routers are supported yet") {
		t.Errorf("empty list markdown = %s", empty)
	}
}

func TestExampleListedLastAndMarked(t *testing.T) {
	l := FromDrivers(nil)
	if len(l.Routers) != 1 {
		t.Fatalf("want only the demo example, got %+v", l.Routers)
	}
	e := l.Routers[0]
	if !e.Example || e.Driver != "fake" || e.Caps[driver.CapDevices] != driver.Supported {
		t.Errorf("example = %+v", e)
	}
	md := string(Markdown(l))
	if !strings.Contains(md, "No routers are supported yet") || !strings.Contains(md, "## Example") || !strings.Contains(md, "🎭 Demo") {
		t.Errorf("markdown:\n%s", md)
	}

	// Real routers come first, sorted; the example stays last.
	l = Build(sampleMetas(), sampleMetas()[0])
	if last := l.Routers[len(l.Routers)-1]; !last.Example || l.Routers[0].Example {
		t.Errorf("order = %+v", l.Routers)
	}
}

func TestFakeNeverRegistered(t *testing.T) {
	for _, r := range driver.All() {
		if r.Meta().ID == "fake" {
			t.Fatal("the fake driver must not be registered, it would match real routers")
		}
	}
}
