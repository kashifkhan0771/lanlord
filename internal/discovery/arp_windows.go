package discovery

import (
	"bytes"
	"context"
	"os/exec"
)

// ARPTable reads the OS ARP table.
func ARPTable(ctx context.Context) ([]ARPEntry, error) {
	out, err := exec.CommandContext(ctx, "arp", "-a").Output()
	if err != nil {
		return nil, err
	}
	return parseARPWindows(bytes.NewReader(out)), nil
}
