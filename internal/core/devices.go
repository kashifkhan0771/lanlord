package core

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
)

// refreshAfter is how long a device list stays fresh. Each refresh is a
// router login, so pages opening in quick succession share one.
const refreshAfter = 30 * time.Second

// Device is a device as the UI shows it: what the router reports, plus what
// the user told us about it.
type Device struct {
	MAC          string      `json:"mac"`
	Name         string      `json:"name"`
	Group        string      `json:"group"`
	IP           string      `json:"ip"`
	Hostname     string      `json:"hostname"`
	Vendor       string      `json:"vendor"`
	Conn         driver.Conn `json:"conn"`
	Online       bool        `json:"online"`
	Private      bool        `json:"private"` // random MAC, no vendor
	ThisComputer bool        `json:"this_computer"`
	Blocked      bool        `json:"blocked"`
	BlockedUntil *time.Time  `json:"blocked_until,omitempty"`
	FirstSeen    time.Time   `json:"first_seen"`
	LastSeen     time.Time   `json:"last_seen"`
}

// Devices returns every device we have seen, refreshing from the router when
// the last refresh is older than 30 seconds. A failed refresh is not an
// error here, the list is returned from the database and the connection
// status tells the user what is wrong.
func (m *Manager) Devices(ctx context.Context) ([]Device, error) {
	m.mu.Lock()
	stale := m.now().Sub(m.refreshed) > refreshAfter
	m.mu.Unlock()
	if stale {
		_ = m.RefreshDevices(ctx)
	}
	return m.storedDevices(ctx)
}

// RefreshDevices reads the live device list and records it.
func (m *Manager) RefreshDevices(ctx context.Context) error {
	live, err := m.liveDevices(ctx)
	if err != nil {
		return err
	}
	if err := m.recordDevices(ctx, live); err != nil {
		return err
	}
	byMAC := make(map[string]driver.Device, len(live))
	for _, d := range live {
		byMAC[d.MAC] = d
	}
	m.mu.Lock()
	m.live, m.refreshed = byMAC, m.now()
	m.mu.Unlock()
	return nil
}

func (m *Manager) liveDevices(ctx context.Context) ([]driver.Device, error) {
	m.mu.Lock()
	state, gw := m.state, m.gatewayIP
	m.mu.Unlock()

	if state == StateGeneric || state == StateGuest {
		entries, err := m.opts.ARP(ctx)
		if err != nil {
			return nil, err
		}
		var out []driver.Device
		for _, e := range entries {
			if e.IP != gw {
				out = append(out, driver.Device{MAC: e.MAC, IP: e.IP})
			}
		}
		return out, nil
	}

	if !m.can(driver.CapDevices) {
		return nil, ErrUnsupported
	}
	var out []driver.Device
	err := m.withRouter(ctx, func(r driver.Router) error {
		l, ok := r.(driver.DeviceLister)
		if !ok {
			return ErrUnsupported
		}
		devs, err := l.ListDevices(ctx)
		out = devs
		return err
	})
	for i := range out {
		out[i].MAC = discovery.NormalizeMAC(out[i].MAC)
	}
	return out, err
}

// recordDevices upserts the live list and raises a "new device" alert for
// MACs we have never seen. The very first refresh raises no alerts, or the
// user would get one for every device they already own.
func (m *Manager) recordDevices(ctx context.Context, live []driver.Device) error {
	now, key := m.now().Format(time.RFC3339), m.routerKey()
	tx, err := m.opts.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var known int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM devices WHERE router_key = ?`, key).Scan(&known); err != nil {
		return err
	}
	for _, d := range live {
		if d.MAC == "" {
			continue
		}
		res, err := tx.ExecContext(ctx, `UPDATE devices SET ip = ?, hostname = ?, conn = ?, last_seen = ? WHERE router_key = ? AND mac = ?`,
			d.IP, d.Hostname, string(d.Conn), now, key, d.MAC)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO devices (router_key, mac, ip, hostname, conn, first_seen, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			key, d.MAC, d.IP, d.Hostname, string(d.Conn), now, now); err != nil {
			return err
		}
		if known > 0 {
			label := d.Hostname
			if label == "" {
				label = d.MAC
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO alerts (router_key, kind, mac, message, created_at) VALUES (?, 'new_device', ?, ?, ?)`,
				key, d.MAC, "New device joined: "+label, now); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (m *Manager) storedDevices(ctx context.Context) ([]Device, error) {
	rows, err := m.opts.DB.QueryContext(ctx, `
		SELECT d.mac, d.name, COALESCE(d.group_name, ''), d.ip, d.hostname, d.conn, d.first_seen, d.last_seen,
			b.mac IS NOT NULL, b.until
		FROM devices d LEFT JOIN blocks b ON b.router_key = d.router_key AND b.mac = d.mac
		WHERE d.router_key = ?
		ORDER BY d.last_seen DESC, d.mac`, m.routerKey())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	m.mu.Lock()
	live, host, vendor := m.live, m.hostMAC, m.vendor
	m.mu.Unlock()

	var out []Device
	for rows.Next() {
		var d Device
		var conn, first, last string
		var until sql.NullString
		if err := rows.Scan(&d.MAC, &d.Name, &d.Group, &d.IP, &d.Hostname, &conn, &first, &last, &d.Blocked, &until); err != nil {
			return nil, err
		}
		d.Conn = driver.Conn(conn)
		d.FirstSeen, _ = time.Parse(time.RFC3339, first)
		d.LastSeen, _ = time.Parse(time.RFC3339, last)
		if until.Valid {
			t, _ := time.Parse(time.RFC3339, until.String)
			d.BlockedUntil = &t
		}
		_, d.Online = live[d.MAC]
		d.Private = discovery.IsRandomMAC(d.MAC)
		d.ThisComputer = d.MAC == host
		if vendor != nil && !d.Private {
			d.Vendor = vendor(d.MAC)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeviceUpdate holds the fields a user can change. Nil means unchanged, and
// an empty Group removes the device from its group.
type DeviceUpdate struct {
	Name  *string `json:"name"`
	Group *string `json:"group"`
}

// UpdateDevice renames a device or moves it to a group.
func (m *Manager) UpdateDevice(ctx context.Context, mac string, u DeviceUpdate) error {
	mac = discovery.NormalizeMAC(mac)
	if u.Name != nil {
		name := strings.TrimSpace(*u.Name)
		if len(name) > 64 {
			return fmt.Errorf("%w: name is longer than 64 characters", ErrInvalid)
		}
		if err := m.execOne(ctx, `UPDATE devices SET name = ? WHERE router_key = ? AND mac = ?`, name, m.routerKey(), mac); err != nil {
			return err
		}
	}
	if u.Group != nil {
		var group any // NULL when empty
		if g := strings.TrimSpace(*u.Group); g != "" {
			group = g
		}
		err := m.execOne(ctx, `UPDATE devices SET group_name = ? WHERE router_key = ? AND mac = ?`, group, m.routerKey(), mac)
		if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
			return fmt.Errorf("%w: no group named %q", ErrInvalid, *u.Group)
		}
		return err
	}
	return nil
}

// Groups lists group names, sorted.
func (m *Manager) Groups(ctx context.Context) ([]string, error) {
	rows, err := m.opts.DB.QueryContext(ctx, `SELECT name FROM groups ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// AddGroup creates a group. Adding an existing name is not an error.
func (m *Manager) AddGroup(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 40 {
		return fmt.Errorf("%w: group name must be 1 to 40 characters", ErrInvalid)
	}
	_, err := m.opts.DB.ExecContext(ctx, `INSERT INTO groups (name) VALUES (?) ON CONFLICT DO NOTHING`, name)
	return err
}

// DeleteGroup removes a group. Its devices stay, without a group.
func (m *Manager) DeleteGroup(ctx context.Context, name string) error {
	return m.execOne(ctx, `DELETE FROM groups WHERE name = ?`, name)
}

// Alert is an in-app notification.
type Alert struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	MAC       string    `json:"mac"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	Read      bool      `json:"read"`
}

// Alerts returns the current router's 50 newest alerts.
func (m *Manager) Alerts(ctx context.Context) ([]Alert, error) {
	rows, err := m.opts.DB.QueryContext(ctx,
		`SELECT id, kind, mac, message, created_at, read FROM alerts WHERE router_key = ? ORDER BY id DESC LIMIT 50`,
		m.routerKey())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		var created string
		if err := rows.Scan(&a.ID, &a.Kind, &a.MAC, &a.Message, &created, &a.Read); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkAlertsRead marks every alert of the current router as read.
func (m *Manager) MarkAlertsRead(ctx context.Context) error {
	_, err := m.opts.DB.ExecContext(ctx, `UPDATE alerts SET read = 1 WHERE router_key = ? AND read = 0`, m.routerKey())
	return err
}

// execOne runs a statement that must change exactly one row.
func (m *Manager) execOne(ctx context.Context, query string, args ...any) error {
	res, err := m.opts.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
