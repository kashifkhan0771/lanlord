package discovery

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseARPBSD(t *testing.T) {
	in := `? (192.168.1.1) at a4:2b:b0:1:2:3 on en0 ifscope [ethernet]
? (192.168.1.20) at (incomplete) on en0 ifscope [ethernet]
? (192.168.1.255) at ff:ff:ff:ff:ff:ff on en0 ifscope [ethernet]
? (192.168.1.31) at 3c:22:fb:aa:bb:cc on en0 ifscope [ethernet]
`
	want := []ARPEntry{
		{IP: "192.168.1.1", MAC: "a4:2b:b0:01:02:03"},
		{IP: "192.168.1.31", MAC: "3c:22:fb:aa:bb:cc"},
	}
	if got := parseARPBSD(strings.NewReader(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestParseProcNetARP(t *testing.T) {
	in := `IP address       HW type     Flags       HW address            Mask     Device
192.168.1.1      0x1         0x2         a4:2b:b0:12:34:56     *        wlan0
192.168.1.50     0x1         0x0         00:00:00:00:00:00     *        wlan0
`
	want := []ARPEntry{{IP: "192.168.1.1", MAC: "a4:2b:b0:12:34:56"}}
	if got := parseProcNetARP(strings.NewReader(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestParseARPWindows(t *testing.T) {
	in := `
Interface: 192.168.1.10 --- 0xb
  Internet Address      Physical Address      Type
  192.168.1.1           A4-2B-B0-12-34-56     dynamic
  192.168.1.255         ff-ff-ff-ff-ff-ff     static
  224.0.0.22            01-00-5e-00-00-16     static
`
	want := []ARPEntry{{IP: "192.168.1.1", MAC: "a4:2b:b0:12:34:56"}}
	if got := parseARPWindows(strings.NewReader(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestLookupMAC(t *testing.T) {
	entries := []ARPEntry{{IP: "192.168.1.1", MAC: "a4:2b:b0:12:34:56"}}
	if got := LookupMAC(entries, "192.168.1.1"); got != "a4:2b:b0:12:34:56" {
		t.Errorf("got %q", got)
	}
	if got := LookupMAC(entries, "192.168.1.2"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}
