package discovery

import (
	"context"
	"os"
)

// ARPTable reads the OS ARP table.
func ARPTable(_ context.Context) ([]ARPEntry, error) {
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return parseProcNetARP(f), nil
}
