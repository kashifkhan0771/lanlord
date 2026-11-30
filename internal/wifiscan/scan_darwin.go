package wifiscan

import (
	"context"
	"os/exec"
)

// Scan lists nearby networks with system_profiler.
func Scan(ctx context.Context) (Result, error) {
	out, err := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType").Output()
	if err != nil {
		return Result{}, err
	}
	return ParseProfiler(string(out)), nil
}
