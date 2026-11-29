package config

import (
	"strings"
	"testing"
)

func TestLoadValidation(t *testing.T) {
	validHexKEK := strings.Repeat("ab", 32)
	baseEnv := map[string]string{
		"DATABASE_URL":  "postgres://u:p@localhost:5432/db?sslmode=disable",
		"PUTREFIED_KEK": validHexKEK,
	}
	lookup := func(extra map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return baseEnv[k]
		}
	}

	cfg, err := LoadFromLookup(lookup(nil))
	if err != nil {
		t.Fatalf("expected valid config to load, got: %v", err)
	}
	if cfg.Mode != ModeAll || cfg.Workers != 10 || len(cfg.KEK) != 32 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cases := []struct {
		name string
		env  map[string]string
	}{
		{"missing database url", map[string]string{"DATABASE_URL": ""}},
		{"missing kek", map[string]string{"PUTREFIED_KEK": ""}},
		{"short kek", map[string]string{"PUTREFIED_KEK": "abcd"}},
		{"invalid mode", map[string]string{"PUTREFIED_MODE": "bogus"}},
		{"zero workers", map[string]string{"PUTREFIED_WORKERS": "0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadFromLookup(lookup(tc.env)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
