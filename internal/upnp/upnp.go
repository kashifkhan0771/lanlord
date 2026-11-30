// Package upnp reads router information over UPnP IGD, the standard
// protocol many home routers answer without a password: internet link
// status and uptime, traffic counters, and the ports that apps on the
// network have opened. These are documented, standard calls, so using them
// does not break Lanlord's "never guess an endpoint" rule.
//
// Everything here is read-only. Lanlord never adds or removes port
// mappings.
package upnp

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ErrNoIGD means the router's UPnP description lists no internet gateway
// service.
var ErrNoIGD = errors.New("the router does not offer UPnP internet gateway information")

// maxMappings caps how many port mappings are read.
const maxMappings = 100

// Info is what the router reports over UPnP. Zero values mean the router
// did not answer that question.
type Info struct {
	Connection    string    `json:"connection,omitempty"` // "Connected", "Disconnected", ...
	UptimeSeconds int64     `json:"uptime_seconds,omitempty"`
	ExternalIP    string    `json:"external_ip,omitempty"`
	BytesSent     uint64    `json:"bytes_sent,omitempty"`
	BytesReceived uint64    `json:"bytes_received,omitempty"`
	MaxUpBits     uint64    `json:"max_up_bits,omitempty"`
	MaxDownBits   uint64    `json:"max_down_bits,omitempty"`
	Ports         []Mapping `json:"ports"`
	ReadAt        time.Time `json:"read_at"`
}

// Mapping is one port an app opened on the router through UPnP.
type Mapping struct {
	ExternalPort   int    `json:"external_port"`
	Protocol       string `json:"protocol"`
	InternalClient string `json:"internal_client"`
	InternalPort   int    `json:"internal_port"`
	Description    string `json:"description,omitempty"`
	Enabled        bool   `json:"enabled"`
	LeaseSeconds   int64  `json:"lease_seconds,omitempty"` // 0 means until removed
}

// Services are the control URLs found in the description.
type Services struct {
	ConnType  string // full service type, needed in SOAP actions
	ConnURL   string
	CommonURL string
}

const (
	commonType = "urn:schemas-upnp-org:service:WANCommonInterfaceConfig:1"
)

var connTypes = []string{
	"urn:schemas-upnp-org:service:WANIPConnection:2",
	"urn:schemas-upnp-org:service:WANIPConnection:1",
	"urn:schemas-upnp-org:service:WANPPPConnection:1",
}

// Read asks the router at gatewayIP for everything in Info. location is the
// UPnP description URL from SSDP. Each question is asked separately, and
// one the router refuses is left empty; Read fails only when it learns
// nothing.
func Read(ctx context.Context, gatewayIP, location string) (Info, error) {
	loc, err := url.Parse(location)
	if err != nil || loc.Hostname() != gatewayIP {
		return Info{}, fmt.Errorf("upnp: description %q is not on the router", location)
	}
	c := driver.NewClient(gatewayIP) // cannot connect anywhere but the router
	desc, err := get(ctx, c, location)
	if err != nil {
		return Info{}, err
	}
	svc, err := FindServices(desc, loc)
	if err != nil {
		return Info{}, err
	}
	info := query(ctx, c, svc)
	if info.Connection == "" && info.ExternalIP == "" && len(info.Ports) == 0 && info.BytesSent == 0 && info.BytesReceived == 0 {
		return Info{}, errors.New("the router lists UPnP services but answered none of them")
	}
	return info, nil
}

func query(ctx context.Context, c *driver.Client, svc Services) Info {
	info := Info{Ports: []Mapping{}, ReadAt: time.Now()}
	if svc.ConnURL != "" {
		if r, err := call(ctx, c, svc.ConnURL, svc.ConnType, "GetStatusInfo", nil); err == nil {
			info.Connection = r["NewConnectionStatus"]
			info.UptimeSeconds, _ = strconv.ParseInt(r["NewUptime"], 10, 64)
		}
		if r, err := call(ctx, c, svc.ConnURL, svc.ConnType, "GetExternalIPAddress", nil); err == nil {
			info.ExternalIP = r["NewExternalIPAddress"]
		}
		for i := 0; i < maxMappings; i++ {
			r, err := call(ctx, c, svc.ConnURL, svc.ConnType, "GetGenericPortMappingEntry",
				[][2]string{{"NewPortMappingIndex", strconv.Itoa(i)}})
			if err != nil {
				break // the router answers past the last entry with a fault
			}
			info.Ports = append(info.Ports, mappingFrom(r))
		}
	}
	if svc.CommonURL != "" {
		if r, err := call(ctx, c, svc.CommonURL, commonType, "GetTotalBytesSent", nil); err == nil {
			info.BytesSent, _ = strconv.ParseUint(r["NewTotalBytesSent"], 10, 64)
		}
		if r, err := call(ctx, c, svc.CommonURL, commonType, "GetTotalBytesReceived", nil); err == nil {
			info.BytesReceived, _ = strconv.ParseUint(r["NewTotalBytesReceived"], 10, 64)
		}
		if r, err := call(ctx, c, svc.CommonURL, commonType, "GetCommonLinkProperties", nil); err == nil {
			info.MaxUpBits, _ = strconv.ParseUint(r["NewLayer1UpstreamMaxBitRate"], 10, 64)
			info.MaxDownBits, _ = strconv.ParseUint(r["NewLayer1DownstreamMaxBitRate"], 10, 64)
		}
	}
	return info
}

func mappingFrom(r map[string]string) Mapping {
	ext, _ := strconv.Atoi(r["NewExternalPort"])
	in, _ := strconv.Atoi(r["NewInternalPort"])
	lease, _ := strconv.ParseInt(r["NewLeaseDuration"], 10, 64)
	return Mapping{
		ExternalPort:   ext,
		Protocol:       strings.ToUpper(r["NewProtocol"]),
		InternalClient: r["NewInternalClient"],
		InternalPort:   in,
		Description:    r["NewPortMappingDescription"],
		Enabled:        r["NewEnabled"] == "1" || strings.EqualFold(r["NewEnabled"], "true"),
		LeaseSeconds:   lease,
	}
}

// FindServices reads a UPnP description and returns the control URLs of
// the internet connection and traffic services, resolved against base.
// URLs that point off the router are refused.
func FindServices(desc []byte, base *url.URL) (Services, error) {
	type service struct {
		Type       string `xml:"serviceType"`
		ControlURL string `xml:"controlURL"`
	}
	type device struct {
		Services []service `xml:"serviceList>service"`
		Devices  []device  `xml:"deviceList>device"`
	}
	var doc struct {
		URLBase string `xml:"URLBase"`
		Device  device `xml:"device"`
	}
	if err := xml.Unmarshal(desc, &doc); err != nil {
		return Services{}, fmt.Errorf("upnp: bad description: %w", err)
	}
	if doc.URLBase != "" {
		if u, err := url.Parse(doc.URLBase); err == nil {
			base = u
		}
	}
	var all []service
	var walk func(d device)
	walk = func(d device) {
		all = append(all, d.Services...)
		for _, sub := range d.Devices {
			walk(sub)
		}
	}
	walk(doc.Device)

	resolve := func(ref string) string {
		u, err := base.Parse(strings.TrimSpace(ref))
		if err != nil || u.Hostname() != base.Hostname() {
			return ""
		}
		return u.String()
	}
	var s Services
	for _, want := range connTypes {
		for _, sv := range all {
			if s.ConnURL == "" && strings.TrimSpace(sv.Type) == want {
				s.ConnType, s.ConnURL = want, resolve(sv.ControlURL)
			}
		}
	}
	for _, sv := range all {
		if strings.TrimSpace(sv.Type) == commonType {
			s.CommonURL = resolve(sv.ControlURL)
		}
	}
	if s.ConnURL == "" && s.CommonURL == "" {
		return s, ErrNoIGD
	}
	return s, nil
}

func get(ctx context.Context, c *driver.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upnp: description answered %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// call runs one SOAP action and returns the fields of its response.
func call(ctx context.Context, c *driver.Client, controlURL, serviceType, action string, args [][2]string) (map[string]string, error) {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>`)
	fmt.Fprintf(&b, `<u:%s xmlns:u="%s">`, action, serviceType)
	for _, a := range args {
		fmt.Fprintf(&b, "<%s>", a[0])
		_ = xml.EscapeText(&b, []byte(a[1]))
		fmt.Fprintf(&b, "</%s>", a[0])
	}
	fmt.Fprintf(&b, `</u:%s></s:Body></s:Envelope>`, action)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlURL, &b)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+serviceType+"#"+action+`"`)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upnp: %s answered %d", action, resp.StatusCode)
	}
	return ParseResponse(body, action+"Response")
}

// ParseResponse returns the child elements of the named SOAP response
// element, by local name.
func ParseResponse(body []byte, element string) (map[string]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(body))
	out := map[string]string{}
	inside, field := false, ""
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("upnp: bad response: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == element {
				inside = true
			} else if inside {
				field = t.Name.Local
				out[field] = ""
			}
		case xml.CharData:
			if inside && field != "" {
				out[field] += strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			if t.Name.Local == element {
				return out, nil
			}
			field = ""
		}
	}
	return nil, fmt.Errorf("upnp: no %s in the answer", element)
}
