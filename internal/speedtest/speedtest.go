// Package speedtest measures the internet connection with M-Lab's open
// NDT7 test. M-Lab publishes every result, including the client's IP
// address, as open data, so the UI asks before the first run.
package speedtest

import (
	"context"
	"errors"
	"time"

	"github.com/m-lab/ndt7-client-go"
	"github.com/m-lab/ndt7-client-go/spec"
)

// Result of one test. Speeds are in megabits per second.
type Result struct {
	DownloadMbps float64 `json:"download_mbps"`
	UploadMbps   float64 `json:"upload_mbps"`
	LatencyMS    float64 `json:"latency_ms"`
	Server       string  `json:"server"`
}

// Progress is reported while a test runs.
type Progress struct {
	Phase string  `json:"phase"` // "download" or "upload"
	Mbps  float64 `json:"mbps"`
}

// Func runs a test. The real one is Run, tests and the demo use stubs.
type Func func(ctx context.Context, progress func(Progress)) (Result, error)

// Run runs a download then an upload test against the nearest M-Lab server.
func Run(ctx context.Context, progress func(Progress)) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	c := ndt7.NewClient("lanlord", "1")
	var res Result

	down, err := c.StartDownload(ctx)
	if err != nil {
		return res, err
	}
	for m := range down {
		// The client side counts bytes received, the server side knows the RTT.
		if m.Origin == spec.OriginClient && m.AppInfo != nil {
			res.DownloadMbps = mbps(m.AppInfo.NumBytes, m.AppInfo.ElapsedTime)
			progress(Progress{Phase: "download", Mbps: res.DownloadMbps})
		}
		if m.Origin == spec.OriginServer && m.TCPInfo != nil && m.TCPInfo.MinRTT > 0 {
			res.LatencyMS = float64(m.TCPInfo.MinRTT) / 1000
		}
	}
	res.Server = c.FQDN

	up, err := c.StartUpload(ctx)
	if err != nil {
		return res, err
	}
	for m := range up {
		if m.Origin == spec.OriginClient && m.AppInfo != nil {
			res.UploadMbps = mbps(m.AppInfo.NumBytes, m.AppInfo.ElapsedTime)
			progress(Progress{Phase: "upload", Mbps: res.UploadMbps})
		}
	}
	if res.DownloadMbps == 0 && res.UploadMbps == 0 {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, errors.New("speed test got no measurements")
	}
	return res, nil
}

// mbps converts bytes over microseconds to megabits per second.
func mbps(bytes, elapsedMicros int64) float64 {
	if elapsedMicros <= 0 {
		return 0
	}
	return float64(bytes) * 8 / float64(elapsedMicros)
}

// Fake is a pretend test for the demo. It never touches the network.
func Fake(ctx context.Context, progress func(Progress)) (Result, error) {
	for i := 1; i <= 10; i++ {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if i <= 5 {
			progress(Progress{Phase: "download", Mbps: float64(i) * 61})
		} else {
			progress(Progress{Phase: "upload", Mbps: float64(i-5) * 9.6})
		}
	}
	return Result{DownloadMbps: 305, UploadMbps: 48, LatencyMS: 12, Server: "demo.example"}, nil
}
