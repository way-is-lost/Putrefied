//go:build windows

package scrapli

import (
	"context"
	"fmt"

	"putrefied/internal/collector"
)

// Driver is a Windows build stub; scrapligo/v2 requires a Linux/Docker runtime.
type Driver struct{}

var _ collector.Driver = (*Driver)(nil)

// NewDriver constructs the Windows stub collector.Driver.
func NewDriver() *Driver {
	return &Driver{}
}

// TestConnection returns collector.ErrNotSupportedOnOS on Windows.
func (d *Driver) TestConnection(_ context.Context, _ collector.Target) error {
	return fmt.Errorf("%w: scrapligo/v2 requires Linux/Docker runtime", collector.ErrNotSupportedOnOS)
}

// FetchConfig returns collector.ErrNotSupportedOnOS on Windows.
func (d *Driver) FetchConfig(_ context.Context, _ collector.Target) (collector.Result, error) {
	return collector.Result{}, fmt.Errorf("%w: scrapligo/v2 requires Linux/Docker runtime", collector.ErrNotSupportedOnOS)
}
