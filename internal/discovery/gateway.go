// Package discovery collects clues about the router without logging in.
package discovery

import "github.com/jackpal/gateway"

// Gateway returns the IPv4 address of the default gateway.
func Gateway() (string, error) {
	ip, err := gateway.DiscoverGateway()
	if err != nil {
		return "", err
	}
	return ip.String(), nil
}
