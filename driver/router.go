package driver

import "context"

// Rebooter restarts the router. Capability: reboot. The router drops the
// session while it restarts, so callers must not use it afterwards.
type Rebooter interface {
	Reboot(ctx context.Context) error
}
