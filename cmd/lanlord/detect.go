package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
	"github.com/kashifkhan0771/lanlord/drivers/fake"
	"github.com/kashifkhan0771/lanlord/internal/detect"
	"github.com/kashifkhan0771/lanlord/internal/discovery"
)

type detectResult struct {
	Fingerprint driver.Fingerprint `json:"fingerprint"`
	DriverID    string             `json:"driver_id,omitempty"`
	Score       float64            `json:"score"`
}

func runDetect(args []string) error {
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	fakePreset := fs.String("fake", "", "detect a fake router on localhost instead ("+strings.Join(fake.PresetNames(), ", ")+")")
	dataDir := fs.String("data-dir", defaultDataDir(), "where Lanlord keeps its data (OUI cache)")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	drivers := driver.All()
	opts := discovery.Options{DataDir: *dataDir, SSDPWait: 2 * time.Second}

	if *fakePreset != "" {
		r, err := fake.New(*fakePreset)
		if err != nil {
			return err
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		srv := &http.Server{Handler: r.Handler(), ReadHeaderTimeout: 5 * time.Second}
		go func() { _ = srv.Serve(ln) }()
		defer func() { _ = srv.Close() }()

		drivers = append(drivers, r)
		opts = discovery.Options{Target: ln.Addr().String()}
	} else if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return err
	}

	fp, err := discovery.Collect(ctx, opts)
	if err != nil {
		return err
	}
	res := detectResult{Fingerprint: fp}
	best, score := detect.Best(fp, drivers)
	res.Score = score
	if best != nil {
		res.DriverID = best.Meta().ID
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	printDetect(os.Stdout, res)
	return nil
}

func printDetect(out io.Writer, res detectResult) {
	fp := res.Fingerprint
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	row := func(label, value string) {
		if value != "" {
			_, _ = fmt.Fprintf(w, "%s\t%s\n", label, value)
		}
	}

	row("Gateway", fp.GatewayIP)
	mac := fp.GatewayMAC
	if fp.MACVendor != "" {
		mac += "  (" + fp.MACVendor + ")"
	}
	row("MAC", mac)
	row("UPnP", strings.TrimSpace(strings.Join([]string{fp.SSDP.Manufacturer, fp.SSDP.ModelName, fp.SSDP.ModelNumber}, " ")))
	row("UPnP server", fp.SSDP.Server)
	if fp.Web.URL != "" {
		row("Login page", fmt.Sprintf("%s  (%d)", fp.Web.URL, fp.Web.Status))
	}
	row("  Title", fp.Web.Title)
	row("  Server", fp.Web.Server)
	row("  Assets", strings.Join(fp.Web.Assets, ", "))
	row("  Form fields", strings.Join(fp.Web.FormFields, ", "))
	row("  Favicon", fp.Web.FaviconHash)
	row("  TLS cert", fp.Web.TLSSubject)
	for _, e := range fp.Errors {
		row("Skipped "+e.Source, e.Error)
	}

	if res.DriverID != "" {
		row("Driver", fmt.Sprintf("%s  (score %.2f)", res.DriverID, res.Score))
	} else {
		row("Driver", "no driver matched, generic mode")
	}
	_ = w.Flush()
}
