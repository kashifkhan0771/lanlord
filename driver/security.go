package driver

import "context"

// SecuritySettings are router settings that affect how safe the network
// is. A nil field means the driver cannot read that setting.
type SecuritySettings struct {
	WPS         *bool `json:"wps,omitempty"`
	RemoteAdmin *bool `json:"remote_admin,omitempty"` // admin page reachable from the internet
	UPnP        *bool `json:"upnp,omitempty"`
	// DefaultPassword is true when the router itself warns that the admin
	// password was never changed. Drivers set it only when the router says so.
	DefaultPassword *bool `json:"default_password,omitempty"`
}

// SecurityConfigurer reads and changes security settings. Capability:
// security. SetSecurity changes only the non-nil fields, and never
// DefaultPassword.
type SecurityConfigurer interface {
	GetSecurity(ctx context.Context) (SecuritySettings, error)
	SetSecurity(ctx context.Context, s SecuritySettings) error
}
