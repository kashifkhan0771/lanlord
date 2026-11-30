package redact

import (
	"net/http"
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"form password", "user=admin&password=hunter2&lang=en", "user=admin&password=REDACTED&lang=en"},
		{"vendor token field", "x.X_HW_Token=abc123&x.Mode=1", "x.X_HW_Token=REDACTED&x.Mode=1"},
		{"cookie pair", "SessionID_R3=deadbeef; path=/", "SessionID_R3=REDACTED; path=/"},
		{"json string", `{"Password": "hunter2", "Model": "HG8245"}`, `{"Password": "REDACTED", "Model": "HG8245"}`},
		{"json wifi key", `{"WlanPreSharedKey":"my wifi pass"}`, `{"WlanPreSharedKey":"REDACTED"}`},
		{"json escaped quote", `{"pwd":"a\"b","ok":"yes"}`, `{"pwd":"REDACTED","ok":"yes"}`},
		{"json serial number", `{"SerialNumber": 48575443}`, `{"SerialNumber": "REDACTED"}`},
		{"short sn", `{"sn":"ABCD1234"}`, `{"sn":"REDACTED"}`},
		{"not secret look-alike", `{"ssnname":"x","monkey":"y"}`, `{"ssnname":"x","monkey":"y"}`},
		{"empty value kept", "password=&user=a", "password=&user=a"},
		{"public ipv4", "wan ip 203.0.113.7 up", "wan ip [public-ip] up"},
		{"private ipv4 kept", "gw 192.168.1.1 dev 10.0.0.2", "gw 192.168.1.1 dev 10.0.0.2"},
		{"loopback kept", "127.0.0.1:7171", "127.0.0.1:7171"},
		{"public ipv6", "addr 2001:4860:4860::8888 ok", "addr [public-ip] ok"},
		{"link-local ipv6 kept", "fe80::1 on en0", "fe80::1 on en0"},
		{"mac kept", "mac aa:bb:cc:dd:ee:ff", "mac aa:bb:cc:dd:ee:ff"},
		{"time kept", "at 12:30:45", "at 12:30:45"},
		{"subnet mask kept", "mask 255.255.255.0 and 255.255.0.0", "mask 255.255.255.0 and 255.255.0.0"},
		{"tr-069 pair", "<ParaName>KeyPassphrase</ParaName><ParaValue>c2VjcmV0==</ParaValue><ParaName>ESSID</ParaName><ParaValue>home</ParaValue>",
			"<ParaName>KeyPassphrase</ParaName><ParaValue>REDACTED</ParaValue><ParaName>ESSID</ParaName><ParaValue>home</ParaValue>"},
		{"tr-069 serial", "<ParaName>SerialNumber</ParaName><ParaValue>SN00000001</ParaValue>", "<ParaName>SerialNumber</ParaName><ParaValue>REDACTED</ParaValue>"},
		{"xml element", "<WPAKey>wifi pass</WPAKey><Model>F1611A</Model>", "<WPAKey>REDACTED</WPAKey><Model>F1611A</Model>"},
		{"hidden input", `<input type="hidden" name="_sessionTOKEN" value="ab12"/><input name="lang" value="en">`,
			`<input type="hidden" name="_sessionTOKEN" value="REDACTED"/><input name="lang" value="en">`},
		{"empty input kept", `<input id="_sessionTOKEN" value=""/>`, `<input id="_sessionTOKEN" value=""/>`},
		{"js hex token", `var _sessionTmpToken = "\x61\x62\x63";`, `var _sessionTmpToken = "REDACTED";`},
		{"js single quotes", `csrf_token='abc'`, `csrf_token='REDACTED'`},
		{"js not secret kept", `var title = "F1611A"; var tok = ""`, `var title = "F1611A"; var tok = ""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := String(tt.in); got != tt.want {
				t.Errorf("String(%q)\n got: %q\nwant: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHeader(t *testing.T) {
	h := http.Header{
		"Cookie":        {"SessionID=abc"},
		"Set-Cookie":    {"sid=xyz; HttpOnly"},
		"Authorization": {"Basic YWRtaW46YWRtaW4="},
		"X-Csrf-Token":  {"tok"},
		"Server":        {"Huawei"},
		"X-Forwarded":   {"for=198.51.100.4"},
	}
	got := Header(h)

	for _, name := range []string{"Cookie", "Set-Cookie", "Authorization", "X-Csrf-Token"} {
		if got.Get(name) != Mask {
			t.Errorf("%s = %q, want %q", name, got.Get(name), Mask)
		}
	}
	if got.Get("Server") != "Huawei" {
		t.Errorf("Server = %q, want unchanged", got.Get("Server"))
	}
	if strings.Contains(got.Get("X-Forwarded"), "198.51.100.4") {
		t.Errorf("public IP leaked in X-Forwarded: %q", got.Get("X-Forwarded"))
	}
	// The input must not change, callers may still need the real values.
	if h.Get("Cookie") != "SessionID=abc" {
		t.Errorf("input header was modified")
	}
}
