package collector

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrAuthFailed indicates SSH or privilege-escalation authentication failed.
	ErrAuthFailed = errors.New("ssh authentication failed")
	// ErrTimeout indicates an SSH connection or command exceeded its deadline or was canceled.
	ErrTimeout = errors.New("ssh operation timed out")
	// ErrUnsupportedVendor indicates the target vendor is not supported by the collector.
	ErrUnsupportedVendor = errors.New("unsupported device vendor")
	// ErrNotSupportedOnOS indicates the collector driver cannot run on the host operating system.
	ErrNotSupportedOnOS = errors.New("collector driver not supported on this OS")
)

// IsAuthError reports whether err represents an authentication failure.
func IsAuthError(err error) bool {
	return errors.Is(err, ErrAuthFailed)
}

var authFailureIndicators = []string{
	"permission denied",
	"authentication failed",
	"publickey",
	"bad secrets",
	"access denied",
	"failed to enter mode",
	"passphrase prompt",
	"no passphrase set",
}

// ClassifyError wraps raw driver or context errors into collector sentinel categories
// (`ErrAuthFailed` or `ErrTimeout`) while preserving the underlying error chain.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, ErrAuthFailed) ||
		errors.Is(err, ErrTimeout) ||
		errors.Is(err, ErrUnsupportedVendor) ||
		errors.Is(err, ErrNotSupportedOnOS) {
		return err
	}

	lower := strings.ToLower(err.Error())
	for _, indicator := range authFailureIndicators {
		if strings.Contains(lower, indicator) {
			return fmt.Errorf("%w: %w", ErrAuthFailed, err)
		}
	}

	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) ||
		strings.Contains(lower, "timeout") ||
		strings.Contains(lower, "timed out") ||
		strings.Contains(lower, "deadline exceeded") {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}

	return err
}
