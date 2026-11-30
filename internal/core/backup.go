package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/kashifkhan0771/lanlord/driver"
)

// ErrDamaged means a backup file no longer matches the checksum taken when
// it was saved, so restoring it could break the router.
var ErrDamaged = errors.New("this backup file has changed or is damaged, it will not be restored")

// ErrOtherRouter stops restoring a backup onto a different router model.
var ErrOtherRouter = errors.New("this backup was made on a different router model")

// Backup is one saved router config file.
type Backup struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Model     string    `json:"model"`
	Firmware  string    `json:"firmware"`
	File      string    `json:"file"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Note      string    `json:"note"`
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// BackupNow exports the router's config and saves it to the backups folder.
func (m *Manager) BackupNow(ctx context.Context, note string) (Backup, error) {
	if !m.can(driver.CapConfigBackup) {
		return Backup{}, ErrUnsupported
	}
	var b Backup
	err := m.withRouter(ctx, func(r driver.Router) error {
		var err error
		b, err = m.exportBackup(ctx, r, note)
		return err
	})
	return b, err
}

// exportBackup does the work of BackupNow inside an open router session.
func (m *Manager) exportBackup(ctx context.Context, r driver.Router, note string) (Backup, error) {
	cb, ok := r.(driver.ConfigBackuper)
	if !ok {
		return Backup{}, ErrUnsupported
	}
	data, err := cb.ExportConfig(ctx)
	if err != nil {
		return Backup{}, err
	}
	info := m.Status().Profile.Info
	now := m.now()
	b := Backup{CreatedAt: now, Model: info.Model, Firmware: info.Firmware, Size: int64(len(data)), Note: note}
	sum := sha256.Sum256(data)
	b.SHA256 = hex.EncodeToString(sum[:])
	if err := os.MkdirAll(m.opts.BackupDir, 0o700); err != nil {
		return Backup{}, err
	}
	// O_EXCL so a backup never overwrites another. Two in the same second
	// (a restore right after a backup) get a numbered name.
	base := now.Format("20060102-150405") + "-" + unsafeName.ReplaceAllString(info.Firmware, "_")
	var f *os.File
	for i := 1; ; i++ {
		b.File = base + ".bin"
		if i > 1 {
			b.File = fmt.Sprintf("%s-%d.bin", base, i)
		}
		f, err = os.OpenFile(filepath.Join(m.opts.BackupDir, b.File), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || i >= 100 {
			return Backup{}, fmt.Errorf("save backup file: %w", err)
		}
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return Backup{}, err
	}
	if err := f.Close(); err != nil {
		return Backup{}, err
	}

	res, err := m.opts.DB.ExecContext(ctx, `
		INSERT INTO backups (router_key, created_at, model, firmware, file, size, sha256, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.routerKey(), now.Format(time.RFC3339), b.Model, b.Firmware, b.File, b.Size, b.SHA256, b.Note)
	if err != nil {
		return Backup{}, err
	}
	b.ID, _ = res.LastInsertId()
	return b, nil
}

// Backups lists the current router's saved backups, newest first.
func (m *Manager) Backups(ctx context.Context) ([]Backup, error) {
	rows, err := m.opts.DB.QueryContext(ctx,
		`SELECT id, created_at, model, firmware, file, size, sha256, note FROM backups WHERE router_key = ? ORDER BY id DESC`,
		m.routerKey())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Backup{}
	for rows.Next() {
		b, err := scanBackup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BackupFile returns a backup's record and its bytes, for download.
func (m *Manager) BackupFile(ctx context.Context, id int64) (Backup, []byte, error) {
	b, err := scanBackup(m.opts.DB.QueryRowContext(ctx,
		`SELECT id, created_at, model, firmware, file, size, sha256, note FROM backups WHERE router_key = ? AND id = ?`,
		m.routerKey(), id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, nil, ErrNotFound
	}
	if err != nil {
		return b, nil, err
	}
	data, err := os.ReadFile(filepath.Join(m.opts.BackupDir, filepath.Base(b.File)))
	if err != nil {
		return b, nil, fmt.Errorf("read backup file: %w", err)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != b.SHA256 {
		return b, nil, ErrDamaged
	}
	return b, data, nil
}

// Restore loads a backup back onto the router. It needs confirm, refuses a
// backup from another model, and always saves a fresh backup of the current
// config first, so a restore can be undone.
func (m *Manager) Restore(ctx context.Context, id int64, confirm bool) error {
	if !m.can(driver.CapConfigBackup) {
		return ErrUnsupported
	}
	b, data, err := m.BackupFile(ctx, id)
	if err != nil {
		return err
	}
	if model := m.Status().Profile.Info.Model; b.Model != "" && model != "" && b.Model != model {
		return fmt.Errorf("%w (%s, this one is %s)", ErrOtherRouter, b.Model, model)
	}
	if !confirm {
		return ErrConfirm
	}
	err = m.withRouter(ctx, func(r driver.Router) error {
		cb, ok := r.(driver.ConfigBackuper)
		if !ok {
			return ErrUnsupported
		}
		if _, err := m.exportBackup(ctx, r, fmt.Sprintf("automatic, before restoring backup #%d", id)); err != nil {
			return fmt.Errorf("back up current config first: %w", err)
		}
		return cb.ImportConfig(ctx, data)
	})
	m.markStale()
	return err
}

func scanBackup(r interface{ Scan(...any) error }) (Backup, error) {
	var b Backup
	var created string
	err := r.Scan(&b.ID, &created, &b.Model, &b.Firmware, &b.File, &b.Size, &b.SHA256, &b.Note)
	b.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return b, err
}
