package upnp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const description = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
 <device>
  <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
  <deviceList><device>
   <deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
   <serviceList><service>
    <serviceType>urn:schemas-upnp-org:service:WANCommonInterfaceConfig:1</serviceType>
    <controlURL>/ctl/CmnIfCfg</controlURL>
   </service></serviceList>
   <deviceList><device>
    <serviceList>
     <service>
      <serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
      <controlURL>/ctl/IPConn</controlURL>
     </service>
     <service>
      <serviceType>urn:schemas-upnp-org:service:WANPPPConnection:1</serviceType>
      <controlURL>http://evil.example.com/ctl</controlURL>
     </service>
    </serviceList>
   </device></deviceList>
  </device></deviceList>
 </device>
</root>`

func soap(action string, fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:` + action + `Response xmlns:u="x">`)
	for k, v := range fields {
		b.WriteString("<" + k + ">" + v + "</" + k + ">")
	}
	b.WriteString(`</u:` + action + `Response></s:Body></s:Envelope>`)
	return b.String()
}

// igd answers like a router: the description, then SOAP by SOAPAction.
func igd(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desc.xml", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, description) })
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		action := r.Header.Get("SOAPAction")
		switch {
		case strings.HasSuffix(action, `#GetStatusInfo"`):
			_, _ = io.WriteString(w, soap("GetStatusInfo", map[string]string{"NewConnectionStatus": "Connected", "NewUptime": "3600"}))
		case strings.HasSuffix(action, `#GetExternalIPAddress"`):
			_, _ = io.WriteString(w, soap("GetExternalIPAddress", map[string]string{"NewExternalIPAddress": "203.0.113.9"}))
		case strings.HasSuffix(action, `#GetGenericPortMappingEntry"`):
			if strings.Contains(string(body), "<NewPortMappingIndex>0<") {
				_, _ = io.WriteString(w, soap("GetGenericPortMappingEntry", map[string]string{
					"NewExternalPort": "3074", "NewProtocol": "udp", "NewInternalClient": "192.168.1.20",
					"NewInternalPort": "3074", "NewEnabled": "1", "NewPortMappingDescription": "Xbox &amp; friends", "NewLeaseDuration": "0",
				}))
				return
			}
			http.Error(w, "<s:Fault>713 SpecifiedArrayIndexInvalid</s:Fault>", http.StatusInternalServerError)
		case strings.HasSuffix(action, `#GetTotalBytesSent"`):
			_, _ = io.WriteString(w, soap("GetTotalBytesSent", map[string]string{"NewTotalBytesSent": "1000"}))
		case strings.HasSuffix(action, `#GetTotalBytesReceived"`):
			_, _ = io.WriteString(w, soap("GetTotalBytesReceived", map[string]string{"NewTotalBytesReceived": "5000"}))
		default:
			http.Error(w, "unsupported", http.StatusInternalServerError) // like routers without GetCommonLinkProperties
		}
	}
	mux.HandleFunc("POST /ctl/IPConn", handler)
	mux.HandleFunc("POST /ctl/CmnIfCfg", handler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFindServices(t *testing.T) {
	base, _ := url.Parse("http://192.168.1.1:5000/desc.xml")
	s, err := FindServices([]byte(description), base)
	if err != nil {
		t.Fatal(err)
	}
	if s.ConnURL != "http://192.168.1.1:5000/ctl/IPConn" || s.ConnType != "urn:schemas-upnp-org:service:WANIPConnection:1" {
		t.Errorf("connection = %+v (the off-router PPP URL must be skipped)", s)
	}
	if s.CommonURL != "http://192.168.1.1:5000/ctl/CmnIfCfg" {
		t.Errorf("common = %q", s.CommonURL)
	}
	if _, err := FindServices([]byte(`<root><device></device></root>`), base); !errors.Is(err, ErrNoIGD) {
		t.Errorf("no services: %v", err)
	}
}

func TestRead(t *testing.T) {
	srv := igd(t)
	info, err := Read(context.Background(), "127.0.0.1", srv.URL+"/desc.xml")
	if err != nil {
		t.Fatal(err)
	}
	if info.Connection != "Connected" || info.UptimeSeconds != 3600 || info.ExternalIP != "203.0.113.9" ||
		info.BytesSent != 1000 || info.BytesReceived != 5000 || info.MaxDownBits != 0 {
		t.Errorf("info = %+v", info)
	}
	if len(info.Ports) != 1 {
		t.Fatalf("ports = %+v", info.Ports)
	}
	p := info.Ports[0]
	if p.ExternalPort != 3074 || p.Protocol != "UDP" || p.InternalClient != "192.168.1.20" || !p.Enabled || p.Description != "Xbox & friends" {
		t.Errorf("port = %+v", p)
	}
}

func TestReadRefusesOtherHosts(t *testing.T) {
	if _, err := Read(context.Background(), "192.168.1.1", "http://203.0.113.5/desc.xml"); err == nil {
		t.Error("a description off the router must be refused")
	}
}

func TestParseResponse(t *testing.T) {
	r, err := ParseResponse([]byte(soap("GetStatusInfo", map[string]string{"NewUptime": " 42 "})), "GetStatusInfoResponse")
	if err != nil || r["NewUptime"] != "42" {
		t.Errorf("got %v, %v", r, err)
	}
	if _, err := ParseResponse([]byte(`<x/>`), "GetStatusInfoResponse"); err == nil {
		t.Error("want error when the response element is missing")
	}
}
