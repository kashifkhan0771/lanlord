package core

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/diagnostics"
	"github.com/kashifkhan0771/lanlord/internal/speedtest"
)

// Speed test errors.
var (
	ErrConsent = errors.New("M-Lab publishes speed test results, including your IP address, as open data. Agree to continue")
	ErrBusy    = errors.New("a speed test is already running")
)

const (
	settingConsent = "mlab_consent"
	settingPinger  = "pinger_seconds"
)

// pingerChoices are the allowed background check intervals in seconds.
// Zero turns the checks off.
var pingerChoices = map[int]bool{0: true, 30: true, 60: true, 300: true}

const defaultPingerSeconds = 60

// SpeedState is the live state of the speed test.
type SpeedState struct {
	Running bool         `json:"running"`
	Phase   string       `json:"phase,omitempty"`
	Mbps    float64      `json:"mbps,omitempty"`
	Error   string       `json:"error,omitempty"`
	Last    *SpeedRecord `json:"last,omitempty"`
}

// SpeedRecord is one saved speed test.
type SpeedRecord struct {
	CreatedAt    time.Time `json:"created_at"`
	DownloadMbps float64   `json:"download_mbps"`
	UploadMbps   float64   `json:"upload_mbps"`
	LatencyMS    float64   `json:"latency_ms"`
	Server       string    `json:"server"`
	Link         string    `json:"link"` // wifi, ethernet or unknown
}

// StartSpeedTest starts a test in the background. Poll SpeedTestState for
// progress. accept records the user's OK to M-Lab publishing the result.
func (m *Manager) StartSpeedTest(ctx context.Context, accept bool) error {
	if m.opts.SpeedTest == nil {
		return ErrUnsupported
	}
	if m.opts.SpeedTestPublic {
		ok, err := m.setting(ctx, settingConsent)
		if err != nil {
			return err
		}
		if ok != "1" {
			if !accept {
				return ErrConsent
			}
			if err := m.setSetting(ctx, settingConsent, "1"); err != nil {
				return err
			}
		}
	}

	m.mu.Lock()
	if m.speed.Running {
		m.mu.Unlock()
		return ErrBusy
	}
	m.speed = SpeedState{Running: true, Phase: "starting", Last: m.speed.Last}
	gw, key := m.gatewayIP, m.key
	m.mu.Unlock()

	// Detached from the request: the test outlives the HTTP call.
	go m.runSpeedTest(context.WithoutCancel(ctx), key, gw)
	return nil
}

func (m *Manager) runSpeedTest(ctx context.Context, routerKey, gatewayIP string) {
	res, err := m.opts.SpeedTest(ctx, func(p speedtest.Progress) {
		m.mu.Lock()
		m.speed.Phase, m.speed.Mbps = p.Phase, p.Mbps
		m.mu.Unlock()
	})
	link := diagnostics.LinkUnknown
	if m.opts.Prober != nil {
		if l, err := m.opts.Prober.Link(ctx, gatewayIP); err == nil {
			link = l.Type
		}
	}

	rec := SpeedRecord{CreatedAt: m.now(), DownloadMbps: res.DownloadMbps, UploadMbps: res.UploadMbps,
		LatencyMS: res.LatencyMS, Server: res.Server, Link: link}
	if err == nil {
		_, err = m.opts.DB.ExecContext(ctx, `
			INSERT INTO speedtests (router_key, created_at, download_mbps, upload_mbps, latency_ms, server, link) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			routerKey, rec.CreatedAt.Format(time.RFC3339), rec.DownloadMbps, rec.UploadMbps, rec.LatencyMS, rec.Server, rec.Link)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.speed.Running, m.speed.Phase, m.speed.Mbps = false, "", 0
	if err != nil {
		m.speed.Error = err.Error()
		return
	}
	m.speed.Last = &rec
}

// SpeedTestState returns the live speed test state.
func (m *Manager) SpeedTestState() SpeedState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.speed
}

// SpeedHistory returns the current router's saved speed tests, newest first.
func (m *Manager) SpeedHistory(ctx context.Context, limit int) ([]SpeedRecord, error) {
	rows, err := m.opts.DB.QueryContext(ctx, `
		SELECT created_at, download_mbps, upload_mbps, latency_ms, server, link
		FROM speedtests WHERE router_key = ? ORDER BY id DESC LIMIT ?`, m.routerKey(), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SpeedRecord{}
	for rows.Next() {
		var r SpeedRecord
		var created string
		if err := rows.Scan(&created, &r.DownloadMbps, &r.UploadMbps, &r.LatencyMS, &r.Server, &r.Link); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Diagnose runs "Check my connection".
func (m *Manager) Diagnose(ctx context.Context) (diagnostics.Report, error) {
	if m.opts.Prober == nil {
		return diagnostics.Report{}, ErrUnsupported
	}
	return diagnostics.Check(ctx, m.opts.Prober, m.Status().GatewayIP), nil
}

// Health is the uptime screen: uptime for a day and a week, the last 24
// hours for a sparkline, recent outages and the check interval.
type Health struct {
	Day           diagnostics.Uptime   `json:"day"`
	Week          diagnostics.Uptime   `json:"week"`
	Hours         []diagnostics.Hour   `json:"hours"`
	Outages       []diagnostics.Outage `json:"outages"`
	PingerSeconds int                  `json:"pinger_seconds"`
}

// Health returns uptime and the outage log.
func (m *Manager) Health(ctx context.Context) (Health, error) {
	var h Health
	var err error
	now, key := m.now(), m.routerKey()
	if h.Day, err = diagnostics.UptimeSince(ctx, m.opts.DB, key, now.Add(-24*time.Hour)); err != nil {
		return h, err
	}
	if h.Week, err = diagnostics.UptimeSince(ctx, m.opts.DB, key, now.Add(-7*24*time.Hour)); err != nil {
		return h, err
	}
	if h.Hours, err = diagnostics.Hourly(ctx, m.opts.DB, key, now); err != nil {
		return h, err
	}
	if h.Outages, err = diagnostics.Outages(ctx, m.opts.DB, key, 50); err != nil {
		return h, err
	}
	h.PingerSeconds, err = m.pingerSeconds(ctx)
	return h, err
}

// OutagesCSV writes the whole outage log as CSV in local time.
func (m *Manager) OutagesCSV(ctx context.Context, w io.Writer) error {
	return diagnostics.WriteCSV(ctx, m.opts.DB, m.routerKey(), w, time.Local)
}

// SetPingerSeconds sets how often the background check runs. 0 turns it off.
func (m *Manager) SetPingerSeconds(ctx context.Context, sec int) error {
	if !pingerChoices[sec] {
		return ErrInvalid
	}
	return m.setSetting(ctx, settingPinger, strconv.Itoa(sec))
}

func (m *Manager) pingerSeconds(ctx context.Context) (int, error) {
	v, err := m.setting(ctx, settingPinger)
	if err != nil || v == "" {
		return defaultPingerSeconds, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || !pingerChoices[n] {
		return defaultPingerSeconds, nil
	}
	return n, nil
}

// runPinger checks the router and internet on the configured interval. It
// reads the interval each round, so a change applies from the next check.
func (m *Manager) runPinger(ctx context.Context) {
	if m.opts.Prober == nil {
		return
	}
	p := &diagnostics.Pinger{DB: m.opts.DB, Prober: m.opts.Prober, Now: m.opts.Now}
	for {
		sec, _ := m.pingerSeconds(ctx)
		wait := time.Duration(sec) * time.Second
		if sec == 0 {
			wait = 30 * time.Second // off, look again later
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		gw, key := m.Status().GatewayIP, m.routerKey()
		if sec == 0 || gw == "" {
			continue
		}
		if err := p.Tick(ctx, key, gw); err != nil && ctx.Err() == nil {
			slog.Warn("background check failed to save", "err", err)
		}
	}
}

func (m *Manager) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := m.opts.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (m *Manager) setSetting(ctx context.Context, key, value string) error {
	_, err := m.opts.DB.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
