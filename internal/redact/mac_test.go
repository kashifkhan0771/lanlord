package redact

import "testing"

func TestMACMasker(t *testing.T) {
	m := NewMACMasker()
	got := m.Replace("a aa:bb:cc:dd:ee:ff b AA-BB-CC-11-22-33 c aa:bb:cc:dd:ee:ff")
	want := "a aa:bb:cc:fe:00:01 b AA-BB-CC-FE-00-02 c aa:bb:cc:fe:00:01"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// Same MAC in another case and separator maps to the same mask.
	if got := m.Replace("AA-BB-CC-DD-EE-FF"); got != "AA-BB-CC-FE-00-01" {
		t.Errorf("upper case form = %q", got)
	}
	// A MAC hidden in an IPv6 interface ID gets the same mask as the MAC.
	if got := m.Replace("02:00:5e:10:20:30 fe80::5eff:fe10:2030"); got != "02:00:5e:fe:00:03 fe80::5eff:fefe:3" {
		t.Errorf("EUI-64 = %q", got)
	}
	for _, keep := range []string{"12:30:45", "2001:db8::1", "aabbccddeeff", "fe80::1"} {
		if got := m.Replace(keep); got != keep {
			t.Errorf("Replace(%q) = %q, want unchanged", keep, got)
		}
	}
}
