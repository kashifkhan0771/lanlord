package fake

import (
	"context"

	"github.com/kashifkhan0771/lanlord/driver"
)

// The fake starts with the risky settings many ISP routers ship with.
func seedSecurity() driver.SecuritySettings {
	on, off := true, false
	return driver.SecuritySettings{WPS: &on, RemoteAdmin: &off, UPnP: &on, DefaultPassword: &on}
}

// GetSecurity implements driver.SecurityConfigurer.
func (r *Router) GetSecurity(_ context.Context) (driver.SecuritySettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapSecurity); err != nil {
		return driver.SecuritySettings{}, err
	}
	return copySecurity(r.security), nil
}

// SetSecurity implements driver.SecurityConfigurer.
func (r *Router) SetSecurity(_ context.Context, s driver.SecuritySettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapSecurity); err != nil {
		return err
	}
	set := func(dst **bool, v *bool) {
		if v != nil {
			b := *v
			*dst = &b
		}
	}
	set(&r.security.WPS, s.WPS)
	set(&r.security.RemoteAdmin, s.RemoteAdmin)
	set(&r.security.UPnP, s.UPnP)
	return nil
}

// SecurityState returns the settings without a login, for tests.
func (r *Router) SecurityState() driver.SecuritySettings {
	r.mu.Lock()
	defer r.mu.Unlock()
	return copySecurity(r.security)
}

func copySecurity(s driver.SecuritySettings) driver.SecuritySettings {
	cp := func(v *bool) *bool {
		if v == nil {
			return nil
		}
		b := *v
		return &b
	}
	return driver.SecuritySettings{WPS: cp(s.WPS), RemoteAdmin: cp(s.RemoteAdmin), UPnP: cp(s.UPnP), DefaultPassword: cp(s.DefaultPassword)}
}
