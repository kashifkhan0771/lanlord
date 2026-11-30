package diagnostics

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kashifkhan0771/lanlord/internal/store"
)

// stubProber is a network where each part can be switched off.
type stubProber struct {
	noLink, routerDown, internetDown, dnsDown bool
	slow                                      time.Duration
	lossEvery                                 int // fail every Nth internet probe
	n                                         int
}

var errDown = errors.New("down")

func (s *stubProber) Link(context.Context, string) (LinkInfo, error) {
	if s.noLink {
		return LinkInfo{}, errDown
	}
	return LinkInfo{Interface: "en0", Type: LinkWiFi}, nil
}

func (s *stubProber) Reach(_ context.Context, addr string) (time.Duration, error) {
	if strings.HasPrefix(addr, "192.168.") {
		if s.routerDown {
			return 0, errDown
		}
		return 2 * time.Millisecond, nil
	}
	if s.internetDown {
		return 0, errDown
	}
	s.n++
	if s.lossEvery > 0 && s.n%s.lossEvery == 0 {
		return 0, errDown
	}
	return 20*time.Millisecond + s.slow, nil
}

func (s *stubProber) Resolve(context.Context, string) error {
	if s.dnsDown {
		return errDown
	}
	return nil
}

func TestCheckVerdicts(t *testing.T) {
	probeGap = 0
	tests := []struct {
		name    string
		p       *stubProber
		failed  string // first failed step
		verdict string
		healthy bool
	}{
		{"all good", &stubProber{}, "", "Everything looks fine.", true},
		{"no link", &stubProber{noLink: true}, "link", "not connected to a network", false},
		{"router down", &stubProber{routerDown: true}, "router", "cannot reach your router", false},
		{"isp down", &stubProber{internetDown: true}, "internet", "usually your ISP", false},
		{"dns down", &stubProber{dnsDown: true}, "dns", "website names fails", false},
		{"lossy", &stubProber{lossEvery: 3}, "", "unstable", false},
		{"slow", &stubProber{slow: 200 * time.Millisecond}, "", "unstable", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Check(context.Background(), tt.p, "192.168.1.1")
			if !strings.Contains(r.Verdict, tt.verdict) || r.Healthy != tt.healthy {
				t.Errorf("verdict = %q healthy=%v", r.Verdict, r.Healthy)
			}
			first := ""
			for _, s := range r.Steps {
				if s.Status == StepFail {
					first = s.ID
					break
				}
			}
			if first != tt.failed {
				t.Errorf("first failed step = %q, want %q (%+v)", first, tt.failed, r.Steps)
			}
			if len(r.Steps) != 5 {
				t.Errorf("got %d steps, want 5", len(r.Steps))
			}
		})
	}
}

func TestQuality(t *testing.T) {
	probeGap = 0
	lat, jit, loss := quality(context.Background(), &stubProber{lossEvery: 5}, "1.1.1.1:443")
	if lat != 20 || jit != 0 || loss != 20 {
		t.Errorf("quality = %v %v %v, want 20 0 20", lat, jit, loss)
	}
}

func pingerEnv(t *testing.T) (*Pinger, *stubProber, *time.Time) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	clock := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	sp := &stubProber{}
	return &Pinger{DB: db.DB, Prober: sp, Now: func() time.Time { return clock }}, sp, &clock
}

func TestPingerOutages(t *testing.T) {
	ctx := context.Background()
	p, sp, clock := pingerEnv(t)
	tick := func() {
		t.Helper()
		if err := p.Tick(ctx, "r1", "192.168.1.1"); err != nil {
			t.Fatal(err)
		}
		*clock = clock.Add(time.Minute)
	}

	tick()
	sp.internetDown = true
	tick() // one failure is not an outage yet
	if o, _ := Outages(ctx, p.DB, "r1", 10); len(o) != 0 {
		t.Fatalf("outage after one failure: %+v", o)
	}
	tick()
	tick()
	sp.internetDown = false
	tick()

	sp.routerDown = true
	tick()
	tick()

	o, _ := Outages(ctx, p.DB, "r1", 10)
	if len(o) != 2 {
		t.Fatalf("outages = %+v, want 2", o)
	}
	router, internet := o[0], o[1]
	if internet.Kind != KindInternet || internet.EndedAt == nil || internet.EndedAt.Sub(internet.StartedAt) != 3*time.Minute {
		t.Errorf("internet outage = %+v, want 3 minutes from the first failure", internet)
	}
	if router.Kind != KindRouter || router.EndedAt != nil {
		t.Errorf("router outage = %+v, want still open", router)
	}

	u, _ := UptimeSince(ctx, p.DB, "r1", clock.Add(-time.Hour))
	if u.Router == nil || *u.Router != 5.0/7*100 || u.Internet == nil {
		t.Errorf("uptime = %+v", u)
	}

	var buf bytes.Buffer
	if err := WriteCSV(ctx, p.DB, "r1", &buf, time.UTC); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], ",3,Internet") || !strings.Contains(lines[2], "ongoing") {
		t.Errorf("csv =\n%s", buf.String())
	}
}

func TestPingerClosesStaleOutageAfterRestart(t *testing.T) {
	ctx := context.Background()
	p, sp, clock := pingerEnv(t)
	sp.internetDown = true
	for i := 0; i < 3; i++ {
		_ = p.Tick(ctx, "r1", "192.168.1.1")
		*clock = clock.Add(time.Minute)
	}
	// Lanlord restarts much later with a working connection.
	*clock = clock.Add(5 * time.Hour)
	sp.internetDown = false
	p2 := &Pinger{DB: p.DB, Prober: sp, Now: p.Now}
	_ = p2.Tick(ctx, "r1", "192.168.1.1")

	o, _ := Outages(ctx, p.DB, "r1", 10)
	if len(o) != 1 || o[0].EndedAt == nil || o[0].EndedAt.Sub(o[0].StartedAt) != 2*time.Minute {
		t.Errorf("stale outage = %+v, want closed at its last check", o)
	}
}

func TestPingerPrunesOldChecks(t *testing.T) {
	ctx := context.Background()
	p, _, clock := pingerEnv(t)
	_ = p.Tick(ctx, "r1", "192.168.1.1")
	*clock = clock.Add(8 * 24 * time.Hour)
	_ = p.Tick(ctx, "r1", "192.168.1.1")
	var n int
	_ = p.DB.QueryRow(`SELECT COUNT(*) FROM pings`).Scan(&n)
	if n != 2 {
		t.Errorf("pings after prune = %d, want only the 2 new ones", n)
	}
}

func TestHourly(t *testing.T) {
	ctx := context.Background()
	p, sp, clock := pingerEnv(t)
	_ = p.Tick(ctx, "r1", "192.168.1.1") // 2 good checks at 12:00
	sp.internetDown = true
	*clock = clock.Add(time.Hour)
	_ = p.Tick(ctx, "r1", "192.168.1.1") // router good, internet bad at 13:00
	hours, err := Hourly(ctx, p.DB, "r1", *clock)
	if err != nil {
		t.Fatal(err)
	}
	if len(hours) != 24 || hours[23].OK == nil || *hours[23].OK != 50 || *hours[22].OK != 100 || hours[0].OK != nil {
		t.Errorf("last hours = %+v %+v, first = %+v", hours[22], hours[23], hours[0])
	}
}

func TestPingerKeepsRoutersApart(t *testing.T) {
	ctx := context.Background()
	p, sp, clock := pingerEnv(t)
	tick := func(key string) {
		t.Helper()
		if err := p.Tick(ctx, key, "192.168.1.1"); err != nil {
			t.Fatal(err)
		}
		*clock = clock.Add(time.Minute)
	}
	sp.internetDown = true
	tick("r1")
	tick("r1") // outage opens on r1
	tick("r1")
	// This computer moves to another network that works.
	sp.internetDown = false
	tick("r2")

	if o, _ := Outages(ctx, p.DB, "r2", 10); len(o) != 0 {
		t.Errorf("r2 outages = %+v, want none from r1", o)
	}
	o, _ := Outages(ctx, p.DB, "r1", 10)
	if len(o) != 1 || o[0].EndedAt == nil || o[0].EndedAt.Sub(o[0].StartedAt) != 2*time.Minute {
		t.Errorf("r1 outage = %+v, want closed at its last check when leaving", o)
	}
	if u, _ := UptimeSince(ctx, p.DB, "r2", clock.Add(-time.Hour)); u.Checks != 1 || *u.Internet != 100 {
		t.Errorf("r2 uptime = %+v, want only its own good check", u)
	}
}
