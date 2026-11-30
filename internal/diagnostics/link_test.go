package diagnostics

import (
	"strings"
	"testing"
)

func TestParseHardwarePorts(t *testing.T) {
	in := `
Hardware Port: Ethernet Adapter (en4)
Device: en4
Ethernet Address: aa:bb:cc:dd:ee:01

Hardware Port: Wi-Fi
Device: en0
Ethernet Address: aa:bb:cc:dd:ee:02

Hardware Port: Thunderbolt Bridge
Device: bridge0
Ethernet Address: N/A
`
	got := parseHardwarePorts(strings.NewReader(in))
	if got["en0"] != "Wi-Fi" || got["en4"] != "Ethernet Adapter (en4)" || got["bridge0"] != "Thunderbolt Bridge" {
		t.Errorf("got %v", got)
	}
}

func TestTypeFromName(t *testing.T) {
	tests := map[string]string{
		"Wi-Fi":                  LinkWiFi,
		"Wireless LAN adapter":   LinkWiFi,
		"Ethernet Adapter (en4)": LinkEthernet,
		"USB 10/100/1000 LAN":    LinkEthernet,
		"utun3":                  LinkUnknown,
	}
	for in, want := range tests {
		if got := typeFromName(in); got != want {
			t.Errorf("typeFromName(%q) = %s, want %s", in, got, want)
		}
	}
}
