//go:build integration && !windows

package scrapli_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"putrified/internal/collector"
	"putrified/internal/collector/scrapli"
)

type smokeEnv struct {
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

func loadSmokeEnv(t *testing.T) smokeEnv {
	t.Helper()

	keyPEM := strings.TrimSpace(os.Getenv("SMOKE_SSH_KEY"))
	if keyPEM == "" {
		if keyPath := strings.TrimSpace(os.Getenv("SMOKE_SSH_KEY_PATH")); keyPath != "" {
			b, err := os.ReadFile(keyPath)
			if err != nil {
				t.Fatalf("read SMOKE_SSH_KEY_PATH: %v", err)
			}
			keyPEM = string(b)
		} else {
			_, priv, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatalf("generate ephemeral ed25519 key: %v", err)
			}
			block, err := ssh.MarshalPrivateKey(priv, "putrified-smoke")
			if err != nil {
				t.Fatalf("marshal ephemeral ed25519 key: %v", err)
			}
			keyPEM = string(pem.EncodeToMemory(block))
		}
	}

	return smokeEnv{
		host:           envStr("SMOKE_HOST", envStr("MOCK_ROUTER_HOST", "mock-routers")),
		iosPort:        envInt("SMOKE_IOS_PORT", 2201),
		eosPort:        envInt("SMOKE_EOS_PORT", 2202),
		junosPort:      envInt("SMOKE_JUNOS_PORT", 2203),
		timeoutPort:    envInt("SMOKE_TIMEOUT_PORT", 2204),
		username:       envStr("SMOKE_USER", "admin"),
		password:       envStr("SMOKE_PASS", "admin123"),
		enableSecret:   envStr("SMOKE_ENABLE", "enable123"),
		allowLegacySSH: envBool("SMOKE_ALLOW_LEGACY_SSH", false),
		sshKeyPEM:      keyPEM,
	}
}

func TestSmokeGate1(t *testing.T) {
	cfg := loadSmokeEnv(t)
	driver := scrapli.NewDriver()

	t.Run("cisco_ios_password_and_enable", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		res, err := driver.FetchConfig(ctx, collector.Target{
			Host:           cfg.host,
			Port:           cfg.iosPort,
			Vendor:         collector.VendorCiscoIOS,
			Username:       cfg.username,
			AuthType:       collector.AuthTypePassword,
			Secret:         cfg.password,
			EnableSecret:   cfg.enableSecret,
			AllowLegacySSH: cfg.allowLegacySSH,
			Timeout:        20 * time.Second,
		})
		if err != nil {
			t.Fatalf("FetchConfig cisco_ios failed: %v", err)
		}
		if strings.TrimSpace(res.RawConfig) == "" {
			t.Fatal("expected non-empty cisco_ios config")
		}
		if !strings.Contains(res.RawConfig, "hostname mock-ios") {
			t.Fatalf("expected cisco_ios config to contain 'hostname mock-ios'")
		}
	})

	t.Run("arista_eos", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		res, err := driver.FetchConfig(ctx, collector.Target{
			Host:           cfg.host,
			Port:           cfg.eosPort,
			Vendor:         collector.VendorAristaEOS,
			Username:       cfg.username,
			AuthType:       collector.AuthTypePassword,
			Secret:         cfg.password,
			EnableSecret:   cfg.enableSecret,
			AllowLegacySSH: cfg.allowLegacySSH,
			Timeout:        20 * time.Second,
		})
		if err != nil {
			t.Fatalf("FetchConfig arista_eos failed: %v", err)
		}
		if !strings.Contains(res.RawConfig, "hostname mock-eos") {
			t.Fatalf("expected arista_eos config to contain 'hostname mock-eos'")
		}
	})

	t.Run("juniper_junos", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		res, err := driver.FetchConfig(ctx, collector.Target{
			Host:           cfg.host,
			Port:           cfg.junosPort,
			Vendor:         collector.VendorJuniperJunos,
			Username:       cfg.username,
			AuthType:       collector.AuthTypePassword,
			Secret:         cfg.password,
			AllowLegacySSH: cfg.allowLegacySSH,
			Timeout:        20 * time.Second,
		})
		if err != nil {
			t.Fatalf("FetchConfig juniper_junos failed: %v", err)
		}
		if !strings.Contains(res.RawConfig, "set system host-name mock-junos") {
			t.Fatalf("expected juniper_junos config to contain 'set system host-name mock-junos'")
		}
	})

	t.Run("cisco_ios_ssh_key", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		res, err := driver.FetchConfig(ctx, collector.Target{
			Host:           cfg.host,
			Port:           cfg.iosPort,
			Vendor:         collector.VendorCiscoIOS,
			Username:       cfg.username,
			AuthType:       collector.AuthTypeSSHKey,
			Secret:         cfg.sshKeyPEM,
			EnableSecret:   cfg.enableSecret,
			AllowLegacySSH: cfg.allowLegacySSH,
			Timeout:        20 * time.Second,
		})
		if err != nil {
			t.Fatalf("FetchConfig cisco_ios ssh_key failed: %v", err)
		}
		if !strings.Contains(res.RawConfig, "hostname mock-ios") {
			t.Fatalf("expected cisco_ios config to contain 'hostname mock-ios'")
		}
	})

	t.Run("context_timeout_cancellation", func(t *testing.T) {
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
			t.Fatal("expected timeout error, got nil")
		}
		if elapsed >= 5*time.Second {
			t.Fatalf("expected cancellation in < 5s, took %s", elapsed)
		}
		if !errors.Is(err, collector.ErrTimeout) {
			t.Fatalf("expected collector.ErrTimeout, got: %v", err)
		}
	})

	t.Run("bad_password_and_bad_enable", func(t *testing.T) {
		cases := []struct {
			name   string
			target collector.Target
		}{
			{
				name: "bad_password",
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
				name: "bad_enable",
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
			t.Run(tc.name, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()

				err := driver.TestConnection(ctx, tc.target)
				if err == nil {
					t.Fatalf("%s: expected auth error, got nil", tc.name)
				}
				if !collector.IsAuthError(err) {
					t.Fatalf("%s: expected collector.IsAuthError(err) == true, got: %v", tc.name, err)
				}
			})
		}
	})
}

func envStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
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

func envBool(key string, fallback bool) bool {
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
