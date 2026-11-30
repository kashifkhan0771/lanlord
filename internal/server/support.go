package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strings"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/core"
	"github.com/kashifkhan0771/lanlord/internal/redact"
	"github.com/kashifkhan0771/lanlord/internal/supported"
)

// issuesURL is where reports are filed.
const issuesURL = "https://github.com/kashifkhan0771/lanlord/issues/new"

// supportedList serves the supported routers list, built from the drivers
// compiled into this binary. The demo's fake router is never in it.
func (a *api) supportedList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, supported.FromDrivers(driver.All()))
}

// reportBody is a redacted report about the user's router, plus a link that
// opens a pre-filled GitHub issue. Nothing is sent anywhere by Lanlord: the
// user reads the text and decides whether to submit the issue.
type reportBody struct {
	Kind     string `json:"kind"` // "add_router" or "works"
	Title    string `json:"title"`
	Text     string `json:"text"`
	IssueURL string `json:"issue_url"`
}

func (a *api) report(w http.ResponseWriter, r *http.Request) {
	m, demo := a.modes.Current()
	if demo != "" {
		writeError(w, http.StatusConflict, "demo", "reports describe your real router, so they are off in demo mode")
		return
	}
	fp, err := m.Fingerprint(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	rep := buildReport(a.version, m.Status(), fp, m.LastCapture())
	writeJSON(w, http.StatusOK, rep)
}

// buildReport writes the report text. Device MACs keep only the maker part,
// public IPs and secret looking values are masked, and this computer's own
// MAC is left out.
func buildReport(version string, st core.Status, fp driver.Fingerprint, capture *core.Capture) reportBody {
	macs := redact.NewMACMasker()
	clean := func(s string) string { return macs.Replace(redact.String(s)) }

	var b strings.Builder
	fmt.Fprintf(&b, "Lanlord: %s\nOS: %s/%s\nGateway: %s\n", version, runtime.GOOS, runtime.GOARCH, st.GatewayIP)

	rep := reportBody{Kind: "add_router", Title: "Add support for my router"}
	if p := st.Profile; p != nil && st.DriverID != "" && st.DriverID != "generic" {
		rep.Kind = "works"
		name := strings.TrimSpace(strings.Join([]string{p.Info.Vendor, p.Info.Model}, " "))
		rep.Title = "Works on my router: " + name
		fmt.Fprintf(&b, "Driver: %s (state %s)\nRouter: %s\nFirmware: %s\nHardware: %s\nISP: %s\nUntested firmware: %t\n",
			st.DriverID, st.State, name, p.Info.Firmware, p.Info.Hardware, p.Info.ISP, p.Untested)
		b.WriteString("Capabilities:\n")
		ids := make([]string, 0, len(p.Caps))
		for id := range p.Caps {
			ids = append(ids, string(id))
		}
		sort.Strings(ids)
		for _, id := range ids {
			c := p.Caps[driver.CapID(id)]
			status := string(c.Status)
			if status == "" {
				status = "unknown"
			}
			fmt.Fprintf(&b, "  %s: %s\n", id, status)
		}
	} else {
		b.WriteString("Driver: none matched\n")
	}

	if capture != nil {
		names := make([]string, 0, len(capture.Steps))
		for step := range capture.Steps {
			names = append(names, step)
		}
		sort.Strings(names)
		parts := make([]string, 0, len(names))
		for _, step := range names {
			parts = append(parts, fmt.Sprintf("%s %d", step, capture.Steps[step]))
		}
		fmt.Fprintf(&b, "Recording: %s, %d requests (%s). Attached to this issue.\n", capture.File, capture.Requests, strings.Join(parts, ", "))
	}

	js, _ := json.MarshalIndent(fp, "", "  ") // a plain struct, cannot fail
	b.WriteString("Fingerprint:\n")
	b.Write(js)
	b.WriteString("\n")
	rep.Text = clean(b.String()) // once: masking a masked MAC would mask it again

	q := url.Values{}
	q.Set("title", rep.Title)
	if rep.Kind == "works" {
		q.Set("template", "works-on-my-router.yml")
	} else {
		q.Set("template", "add-router.yml")
	}
	q.Set("report", rep.Text)
	rep.IssueURL = issuesURL + "?" + q.Encode()
	return rep
}
