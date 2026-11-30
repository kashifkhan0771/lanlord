//go:build !darwin && !linux && !windows

package wifiscan

import "context"

// Scan is not available on this system.
func Scan(context.Context) (Result, error) { return Result{}, ErrUnsupported }
