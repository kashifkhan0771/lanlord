//go:build !darwin && !linux && !windows

package discovery

import (
	"context"
	"errors"
)

// ARPTable is not implemented on this OS yet.
func ARPTable(_ context.Context) ([]ARPEntry, error) {
	return nil, errors.New("reading the ARP table is not supported on this OS")
}
