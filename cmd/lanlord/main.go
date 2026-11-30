// Command lanlord runs the local router dashboard.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	_ "github.com/kashifkhan0771/lanlord/drivers/all" // registers real drivers
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/core"
	"github.com/kashifkhan0771/lanlord/internal/diagnostics"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/redact"
	"github.com/kashifkhan0771/lanlord/internal/secrets"
	"github.com/kashifkhan0771/lanlord/internal/server"
	"github.com/kashifkhan0771/lanlord/internal/speedtest"
	"github.com/kashifkhan0771/lanlord/internal/store"
	"github.com/kashifkhan0771/lanlord/internal/upnp"
	"github.com/kashifkhan0771/lanlord/internal/wifiscan"
	"github.com/kashifkhan0771/lanlord/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: lanlord <command> [flags]

Commands:
  serve     Start the dashboard
  detect    Find the router and show which driver matches (no login)
  report    Clean a browser HAR capture of the router so it is safe to share
  version   Print the version
`

func main() {
	// Every log line goes through redaction: router errors can quote URLs,
	// tokens and addresses.
	slog.SetDefault(slog.New(redact.NewHandler(slog.NewTextHandler(os.Stderr, nil))))

	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "detect":
		err = runDetect(os.Args[2:])
	case "report":
		err = runReport(os.Args[2:])
	case "version":
		fmt.Println(version)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:7171", "address to listen on (loopback only)")
	dataDir := fs.String("data-dir", defaultDataDir(), "where Lanlord keeps its database")
	_ = fs.Parse(args)

	if err := requireLoopback(*addr); err != nil {
		return err
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(filepath.Join(*dataDir, "lanlord.db"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	opts := realOptions(*dataDir)
	opts.DB = db.DB
	opts.BackupDir = filepath.Join(*dataDir, "backups")
	opts.CaptureDir = filepath.Join(*dataDir, "captures")
	m := core.New(opts)
	go func() {
		m.Start(ctx)
		m.Run(ctx)
	}()
	go loadVendors(ctx, m, *dataDir)

	modes := server.NewModes(m, demoFactory(ctx, *dataDir))
	defer modes.StopDemo()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(server.Config{Addr: *addr, Version: version, Static: web.Static, Modes: modes}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	fmt.Printf("Lanlord %s running at http://%s\n", version, *addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// requireLoopback refuses non-loopback addresses. Lanlord holds the router admin
// password, so it must not be reachable from the LAN until LAN mode with a
// dashboard password exists.
func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("bad --addr %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("--addr %q is not a loopback address, LAN mode is not available yet", addr)
	}
	return nil
}

func realOptions(dataDir string) core.Options {
	return core.Options{
		Drivers: driver.All(),
		Locate:  discovery.Locate,
		Fingerprint: func(ctx context.Context) (driver.Fingerprint, error) {
			return discovery.Collect(ctx, discovery.Options{DataDir: dataDir, SSDPWait: 2 * time.Second})
		},
		HostMAC:         discovery.HostMAC,
		ARP:             discovery.ARPTable,
		DNSLookup:       filter.DNSLookup,
		Prober:          diagnostics.NetProber{},
		SpeedTest:       speedtest.Run,
		WiFiScan:        wifiscan.Scan,
		UPnP:            upnp.Read,
		SpeedTestPublic: true,
	}
}

// demoFactory starts demo Managers on a fake router. Each demo gets its own
// database, wiped first, and an in-memory password store, so a demo never
// touches the user's real data or keychain.
func demoFactory(ctx context.Context, dataDir string) server.DemoFactory {
	return func(preset string) (*core.Manager, func(), error) {
		r, err := fake.New(preset)
		if err != nil {
			return nil, nil, err
		}
		path := filepath.Join(dataDir, "lanlord-fake.db")
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(path + suffix)
		}
		db, err := store.Open(path)
		if err != nil {
			return nil, nil, err
		}
		backups := filepath.Join(dataDir, "demo-backups")
		_ = os.RemoveAll(backups)

		opts := fakeOptions(r)
		opts.DB = db.DB
		opts.Secrets = secrets.NewMemory()
		opts.BackupDir = backups
		m := core.New(opts)
		m.Start(ctx) // instant for a fake router

		demoCtx, cancel := context.WithCancel(ctx)
		go m.Run(demoCtx)
		return m, func() { cancel(); _ = db.Close() }, nil
	}
}

// fakeOptions wires the Manager to an in-memory router on a pretend network.
func fakeOptions(r *fake.Router) core.Options {
	return core.Options{
		Drivers: []driver.Router{r},
		Locate: func(context.Context) (discovery.Router, error) {
			return discovery.Router{IP: "192.168.1.1", MAC: "02:fa:ce:00:00:01"}, nil
		},
		Fingerprint: func(context.Context) (driver.Fingerprint, error) {
			return driver.Fingerprint{
				GatewayIP: "192.168.1.1",
				Web:       driver.WebInfo{Title: fake.PageTitle},
				SSDP:      driver.SSDPInfo{ModelName: fake.Model, Location: "http://192.168.1.1:5000/rootDesc.xml"},
			}, nil
		},
		HostMAC:   func(string) (string, error) { return fake.HostMAC, nil },
		ARP:       func(context.Context) ([]discovery.ARPEntry, error) { return nil, nil },
		Prober:    diagnostics.FakeProber{},
		SpeedTest: speedtest.Fake,
		WiFiScan:  wifiscan.Fake,
		UPnP:      upnp.Fake,
	}
}

// loadVendors loads the OUI list in the background, the first run downloads it.
func loadVendors(ctx context.Context, m *core.Manager, dataDir string) {
	oui, err := discovery.LoadOUI(ctx, dataDir)
	if err != nil {
		slog.Warn("MAC vendor list not available", "err", err)
		return
	}
	m.SetVendorLookup(oui.Vendor)
}

func defaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".lanlord"
	}
	return filepath.Join(home, ".lanlord")
}
