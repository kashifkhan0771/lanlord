package discovery

import (
	"bytes"
	"context"
	"os/exec"
)

// ARPTable reads the OS ARP table.
func ARPTable(ctx context.Context) ([]ARPEntry, error) {
	out, err := exec.CommandContext(ctx, "arp", "-an").Output()
	if err != nil {
		return nil, err
	}
	return parseARPBSD(bytes.NewReader(out)), nil
}
