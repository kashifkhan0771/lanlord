package discovery

import (
	"strings"
	"testing"
)

func TestOUI(t *testing.T) {
	csvData := `Registry,Assignment,Organization Name,Organization Address
MA-L,A42BB0,"TP-LINK TECHNOLOGIES CO.,LTD.","Shenzhen, CN"
MA-L,00E0FC,HUAWEI TECHNOLOGIES CO.,LTD,Shenzhen CN
`
	vendors, err := parseOUICSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatal(err)
	}
	o := &OUI{vendors: vendors}
	if got := o.Vendor("a4:2b:b0:12:34:56"); got != "TP-LINK TECHNOLOGIES CO.,LTD." {
		t.Errorf("Vendor = %q", got)
	}
	if got := o.Vendor("00-E0-FC-01-02-03"); got != "HUAWEI TECHNOLOGIES CO." {
		t.Errorf("Vendor = %q", got)
	}
	if got := o.Vendor("11:22:33:44:55:66"); got != "" {
		t.Errorf("unknown vendor = %q, want empty", got)
	}
}

func TestIsRandomMAC(t *testing.T) {
	tests := map[string]bool{
		"a4:2b:b0:12:34:56": false,
		"da:a1:19:12:34:56": true, // 0xda has the local bit set
		"02:00:00:00:00:01": true,
		"bad":               false,
	}
	for mac, want := range tests {
		if got := IsRandomMAC(mac); got != want {
			t.Errorf("IsRandomMAC(%q) = %v, want %v", mac, got, want)
		}
	}
}
