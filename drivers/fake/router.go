package fake

import (
	"context"

	"github.com/kashifkhan0771/lanlord/driver"
)

// Reboot implements driver.Rebooter. Like a real router it ends the session.
func (r *Router) Reboot(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapReboot); err != nil {
		return err
	}
	r.boots++
	r.loggedIn = false
	return nil
}

// Boots returns how many times the router was rebooted, for tests.
func (r *Router) Boots() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.boots
}
