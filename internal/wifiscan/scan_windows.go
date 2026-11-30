package wifiscan

import (
	"context"
	"os/exec"
)

// Scan lists nearby networks with netsh.
func Scan(ctx context.Context) (Result, error) {
	out, err := exec.CommandContext(ctx, "netsh", "wlan", "show", "networks", "mode=bssid").Output()
	if err != nil {
		return Result{}, err
	}
	return ParseNetsh(string(out)), nil
}
