package diagnostics

import (
	"bytes"
	"context"
	"os/exec"
)

func linkType(ctx context.Context, iface string) string {
	out, err := exec.CommandContext(ctx, "networksetup", "-listallhardwareports").Output()
	if err != nil {
		return LinkUnknown
	}
	port, ok := parseHardwarePorts(bytes.NewReader(out))[iface]
	if !ok {
		return LinkUnknown
	}
	return typeFromName(port)
}
