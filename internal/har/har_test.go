package har

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

var sample = `{"log":{"version":"1.2","creator":{"name":"Chrome","version":"1"},"entries":[
 {"request":{"method":"POST","url":"http://192.168.1.1/login.cgi?token=t0ps3cret",
   "headers":[{"name":"Cookie","value":"SID=abc123; lang=en"},{"name":"Authorization","value":"Basic YWRtaW46aHVudGVyMg=="}],
   "postData":{"mimeType":"application/x-www-form-urlencoded","text":"UserName=admin&PassWord=aHVudGVyMg=="}},
  "response":{"status":200,"headers":[{"name":"Set-Cookie","value":"SID=newsess; path=/; HttpOnly"}],
   "content":{"mimeType":"text/html","text":"ok"}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/devices.asp","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"text/html",
   "text":"new Dev(\"3c:22:fb:10:20:30\",\"phone\") wan 203.0.113.9 key \"WlanPreSharedKey\":\"wifi pass\""}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/again.asp","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"application/json",
   "encoding":"base64","text":"` + base64.StdEncoding.EncodeToString([]byte(`{"mac":"3c:22:fb:10:20:30","password":"x"}`)) + `"}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/?_type=menuData&_tag=wlan","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"text/xml",
   "text":"<ParaName>KeyPassphrase</ParaName><ParaValue>c2VjcmV0MTIz==</ParaValue><ParaName>IPV6Address</ParaName><ParaValue>fe80::3e22:fbff:fe10:2030</ParaValue>"}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"text/html",
   "text":"var _sessionTmpToken = \"\\x61\\x62\\x63\";<input type=\"hidden\" name=\"_sessionTOKEN\" value=\"csrf99\"/> mask 255.255.255.0"}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/cfg.bin","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"application/octet-stream","encoding":"base64","text":"AAECAwQ="}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/logo.png","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"image/png","text":""}}},
 {"request":{"method":"GET","url":"http://192.168.1.1/style.css?v=2","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"text/css","text":""}}},
 {"request":{"method":"GET","url":"https://fonts.example.com/x.js","headers":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"text/javascript","text":"x"}}}
]}}`

func TestClean(t *testing.T) {
	h, err := Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	host := Host(h)
	if host != "192.168.1.1" {
		t.Fatalf("Host = %q", host)
	}
	c := Clean(h, host)
	var buf bytes.Buffer
	if err := Write(&buf, c); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, leak := range []string{"t0ps3cret", "abc123", "YWRtaW46aHVudGVyMg", "aHVudGVyMg", "newsess",
		"10:20:30", "203.0.113.9", "wifi pass", `"password":"x"`, "AAECAwQ", "fonts.example.com",
		"c2VjcmV0MTIz", "fe10:2030", `\\x61`, "csrf99"} {
		if strings.Contains(out, leak) {
			t.Errorf("output still contains %q", leak)
		}
	}
	for _, keep := range []string{"UserName=admin", "SID=REDACTED; lang=REDACTED", "SID=REDACTED; path=/; HttpOnly",
		"3c:22:fb:fe:00:01", "192.168.1.1", BinaryRemoved, "255.255.255.0", "fe80::3e22:fbff:fefe:1"} {
		if !strings.Contains(out, keep) {
			t.Errorf("output lost %q", keep)
		}
	}

	got := Summarize(c)
	if len(got) != 6 {
		t.Fatalf("kept %d entries, want 6 (assets and other hosts dropped): %+v", len(got), got)
	}
	if got[0].Method != "POST" || got[0].Path != "/login.cgi?token=REDACTED" || got[2].Type != "application/json" {
		t.Errorf("summary = %+v", got)
	}

	// The same MAC in a base64 body gets the same mask as in the text body.
	body, err := Body(c.Log.Entries[2])
	if err != nil || !strings.Contains(string(body), "3c:22:fb:fe:00:01") {
		t.Errorf("base64 body = %q, %v", body, err)
	}
}

func TestReadRejectsJunk(t *testing.T) {
	if _, err := Read(strings.NewReader("not json")); err == nil {
		t.Error("want error")
	}
}
