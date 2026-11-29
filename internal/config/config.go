package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"putrified/internal/crypto"
)

const (
	ModeAll    = "all"
	ModeAPI    = "api"
	ModeWorker = "worker"
)

// Config holds validated runtime configuration loaded from environment variables and Docker secrets.
type Config struct {
	Mode              string
	HTTPAddr          string
	DatabaseURL       string
	KEK               []byte
	Workers           int
	SSHTimeout        time.Duration
	LeaseDuration     time.Duration
	SchedulerInterval time.Duration
	PollJitterSeconds int
	SessionTTL        time.Duration
	CookieSecure      bool
	InitialAdminUser  string
	InitialAdminPass  string
}

// String redacts sensitive configuration fields if logged.
func (c Config) String() string {
	return fmt.Sprintf(
		"Config{Mode:%q, HTTPAddr:%q, Workers:%d, SSHTimeout:%s, LeaseDuration:%s, CookieSecure:%v}",
		c.Mode, c.HTTPAddr, c.Workers, c.SSHTimeout, c.LeaseDuration, c.CookieSecure,
	)
}

// Load reads environment configuration and enforces Gate 4 fail-fast validation.
func Load() (Config, error) {
	return LoadFromLookup(os.Getenv)
}

// LoadFromLookup parses and validates configuration using a custom env lookup function.
func LoadFromLookup(getenv func(string) string) (Config, error) {
	mode := strings.ToLower(strings.TrimSpace(getenv("PUTRIFIED_MODE")))
	if mode == "" {
		mode = ModeAll
	}
	switch mode {
	case ModeAll, ModeAPI, ModeWorker:
	default:
		return Config{}, fmt.Errorf("invalid PUTRIFIED_MODE %q: must be all, api, or worker", mode)
	}

	httpAddr := strings.TrimSpace(getenv("PUTRIFIED_HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	dbURL := strings.TrimSpace(getenv("DATABASE_URL"))
	if dbURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	kek, err := crypto.LoadKEK(getenv("PUTRIFIED_KEK"), getenv("PUTRIFIED_KEK_FILE"))
	if err != nil {
		return Config{}, fmt.Errorf("load KEK: %w", err)
	}

	workers := parseIntDefault(getenv("PUTRIFIED_WORKERS"), 10)
	if workers < 1 || workers > 200 {
		return Config{}, fmt.Errorf("PUTRIFIED_WORKERS must be between 1 and 200 (got %d)", workers)
	}

	sshTimeout := parseDurationDefault(getenv("PUTRIFIED_SSH_TIMEOUT"), 45*time.Second)
	if sshTimeout < 2*time.Second || sshTimeout > 5*time.Minute {
		return Config{}, fmt.Errorf("PUTRIFIED_SSH_TIMEOUT must be between 2s and 5m (got %s)", sshTimeout)
	}

	leaseDuration := parseDurationDefault(getenv("PUTRIFIED_LEASE_DURATION"), 90*time.Second)
	if leaseDuration <= sshTimeout {
		leaseDuration = sshTimeout + 30*time.Second
	}

	schedInterval := parseDurationDefault(getenv("PUTRIFIED_SCHEDULER_INTERVAL"), 15*time.Second)
	if schedInterval < 1*time.Second {
		return Config{}, fmt.Errorf("PUTRIFIED_SCHEDULER_INTERVAL must be >= 1s (got %s)", schedInterval)
	}

	jitter := parseIntDefault(getenv("PUTRIFIED_JITTER_SECONDS"), 30)
	if jitter < 0 || jitter > 300 {
		return Config{}, fmt.Errorf("PUTRIFIED_JITTER_SECONDS must be between 0 and 300 (got %d)", jitter)
	}

	sessionTTL := parseDurationDefault(getenv("PUTRIFIED_SESSION_TTL"), 24*time.Hour)
	if sessionTTL < 5*time.Minute {
		return Config{}, fmt.Errorf("PUTRIFIED_SESSION_TTL must be >= 5m (got %s)", sessionTTL)
	}

	cookieSecure := parseBoolDefault(getenv("PUTRIFIED_COOKIE_SECURE"), true)

	return Config{
		Mode:              mode,
		HTTPAddr:          httpAddr,
		DatabaseURL:       dbURL,
		KEK:               kek,
		Workers:           workers,
		SSHTimeout:        sshTimeout,
		LeaseDuration:     leaseDuration,
		SchedulerInterval: schedInterval,
		PollJitterSeconds: jitter,
		SessionTTL:        sessionTTL,
		CookieSecure:      cookieSecure,
		InitialAdminUser:  strings.TrimSpace(getenv("INITIAL_ADMIN_USER")),
		InitialAdminPass:  getenv("INITIAL_ADMIN_PASS"),
	}, nil
}

func parseIntDefault(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return v
}

func parseDurationDefault(raw string, fallback time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return -1
	}
	return v
}

func parseBoolDefault(raw string, fallback bool) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return v
}
