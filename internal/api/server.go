package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"putrefied/internal/collector"
	"putrefied/internal/crypto"
)

// ServerConfig configures the HTTP API server dependencies and security flags.
type ServerConfig struct {
	Store        Store
	Driver       collector.Driver
	KeyRing      *crypto.KeyRing
	SSHTimeout   time.Duration
	SessionTTL   time.Duration
	CookieSecure bool
	Logger       *slog.Logger
	// WebDir optionally serves the built web app from this process, so no separate proxy is needed.
	WebDir string
	// LabConfigDir enables demo scenarios against the bundled simulated routers.
	LabConfigDir string
}

// Server serves the /api/v1 REST endpoints.
type Server struct {
	store        Store
	driver       collector.Driver
	keyRing      *crypto.KeyRing
	sshTimeout   time.Duration
	sessionTTL   time.Duration
	cookieSecure bool
	logger       *slog.Logger
	router       chi.Router
	labConfigDir string
	logins       *loginLimiter
}

// NewServer constructs a configured HTTP API Server with RBAC-protected /api/v1 routes.
func NewServer(cfg ServerConfig) *Server {
	if cfg.SSHTimeout <= 0 {
		cfg.SSHTimeout = 45 * time.Second
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 24 * time.Hour
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	s := &Server{
		store:        cfg.Store,
		driver:       cfg.Driver,
		keyRing:      cfg.KeyRing,
		sshTimeout:   cfg.SSHTimeout,
		sessionTTL:   cfg.SessionTTL,
		cookieSecure: cfg.CookieSecure,
		logger:       cfg.Logger,
		labConfigDir: cfg.LabConfigDir,
		logins:       newLoginLimiter(),
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(bodyLimitMiddleware(maxBodyBytes))
	r.Use(s.accessLogMiddleware)
	r.Use(csrfMiddleware)
	r.Use(securityHeaders)

	r.Route("/api/v1", func(r chi.Router) {
		// Public endpoints
		r.Get("/healthz", s.handleHealthz)
		r.Get("/readyz", s.handleReadyz)
		r.Post("/auth/login", s.handleLogin)

		// Authenticated endpoints (auditor, operator, admin)
		r.Group(func(r chi.Router) {
			r.Use(s.sessionAuthMiddleware)

			r.Post("/auth/logout", s.handleLogout)
			r.Get("/auth/me", s.handleMe)
			r.Get("/dashboard/summary", s.handleDashboardSummary)

			r.Get("/network/topology", s.handleTopology)
			r.Get("/lab/status", s.handleLabStatus)

			r.Get("/devices", s.handleListDevices)
			r.Get("/devices/{id}", s.handleGetDevice)
			r.Get("/devices/{id}/snapshots", s.handleListDeviceSnapshots)

			r.Get("/snapshots/diff", s.handleDiffSnapshots)
			r.Get("/snapshots/{id}", s.handleGetSnapshot)

			r.Get("/compliance/summary", s.handleComplianceSummary)
			r.Get("/compliance/violations", s.handleListViolations)
			r.Get("/compliance/rules", s.handleListRules)

			r.Get("/jobs", s.handleListJobs)
			r.Get("/jobs/{id}", s.handleGetJob)

			// Operator+ endpoints (operator, admin)
			r.Group(func(r chi.Router) {
				r.Use(requireRole("operator", "admin"))

				r.Post("/devices", s.handleCreateDevice)
				r.Put("/devices/{id}", s.handleUpdateDevice)
				r.Delete("/devices/{id}", s.handleDeleteDevice)
				r.Post("/devices/import", s.handleImportDevices)
				r.Post("/devices/{id}/test-ssh", s.handleTestSSH)
				r.Post("/devices/{id}/reachability", s.handleReachability)
				r.Post("/devices/{id}/backup", s.handleTriggerBackup)
				r.Post("/devices/backup-all", s.handleBackupAll)

				r.Get("/snapshots/{id}/download", s.handleDownloadSnapshot)
				r.Post("/compliance/reevaluate", s.handleReevaluateCompliance)
			})

			// Admin-only endpoints
			r.Group(func(r chi.Router) {
				r.Use(requireRole("admin"))

				r.Get("/credentials", s.handleListCredentials)
				r.Post("/credentials", s.handleCreateCredential)
				r.Get("/credentials/{id}", s.handleGetCredential)
				r.Put("/credentials/{id}", s.handleUpdateCredential)
				r.Delete("/credentials/{id}", s.handleDeleteCredential)

				r.Post("/compliance/rules", s.handleCreateRule)
				r.Put("/compliance/rules/{id}", s.handleUpdateRule)
				r.Delete("/compliance/rules/{id}", s.handleDeleteRule)
				r.Post("/compliance/rules/test", s.handleTestRule)
				r.Post("/compliance/rules/import", s.handleImportRules)
				r.Get("/compliance/rules/export", s.handleExportRules)

				r.Get("/users", s.handleListUsers)
				r.Post("/users", s.handleCreateUser)
				r.Put("/users/{id}", s.handleUpdateUser)
				r.Delete("/users/{id}", s.handleDeleteUser)
				r.Post("/users/{id}/reset-password", s.handleResetUserPassword)

				r.Get("/audit-logs", s.handleListAuditLogs)
				r.Post("/lab/scenario", s.handleLabScenario)
			})
		})
	})

	if cfg.WebDir != "" {
		web := r.With(middleware.Compress(5))
		web.Get("/*", spaHandler(cfg.WebDir))
		web.Head("/*", spaHandler(cfg.WebDir))
	}

	s.router = r
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.router
}
