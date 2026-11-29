package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"putrified/internal/storage"
)

// Pool runs bounded concurrent workers claiming and executing backup jobs.
type Pool struct {
	store         JobStore
	executor      *Executor
	concurrency   int
	leaseDuration time.Duration
	pollInterval  time.Duration
	logger        *slog.Logger
}

// NewPool constructs a bounded worker pool.
func NewPool(store JobStore, executor *Executor, concurrency int, leaseDuration time.Duration, logger *slog.Logger) *Pool {
	if concurrency < 1 {
		concurrency = 1
	}
	if leaseDuration < 10*time.Second {
		leaseDuration = 90 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Pool{
		store:         store,
		executor:      executor,
		concurrency:   concurrency,
		leaseDuration: leaseDuration,
		pollInterval:  1 * time.Second,
		logger:        logger,
	}
}

// Run starts the worker goroutines and blocks until ctx is canceled and active workers exit.
func (p *Pool) Run(ctx context.Context) {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "worker"
	}

	var wg sync.WaitGroup
	for i := 0; i < p.concurrency; i++ {
		workerID := fmt.Sprintf("%s-%d-%d", hostname, os.Getpid(), i+1)
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			p.runWorker(ctx, id)
		}(workerID)
	}
	wg.Wait()
}

func (p *Pool) runWorker(ctx context.Context, workerID string) {
	for {
		if ctx.Err() != nil {
			return
		}

		job, err := p.store.ClaimNext(ctx, workerID, p.leaseDuration)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			p.logger.Warn("claim backup job failed", "worker_id", workerID, "error", err)
			if !sleepContext(ctx, p.pollInterval) {
				return
			}
			continue
		}
		if job == nil {
			if !sleepContext(ctx, p.pollInterval) {
				return
			}
			continue
		}

		p.executeWithLease(ctx, workerID, job)
	}
}

func (p *Pool) executeWithLease(ctx context.Context, workerID string, job *storage.BackupJob) {
	renewEvery := p.leaseDuration / 3
	if renewEvery < time.Second {
		renewEvery = time.Second
	}

	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	var hbWg sync.WaitGroup
	hbWg.Add(1)
	go func() {
		defer hbWg.Done()
		ticker := time.NewTicker(renewEvery)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				renewCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err := p.store.RenewLease(renewCtx, job.ID, workerID, p.leaseDuration)
				cancel()
				if err != nil {
					p.logger.Warn("lease renewal failed", "job_id", job.ID, "worker_id", workerID, "error", err)
				}
			}
		}
	}()

	err := p.executor.ExecuteJob(ctx, job)
	stopHeartbeat()
	hbWg.Wait()

	if err != nil {
		p.logger.Warn("backup job failed", "job_id", job.ID, "device_id", job.DeviceID, "error", err)
	} else {
		p.logger.Info("backup job completed", "job_id", job.ID, "device_id", job.DeviceID)
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
