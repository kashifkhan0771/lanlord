package diagnostics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

func linkType(_ context.Context, iface string) string {
	// The kernel only creates this folder for wireless interfaces.
	if _, err := os.Stat(filepath.Join("/sys/class/net", iface, "wireless")); err == nil {
		return LinkWiFi
	}
	if strings.HasPrefix(iface, "en") || strings.HasPrefix(iface, "eth") {
		return LinkEthernet
	}
	return typeFromName(iface)
}
