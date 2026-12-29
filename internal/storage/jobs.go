package storage

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const jobColumns = `
	id, device_id, trigger_type, triggered_by, status, attempt, max_attempts,
	run_after, worker_id, lease_expires_at, changed, snapshot_id,
	error_code, error_message, created_at, started_at, finished_at`

func scanBackupJob(row pgx.Row, withDeviceName bool) (*BackupJob, error) {
	var j BackupJob
	var err error
	if withDeviceName {
		err = row.Scan(
			&j.ID, &j.DeviceID, &j.DeviceName, &j.TriggerType, &j.TriggeredBy, &j.Status,
			&j.Attempt, &j.MaxAttempts, &j.RunAfter, &j.WorkerID, &j.LeaseExpiresAt,
			&j.Changed, &j.SnapshotID, &j.ErrorCode, &j.ErrorMessage,
			&j.CreatedAt, &j.StartedAt, &j.FinishedAt,
		)
	} else {
		err = row.Scan(
			&j.ID, &j.DeviceID, &j.TriggerType, &j.TriggeredBy, &j.Status,
			&j.Attempt, &j.MaxAttempts, &j.RunAfter, &j.WorkerID, &j.LeaseExpiresAt,
			&j.Changed, &j.SnapshotID, &j.ErrorCode, &j.ErrorMessage,
			&j.CreatedAt, &j.StartedAt, &j.FinishedAt,
		)
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// EnqueueManual schedules an immediate manual backup job for a device.
// If a job is already running for that device, it records a skipped_locked audit row and returns ErrDeviceLocked.
func (s *Store) EnqueueManual(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) (*BackupJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin enqueue manual tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM devices WHERE id = $1)`, deviceID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check device existence %s: %w", deviceID, err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	job, locked, err := enqueueManualForDeviceTx(ctx, tx, deviceID, userID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit enqueue manual tx: %w", err)
	}
	if locked {
		return job, ErrDeviceLocked
	}
	return job, nil
}

// EnqueueAllManual schedules immediate manual backups for all enabled devices,
// recording skipped_locked for any device with an active running job.
func (s *Store) EnqueueAllManual(ctx context.Context, userID *uuid.UUID) (queued int, skipped int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("begin enqueue all manual tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	rows, err := tx.Query(ctx, `SELECT id FROM devices WHERE enabled = true ORDER BY name ASC`)
	if err != nil {
		return 0, 0, fmt.Errorf("list enabled devices: %w", err)
	}
	var deviceIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, fmt.Errorf("scan enabled device id: %w", err)
		}
		deviceIDs = append(deviceIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("iterate enabled devices: %w", err)
	}

	for _, id := range deviceIDs {
		_, locked, err := enqueueManualForDeviceTx(ctx, tx, id, userID)
		if err != nil {
			return 0, 0, err
		}
		if locked {
			skipped++
		} else {
			queued++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("commit enqueue all manual tx: %w", err)
	}
	return queued, skipped, nil
}

func enqueueManualForDeviceTx(ctx context.Context, tx pgx.Tx, deviceID uuid.UUID, userID *uuid.UUID) (*BackupJob, bool, error) {
	var running bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM backup_jobs WHERE device_id = $1 AND status = 'running')`,
		deviceID,
	).Scan(&running); err != nil {
		return nil, false, fmt.Errorf("check running job for device %s: %w", deviceID, err)
	}

	if running {
		q := `
			INSERT INTO backup_jobs (
				device_id, trigger_type, triggered_by, status,
				error_code, error_message, finished_at
			)
			VALUES ($1, 'manual', $2, 'skipped_locked', 'device_locked', 'device backup already running', now())
			RETURNING ` + jobColumns
		job, err := scanBackupJob(tx.QueryRow(ctx, q, deviceID, userID), false)
		if err != nil {
			return nil, false, fmt.Errorf("insert skipped_locked job for device %s: %w", deviceID, err)
		}
		return job, true, nil
	}

	// Reuse a waiting job instead of stacking duplicates; this also skips any remaining retry delay.
	reuseQ := `
		UPDATE backup_jobs
		SET run_after = LEAST(run_after, now())
		WHERE id = (
			SELECT id FROM backup_jobs
			WHERE device_id = $1 AND trigger_type = 'manual' AND status = 'queued'
			ORDER BY id ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING ` + jobColumns
	existing, err := scanBackupJob(tx.QueryRow(ctx, reuseQ, deviceID), false)
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fmt.Errorf("reuse queued job for device %s: %w", deviceID, err)
	}

	q := `
		INSERT INTO backup_jobs (device_id, trigger_type, triggered_by, status, run_after)
		VALUES ($1, 'manual', $2, 'queued', now())
		RETURNING ` + jobColumns
	job, err := scanBackupJob(tx.QueryRow(ctx, q, deviceID, userID), false)
	if err != nil {
		return nil, false, fmt.Errorf("insert manual backup job for device %s: %w", deviceID, err)
	}
	return job, false, nil
}

// EnqueueScheduledDue queues scheduled backup jobs for enabled devices due at or before now,
// advancing each device's next_poll_at by its poll interval plus bounded random jitter.
func (s *Store) EnqueueScheduledDue(ctx context.Context, now time.Time, jitterSeconds int) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin enqueue scheduled due tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	type dueDevice struct {
		id           uuid.UUID
		pollInterval int
	}

	rows, err := tx.Query(ctx, `
		SELECT id, poll_interval_seconds
		FROM devices
		WHERE enabled = true AND (next_poll_at IS NULL OR next_poll_at <= $1)
		ORDER BY next_poll_at ASC NULLS FIRST, id ASC
		FOR UPDATE SKIP LOCKED`, now)
	if err != nil {
		return 0, fmt.Errorf("query due devices: %w", err)
	}

	var due []dueDevice
	for rows.Next() {
		var d dueDevice
		if err := rows.Scan(&d.id, &d.pollInterval); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan due device: %w", err)
		}
		due = append(due, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate due devices: %w", err)
	}

	enqueued := 0
	for _, d := range due {
		tag, err := tx.Exec(ctx, `
			INSERT INTO backup_jobs (device_id, trigger_type, status, run_after)
			SELECT $1, 'scheduled', 'queued', $2
			WHERE NOT EXISTS (
				SELECT 1 FROM backup_jobs b
				WHERE b.device_id = $1 AND b.status IN ('queued', 'running')
			)
			ON CONFLICT (device_id) WHERE status = 'queued' AND trigger_type = 'scheduled'
			DO NOTHING`, d.id, now)
		if err != nil {
			return 0, fmt.Errorf("enqueue scheduled job for device %s: %w", d.id, err)
		}
		if tag.RowsAffected() > 0 {
			enqueued++
		}

		jitter := time.Duration(0)
		if jitterSeconds > 0 {
			n, err := randIntN(jitterSeconds + 1)
			if err != nil {
				return 0, fmt.Errorf("generate polling jitter: %w", err)
			}
			jitter = time.Duration(n) * time.Second
		}
		nextPoll := now.Add(time.Duration(d.pollInterval)*time.Second + jitter)

		if _, err := tx.Exec(ctx,
			`UPDATE devices SET next_poll_at = $2, updated_at = now() WHERE id = $1`,
			d.id, nextPoll,
		); err != nil {
			return 0, fmt.Errorf("update next_poll_at for device %s: %w", d.id, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit enqueue scheduled due tx: %w", err)
	}
	return enqueued, nil
}

// ClaimNext atomically claims the highest-priority eligible queued job using SKIP LOCKED.
// Manual triggers take priority over scheduled polls. Returns (nil, nil) when no job can be claimed.
func (s *Store) ClaimNext(ctx context.Context, workerID string, leaseDuration time.Duration) (*BackupJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin claim next tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var jobID int64
	err = tx.QueryRow(ctx, `
		SELECT id
		FROM backup_jobs j
		WHERE j.status = 'queued'
		  AND j.run_after <= now()
		  AND NOT EXISTS (
		      SELECT 1 FROM backup_jobs r
		      WHERE r.device_id = j.device_id AND r.status = 'running'
		  )
		ORDER BY (CASE WHEN j.trigger_type = 'manual' THEN 0 ELSE 1 END), j.run_after ASC, j.id ASC
		FOR UPDATE OF j SKIP LOCKED
		LIMIT 1`,
	).Scan(&jobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("select next backup job: %w", err)
	}

	leaseMS := leaseDuration.Milliseconds()
	if leaseMS < 1 {
		leaseMS = 1
	}

	updateQ := `
		UPDATE backup_jobs
		SET status = 'running',
		    attempt = attempt + 1,
		    worker_id = $2,
		    started_at = COALESCE(started_at, now()),
		    lease_expires_at = now() + ($3::bigint * interval '1 millisecond')
		WHERE id = $1
		RETURNING ` + jobColumns

	job, err := scanBackupJob(tx.QueryRow(ctx, updateQ, jobID, workerID, leaseMS), false)
	if err != nil {
		if isUniqueViolation(err) {
			// Another worker concurrently committed a running job for the same device; back off cleanly.
			return nil, nil
		}
		return nil, fmt.Errorf("claim backup job %d: %w", jobID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		if isUniqueViolation(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("commit claim next tx: %w", err)
	}
	return job, nil
}

// RenewLease extends the lease expiration for an active running job held by workerID.
func (s *Store) RenewLease(ctx context.Context, jobID int64, workerID string, leaseDuration time.Duration) error {
	leaseMS := leaseDuration.Milliseconds()
	if leaseMS < 1 {
		leaseMS = 1
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE backup_jobs
		SET lease_expires_at = now() + ($3::bigint * interval '1 millisecond')
		WHERE id = $1 AND worker_id = $2 AND status = 'running'`,
		jobID, workerID, leaseMS,
	)
	if err != nil {
		return fmt.Errorf("renew lease for job %d: %w", jobID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReapExpiredLeases recovers or fails running jobs whose lease_expires_at is earlier than now.
func (s *Store) ReapExpiredLeases(ctx context.Context, now time.Time, backoff time.Duration) (requeued int, failed int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("begin reap expired leases tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	type expiredJob struct {
		id          int64
		attempt     int
		maxAttempts int
	}

	rows, err := tx.Query(ctx, `
		SELECT id, attempt, max_attempts
		FROM backup_jobs
		WHERE status = 'running' AND lease_expires_at < $1
		FOR UPDATE SKIP LOCKED`, now)
	if err != nil {
		return 0, 0, fmt.Errorf("select expired leases: %w", err)
	}

	var expired []expiredJob
	for rows.Next() {
		var ej expiredJob
		if err := rows.Scan(&ej.id, &ej.attempt, &ej.maxAttempts); err != nil {
			rows.Close()
			return 0, 0, fmt.Errorf("scan expired job: %w", err)
		}
		expired = append(expired, ej)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("iterate expired jobs: %w", err)
	}

	retryAt := now.Add(backoff)
	for _, ej := range expired {
		if ej.attempt < ej.maxAttempts {
			if _, err := tx.Exec(ctx, `
				UPDATE backup_jobs
				SET status = 'queued',
				    run_after = $2,
				    worker_id = '',
				    lease_expires_at = NULL
				WHERE id = $1`, ej.id, retryAt,
			); err != nil {
				return 0, 0, fmt.Errorf("requeue expired job %d: %w", ej.id, err)
			}
			requeued++
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE backup_jobs
				SET status = 'failed',
				    error_code = 'lease_expired',
				    error_message = 'worker lease expired after maximum attempts',
				    worker_id = '',
				    lease_expires_at = NULL,
				    finished_at = $2
				WHERE id = $1`, ej.id, now,
			); err != nil {
				return 0, 0, fmt.Errorf("fail expired job %d: %w", ej.id, err)
			}
			failed++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("commit reap expired leases tx: %w", err)
	}
	return requeued, failed, nil
}

// CompleteUnchanged marks a running job as succeeded with changed=false and updates device last_polled_at.
func (s *Store) CompleteUnchanged(ctx context.Context, jobID int64, deviceID uuid.UUID, polledAt time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin complete unchanged tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE backup_jobs
		SET status = 'succeeded',
		    changed = false,
		    worker_id = '',
		    lease_expires_at = NULL,
		    finished_at = $2
		WHERE id = $1 AND status = 'running'`, jobID, polledAt)
	if err != nil {
		return fmt.Errorf("complete unchanged job %d: %w", jobID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if _, err := tx.Exec(ctx,
		`UPDATE devices SET last_polled_at = $2, updated_at = now() WHERE id = $1`,
		deviceID, polledAt,
	); err != nil {
		return fmt.Errorf("update device last_polled_at %s: %w", deviceID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit complete unchanged tx: %w", err)
	}
	return nil
}

// CompleteWithSnapshot atomically persists a new snapshot and its compliance results,
// updates device status pointers, and marks the backup job succeeded with changed=true.
func (s *Store) CompleteWithSnapshot(ctx context.Context, jobID int64, snap Snapshot, results []ComplianceResult, polledAt time.Time) (*Snapshot, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin complete with snapshot tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if snap.ID == uuid.Nil {
		snap.ID = uuid.New()
	}
	if snap.CompressionCodec == "" {
		snap.CompressionCodec = "zstd"
	}
	if snap.ComplianceStatus == "" {
		snap.ComplianceStatus = "unknown"
	}

	const insertSnapQ = `
		INSERT INTO snapshots (
			id, device_id, sha256_hash, compression_codec, encrypted_payload,
			key_version, raw_size_bytes, line_count, lines_added, lines_removed,
			previous_snapshot_id, compliance_status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING created_at`

	if err := tx.QueryRow(
		ctx, insertSnapQ,
		snap.ID,
		snap.DeviceID,
		snap.SHA256Hash,
		snap.CompressionCodec,
		snap.EncryptedPayload,
		snap.KeyVersion,
		snap.RawSizeBytes,
		snap.LineCount,
		snap.LinesAdded,
		snap.LinesRemoved,
		snap.PreviousSnapshotID,
		snap.ComplianceStatus,
	).Scan(&snap.CreatedAt); err != nil {
		return nil, fmt.Errorf("insert snapshot %s: %w", snap.ID, err)
	}

	if err := insertComplianceResultsTx(ctx, tx, snap.ID, results); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE devices
		SET last_polled_at = $2,
		    last_snapshot_id = $3,
		    compliance_status = $4,
		    updated_at = now()
		WHERE id = $1`,
		snap.DeviceID, polledAt, snap.ID, snap.ComplianceStatus,
	); err != nil {
		return nil, fmt.Errorf("update device snapshot pointers %s: %w", snap.DeviceID, err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE backup_jobs
		SET status = 'succeeded',
		    changed = true,
		    snapshot_id = $2,
		    worker_id = '',
		    lease_expires_at = NULL,
		    finished_at = $3
		WHERE id = $1 AND status = 'running'`,
		jobID, snap.ID, polledAt,
	)
	if err != nil {
		return nil, fmt.Errorf("complete job %d with snapshot: %w", jobID, err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit complete with snapshot tx: %w", err)
	}
	return &snap, nil
}

// FailOrRetry transitions a running job to failed (when authFailed or attempts are exhausted)
// or requeues it with retryDelay for transient errors.
func (s *Store) FailOrRetry(ctx context.Context, jobID int64, errorCode, errorMessage string, authFailed bool, retryDelay time.Duration) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin fail or retry tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var attempt, maxAttempts int
	err = tx.QueryRow(ctx,
		`SELECT attempt, max_attempts FROM backup_jobs WHERE id = $1 AND status = 'running' FOR UPDATE`,
		jobID,
	).Scan(&attempt, &maxAttempts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lock running job %d: %w", jobID, err)
	}

	if authFailed || attempt >= maxAttempts {
		if _, err := tx.Exec(ctx, `
			UPDATE backup_jobs
			SET status = 'failed',
			    error_code = $2,
			    error_message = $3,
			    worker_id = '',
			    lease_expires_at = NULL,
			    finished_at = now()
			WHERE id = $1`,
			jobID, errorCode, errorMessage,
		); err != nil {
			return fmt.Errorf("mark job %d failed: %w", jobID, err)
		}
	} else {
		delayMS := retryDelay.Milliseconds()
		if delayMS < 0 {
			delayMS = 0
		}
		if _, err := tx.Exec(ctx, `
			UPDATE backup_jobs
			SET status = 'queued',
			    run_after = now() + ($4::bigint * interval '1 millisecond'),
			    error_code = $2,
			    error_message = $3,
			    worker_id = '',
			    lease_expires_at = NULL
			WHERE id = $1`,
			jobID, errorCode, errorMessage, delayMS,
		); err != nil {
			return fmt.Errorf("requeue job %d: %w", jobID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit fail or retry tx: %w", err)
	}
	return nil
}

// ListJobs returns filtered, paginated backup jobs ordered newest-first alongside the total match count.
func (s *Store) ListJobs(ctx context.Context, filter JobFilter) ([]BackupJob, int, error) {
	var where []string
	var args []any
	argIdx := 1

	if filter.DeviceID != nil {
		where = append(where, fmt.Sprintf("j.device_id = $%d", argIdx))
		args = append(args, *filter.DeviceID)
		argIdx++
	}
	if filter.Status != "" {
		where = append(where, fmt.Sprintf("j.status = $%d", argIdx))
		args = append(args, filter.Status)
		argIdx++
	}
	if filter.TriggerType != "" {
		where = append(where, fmt.Sprintf("j.trigger_type = $%d", argIdx))
		args = append(args, filter.TriggerType)
		argIdx++
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM backup_jobs j "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count backup jobs: %w", err)
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	listArgs := append(args, limit, offset)
	listQ := fmt.Sprintf(`
		SELECT j.id, j.device_id, COALESCE(d.name, ''), j.trigger_type, j.triggered_by, j.status,
		       j.attempt, j.max_attempts, j.run_after, j.worker_id, j.lease_expires_at,
		       j.changed, j.snapshot_id, j.error_code, j.error_message,
		       j.created_at, j.started_at, j.finished_at
		FROM backup_jobs j
		LEFT JOIN devices d ON d.id = j.device_id
		%s
		ORDER BY j.created_at DESC, j.id DESC
		LIMIT $%d OFFSET $%d`, whereSQL, argIdx, argIdx+1)

	rows, err := s.pool.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list backup jobs: %w", err)
	}
	defer rows.Close()

	var jobs []BackupJob
	for rows.Next() {
		job, err := scanBackupJob(rows, true)
		if err != nil {
			return nil, 0, fmt.Errorf("scan backup job: %w", err)
		}
		jobs = append(jobs, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate backup jobs: %w", err)
	}
	return jobs, total, nil
}

// GetJob retrieves a single backup job by ID.
func (s *Store) GetJob(ctx context.Context, id int64) (*BackupJob, error) {
	const q = `
		SELECT j.id, j.device_id, COALESCE(d.name, ''), j.trigger_type, j.triggered_by, j.status,
		       j.attempt, j.max_attempts, j.run_after, j.worker_id, j.lease_expires_at,
		       j.changed, j.snapshot_id, j.error_code, j.error_message,
		       j.created_at, j.started_at, j.finished_at
		FROM backup_jobs j
		LEFT JOIN devices d ON d.id = j.device_id
		WHERE j.id = $1`

	job, err := scanBackupJob(s.pool.QueryRow(ctx, q, id), true)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get backup job %d: %w", id, err)
	}
	return job, nil
}

// GetDashboardSummary returns fleet device/compliance counts, recent failure/queue stats, and latest jobs.
func (s *Store) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	var out DashboardSummary

	const devQ = `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE enabled = true),
		       COUNT(*) FILTER (WHERE compliance_status = 'compliant'),
		       COUNT(*) FILTER (WHERE compliance_status = 'non_compliant'),
		       COUNT(*) FILTER (WHERE compliance_status = 'unknown')
		FROM devices`
	if err := s.pool.QueryRow(ctx, devQ).Scan(
		&out.TotalDevices,
		&out.EnabledDevices,
		&out.CompliantDevices,
		&out.NonCompliantDevices,
		&out.UnknownDevices,
	); err != nil {
		return nil, fmt.Errorf("query dashboard device counts: %w", err)
	}

	const jobCountQ = `
		SELECT COUNT(*) FILTER (WHERE status = 'failed' AND finished_at >= now() - interval '24 hours'),
		       COUNT(*) FILTER (WHERE status = 'running'),
		       COUNT(*) FILTER (WHERE status = 'queued')
		FROM backup_jobs`
	if err := s.pool.QueryRow(ctx, jobCountQ).Scan(
		&out.FailedJobs24h,
		&out.RunningJobs,
		&out.QueuedJobs,
	); err != nil {
		return nil, fmt.Errorf("query dashboard job counts: %w", err)
	}

	recent, _, err := s.ListJobs(ctx, JobFilter{Limit: 10})
	if err != nil {
		return nil, fmt.Errorf("query dashboard recent jobs: %w", err)
	}
	out.RecentJobs = recent

	return &out, nil
}

func randIntN(max int) (int, error) {
	if max <= 1 {
		return 0, nil
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}
