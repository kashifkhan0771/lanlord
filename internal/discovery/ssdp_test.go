package discovery

import (
	"strings"
	"testing"
)

func TestParseSSDPReply(t *testing.T) {
	reply := "HTTP/1.1 200 OK\r\n" +
		"CACHE-CONTROL: max-age=1800\r\n" +
		"LOCATION: http://192.168.1.1:49652/desc.xml\r\n" +
		"SERVER: Linux/3.10 UPnP/1.0 ExampleOS/1.0\r\n" +
		"ST: upnp:rootdevice\r\n\r\n"
	server, location, err := parseSSDPReply([]byte(reply))
	if err != nil {
		t.Fatal(err)
	}
	if server != "Linux/3.10 UPnP/1.0 ExampleOS/1.0" || location != "http://192.168.1.1:49652/desc.xml" {
		t.Errorf("got %q, %q", server, location)
	}

	if _, _, err := parseSSDPReply([]byte("HTTP/1.1 200 OK\r\n\r\n")); err == nil {
		t.Error("want error for reply without LOCATION")
	}
}

func TestParseDescription(t *testing.T) {
	xmlDoc := `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <specVersion><major>1</major><minor>0</minor></specVersion>
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <friendlyName>EX-100</friendlyName>
    <manufacturer>Example Networks Inc.</manufacturer>
    <modelName>Example EX-100</modelName>
    <modelNumber>EX-100</modelNumber>
    <deviceList><device><friendlyName>WANDevice</friendlyName></device></deviceList>
  </device>
</root>`
	got, err := parseDescription(strings.NewReader(xmlDoc))
	if err != nil {
		t.Fatal(err)
	}
	if got.Manufacturer != "Example Networks Inc." || got.ModelName != "Example EX-100" ||
		got.ModelNumber != "EX-100" || got.FriendlyName != "EX-100" {
		t.Errorf("got %+v", got)
	}
}
