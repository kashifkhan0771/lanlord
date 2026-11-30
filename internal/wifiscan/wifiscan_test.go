package wifiscan

import "testing"

const profilerSample = `Wi-Fi:

      Software Versions:
          CoreWLAN: 16.0 (1657)
      Interfaces:
        en0:
          Card Type: Wi-Fi  (0x14E4, 0x4387)
          MAC Address: 00:00:5e:00:53:01
          Supported PHY Modes: 802.11 a/b/g/n/ac/ax
          Supported Channels: 1 (2GHz), 6 (2GHz), 11 (2GHz), 13 (2GHz), 36 (5GHz), 149 (5GHz), 153 (5GHz), 1 (6GHz)
          Status: Connected
          Current Network Information:
            <redacted>:
              PHY Mode: 802.11ac
              Channel: 153 (5GHz, 40MHz)
              Security: WPA2 Personal
              Signal / Noise: -66 dBm / -97 dBm
          Other Local Wi-Fi Networks:
            <redacted>:
              PHY Mode: 802.11a/n/ac
              Channel: 149 (5GHz, 40MHz)
              Security: WPA2 Personal
              Signal / Noise: -42 dBm / -96 dBm
            Neighbor Net:
              PHY Mode: 802.11b/g/n
              Channel: 6 (2GHz, 20MHz)
              Security: WPA2 Personal
            <redacted>:
              Channel: 5 (6GHz, 160MHz)
        awdl0:
          MAC Address: 00:00:5e:00:53:02
          Supported Channels: 6 (2GHz), 44 (5GHz)
`

func TestParseProfiler(t *testing.T) {
	r := ParseProfiler(profilerSample)
	if len(r.Networks) != 4 {
		t.Fatalf("networks = %+v", r.Networks)
	}
	cur := r.Networks[0]
	if !cur.Current || cur.Channel != 153 || cur.Band != "5ghz" || cur.Strength != 68 || cur.SSID != "" || cur.Security != "WPA2 Personal" {
		t.Errorf("current = %+v", cur)
	}
	if n := r.Networks[2]; n.SSID != "Neighbor Net" || n.Channel != 6 || n.Band != "2.4ghz" || n.Current {
		t.Errorf("neighbor = %+v", n)
	}
	if n := r.Networks[3]; n.Band != "6ghz" || n.Channel != 5 {
		t.Errorf("6 GHz = %+v", n)
	}
	if want := []int{1, 6, 11, 13, 36, 149, 153}; !equal(r.Allowed, want) {
		t.Errorf("allowed = %v, want %v (6 GHz and other interfaces left out)", r.Allowed, want)
	}
}

func TestParseNmcli(t *testing.T) {
	out := "*:Home\\:Net:36:80:WPA2 WPA3\n :Cafe:6:45:\n :Other:1:20\n :bad:x:1\n"
	r := ParseNmcli(out)
	if len(r.Networks) != 3 || r.Networks[0].SSID != "Home:Net" || !r.Networks[0].Current || r.Networks[0].Band != "5ghz" || r.Networks[1].Strength != 45 || r.Networks[0].Security != "WPA2 WPA3" {
		t.Errorf("networks = %+v", r.Networks)
	}
}

func TestParseNetsh(t *testing.T) {
	out := `
Interface name : Wi-Fi
There are 2 networks currently visible.

SSID 1 : Home
    Network type            : Infrastructure
    Authentication          : WPA2-Personal
    BSSID 1                 : 00:00:5e:00:53:10
         Signal             : 88%
         Radio type         : 802.11ac
         Band               : 5 GHz
         Channel            : 44
    BSSID 2                 : 00:00:5e:00:53:11
         Signal             : 70%
         Channel            : 6

SSID 2 :
    BSSID 1                 : 00:00:5e:00:53:12
         Signal             : 30%
         Channel            : 11
`
	r := ParseNetsh(out)
	if len(r.Networks) != 3 {
		t.Fatalf("networks = %+v", r.Networks)
	}
	if n := r.Networks[0]; n.SSID != "Home" || n.Channel != 44 || n.Band != "5ghz" || n.Strength != 88 || n.Security != "WPA2-Personal" {
		t.Errorf("first = %+v", n)
	}
	if n := r.Networks[1]; n.Channel != 6 || n.Band != "2.4ghz" {
		t.Errorf("second radio = %+v", n)
	}
	if n := r.Networks[2]; n.SSID != "" || n.Channel != 11 {
		t.Errorf("hidden = %+v", n)
	}
}

func TestAdvise(t *testing.T) {
	res := Result{
		Networks: []Network{
			{Channel: 1, Band: "2.4ghz"}, {Channel: 2, Band: "2.4ghz"}, {Channel: 6, Band: "2.4ghz"},
			{Channel: 11, Band: "2.4ghz", Current: true}, // our own, ignored for the suggestion
			{Channel: 36, Band: "5ghz"}, {Channel: 149, Band: "5ghz"}, {Channel: 149, Band: "5ghz"},
		},
		Allowed: []int{1, 6, 11, 149, 153},
	}
	a := Advise(res)
	if a[0].Band != "2.4ghz" || a[0].Suggest != 11 || a[0].Current != 11 || a[1].Current != 0 {
		t.Errorf("2.4 GHz = %+v", a[0])
	}
	if a[1].Band != "5ghz" || a[1].Suggest != 153 {
		t.Errorf("5 GHz = %+v, want 153 (36 not allowed here, 149 busy)", a[1])
	}
	if len(a[1].Usage) != 2 || a[1].Usage[1] != (Usage{Channel: 149, Networks: 2}) {
		t.Errorf("usage = %+v", a[1].Usage)
	}
	if empty := Advise(Result{}); empty[0].Suggest != 0 {
		t.Errorf("nothing heard should suggest nothing, got %+v", empty)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
