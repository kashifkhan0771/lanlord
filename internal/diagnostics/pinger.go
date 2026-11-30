package diagnostics

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"time"
)

// Outage kinds.
const (
	KindRouter   = "router"   // this computer could not reach the router
	KindInternet = "internet" // router fine, internet down
)

// failsToOpen is how many failed checks in a row open an outage, so one
// dropped connection is not reported as an outage.
const failsToOpen = 2

// pingsKeep is how long raw check results are kept.
const pingsKeep = 7 * 24 * time.Hour

// Pinger checks the router and the internet on a timer and keeps an outage
// log the user can show their ISP.
type Pinger struct {
	DB     *sql.DB
	Prober Prober
	Now    func() time.Time

	key       string // router the counts below belong to
	fails     map[string]int
	firstFail map[string]time.Time
	pruned    time.Time
}

// Tick runs one check of the router and the internet and records it under
// routerKey, the key of the router this computer is connected to.
func (p *Pinger) Tick(ctx context.Context, routerKey, gatewayIP string) error {
	if p.fails == nil || routerKey != p.key {
		p.key = routerKey
		p.fails, p.firstFail = map[string]int{}, map[string]time.Time{}
		// An outage still open from before a restart, or on the network
		// this computer just left, ended at some unknown time. Close it at
		// its last recorded check.
		if _, err := p.DB.ExecContext(ctx, `
			UPDATE outages SET ended_at = COALESCE(
				(SELECT MAX(created_at) FROM pings
				 WHERE router_key = outages.router_key AND created_at >= outages.started_at), started_at)
			WHERE ended_at IS NULL`); err != nil {
			return err
		}
	}
	now := p.Now().UTC()

	routerRTT, routerErr := reachRouter(ctx, p.Prober, gatewayIP)
	if err := p.record(ctx, now, KindRouter, routerRTT, routerErr); err != nil {
		return err
	}
	if routerErr != nil {
		// Without the router the internet is down too, but that is not the
		// ISP's fault, so only a router outage is counted.
		return p.prune(ctx, now)
	}
	_, netRTT, netErr := reachInternet(ctx, p.Prober)
	if err := p.record(ctx, now, KindInternet, netRTT, netErr); err != nil {
		return err
	}
	return p.prune(ctx, now)
}

func (p *Pinger) record(ctx context.Context, now time.Time, kind string, rtt time.Duration, failure error) error {
	ok := failure == nil
	var msVal any
	if ok {
		msVal = ms(rtt)
	}
	ts := now.Format(time.RFC3339)
	if _, err := p.DB.ExecContext(ctx, `INSERT INTO pings (router_key, created_at, target, ok, ms) VALUES (?, ?, ?, ?, ?)`,
		p.key, ts, kind, ok, msVal); err != nil {
		return err
	}

	if ok {
		if p.fails[kind] >= failsToOpen {
			if _, err := p.DB.ExecContext(ctx, `UPDATE outages SET ended_at = ? WHERE router_key = ? AND kind = ? AND ended_at IS NULL`, ts, p.key, kind); err != nil {
				return err
			}
		}
		p.fails[kind] = 0
		return nil
	}

	p.fails[kind]++
	if p.fails[kind] == 1 {
		p.firstFail[kind] = now
	}
	if p.fails[kind] == failsToOpen {
		_, err := p.DB.ExecContext(ctx, `INSERT INTO outages (router_key, kind, started_at) VALUES (?, ?, ?)`,
			p.key, kind, p.firstFail[kind].Format(time.RFC3339))
		return err
	}
	return nil
}

// prune drops check results older than pingsKeep, at most once an hour.
func (p *Pinger) prune(ctx context.Context, now time.Time) error {
	if now.Sub(p.pruned) < time.Hour {
		return nil
	}
	p.pruned = now
	_, err := p.DB.ExecContext(ctx, `DELETE FROM pings WHERE created_at < ?`, now.Add(-pingsKeep).Format(time.RFC3339))
	return err
}

// Uptime is the share of successful checks per target.
type Uptime struct {
	Router   *float64 `json:"router"`   // percent, nil when there are no checks
	Internet *float64 `json:"internet"` // percent, nil when there are no checks
	Checks   int      `json:"checks"`
}

// UptimeSince summarises the checks of router routerKey since t.
func UptimeSince(ctx context.Context, db *sql.DB, routerKey string, t time.Time) (Uptime, error) {
	var u Uptime
	rows, err := db.QueryContext(ctx, `
		SELECT target, COUNT(*), SUM(ok) FROM pings WHERE router_key = ? AND created_at >= ? GROUP BY target`,
		routerKey, t.UTC().Format(time.RFC3339))
	if err != nil {
		return u, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var target string
		var total, ok int
		if err := rows.Scan(&target, &total, &ok); err != nil {
			return u, err
		}
		pct := float64(ok) * 100 / float64(total)
		switch target {
		case KindRouter:
			u.Router = &pct
			u.Checks = total
		case KindInternet:
			u.Internet = &pct
		}
	}
	return u, rows.Err()
}

// Hour is the internet health of one hour, for the dashboard sparkline.
type Hour struct {
	Hour string   `json:"hour"` // RFC 3339, start of the hour in UTC
	OK   *float64 `json:"ok"`   // percent of good checks, nil when none ran
}

// Hourly returns the last 24 hours of router routerKey, oldest first. A
// check counts as good only when both the router and the internet answered.
func Hourly(ctx context.Context, db *sql.DB, routerKey string, now time.Time) ([]Hour, error) {
	now = now.UTC().Truncate(time.Hour)
	from := now.Add(-23 * time.Hour)
	rows, err := db.QueryContext(ctx, `
		SELECT substr(created_at, 1, 13), COUNT(*), SUM(ok) FROM pings
		WHERE router_key = ? AND created_at >= ? GROUP BY 1`, routerKey, from.Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	byHour := map[string]float64{}
	for rows.Next() {
		var h string
		var total, ok int
		if err := rows.Scan(&h, &total, &ok); err != nil {
			return nil, err
		}
		byHour[h] = float64(ok) * 100 / float64(total)
	}
	out := make([]Hour, 24)
	for i := range out {
		t := from.Add(time.Duration(i) * time.Hour)
		out[i].Hour = t.Format(time.RFC3339)
		if v, ok := byHour[t.Format("2006-01-02T15")]; ok {
			out[i].OK = &v
		}
	}
	return out, rows.Err()
}

// Outage is one row of the outage log.
type Outage struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// Outages returns the newest outages of router routerKey first.
func Outages(ctx context.Context, db *sql.DB, routerKey string, limit int) ([]Outage, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, kind, started_at, ended_at FROM outages WHERE router_key = ? ORDER BY id DESC LIMIT ?`,
		routerKey, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Outage{}
	for rows.Next() {
		var o Outage
		var start string
		var end sql.NullString
		if err := rows.Scan(&o.ID, &o.Kind, &start, &end); err != nil {
			return nil, err
		}
		o.StartedAt, _ = time.Parse(time.RFC3339, start)
		if end.Valid {
			t, _ := time.Parse(time.RFC3339, end.String)
			o.EndedAt = &t
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// WriteCSV writes every outage of router routerKey as CSV, oldest first, in
// local time so it reads naturally when sent to an ISP.
func WriteCSV(ctx context.Context, db *sql.DB, routerKey string, w io.Writer, loc *time.Location) error {
	all, err := Outages(ctx, db, routerKey, 1_000_000)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"start", "end", "duration_minutes", "what_was_down"})
	for i := len(all) - 1; i >= 0; i-- {
		o := all[i]
		end, dur := "ongoing", ""
		if o.EndedAt != nil {
			end = o.EndedAt.In(loc).Format("2006-01-02 15:04:05")
			dur = fmt.Sprintf("%.0f", o.EndedAt.Sub(o.StartedAt).Minutes())
		}
		what := "Internet (router was reachable)"
		if o.Kind == KindRouter {
			what = "Router not reachable from this computer"
		}
		_ = cw.Write([]string{o.StartedAt.In(loc).Format("2006-01-02 15:04:05"), end, dur, what})
	}
	cw.Flush()
	return cw.Error()
}
