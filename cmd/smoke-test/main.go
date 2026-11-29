//go:build !windows

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"putrefied/internal/collector"
	"putrefied/internal/collector/scrapli"
)

type smokeConfig struct {
	host           string
	iosPort        int
	eosPort        int
	junosPort      int
	timeoutPort    int
	username       string
	password       string
	enableSecret   string
	allowLegacySSH bool
	sshKeyPEM      string
}

type smokeCheck struct {
	name string
	run  func(driver collector.Driver, cfg smokeConfig) error
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FAIL] smoke-test config: %v\n", err)
		os.Exit(1)
	}

	driver := scrapli.NewDriver()
	checks := []smokeCheck{
		{name: "1. Cisco IOS (enable + --More-- disabled + show running-config)", run: checkCiscoIOS},
		{name: "2. Arista EOS (show running-config)", run: checkAristaEOS},
		{name: "3. Juniper Junos (show configuration | display set)", run: checkJuniperJunos},
		{name: "4. Cisco IOS SSH Key Auth", run: checkCiscoIOSSSHKey},
		{name: "5. Context Timeout Cancellation (< 5s)", run: checkTimeoutCancellation},
		{name: "6. Auth Failure Classification (bad password + bad enable)", run: checkAuthFailures},
	}

	failed := 0
	for _, chk := range checks {
		start := time.Now()
		err := chk.run(driver, cfg)
		elapsed := time.Since(start).Round(time.Millisecond)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "[FAIL] %s (%s): %v\n", chk.name, elapsed, err)
			continue
		}
		fmt.Printf("[PASS] %s (%s)\n", chk.name, elapsed)
	}

	if failed > 0 {
		fmt.Fprintf(os.Stderr, "Gate 1 smoke test failed: %d/%d checks failed\n", failed, len(checks))
		os.Exit(1)
	}
	fmt.Printf("Gate 1 smoke test passed: all %d checks succeeded\n", len(checks))
}

func checkCiscoIOS(driver collector.Driver, cfg smokeConfig) error {
	return fetchAndVerifyContains(driver, collector.Target{
		Host:           cfg.host,
		Port:           cfg.iosPort,
		Vendor:         collector.VendorCiscoIOS,
		Username:       cfg.username,
		AuthType:       collector.AuthTypePassword,
		Secret:         cfg.password,
		EnableSecret:   cfg.enableSecret,
		AllowLegacySSH: cfg.allowLegacySSH,
		Timeout:        20 * time.Second,
	}, "hostname mock-ios")
}

func checkAristaEOS(driver collector.Driver, cfg smokeConfig) error {
	return fetchAndVerifyContains(driver, collector.Target{
		Host:           cfg.host,
		Port:           cfg.eosPort,
		Vendor:         collector.VendorAristaEOS,
		Username:       cfg.username,
		AuthType:       collector.AuthTypePassword,
		Secret:         cfg.password,
		EnableSecret:   cfg.enableSecret,
		AllowLegacySSH: cfg.allowLegacySSH,
		Timeout:        20 * time.Second,
	}, "hostname mock-eos")
}

func checkJuniperJunos(driver collector.Driver, cfg smokeConfig) error {
	return fetchAndVerifyContains(driver, collector.Target{
		Host:           cfg.host,
		Port:           cfg.junosPort,
		Vendor:         collector.VendorJuniperJunos,
		Username:       cfg.username,
		AuthType:       collector.AuthTypePassword,
		Secret:         cfg.password,
		AllowLegacySSH: cfg.allowLegacySSH,
		Timeout:        20 * time.Second,
	}, "set system host-name mock-junos")
}

func checkCiscoIOSSSHKey(driver collector.Driver, cfg smokeConfig) error {
	return fetchAndVerifyContains(driver, collector.Target{
		Host:           cfg.host,
		Port:           cfg.iosPort,
		Vendor:         collector.VendorCiscoIOS,
		Username:       cfg.username,
		AuthType:       collector.AuthTypeSSHKey,
		Secret:         cfg.sshKeyPEM,
		EnableSecret:   cfg.enableSecret,
		AllowLegacySSH: cfg.allowLegacySSH,
		Timeout:        20 * time.Second,
	}, "hostname mock-ios")
}

func checkTimeoutCancellation(driver collector.Driver, cfg smokeConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	_, err := driver.FetchConfig(ctx, collector.Target{
		Host:           cfg.host,
		Port:           cfg.timeoutPort,
		Vendor:         collector.VendorCiscoIOS,
		Username:       cfg.username,
		AuthType:       collector.AuthTypePassword,
		Secret:         cfg.password,
		EnableSecret:   cfg.enableSecret,
		AllowLegacySSH: cfg.allowLegacySSH,
		Timeout:        30 * time.Second,
	})
	elapsed := time.Since(start)

	if err == nil {
		return errors.New("expected timeout error, got nil")
	}
	if elapsed >= 5*time.Second {
		return fmt.Errorf("cancellation took %s (expected < 5s)", elapsed)
	}
	if !errors.Is(err, collector.ErrTimeout) {
		return fmt.Errorf("expected collector.ErrTimeout, got: %w", err)
	}
	return nil
}

func checkAuthFailures(driver collector.Driver, cfg smokeConfig) error {
	cases := []struct {
		label  string
		target collector.Target
	}{
		{
			label: "bad password",
			target: collector.Target{
				Host:           cfg.host,
				Port:           cfg.iosPort,
				Vendor:         collector.VendorCiscoIOS,
				Username:       cfg.username,
				AuthType:       collector.AuthTypePassword,
				Secret:         "invalid-smoke-password",
				EnableSecret:   cfg.enableSecret,
				AllowLegacySSH: cfg.allowLegacySSH,
				Timeout:        15 * time.Second,
			},
		},
		{
			label: "bad enable secret",
			target: collector.Target{
				Host:           cfg.host,
				Port:           cfg.iosPort,
				Vendor:         collector.VendorCiscoIOS,
				Username:       cfg.username,
				AuthType:       collector.AuthTypePassword,
				Secret:         cfg.password,
				EnableSecret:   "invalid-smoke-enable",
				AllowLegacySSH: cfg.allowLegacySSH,
				Timeout:        15 * time.Second,
			},
		},
	}

	for _, tc := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := driver.TestConnection(ctx, tc.target)
		cancel()
		if err == nil {
			return fmt.Errorf("%s: expected error, got nil", tc.label)
		}
		if !collector.IsAuthError(err) {
			return fmt.Errorf("%s: expected collector.IsAuthError(err) == true, got: %w", tc.label, err)
		}
	}
	return nil
}

func fetchAndVerifyContains(driver collector.Driver, target collector.Target, expected string) error {
	ctx, cancel := context.WithTimeout(context.Background(), target.Timeout)
	defer cancel()

	res, err := driver.FetchConfig(ctx, target)
	if err != nil {
		return err
	}
	if strings.TrimSpace(res.RawConfig) == "" {
		return errors.New("received empty configuration output")
	}
	if !strings.Contains(res.RawConfig, expected) {
		return fmt.Errorf("configuration output missing expected substring %q (len=%d)", expected, len(res.RawConfig))
	}
	return nil
}

func loadConfig() (smokeConfig, error) {
	cfg := smokeConfig{
		host:           envOrDefault("SMOKE_HOST", envOrDefault("MOCK_ROUTER_HOST", "mock-routers")),
		iosPort:        envIntOrDefault("SMOKE_IOS_PORT", 2201),
		eosPort:        envIntOrDefault("SMOKE_EOS_PORT", 2202),
		junosPort:      envIntOrDefault("SMOKE_JUNOS_PORT", 2203),
		timeoutPort:    envIntOrDefault("SMOKE_TIMEOUT_PORT", 2204),
		username:       envOrDefault("SMOKE_USER", "admin"),
		password:       envOrDefault("SMOKE_PASS", "admin123"),
		enableSecret:   envOrDefault("SMOKE_ENABLE", "enable123"),
		allowLegacySSH: envBoolOrDefault("SMOKE_ALLOW_LEGACY_SSH", false),
	}

	keyPEM, err := loadOrGenerateSSHKey()
	if err != nil {
		return smokeConfig{}, err
	}
	cfg.sshKeyPEM = keyPEM

	return cfg, nil
}

func loadOrGenerateSSHKey() (string, error) {
	if raw := os.Getenv("SMOKE_SSH_KEY"); strings.TrimSpace(raw) != "" {
		return raw, nil
	}
	if keyPath := os.Getenv("SMOKE_SSH_KEY_PATH"); strings.TrimSpace(keyPath) != "" {
		b, err := os.ReadFile(keyPath)
		if err != nil {
			return "", fmt.Errorf("read SMOKE_SSH_KEY_PATH: %w", err)
		}
		return string(b), nil
	}

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("generate ephemeral ed25519 key: %w", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "putrefied-smoke")
	if err != nil {
		return "", fmt.Errorf("marshal ephemeral ed25519 key: %w", err)
	}
	return string(pem.EncodeToMemory(block)), nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBoolOrDefault(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}
