package upnp

import (
	"context"
	"time"
)

// Fake returns made-up router answers, for demo mode.
func Fake(context.Context, string, string) (Info, error) {
	return Info{
		Connection:    "Connected",
		UptimeSeconds: 3*86400 + 4*3600 + 12*60,
		ExternalIP:    "203.0.113.24",
		BytesSent:     18_400_000_000,
		BytesReceived: 231_700_000_000,
		MaxUpBits:     50_000_000,
		MaxDownBits:   300_000_000,
		Ports: []Mapping{
			{ExternalPort: 3074, Protocol: "UDP", InternalClient: "192.168.1.17", InternalPort: 3074, Description: "Xbox", Enabled: true},
			{ExternalPort: 51413, Protocol: "TCP", InternalClient: "192.168.1.14", InternalPort: 51413, Description: "Transmission", Enabled: true},
		},
		ReadAt: time.Now(),
	}, nil
}
