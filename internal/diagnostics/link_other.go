//go:build !darwin && !linux

package diagnostics

import "context"

// On Windows the interface name is what the user named the adapter, which
// is "Wi-Fi" or "Ethernet" unless they renamed it.
func linkType(_ context.Context, iface string) string {
	return typeFromName(iface)
}
