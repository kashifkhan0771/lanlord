package wifiscan

import (
	"context"
	"errors"
	"os/exec"
)

// Scan lists nearby networks with NetworkManager's nmcli.
func Scan(ctx context.Context) (Result, error) {
	if _, err := exec.LookPath("nmcli"); err != nil {
		return Result{}, errors.Join(ErrUnsupported, errors.New("nmcli (NetworkManager) is not installed"))
	}
	out, err := exec.CommandContext(ctx, "nmcli", "-t", "-f", "IN-USE,SSID,CHAN,SIGNAL,SECURITY", "dev", "wifi", "list", "--rescan", "auto").Output()
	if err != nil {
		return Result{}, err
	}
	return ParseNmcli(string(out)), nil
}
