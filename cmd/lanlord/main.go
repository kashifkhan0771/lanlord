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
	"strings"
	"syscall"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/core"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
	"github.com/kashifkhan0771/lanlord/internal/filter"
	"github.com/kashifkhan0771/lanlord/internal/server"
	"github.com/kashifkhan0771/lanlord/internal/store"
	"github.com/kashifkhan0771/lanlord/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: lanlord <command> [flags]

Commands:
  serve     Start the dashboard
  detect    Find the router and show which driver matches (no login)
  version   Print the version
`

func main() {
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
	fakePreset := fs.String("fake", "", "use a fake router instead of the real one ("+strings.Join(fake.PresetNames(), ", ")+")")
	_ = fs.Parse(args)

	if err := requireLoopback(*addr); err != nil {
		return err
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var opts core.Options
	dbFile := "lanlord.db"
	if *fakePreset != "" {
		r, err := fake.New(*fakePreset)
		if err != nil {
			return err
		}
		// Keep fake runs away from real data: their own database, started
		// fresh each time, and an in-memory keychain.
		dbFile = "lanlord-fake.db"
		for _, suffix := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(filepath.Join(*dataDir, dbFile+suffix))
		}
		keyring.MockInit()
		opts = fakeOptions(r)
		fmt.Printf("Fake router %q, log in with %s / %s\n", *fakePreset, fake.Username, fake.Password)
	} else {
		opts = realOptions(*dataDir)
	}

	db, err := store.Open(filepath.Join(*dataDir, dbFile))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	opts.DB = db.DB

	m := core.New(opts)
	go func() {
		m.Start(ctx)
		m.Run(ctx)
	}()
	if *fakePreset == "" {
		go loadVendors(ctx, m, *dataDir)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(server.Config{Addr: *addr, Version: version, Static: web.Static, Core: m}),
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
		HostMAC:   discovery.HostMAC,
		ARP:       discovery.ARPTable,
		DNSLookup: filter.DNSLookup,
	}
}

// fakeOptions wires the Manager to an in-memory router on a pretend network.
func fakeOptions(r *fake.Router) core.Options {
	return core.Options{
		Drivers: []driver.Router{r},
		Locate: func(context.Context) (string, string, error) {
			return "192.168.1.1", "02:fa:ce:00:00:01", nil
		},
		Fingerprint: func(context.Context) (driver.Fingerprint, error) {
			return driver.Fingerprint{GatewayIP: "192.168.1.1", Web: driver.WebInfo{Title: fake.PageTitle}}, nil
		},
		HostMAC: func(string) (string, error) { return fake.HostMAC, nil },
		ARP:     func(context.Context) ([]discovery.ARPEntry, error) { return nil, nil },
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
