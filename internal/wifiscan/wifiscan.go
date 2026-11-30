// Package wifiscan lists nearby Wi-Fi networks from this computer, using the
// tool each OS ships with, and suggests a less crowded channel. It needs no
// router driver: it only listens, like any device choosing a network.
package wifiscan

import (
	"bufio"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrUnsupported means this OS has no scan tool Lanlord knows.
var ErrUnsupported = errors.New("Wi-Fi scanning is not supported on this system")

// Network is one network heard nearby.
type Network struct {
	SSID     string `json:"ssid,omitempty"` // may be hidden by the OS
	Channel  int    `json:"channel"`
	Band     string `json:"band"`     // "2.4ghz", "5ghz" or "6ghz"
	Strength int    `json:"strength"` // 0 to 100, 0 when unknown
	Current  bool   `json:"current"`  // the network this computer is on
	// Security is the OS's own wording, for example "WPA2 Personal".
	Security string `json:"security,omitempty"`
}

// Result is one scan.
type Result struct {
	Networks []Network `json:"networks"`
	// Allowed lists the channels this computer may use where it is, when
	// the OS says. Suggestions only pick from these.
	Allowed []int `json:"allowed,omitempty"`
}

// BandOf returns the band of a channel number. 6 GHz channels overlap the
// 5 GHz numbers, so parsers that know the band set it directly.
func BandOf(ch int) string {
	if ch >= 1 && ch <= 14 {
		return "2.4ghz"
	}
	return "5ghz"
}

// strengthFromDBM turns a signal in dBm into 0 to 100, as most tools show it.
func strengthFromDBM(dbm int) int {
	return max(0, min(100, 2*(dbm+100)))
}

var (
	profilerChannel = regexp.MustCompile(`^Channel:\s*(\d+)\s*\((\d+)GHz`)
	profilerSignal  = regexp.MustCompile(`^Signal / Noise:\s*(-?\d+)\s*dBm`)
	profilerAllowed = regexp.MustCompile(`(\d+)\s*\((\d+)GHz\)`)
)

// ParseProfiler reads `system_profiler SPAirPortDataType` output (macOS).
// Without location permission macOS hides network names, which is fine:
// only channels matter here.
func ParseProfiler(out string) Result {
	var res Result
	section := ""
	var cur *Network
	flush := func() {
		if cur != nil && cur.Channel > 0 {
			res.Networks = append(res.Networks, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "Supported Channels:") && res.Allowed == nil:
			for _, m := range profilerAllowed.FindAllStringSubmatch(line, -1) {
				if n, err := strconv.Atoi(m[1]); err == nil && m[2] != "6" {
					res.Allowed = append(res.Allowed, n)
				}
			}
		case line == "Current Network Information:":
			flush()
			section = "current"
		case line == "Other Local Wi-Fi Networks:":
			flush()
			section = "other"
		case section != "" && strings.HasSuffix(line, ":") && !strings.Contains(line, ": "):
			// A network name line ends a block. A line that is not indented
			// like a network (for example the next interface) ends the section.
			flush()
			cur = &Network{SSID: strings.TrimSuffix(line, ":"), Current: section == "current"}
			if cur.SSID == "<redacted>" {
				cur.SSID = ""
			}
		case cur != nil:
			if m := profilerChannel.FindStringSubmatch(line); m != nil {
				cur.Channel, _ = strconv.Atoi(m[1])
				cur.Band = map[string]string{"2": "2.4ghz", "5": "5ghz", "6": "6ghz"}[m[2]]
			} else if v, ok := strings.CutPrefix(line, "Security:"); ok {
				cur.Security = strings.TrimSpace(v)
			} else if m := profilerSignal.FindStringSubmatch(line); m != nil {
				dbm, _ := strconv.Atoi(m[1])
				cur.Strength = strengthFromDBM(dbm)
			} else if strings.HasPrefix(line, "MAC Address:") || strings.HasPrefix(line, "Supported") {
				flush()
				section = ""
			}
		}
	}
	flush()
	return res
}

// ParseNmcli reads `nmcli -t -f IN-USE,SSID,CHAN,SIGNAL,SECURITY dev wifi list`
// output (Linux). Fields are colon separated, with colons in names escaped.
func ParseNmcli(out string) Result {
	var res Result
	for _, line := range strings.Split(out, "\n") {
		f := splitEscaped(strings.TrimSpace(line))
		if len(f) < 4 {
			continue
		}
		ch, err := strconv.Atoi(f[2])
		if err != nil || ch <= 0 {
			continue
		}
		sig, _ := strconv.Atoi(f[3])
		n := Network{SSID: f[1], Channel: ch, Band: BandOf(ch), Strength: sig, Current: f[0] == "*"}
		if len(f) > 4 {
			n.Security = f[4]
		}
		res.Networks = append(res.Networks, n)
	}
	return res
}

func splitEscaped(s string) []string {
	var out []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case s[i] == ':':
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteByte(s[i])
		}
	}
	return append(out, b.String())
}

var (
	netshSSID    = regexp.MustCompile(`^SSID \d+ : ?(.*)$`)
	netshSignal  = regexp.MustCompile(`^Signal\s*:\s*(\d+)%`)
	netshChannel = regexp.MustCompile(`^Channel\s*:\s*(\d+)`)
	netshBand    = regexp.MustCompile(`^Band\s*:\s*([\d.]+)\s*GHz`)
	netshAuth    = regexp.MustCompile(`^Authentication\s*:\s*(.+)$`)
)

// ParseNetsh reads `netsh wlan show networks mode=bssid` output (Windows).
// Each BSSID is one radio, so one network name can give several entries.
func ParseNetsh(out string) Result {
	var res Result
	ssid, auth := "", ""
	var cur *Network
	flush := func() {
		if cur != nil && cur.Channel > 0 {
			if cur.Band == "" {
				cur.Band = BandOf(cur.Channel)
			}
			res.Networks = append(res.Networks, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case netshSSID.MatchString(line):
			flush()
			ssid, auth = netshSSID.FindStringSubmatch(line)[1], ""
		case netshAuth.MatchString(line):
			auth = strings.TrimSpace(netshAuth.FindStringSubmatch(line)[1])
		case strings.HasPrefix(line, "BSSID"):
			flush()
			cur = &Network{SSID: ssid, Security: auth}
		case cur != nil:
			if m := netshSignal.FindStringSubmatch(line); m != nil {
				cur.Strength, _ = strconv.Atoi(m[1])
			} else if m := netshChannel.FindStringSubmatch(line); m != nil {
				cur.Channel, _ = strconv.Atoi(m[1])
			} else if m := netshBand.FindStringSubmatch(line); m != nil {
				cur.Band = map[string]string{"2.4": "2.4ghz", "5": "5ghz", "6": "6ghz"}[m[1]]
			}
		}
	}
	flush()
	return res
}

// Usage is how crowded one channel is.
type Usage struct {
	Channel  int `json:"channel"`
	Networks int `json:"networks"`
}

// Advice is the scan summary for one band.
type Advice struct {
	Band    string  `json:"band"`
	Usage   []Usage `json:"usage"`
	Suggest int     `json:"suggest"` // 0 when there is nothing to suggest
	// Current is the channel of this computer's own network in this band,
	// usually the user's router. 0 when it is on another band.
	Current int `json:"current,omitempty"`
}

// Non-overlapping 2.4 GHz channels, and 5 GHz channels without radar
// checks (DFS), which routers can switch to without a pause.
var (
	candidates24 = []int{1, 6, 11}
	candidates5  = []int{36, 40, 44, 48, 149, 153, 157, 161, 165}
)

// Advise counts nearby networks per channel and suggests the quietest
// candidate channel for each band. The computer's own network is left out,
// since it is usually the user's router. In 2.4 GHz a network also
// disturbs channels up to 4 away, so those count at a lower weight.
func Advise(res Result) []Advice {
	var out []Advice
	for _, band := range []string{"2.4ghz", "5ghz"} {
		count := map[int]int{}
		var others []Network
		a := Advice{Band: band, Usage: []Usage{}}
		for _, n := range res.Networks {
			if n.Band != band {
				continue
			}
			count[n.Channel]++
			if n.Current {
				a.Current = n.Channel
			} else {
				others = append(others, n)
			}
		}
		for ch, n := range count {
			a.Usage = append(a.Usage, Usage{Channel: ch, Networks: n})
		}
		slices.SortFunc(a.Usage, func(x, y Usage) int { return x.Channel - y.Channel })

		cands := candidates5
		if band == "2.4ghz" {
			cands = candidates24
		}
		best, bestScore := 0, 0.0
		for _, c := range cands {
			if len(res.Allowed) > 0 && !slices.Contains(res.Allowed, c) {
				continue
			}
			score := 0.0
			for _, n := range others {
				d := abs(n.Channel - c)
				switch {
				case d == 0:
					score++
				case band == "2.4ghz" && d <= 4:
					score += float64(5-d) / 5
				}
			}
			if best == 0 || score < bestScore {
				best, bestScore = c, score
			}
		}
		if len(count) > 0 {
			a.Suggest = best
		}
		out = append(out, a)
	}
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
