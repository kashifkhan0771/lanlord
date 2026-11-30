package core

import (
	"context"
	"fmt"

	"github.com/kashifkhan0771/lanlord/internal/upnp"
)

// PortView is a UPnP port mapping with the device that asked for it.
type PortView struct {
	upnp.Mapping
	Device string `json:"device,omitempty"` // name of the device at InternalClient
}

// RouterUPnP is what the router says over UPnP.
type RouterUPnP struct {
	upnp.Info
	Ports []PortView `json:"ports"`
}

// UPnP reads link status, traffic and open ports over UPnP. It needs no
// driver and no password, only a router that answers UPnP discovery.
func (m *Manager) UPnP(ctx context.Context) (RouterUPnP, error) {
	if m.opts.UPnP == nil {
		return RouterUPnP{}, ErrUnsupported
	}
	fp, err := m.Fingerprint(ctx)
	if err != nil {
		return RouterUPnP{}, err
	}
	if fp.SSDP.Location == "" {
		return RouterUPnP{}, fmt.Errorf("%w: your router did not answer UPnP discovery, so UPnP is probably off", ErrUnsupported)
	}
	info, err := m.opts.UPnP(ctx, m.Status().GatewayIP, fp.SSDP.Location)
	if err != nil {
		return RouterUPnP{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}

	names := map[string]string{}
	if devs, err := m.storedDevices(ctx); err == nil {
		for _, d := range devs {
			if d.IP == "" {
				continue
			}
			switch {
			case d.Name != "":
				names[d.IP] = d.Name
			case d.Hostname != "":
				names[d.IP] = d.Hostname
			case d.Vendor != "":
				names[d.IP] = d.Vendor
			}
		}
	}
	out := RouterUPnP{Info: info, Ports: make([]PortView, 0, len(info.Ports))}
	for _, p := range info.Ports {
		out.Ports = append(out.Ports, PortView{Mapping: p, Device: names[p.InternalClient]})
	}
	return out, nil
}
