//go:build !windows

package scrapli

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	scrapligocli "github.com/scrapli/scrapligo/v2/cli"
	scrapligoerrors "github.com/scrapli/scrapligo/v2/errors"
	scrapligooptions "github.com/scrapli/scrapligo/v2/options"

	"putrefied/internal/collector"
)

const (
	defaultSSHPort   = 22
	defaultTimeout   = 45 * time.Second
	closeGracePeriod = 5 * time.Second
	sshBinPath       = "/usr/bin/ssh"
	legacySSHArgs    = "-o KexAlgorithms=+diffie-hellman-group14-sha1,diffie-hellman-group1-sha1 -o HostKeyAlgorithms=+ssh-rsa -o PubkeyAcceptedAlgorithms=+ssh-rsa -o Ciphers=+aes128-cbc,3des-cbc"
)

//go:embed frr_definition.yaml
var frrDefinitionYAML []byte

type vendorSpec struct {
	platform       scrapligocli.PlatformName
	definitionName string
	definitionYAML []byte
	readCommand    string
}

var vendorSpecs = map[string]vendorSpec{
	collector.VendorCiscoIOS: {
		platform:    scrapligocli.CiscoIosxe,
		readCommand: "show running-config",
	},
	collector.VendorAristaEOS: {
		platform:    scrapligocli.AristaEos,
		readCommand: "show running-config",
	},
	collector.VendorJuniperJunos: {
		platform:    scrapligocli.JuniperJunos,
		readCommand: "show configuration | display set",
	},
	collector.VendorNokiaSRLinux: {
		platform:    scrapligocli.NokiaSrlinux,
		readCommand: "info flat",
	},
	collector.VendorFRR: {
		definitionName: "frr",
		definitionYAML: frrDefinitionYAML,
		readCommand:    "show running-config",
	},
}

// Driver implements collector.Driver using scrapligo/v2 over the OpenSSH bin transport.
type Driver struct{}

var _ collector.Driver = (*Driver)(nil)

// NewDriver constructs a scrapligo-backed collector.Driver.
func NewDriver() *Driver {
	return &Driver{}
}

// TestConnection validates SSH connectivity, authentication, and privilege escalation
// against target without running any configuration commands.
func (d *Driver) TestConnection(ctx context.Context, target collector.Target) error {
	c, _, opCtx, cancel, cleanup, err := openSession(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	defer cancel()

	closeSession(c, opCtx)
	return nil
}

// FetchConfig connects to target and executes the vendor's strictly read-only
// configuration retrieval command.
func (d *Driver) FetchConfig(ctx context.Context, target collector.Target) (collector.Result, error) {
	start := time.Now()

	c, spec, opCtx, cancel, cleanup, err := openSession(ctx, target)
	if err != nil {
		return collector.Result{}, err
	}
	defer cleanup()
	defer cancel()
	defer closeSession(c, opCtx)

	res, err := c.SendInput(opCtx, spec.readCommand)
	if err != nil {
		return collector.Result{}, classifyDriverError(err, opCtx)
	}

	if res.ResultsFailedIndicator != "" {
		return collector.Result{}, classifyDriverError(
			fmt.Errorf("device command failed with indicator %q", res.ResultsFailedIndicator),
			opCtx,
		)
	}

	return collector.Result{
		RawConfig: res.Result(),
		Duration:  time.Since(start),
	}, nil
}

func openSession(
	ctx context.Context,
	target collector.Target,
) (*scrapligocli.Cli, vendorSpec, context.Context, context.CancelFunc, func(), error) {
	spec, ok := vendorSpecs[target.Vendor]
	if !ok {
		return nil, vendorSpec{}, nil, nil, nil, fmt.Errorf("%w: %q", collector.ErrUnsupportedVendor, target.Vendor)
	}

	if strings.TrimSpace(target.Host) == "" {
		return nil, vendorSpec{}, nil, nil, nil, errors.New("target host is required")
	}

	port := target.Port
	if port == 0 {
		port = defaultSSHPort
	}
	if port < 1 || port > 65535 {
		return nil, vendorSpec{}, nil, nil, nil, fmt.Errorf("invalid ssh port %d", port)
	}

	timeout := target.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	extraArgs := "-o ConnectTimeout=10"
	if target.AllowLegacySSH {
		extraArgs += " " + legacySSHArgs
	}

	defOpt := scrapligooptions.WithDefinitionFileOrName(spec.platform)
	if len(spec.definitionYAML) > 0 {
		defOpt = scrapligooptions.WithDefinitionContent(spec.definitionName, spec.definitionYAML)
	}

	opts := []scrapligooptions.Option{
		defOpt,
		scrapligooptions.WithTransportBin(),
		scrapligooptions.WithBinTransportBinOverride(sshBinPath),
		scrapligooptions.WithPort(uint16(port)), //nolint:gosec // Port bounds validated in [1, 65535] above.
		scrapligooptions.WithUsername(target.Username),
		scrapligooptions.WithOperationTimeout(timeout),
		scrapligooptions.WithNoNormalizeTrailingWhitespace(),
		scrapligooptions.WithBinTransportKnownHostsFile("/dev/null"),
		scrapligooptions.WithBinTransportExtraArgs(extraArgs),
	}

	cleanup := func() {}

	switch target.AuthType {
	case collector.AuthTypePassword:
		opts = append(opts, scrapligooptions.WithPassword(target.Secret))
	case collector.AuthTypeSSHKey:
		// OpenSSH bin transport executes /usr/bin/ssh and expects an on-disk key path (-i)
		// rather than an in-memory buffer, so stage the key in /dev/shm with 0600 permissions.
		keyPath, keyCleanup, err := writeEphemeralKey(target.Secret)
		if err != nil {
			return nil, vendorSpec{}, nil, nil, nil, err
		}
		cleanup = keyCleanup
		extraArgs += " -o IdentitiesOnly=yes -o PreferredAuthentications=publickey"
		opts = append(opts,
			scrapligooptions.WithBinTransportExtraArgs(extraArgs),
			scrapligooptions.WithPrivateKeyPath(keyPath),
		)
	default:
		return nil, vendorSpec{}, nil, nil, nil, fmt.Errorf("unsupported auth type %q", target.AuthType)
	}

	if target.EnableSecret != "" {
		opts = append(opts, scrapligooptions.WithLookupKeyValue("enable", target.EnableSecret))
	}

	c, err := scrapligocli.NewCli(target.Host, opts...)
	if err != nil {
		cleanup()
		return nil, vendorSpec{}, nil, nil, nil, classifyDriverError(err, ctx)
	}

	opCtx, cancel := context.WithTimeout(ctx, timeout)
	openRes, err := c.Open(opCtx)
	if err != nil {
		cancel()
		cleanup()
		return nil, vendorSpec{}, nil, nil, nil, classifyDriverError(err, opCtx)
	}
	if err := validateOpenResult(c, opCtx, target, openRes); err != nil {
		closeSession(c, opCtx)
		cancel()
		cleanup()
		return nil, vendorSpec{}, nil, nil, nil, err
	}

	return c, spec, opCtx, cancel, cleanup, nil
}

func validateOpenResult(c *scrapligocli.Cli, opCtx context.Context, target collector.Target, openRes *scrapligocli.Result) error {
	if openRes != nil {
		if openRes.ResultsFailedIndicator != "" {
			return classifyDriverError(
				fmt.Errorf("on-open failed with indicator %q", openRes.ResultsFailedIndicator),
				opCtx,
			)
		}
		lowerOut := strings.ToLower(openRes.Result())
		if strings.Contains(lowerOut, "bad secrets") ||
			strings.Contains(lowerOut, "access denied") ||
			strings.Contains(lowerOut, "authentication failed") {
			return fmt.Errorf("%w: privilege escalation rejected", collector.ErrAuthFailed)
		}
	}

	if target.Vendor == collector.VendorCiscoIOS || target.Vendor == collector.VendorAristaEOS {
		promptRes, err := c.GetPrompt(opCtx)
		if err != nil {
			return classifyDriverError(err, opCtx)
		}
		prompt := strings.TrimSpace(promptRes.Result())
		if strings.HasSuffix(prompt, ">") {
			return fmt.Errorf("%w: stuck in unprivileged mode (%q) after enable", collector.ErrAuthFailed, prompt)
		}
	}

	return nil
}

func closeSession(c *scrapligocli.Cli, opCtx context.Context) {
	closeCtx, cancelClose := context.WithTimeout(context.Background(), closeGracePeriod)
	defer cancelClose()

	if opCtx.Err() != nil {
		// Force-close avoids waiting on on_close_instructions ("exit") over a timed-out session.
		_, _ = c.Close(closeCtx, scrapligocli.WithForceClose())
		return
	}

	_, _ = c.Close(closeCtx)
}

func classifyDriverError(err error, opCtx context.Context) error {
	if err == nil {
		return nil
	}

	classified := collector.ClassifyError(err)
	if collector.IsAuthError(classified) || errors.Is(classified, collector.ErrTimeout) {
		return classified
	}

	if errors.Is(err, scrapligoerrors.ErrTimeout) ||
		errors.Is(err, scrapligoerrors.ErrCancelled) ||
		errors.Is(opCtx.Err(), context.DeadlineExceeded) ||
		errors.Is(opCtx.Err(), context.Canceled) {
		return fmt.Errorf("%w: %w", collector.ErrTimeout, err)
	}

	return classified
}

func writeEphemeralKey(secret string) (string, func(), error) {
	if strings.TrimSpace(secret) == "" {
		return "", nil, fmt.Errorf("%w: empty ssh private key", collector.ErrAuthFailed)
	}

	dir := os.TempDir()
	if info, err := os.Stat("/dev/shm"); err == nil && info.IsDir() {
		dir = "/dev/shm"
	}

	f, err := os.CreateTemp(dir, "putrefied-key-*")
	if err != nil {
		return "", nil, fmt.Errorf("create ephemeral key file: %w", err)
	}

	path := f.Name()
	success := false
	defer func() {
		if !success {
			_ = f.Close()
			_ = os.Remove(path)
		}
	}()

	if err := f.Chmod(0o600); err != nil {
		return "", nil, fmt.Errorf("chmod ephemeral key file: %w", err)
	}

	normalized := strings.ReplaceAll(secret, "\r\n", "\n")
	payload := []byte(normalized)
	if payload[len(payload)-1] != '\n' {
		payload = append(payload, '\n')
	}
	payloadLen := len(payload)

	if _, err := f.Write(payload); err != nil {
		clearBytes(payload)
		return "", nil, fmt.Errorf("write ephemeral key file: %w", err)
	}
	clearBytes(payload)

	if err := f.Sync(); err != nil {
		return "", nil, fmt.Errorf("sync ephemeral key file: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", nil, fmt.Errorf("close ephemeral key file: %w", err)
	}

	success = true

	cleanup := func() {
		overwriteAndRemove(path, payloadLen)
	}
	return path, cleanup, nil
}

func overwriteAndRemove(path string, size int) {
	if f, err := os.OpenFile(path, os.O_WRONLY, 0o600); err == nil {
		if size > 0 {
			zeros := make([]byte, size)
			_, _ = f.Write(zeros)
			_ = f.Sync()
		}
		_ = f.Close()
	}
	_ = os.Remove(path)
}

func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
