package discovery

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

const ssdpAddr = "239.255.255.250:1900"

const mSearch = "M-SEARCH * HTTP/1.1\r\n" +
	"HOST: 239.255.255.250:1900\r\n" +
	"MAN: \"ssdp:discover\"\r\n" +
	"MX: 2\r\n" +
	"ST: upnp:rootdevice\r\n\r\n"

// SSDP asks the LAN for UPnP devices and reads the device description of the
// one at gatewayIP. Replies from other hosts are ignored, so we never fetch
// URLs that some other device on the LAN hands us.
func SSDP(ctx context.Context, client *driver.Client, gatewayIP string, wait time.Duration) (driver.SSDPInfo, error) {
	var info driver.SSDPInfo

	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return info, err
	}
	defer func() { _ = conn.Close() }()

	dst, err := net.ResolveUDPAddr("udp4", ssdpAddr)
	if err != nil {
		return info, err
	}
	if _, err := conn.WriteTo([]byte(mSearch), dst); err != nil {
		return info, err
	}
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		return info, err
	}

	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return info, errors.New("no SSDP reply from the gateway (UPnP may be off)")
			}
			return info, err
		}
		udp, ok := from.(*net.UDPAddr)
		if !ok || udp.IP.String() != gatewayIP {
			continue
		}
		server, location, err := parseSSDPReply(buf[:n])
		if err != nil {
			continue
		}
		info.Server = server
		loc, err := url.Parse(location)
		if err != nil || loc.Hostname() != gatewayIP {
			continue
		}
		desc, err := fetchDescription(ctx, client, location)
		if err != nil {
			return info, err
		}
		desc.Server = server
		desc.Location = location
		return desc, nil
	}
}

// parseSSDPReply reads the SERVER and LOCATION headers of an M-SEARCH reply.
func parseSSDPReply(b []byte) (server, location string, err error) {
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(b)), nil)
	if err != nil {
		return "", "", err
	}
	_ = resp.Body.Close()
	location = resp.Header.Get("Location")
	if location == "" {
		return "", "", errors.New("SSDP reply has no LOCATION")
	}
	return resp.Header.Get("Server"), location, nil
}

func fetchDescription(ctx context.Context, client *driver.Client, location string) (driver.SSDPInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return driver.SSDPInfo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return driver.SSDPInfo{}, fmt.Errorf("fetch UPnP description: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	return parseDescription(io.LimitReader(resp.Body, 1<<20))
}

// parseDescription reads the root device fields of a UPnP description XML.
func parseDescription(r io.Reader) (driver.SSDPInfo, error) {
	var doc struct {
		Device struct {
			FriendlyName string `xml:"friendlyName"`
			Manufacturer string `xml:"manufacturer"`
			ModelName    string `xml:"modelName"`
			ModelNumber  string `xml:"modelNumber"`
		} `xml:"device"`
	}
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return driver.SSDPInfo{}, fmt.Errorf("parse UPnP description: %w", err)
	}
	return driver.SSDPInfo{
		FriendlyName: doc.Device.FriendlyName,
		Manufacturer: doc.Device.Manufacturer,
		ModelName:    doc.Device.ModelName,
		ModelNumber:  doc.Device.ModelNumber,
	}, nil
}
