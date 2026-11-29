package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"

	"putrified/internal/branding"
	"putrified/internal/collector/scrapli"
	"putrified/internal/compliance"
	"putrified/internal/config"
	"putrified/internal/crypto"
	"putrified/internal/storage"
	"putrified/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		if err := runResetPassword(os.Args[2:], logger); err != nil {
			logger.Error("reset-password failed", "error", err)
			os.Exit(1)
		}
		return
	}

	modeFlag := flag.String("mode", "", "execution mode: all, api, or worker (overrides PUTRIFIED_MODE)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		logger.Error("startup configuration validation failed", "error", err)
		os.Exit(1)
	}
	if strings.TrimSpace(*modeFlag) != "" {
		cfg.Mode = strings.ToLower(strings.TrimSpace(*modeFlag))
		switch cfg.Mode {
		case config.ModeAll, config.ModeAPI, config.ModeWorker:
		default:
			logger.Error("invalid --mode flag", "mode", cfg.Mode)
			os.Exit(1)
		}
	}

	// Gate 4: validate embedded starter compliance TOML on every startup before touching DB.
	starterRules, err := compliance.LoadStarterPolicies()
	if err != nil {
		logger.Error("embedded starter compliance TOML invalid", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, keyRing, err := initDatabaseAndKeyRing(ctx, cfg, logger)
	if err != nil {
		logger.Error("startup initialization failed", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	if seeded, err := seedStarterPolicies(ctx, store, starterRules); err != nil {
		logger.Error("starter compliance policy seeding failed", "error", err)
		os.Exit(1)
	} else if seeded {
		logger.Info("seeded starter compliance policies", "count", len(starterRules))
	}

	if err := bootstrapInitialAdmin(ctx, store, cfg, logger); err != nil {
		logger.Error("initial admin bootstrap failed", "error", err)
		os.Exit(1)
	}

	logger.Info("starting service",
		"app", branding.AppName,
		"version", branding.Version,
		"mode", cfg.Mode,
		"workers", cfg.Workers,
	)

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	if cfg.Mode == config.ModeWorker || cfg.Mode == config.ModeAll {
		driver := scrapli.NewDriver()
		exec := worker.NewExecutor(store, driver, keyRing, cfg.SSHTimeout, logger)
		pool := worker.NewPool(store, exec, cfg.Workers, cfg.LeaseDuration, logger)
		sched := worker.NewScheduler(store, cfg.SchedulerInterval, cfg.PollJitterSeconds, logger)

		wg.Add(2)
		go func() {
			defer wg.Done()
			sched.Run(ctx)
		}()
		go func() {
			defer wg.Done()
			pool.Run(ctx)
		}()
	}

	if cfg.Mode == config.ModeAPI || cfg.Mode == config.ModeAll {
		srv := buildPlaceholderHTTPServer(cfg, store)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("http server error: %w", err)
			}
		}()
		go func() {
			<-ctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
		}()
	}

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received; draining workers and HTTP server")
	case err := <-errCh:
		logger.Error("fatal runtime error", "error", err)
		stop()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		logger.Info("shutdown complete")
	case <-time.After(15 * time.Second):
		logger.Warn("shutdown grace period exceeded; exiting")
	}
}

func initDatabaseAndKeyRing(ctx context.Context, cfg config.Config, logger *slog.Logger) (*storage.Store, *crypto.KeyRing, error) {
	connCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	store, err := storage.NewStore(connCtx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := store.Ping(connCtx); err != nil {
		store.Close()
		return nil, nil, fmt.Errorf("ping postgres: %w", err)
	}

	if err := store.RunMigrations(connCtx); err != nil {
		store.Close()
		return nil, nil, fmt.Errorf("run migrations: %w", err)
	}

	keyRing, err := loadOrInitKeyRing(connCtx, store, cfg.KEK, logger)
	if err != nil {
		store.Close()
		return nil, nil, err
	}
	return store, keyRing, nil
}

func loadOrInitKeyRing(ctx context.Context, store *storage.Store, kek []byte, logger *slog.Logger) (*crypto.KeyRing, error) {
	keys, err := store.ListEncryptionKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("list encryption keys: %w", err)
	}

	if len(keys) == 0 {
		dek, err := crypto.GenerateDEK()
		if err != nil {
			return nil, fmt.Errorf("generate initial DEK: %w", err)
		}
		wrapped, err := crypto.WrapDEK(kek, dek)
		if err != nil {
			return nil, fmt.Errorf("wrap initial DEK: %w", err)
		}
		err = store.InsertEncryptionKey(ctx, storage.EncryptionKey{
			KeyVersion:   1,
			EncryptedDEK: wrapped,
			Status:       "active",
		})
		if err != nil && !errors.Is(err, storage.ErrConflict) {
			return nil, fmt.Errorf("store initial DEK: %w", err)
		}
		logger.Info("initialized initial data encryption key", "key_version", 1)
		keys, err = store.ListEncryptionKeys(ctx)
		if err != nil {
			return nil, fmt.Errorf("reload encryption keys: %w", err)
		}
	}

	wrappedMap := make(map[int][]byte, len(keys))
	activeVersion := 0
	for _, k := range keys {
		wrappedMap[k.KeyVersion] = k.EncryptedDEK
		if k.Status == "active" {
			activeVersion = k.KeyVersion
		}
	}
	if activeVersion == 0 {
		return nil, errors.New("no active encryption key found in database")
	}

	ring, err := crypto.NewKeyRing(kek, wrappedMap, activeVersion)
	if err != nil {
		return nil, fmt.Errorf("unwrap encryption keys: %w", err)
	}
	return ring, nil
}

func seedStarterPolicies(ctx context.Context, store *storage.Store, starter []compliance.Rule) (bool, error) {
	dbRules := make([]storage.ComplianceRule, len(starter))
	for i, r := range starter {
		dbRules[i] = storage.ComplianceRule{
			ID:                  uuid.New(),
			RuleKey:             r.RuleKey,
			Name:                r.Name,
			Description:         r.Description,
			Severity:            r.Severity,
			Vendors:             r.Vendors,
			SectionRegex:        r.SectionRegex,
			RequireSectionMatch: r.RequireSectionMatch,
			MatchType:           r.MatchType,
			Pattern:             r.Pattern,
			Enabled:             r.Enabled,
		}
	}
	return store.SeedStarterRulesOnce(ctx, dbRules)
}

func bootstrapInitialAdmin(ctx context.Context, store *storage.Store, cfg config.Config, logger *slog.Logger) error {
	count, err := store.CountUsers(ctx)
	if err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return nil
	}
	if cfg.InitialAdminUser == "" || cfg.InitialAdminPass == "" {
		return errors.New("users table is empty and INITIAL_ADMIN_USER / INITIAL_ADMIN_PASS are required for initial bootstrap")
	}

	hash, err := crypto.HashPassword(cfg.InitialAdminPass)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}

	user, err := store.CreateUser(ctx, storage.User{
		ID:           uuid.New(),
		Username:     cfg.InitialAdminUser,
		PasswordHash: hash,
		Role:         "admin",
		IsActive:     true,
	})
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			return nil
		}
		return fmt.Errorf("create initial admin: %w", err)
	}
	logger.Info("bootstrapped initial admin user", "username", user.Username)
	return nil
}

func runResetPassword(args []string, logger *slog.Logger) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	username := fs.String("user", "", "username to reset")
	password := fs.String("password", "", "new password (or set RESET_PASSWORD)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	userTrim := strings.TrimSpace(*username)
	if userTrim == "" {
		return errors.New("--user is required")
	}
	newPass := *password
	if newPass == "" {
		newPass = os.Getenv("RESET_PASSWORD")
	}
	if strings.TrimSpace(newPass) == "" {
		return errors.New("new password must be supplied via --password or RESET_PASSWORD")
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := storage.NewStore(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer store.Close()

	u, err := store.GetUserByUsername(ctx, userTrim)
	if err != nil {
		return fmt.Errorf("lookup user %q: %w", userTrim, err)
	}

	hash, err := crypto.HashPassword(newPass)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	if err := store.UpdateUserPassword(ctx, u.ID, hash); err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if err := store.DeleteUserSessions(ctx, u.ID); err != nil {
		return fmt.Errorf("invalidate user sessions: %w", err)
	}

	_ = store.InsertAuditLog(ctx, storage.AuditLog{
		ActorUserID:   &u.ID,
		ActorUsername: "cli:reset-password",
		Action:        "user.password_reset_cli",
		ResourceType:  "user",
		ResourceID:    u.ID.String(),
		Metadata: map[string]any{
			"target_username": u.Username,
		},
		SourceIP: "localhost-cli",
	})

	logger.Info("password reset complete", "username", u.Username)
	return nil
}

func buildPlaceholderHTTPServer(cfg config.Config, store *storage.Store) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/api/v1/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := store.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
}
