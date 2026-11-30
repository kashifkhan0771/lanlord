package discovery

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ouiURL    = "https://standards-oui.ieee.org/oui/oui.csv"
	ouiFile   = "oui.csv"
	ouiMaxAge = 30 * 24 * time.Hour
)

// OUI maps MAC prefixes to vendor names.
type OUI struct {
	vendors map[string]string // "A42BB0" to vendor
}

// LoadOUI reads the IEEE OUI list cached in dataDir, downloading it when it is
// missing or older than 30 days. If the download fails but an old copy
// exists, the old copy is used.
func LoadOUI(ctx context.Context, dataDir string) (*OUI, error) {
	path := filepath.Join(dataDir, ouiFile)
	info, statErr := os.Stat(path)
	if statErr != nil || time.Since(info.ModTime()) > ouiMaxAge {
		if err := downloadOUI(ctx, path); err != nil && statErr != nil {
			return nil, err
		}
	}
	f, err := os.Open(path) //nolint:gosec // path is built from our own data dir
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	vendors, err := parseOUICSV(f)
	if err != nil {
		return nil, err
	}
	return &OUI{vendors: vendors}, nil
}

// Vendor returns the vendor for mac, or "" when unknown.
func (o *OUI) Vendor(mac string) string {
	hex := strings.ToUpper(strings.NewReplacer(":", "", "-", "").Replace(mac))
	if len(hex) < 6 {
		return ""
	}
	return o.vendors[hex[:6]]
}

// IsRandomMAC reports whether mac is locally administered. Phones and laptops
// use these for privacy, so they have no vendor.
func IsRandomMAC(mac string) bool {
	m := NormalizeMAC(mac)
	if m == "" {
		return false
	}
	var first byte
	_, _ = fmt.Sscanf(m[:2], "%02x", &first)
	return first&0x02 != 0
}

// parseOUICSV reads the IEEE CSV: Registry,Assignment,Organization Name,Address.
func parseOUICSV(r io.Reader) (map[string]string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse OUI list: %w", err)
	}
	out := make(map[string]string, len(rows))
	for i, row := range rows {
		if i == 0 || len(row) < 3 {
			continue // header or broken row
		}
		out[strings.ToUpper(row[1])] = strings.TrimSpace(row[2])
	}
	if len(out) == 0 {
		return nil, errors.New("OUI list is empty")
	}
	return out, nil
}

// downloadOUI fetches the list into a temp file first, so a failed download
// never replaces a good cached copy.
func downloadOUI(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ouiURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "lanlord")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download OUI list: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download OUI list: %s", resp.Status)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "oui-*.csv")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("download OUI list: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
