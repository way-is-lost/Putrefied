package collector

import (
	"context"
	"fmt"
	"time"
)

// Supported device vendor identifiers.
const (
	VendorCiscoIOS     = "cisco_ios"
	VendorAristaEOS    = "arista_eos"
	VendorJuniperJunos = "juniper_junos"
	VendorNokiaSRLinux = "nokia_srlinux"
	VendorFRR          = "frr"
)

// Supported SSH authentication types.
const (
	AuthTypePassword = "password"
	AuthTypeSSHKey   = "ssh_key"
)

// IsValidVendor reports whether v is a supported network device vendor identifier.
func IsValidVendor(v string) bool {
	switch v {
	case VendorCiscoIOS,
		VendorAristaEOS,
		VendorJuniperJunos,
		VendorNokiaSRLinux,
		VendorFRR:
		return true
	default:
		return false
	}
}

// Target describes the connection parameters and credentials for a device SSH operation.
type Target struct {
	Host           string
	Port           int
	Vendor         string
	Username       string
	AuthType       string
	Secret         string
	EnableSecret   string
	AllowLegacySSH bool
	Timeout        time.Duration
}

// String redacts sensitive credential fields if Target is formatted or logged.
func (t Target) String() string {
	return fmt.Sprintf(
		"Target{Host:%q, Port:%d, Vendor:%q, Username:%q, AuthType:%q, Secret:[REDACTED], EnableSecret:[REDACTED], AllowLegacySSH:%t, Timeout:%s}",
		t.Host, t.Port, t.Vendor, t.Username, t.AuthType, t.AllowLegacySSH, t.Timeout,
	)
}

// Result contains the raw device configuration and collection elapsed time.
type Result struct {
	RawConfig string
	Duration  time.Duration
}

// String redacts raw device configuration content if Result is formatted or logged.
func (r Result) String() string {
	return fmt.Sprintf("Result{RawConfigBytes:%d, Duration:%s}", len(r.RawConfig), r.Duration)
}

// Driver defines the vendor-agnostic, strictly read-only SSH collection contract.
type Driver interface {
	TestConnection(ctx context.Context, target Target) error
	FetchConfig(ctx context.Context, target Target) (Result, error)
}
