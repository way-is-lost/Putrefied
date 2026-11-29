//go:build integration

package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL or DATABASE_URL must be set for storage integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := NewStore(ctx, dsn)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(store.Close)

	resetSchema(ctx, t, store)
	return store
}

func resetSchema(ctx context.Context, t *testing.T, store *Store) {
	t.Helper()
	if _, err := store.pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset public schema: %v", err)
	}
	if err := store.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
}

func seedKeyCredDevice(ctx context.Context, t *testing.T, store *Store, suffix string) (EncryptionKey, *CredentialProfile, *Device) {
	t.Helper()

	key := EncryptionKey{
		KeyVersion:   1,
		EncryptedDEK: []byte("wrapped-dek-v1"),
		Status:       "active",
	}
	if err := store.InsertEncryptionKey(ctx, key); err != nil {
		t.Fatalf("InsertEncryptionKey: %v", err)
	}

	cred, err := store.CreateCredential(ctx, CredentialProfile{
		Name:            "cred-" + suffix,
		Username:        "netadmin",
		AuthType:        "password",
		EncryptedSecret: []byte("enc-secret"),
		KeyVersion:      1,
	})
	if err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}

	dev, err := store.CreateDevice(ctx, Device{
		Name:                "rtr-" + suffix,
		Host:                "10.0.0.1",
		Port:                22,
		Vendor:              "cisco_ios",
		CredentialProfileID: cred.ID,
		PollIntervalSeconds: 300,
		Enabled:             true,
	})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}

	return key, cred, dev
}

func TestMigrationsIdempotentAndConcurrent(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- store.RunMigrations(ctx)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent RunMigrations failed: %v", err)
		}
	}
}

func TestSnapshotsEncryptedPayloadStorageExternal(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	var attstorage string
	err := store.pool.QueryRow(ctx, `
		SELECT a.attstorage::text
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relname = 'snapshots'
		  AND a.attname = 'encrypted_payload'`,
	).Scan(&attstorage)
	if err != nil {
		t.Fatalf("query pg_attribute.attstorage: %v", err)
	}
	if attstorage != "e" {
		t.Fatalf("expected snapshots.encrypted_payload attstorage='e' (EXTERNAL), got %q", attstorage)
	}
}

func TestDeleteCredentialInUse(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, cred, dev := seedKeyCredDevice(ctx, t, store, "cred-use")

	err := store.DeleteCredential(ctx, cred.ID)
	if !errors.Is(err, ErrCredentialInUse) {
		t.Fatalf("expected ErrCredentialInUse, got %v", err)
	}

	if err := store.DeleteDevice(ctx, dev.ID); err != nil {
		t.Fatalf("DeleteDevice: %v", err)
	}
	if err := store.DeleteCredential(ctx, cred.ID); err != nil {
		t.Fatalf("DeleteCredential after device delete: %v", err)
	}
}

func TestClaimNextConcurrentSameDeviceExclusivity(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, _, dev := seedKeyCredDevice(ctx, t, store, "race")

	const totalJobs = 5
	for i := 0; i < totalJobs; i++ {
		if _, err := store.EnqueueManual(ctx, dev.ID, nil); err != nil {
			t.Fatalf("EnqueueManual #%d: %v", i, err)
		}
	}

	var activeRunning atomic.Int32
	var maxObservedRunning atomic.Int32
	var completed atomic.Int32

	const workers = 10
	var wg sync.WaitGroup
	errs := make(chan error, workers*20)

	for w := 0; w < workers; w++ {
		workerID := fmt.Sprintf("worker-%d", w)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for int(completed.Load()) < totalJobs {
				job, err := store.ClaimNext(ctx, workerID, 30*time.Second)
				if err != nil {
					errs <- fmt.Errorf("%s ClaimNext: %w", workerID, err)
					return
				}
				if job == nil {
					time.Sleep(5 * time.Millisecond)
					continue
				}

				cur := activeRunning.Add(1)
				for {
					prev := maxObservedRunning.Load()
					if cur <= prev || maxObservedRunning.CompareAndSwap(prev, cur) {
						break
					}
				}
				if cur > 1 {
					errs <- fmt.Errorf("%s observed %d concurrent running jobs for same device", workerID, cur)
				}

				var dbRunning int
				if err := store.pool.QueryRow(ctx,
					`SELECT COUNT(*) FROM backup_jobs WHERE device_id = $1 AND status = 'running'`,
					dev.ID,
				).Scan(&dbRunning); err != nil {
					errs <- fmt.Errorf("%s count running: %w", workerID, err)
				} else if dbRunning > 1 {
					errs <- fmt.Errorf("%s observed %d running rows in DB", workerID, dbRunning)
				}

				time.Sleep(10 * time.Millisecond)
				activeRunning.Add(-1)

				if err := store.CompleteUnchanged(ctx, job.ID, dev.ID, time.Now().UTC()); err != nil {
					errs <- fmt.Errorf("%s CompleteUnchanged job %d: %w", workerID, job.ID, err)
					return
				}
				completed.Add(1)
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("race test error: %v", err)
	}

	if maxObservedRunning.Load() != 1 {
		t.Fatalf("expected maxObservedRunning=1, got %d", maxObservedRunning.Load())
	}
	if completed.Load() != totalJobs {
		t.Fatalf("expected %d completed jobs, got %d", totalJobs, completed.Load())
	}

	var succeededCount, nonSucceededCount int
	if err := store.pool.QueryRow(ctx,
		`SELECT COUNT(*) FILTER (WHERE status = 'succeeded'), COUNT(*) FILTER (WHERE status != 'succeeded')
		 FROM backup_jobs WHERE device_id = $1`,
		dev.ID,
	).Scan(&succeededCount, &nonSucceededCount); err != nil {
		t.Fatalf("verify final job states: %v", err)
	}
	if succeededCount != totalJobs || nonSucceededCount != 0 {
		t.Fatalf("unexpected final job counts: succeeded=%d nonSucceeded=%d", succeededCount, nonSucceededCount)
	}
}

func TestEnqueueManualWhileRunningRecordsSkippedLocked(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, _, dev := seedKeyCredDevice(ctx, t, store, "locked")

	job, err := store.EnqueueManual(ctx, dev.ID, nil)
	if err != nil {
		t.Fatalf("initial EnqueueManual: %v", err)
	}

	claimed, err := store.ClaimNext(ctx, "worker-1", 30*time.Second)
	if err != nil {
		t.Fatalf("ClaimNext: %v", err)
	}
	if claimed == nil || claimed.ID != job.ID {
		t.Fatalf("expected claimed job %d, got %+v", job.ID, claimed)
	}

	skippedJob, err := store.EnqueueManual(ctx, dev.ID, nil)
	if !errors.Is(err, ErrDeviceLocked) {
		t.Fatalf("expected ErrDeviceLocked, got %v", err)
	}
	if skippedJob == nil || skippedJob.Status != "skipped_locked" {
		t.Fatalf("expected skipped_locked job record, got %+v", skippedJob)
	}

	jobs, total, err := store.ListJobs(ctx, JobFilter{DeviceID: &dev.ID, Status: "skipped_locked"})
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	if total != 1 || len(jobs) != 1 {
		t.Fatalf("expected 1 skipped_locked job, got total=%d len=%d", total, len(jobs))
	}
}

func TestReapExpiredLeasesRecoveryAndExhaustion(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, _, dev := seedKeyCredDevice(ctx, t, store, "reap")

	job, err := store.EnqueueManual(ctx, dev.ID, nil)
	if err != nil {
		t.Fatalf("EnqueueManual: %v", err)
	}

	claimed, err := store.ClaimNext(ctx, "crashed-worker", 1*time.Millisecond)
	if err != nil || claimed == nil {
		t.Fatalf("ClaimNext: job=%+v err=%v", claimed, err)
	}

	// Simulate lease expiry in the past.
	past := time.Now().UTC().Add(-10 * time.Second)
	if _, err := store.pool.Exec(ctx, `UPDATE backup_jobs SET lease_expires_at = $2 WHERE id = $1`, claimed.ID, past); err != nil {
		t.Fatalf("force expired lease: %v", err)
	}

	requeued, failed, err := store.ReapExpiredLeases(ctx, time.Now().UTC(), 0)
	if err != nil {
		t.Fatalf("ReapExpiredLeases #1: %v", err)
	}
	if requeued != 1 || failed != 0 {
		t.Fatalf("expected requeued=1 failed=0, got requeued=%d failed=%d", requeued, failed)
	}

	recovered, err := store.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if recovered.Status != "queued" || recovered.WorkerID != "" || recovered.LeaseExpiresAt != nil {
		t.Fatalf("unexpected recovered job state: %+v", recovered)
	}

	// Exhaust max_attempts and verify reaper marks it failed.
	if _, err := store.pool.Exec(ctx,
		`UPDATE backup_jobs SET status = 'running', attempt = max_attempts, worker_id = 'dead', lease_expires_at = $2 WHERE id = $1`,
		job.ID, past,
	); err != nil {
		t.Fatalf("force exhausted running job: %v", err)
	}

	requeued, failed, err = store.ReapExpiredLeases(ctx, time.Now().UTC(), 5*time.Second)
	if err != nil {
		t.Fatalf("ReapExpiredLeases #2: %v", err)
	}
	if requeued != 0 || failed != 1 {
		t.Fatalf("expected requeued=0 failed=1, got requeued=%d failed=%d", requeued, failed)
	}

	exhausted, err := store.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetJob exhausted: %v", err)
	}
	if exhausted.Status != "failed" || exhausted.ErrorCode != "lease_expired" {
		t.Fatalf("unexpected exhausted job state: %+v", exhausted)
	}
}

func TestSeedStarterRulesOnceDoesNotResurrectDeletedRules(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	starter := []ComplianceRule{
		{
			ID:        uuid.New(),
			RuleKey:   "no-telnet-vty",
			Name:      "Disallow Telnet on VTY",
			Severity:  "critical",
			Vendors:   []string{"cisco_ios"},
			MatchType: "must_not_contain",
			Pattern:   `transport input.*telnet`,
			Enabled:   true,
		},
		{
			ID:        uuid.New(),
			RuleKey:   "ssh-v2-only",
			Name:      "Require SSHv2",
			Severity:  "high",
			Vendors:   []string{"cisco_ios"},
			MatchType: "must_contain",
			Pattern:   `ip ssh version 2`,
			Enabled:   true,
		},
	}

	seeded, err := store.SeedStarterRulesOnce(ctx, starter)
	if err != nil {
		t.Fatalf("SeedStarterRulesOnce #1: %v", err)
	}
	if !seeded {
		t.Fatalf("expected initial SeedStarterRulesOnce to return true")
	}

	isSeeded, err := store.IsStarterSeeded(ctx)
	if err != nil || !isSeeded {
		t.Fatalf("expected IsStarterSeeded=true, got %v (err=%v)", isSeeded, err)
	}

	rules, err := store.ListRules(ctx)
	if err != nil || len(rules) != 2 {
		t.Fatalf("expected 2 seeded rules, got %d (err=%v)", len(rules), err)
	}

	// Admin deletes all starter rules.
	for _, r := range rules {
		if err := store.DeleteRule(ctx, r.ID); err != nil {
			t.Fatalf("DeleteRule %s: %v", r.RuleKey, err)
		}
	}

	// Subsequent boot seeding must NOT resurrect deleted rules.
	seededAgain, err := store.SeedStarterRulesOnce(ctx, starter)
	if err != nil {
		t.Fatalf("SeedStarterRulesOnce #2: %v", err)
	}
	if seededAgain {
		t.Fatalf("expected second SeedStarterRulesOnce to return false")
	}

	afterRules, err := store.ListRules(ctx)
	if err != nil {
		t.Fatalf("ListRules after re-seed: %v", err)
	}
	if len(afterRules) != 0 {
		t.Fatalf("expected 0 rules (no resurrection), got %d", len(afterRules))
	}
}
