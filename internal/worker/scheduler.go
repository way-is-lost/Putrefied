package worker

import (
	"context"
	"log/slog"
	"time"
)

// Scheduler periodically enqueues due device backups, reaps stale worker leases, and prunes expired sessions.
type Scheduler struct {
	store         JobStore
	interval      time.Duration
	jitterSeconds int
	leaseBackoff  time.Duration
	logger        *slog.Logger
}

// NewScheduler constructs a periodic scheduler/reaper.
func NewScheduler(store JobStore, interval time.Duration, jitterSeconds int, logger *slog.Logger) *Scheduler {
	if interval < time.Second {
		interval = 15 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		store:         store,
		interval:      interval,
		jitterSeconds: jitterSeconds,
		leaseBackoff:  30 * time.Second,
		logger:        logger,
	}
}

// Run runs the scheduler loop until ctx is canceled.
func (s *Scheduler) Run(ctx context.Context) {
	s.tick(ctx)

	schedTicker := time.NewTicker(s.interval)
	reapTicker := time.NewTicker(15 * time.Second)
	sessionTicker := time.NewTicker(15 * time.Minute)
	defer schedTicker.Stop()
	defer reapTicker.Stop()
	defer sessionTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-schedTicker.C:
			s.tick(ctx)
		case <-reapTicker.C:
			s.reap(ctx)
		case <-sessionTicker.C:
			s.pruneSessions(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	n, err := s.store.EnqueueScheduledDue(reqCtx, time.Now().UTC(), s.jitterSeconds)
	if err != nil && ctx.Err() == nil {
		s.logger.Warn("enqueue scheduled backups failed", "error", err)
		return
	}
	if n > 0 {
		s.logger.Info("enqueued scheduled backups", "count", n)
	}
}

func (s *Scheduler) reap(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	requeued, failed, err := s.store.ReapExpiredLeases(reqCtx, time.Now().UTC(), s.leaseBackoff)
	if err != nil && ctx.Err() == nil {
		s.logger.Warn("reap expired leases failed", "error", err)
		return
	}
	if requeued > 0 || failed > 0 {
		s.logger.Warn("reaped expired job leases", "requeued", requeued, "failed", failed)
	}
}

func (s *Scheduler) pruneSessions(ctx context.Context) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	deleted, err := s.store.DeleteExpiredSessions(reqCtx, time.Now().UTC())
	if err != nil && ctx.Err() == nil {
		s.logger.Warn("prune expired sessions failed", "error", err)
		return
	}
	if deleted > 0 {
		s.logger.Info("pruned expired sessions", "count", deleted)
	}
}
