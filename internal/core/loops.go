package core

import (
	"context"
	"log/slog"
	"time"
)

// Background loop intervals. Device refreshes are a router login each, so
// they are kept rare.
const (
	blockCheckEvery    = 30 * time.Second
	deviceRefreshEvery = 5 * time.Minute
	scheduleEvery      = time.Minute
	networkCheckEvery  = time.Minute
)

// Run ends timed blocks, refreshes devices (for new device alerts), runs
// scheduled reboots and the background connection check, and notices a move
// to another network, until ctx is done. Errors are logged, never retried in
// a tight loop.
func (m *Manager) Run(ctx context.Context) {
	go m.runPinger(ctx)

	blocks := time.NewTicker(blockCheckEvery)
	devices := time.NewTicker(deviceRefreshEvery)
	schedules := time.NewTicker(scheduleEvery)
	network := time.NewTicker(networkCheckEvery)
	defer network.Stop()
	defer blocks.Stop()
	defer devices.Stop()
	defer schedules.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-blocks.C:
			if err := m.ExpireBlocks(ctx); err != nil {
				slog.Warn("timed unblock failed, will try again", "err", err)
			}
		case <-network.C:
			m.checkNetwork(ctx)
		case <-schedules.C:
			m.checkRebootSchedule(ctx)
			m.runSchedules(ctx)
		case <-devices.C:
			if s := m.Status().State; s != StateReady && s != StateGeneric && s != StateGuest {
				continue
			}
			if err := m.RefreshDevices(ctx); err != nil {
				slog.Warn("device refresh failed", "err", err)
			}
		}
	}
}

// checkNetwork starts over when this computer is on another router than the
// one Lanlord is using, so the new network's data is filed under its own
// router. A router it cannot identify this time (offline, or a login page
// that did not load) is not taken as a change.
func (m *Manager) checkNetwork(ctx context.Context) {
	r, err := m.opts.Locate(ctx)
	if err != nil || (r.MAC == "" && r.PageID == "") {
		return
	}
	if r.Key() == m.routerKey() && r.IP == m.Status().GatewayIP {
		return
	}
	slog.Info("network changed, finding the router again")
	m.Start(ctx)
}
