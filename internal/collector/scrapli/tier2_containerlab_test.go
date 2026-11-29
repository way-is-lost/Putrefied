//go:build tier2 && !windows

package scrapli_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"putrified/internal/collector"
	"putrified/internal/collector/scrapli"
)

func TestTier2ContainerlabRealNOS(t *testing.T) {
	driver := scrapli.NewDriver()

	if srlHost := strings.TrimSpace(os.Getenv("TIER2_SRL_HOST")); srlHost != "" {
		t.Run("nokia_srlinux", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			res, err := driver.FetchConfig(ctx, collector.Target{
				Host:     srlHost,
				Port:     22,
				Vendor:   collector.VendorNokiaSRLinux,
				Username: tier2Env("TIER2_SRL_USER", "admin"),
				AuthType: collector.AuthTypePassword,
				Secret:   tier2Env("TIER2_SRL_PASS", "NokiaSrl1!"),
				Timeout:  30 * time.Second,
			})
			if err != nil {
				t.Fatalf("FetchConfig nokia_srlinux failed: %v", err)
			}
			if strings.TrimSpace(res.RawConfig) == "" {
				t.Fatal("expected non-empty Nokia SR Linux config")
			}
			if collector.HashNormalized(collector.VendorNokiaSRLinux, res.RawConfig) == "" {
				t.Fatal("expected non-empty normalized hash")
			}
			t.Logf("Nokia SR Linux config fetched (%d bytes, %s)", len(res.RawConfig), res.Duration)
		})
	} else {
		t.Log("TIER2_SRL_HOST not set; skipping nokia_srlinux")
	}

	if frrHost := strings.TrimSpace(os.Getenv("TIER2_FRR_HOST")); frrHost != "" {
		t.Run("frr", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			res, err := driver.FetchConfig(ctx, collector.Target{
				Host:     frrHost,
				Port:     22,
				Vendor:   collector.VendorFRR,
				Username: tier2Env("TIER2_FRR_USER", "admin"),
				AuthType: collector.AuthTypePassword,
				Secret:   tier2Env("TIER2_FRR_PASS", "admin123"),
				Timeout:  30 * time.Second,
			})
			if err != nil {
				t.Fatalf("FetchConfig frr failed: %v", err)
			}
			if strings.TrimSpace(res.RawConfig) == "" {
				t.Fatal("expected non-empty FRR config")
			}
			if collector.HashNormalized(collector.VendorFRR, res.RawConfig) == "" {
				t.Fatal("expected non-empty normalized hash")
			}
			t.Logf("FRR config fetched (%d bytes, %s)", len(res.RawConfig), res.Duration)
		})
	} else {
		t.Log("TIER2_FRR_HOST not set; skipping frr")
	}
}

func tier2Env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
