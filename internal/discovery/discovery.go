package discovery

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Options controls what Collect looks at.
type Options struct {
	// Target is the router as "host" or "host:port". Empty means the
	// default gateway.
	Target string
	// DataDir holds the OUI cache. Empty skips the MAC vendor lookup.
	DataDir string
	// SSDPWait is how long to wait for SSDP replies. Zero skips SSDP.
	SSDPWait time.Duration
}

// Collect gathers every clue it can about the router. It never logs in.
// A clue source that fails is recorded in Fingerprint.Errors and skipped,
// so one dead source does not stop the others.
func Collect(ctx context.Context, opts Options) (driver.Fingerprint, error) {
	var fp driver.Fingerprint
	fail := func(source string, err error) {
		fp.Errors = append(fp.Errors, driver.ClueError{Source: source, Error: err.Error()})
	}

	target := opts.Target
	if target == "" {
		gw, err := Gateway()
		if err != nil {
			return fp, err
		}
		target = gw
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		host, port = target, ""
	}
	fp.GatewayIP = host
	client := driver.NewClient(host)

	if opts.SSDPWait > 0 {
		if info, err := SSDP(ctx, client, host, opts.SSDPWait); err != nil {
			fail("ssdp", err)
		} else {
			fp.SSDP = info
		}
	}

	// With an explicit port we know the scheme is plain HTTP on that port.
	// Otherwise try HTTP first, since most routers serve their login page
	// there or redirect from it to HTTPS.
	bases := []string{"http://" + host, "https://" + host}
	if port != "" {
		bases = []string{"http://" + target}
	}
	for _, base := range bases {
		info, err := Web(ctx, client, base)
		if err != nil {
			fail("web "+base, err)
			continue
		}
		fp.Web = info
		break
	}

	// Read ARP after the requests above, the OS only adds the gateway to
	// its ARP cache once we have sent it traffic.
	if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() {
		if entries, err := ARPTable(ctx); err != nil {
			fail("arp", err)
		} else if fp.GatewayMAC = LookupMAC(entries, host); fp.GatewayMAC == "" {
			fail("arp", errors.New("gateway not found in the ARP table"))
		}
	}

	if fp.GatewayMAC != "" && opts.DataDir != "" {
		if oui, err := LoadOUI(ctx, opts.DataDir); err != nil {
			fail("oui", err)
		} else {
			fp.MACVendor = oui.Vendor(fp.GatewayMAC)
		}
	}
	return fp, nil
}
