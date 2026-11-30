package driver

import "context"

// ConfigBackuper exports and imports the router's own config file.
// Capability: config_backup. Many ISP firmwares encrypt this file, so
// Lanlord stores and restores it but never promises to show what is inside.
type ConfigBackuper interface {
	ExportConfig(ctx context.Context) ([]byte, error)
	ImportConfig(ctx context.Context, data []byte) error
}
