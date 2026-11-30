package diagnostics

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Step states.
const (
	StepOK      = "ok"
	StepFail    = "fail"
	StepWarn    = "warn"
	StepSkipped = "skipped"
)

// Step is one line of "Check my connection".
type Step struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// Report is the result of Check.
type Report struct {
	Steps     []Step   `json:"steps"`
	Verdict   string   `json:"verdict"`
	Healthy   bool     `json:"healthy"`
	Link      LinkInfo `json:"link"`
	LatencyMS float64  `json:"latency_ms"`
	JitterMS  float64  `json:"jitter_ms"`
	LossPct   float64  `json:"loss_pct"`
}

// qualityProbes is how many connects measure latency, jitter and loss.
const qualityProbes = 10

// probeGap spaces the quality probes out. Tests set it to zero.
var probeGap = 100 * time.Millisecond

// Check walks from this computer outwards and stops explaining at the first
// broken hop, because everything after it fails for the same reason.
func Check(ctx context.Context, p Prober, gatewayIP string) Report {
	var r Report
	add := func(id, title, status, detail string) {
		r.Steps = append(r.Steps, Step{ID: id, Title: title, Status: status, Detail: detail})
	}
	skipRest := func(ids ...[2]string) {
		for _, s := range ids {
			add(s[0], s[1], StepSkipped, "Skipped, an earlier step failed.")
		}
	}
	steps := [][2]string{
		{"link", "This computer's connection"},
		{"router", "Router reachable"},
		{"dns", "Website names (DNS)"},
		{"internet", "Internet reachable"},
		{"quality", "Connection quality"},
	}

	link, err := p.Link(ctx, gatewayIP)
	r.Link = link
	if err != nil || gatewayIP == "" {
		add("link", steps[0][1], StepFail, "No active network connection to a router.")
		skipRest(steps[1:]...)
		r.Verdict = "This computer is not connected to a network. Check Wi-Fi or the network cable."
		return r
	}
	add("link", steps[0][1], StepOK, linkLabel(link))

	rtt, err := reachRouter(ctx, p, gatewayIP)
	if err != nil {
		add("router", steps[1][1], StepFail, "No answer from "+gatewayIP+".")
		skipRest(steps[2:]...)
		r.Verdict = "This computer cannot reach your router."
		if link.Type == LinkWiFi {
			r.Verdict += " Move closer to it or reconnect to the Wi-Fi."
		}
		r.Verdict += " If that does not help, restart the router."
		return r
	}
	add("router", steps[1][1], StepOK, fmt.Sprintf("Answered in %.0f ms.", ms(rtt)))

	dnsErr := p.Resolve(ctx, "example.com")
	target, _, netErr := reachInternet(ctx, p)

	if dnsErr != nil {
		add("dns", steps[2][1], StepFail, "Looking up example.com failed.")
	} else {
		add("dns", steps[2][1], StepOK, "Names resolve.")
	}
	if netErr != nil {
		add("internet", steps[3][1], StepFail, "None of 1.1.1.1, 8.8.8.8 or 9.9.9.9 answered.")
		skipRest(steps[4])
		r.Verdict = "Your router is fine, but the internet connection is down. This is usually your ISP. " +
			"Restart the router, and if it stays down, call your ISP."
		return r
	}
	add("internet", steps[3][1], StepOK, "Reached "+target+".")

	r.LatencyMS, r.JitterMS, r.LossPct = quality(ctx, p, target)
	q := fmt.Sprintf("%.0f ms latency, %.0f ms jitter, %.0f%% loss.", r.LatencyMS, r.JitterMS, r.LossPct)
	unstable := r.LossPct > 5 || r.LatencyMS > 150 || r.JitterMS > 50
	if unstable {
		add("quality", steps[4][1], StepWarn, q)
	} else {
		add("quality", steps[4][1], StepOK, q)
	}

	switch {
	case dnsErr != nil:
		r.Verdict = "The internet works, but looking up website names fails. Your DNS servers have a problem. " +
			"If the Category blocker is on, try turning it off."
	case unstable:
		r.Verdict = "You are online, but the connection is unstable (" + q + ")"
		if link.Type == LinkWiFi {
			r.Verdict += " Wi-Fi is a common cause, try closer to the router or on a cable."
		}
	default:
		r.Verdict = "Everything looks fine."
		r.Healthy = true
	}
	return r
}

// quality connects to target a few times and returns average latency,
// jitter (average change between probes) and loss, all in ms or percent.
func quality(ctx context.Context, p Prober, target string) (latency, jitter, loss float64) {
	var rtts []float64
	failed := 0
	for i := 0; i < qualityProbes; i++ {
		d, err := p.Reach(ctx, target)
		if err != nil {
			failed++
		} else {
			rtts = append(rtts, ms(d))
		}
		select {
		case <-ctx.Done():
			return 0, 0, 100
		case <-time.After(probeGap):
		}
	}
	loss = float64(failed) * 100 / qualityProbes
	if len(rtts) == 0 {
		return 0, 0, loss
	}
	for i, v := range rtts {
		latency += v
		if i > 0 {
			jitter += math.Abs(v - rtts[i-1])
		}
	}
	latency /= float64(len(rtts))
	if len(rtts) > 1 {
		jitter /= float64(len(rtts) - 1)
	}
	return latency, jitter, loss
}

func linkLabel(l LinkInfo) string {
	switch l.Type {
	case LinkWiFi:
		return "Connected over Wi-Fi (" + l.Interface + ")."
	case LinkEthernet:
		return "Connected by cable (" + l.Interface + ")."
	}
	return "Connected (" + l.Interface + ")."
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
