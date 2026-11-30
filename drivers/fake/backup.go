package fake

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"

	"github.com/kashifkhan0771/lanlord/driver"
)

// configMagic starts every fake config file, like real firmware headers do.
const configMagic = "FAKECFG1"

type configFile struct {
	Filter driver.MACFilter `json:"filter"`
	Sites  []string         `json:"sites"`
	DNS    driver.DNSConfig `json:"dns"`
}

// ExportConfig implements driver.ConfigBackuper. The body is base64, so it
// looks as opaque as a real encrypted ISP config.
func (r *Router) ExportConfig(_ context.Context) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapConfigBackup); err != nil {
		return nil, err
	}
	b, err := json.Marshal(configFile{Filter: r.filter, Sites: r.sites, DNS: r.dns})
	if err != nil {
		return nil, err
	}
	return append([]byte(configMagic), base64.StdEncoding.EncodeToString(b)...), nil
}

// ImportConfig implements driver.ConfigBackuper.
func (r *Router) ImportConfig(_ context.Context, data []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(driver.CapConfigBackup); err != nil {
		return err
	}
	body, ok := bytes.CutPrefix(data, []byte(configMagic))
	if !ok {
		return errors.New("fake: not a config file for this router")
	}
	raw, err := base64.StdEncoding.DecodeString(string(body))
	if err != nil {
		return errors.New("fake: config file is damaged")
	}
	var c configFile
	if err := json.Unmarshal(raw, &c); err != nil {
		return errors.New("fake: config file is damaged")
	}
	r.filter, r.sites, r.dns = c.Filter, c.Sites, c.DNS
	return nil
}
