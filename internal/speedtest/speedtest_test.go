package speedtest

import (
	"context"
	"testing"
)

func TestMbps(t *testing.T) {
	// 12.5 MB in 1 second is 100 Mbit/s.
	if got := mbps(12_500_000, 1_000_000); got != 100 {
		t.Errorf("mbps = %v, want 100", got)
	}
	if got := mbps(100, 0); got != 0 {
		t.Errorf("zero elapsed = %v", got)
	}
}

func TestFakeReportsProgress(t *testing.T) {
	var phases []string
	res, err := Fake(context.Background(), func(p Progress) { phases = append(phases, p.Phase) })
	if err != nil || res.DownloadMbps == 0 || len(phases) != 10 || phases[0] != "download" || phases[9] != "upload" {
		t.Errorf("Fake = %+v, %v, phases %v", res, err, phases)
	}
}
