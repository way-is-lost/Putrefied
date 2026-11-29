package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetSnapshot retrieves a snapshot by ID, including its encrypted payload.
func (s *Store) GetSnapshot(ctx context.Context, id uuid.UUID) (*Snapshot, error) {
	const q = `
		SELECT id, device_id, sha256_hash, compression_codec, encrypted_payload,
		       key_version, raw_size_bytes, line_count, lines_added, lines_removed,
		       previous_snapshot_id, compliance_status, created_at
		FROM snapshots
		WHERE id = $1`

	var out Snapshot
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&out.ID,
		&out.DeviceID,
		&out.SHA256Hash,
		&out.CompressionCodec,
		&out.EncryptedPayload,
		&out.KeyVersion,
		&out.RawSizeBytes,
		&out.LineCount,
		&out.LinesAdded,
		&out.LinesRemoved,
		&out.PreviousSnapshotID,
		&out.ComplianceStatus,
		&out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get snapshot %s: %w", id, err)
	}
	return &out, nil
}

// GetLatestSnapshotForDevice retrieves the most recent snapshot for a device, including its encrypted payload.
func (s *Store) GetLatestSnapshotForDevice(ctx context.Context, deviceID uuid.UUID) (*Snapshot, error) {
	const q = `
		SELECT id, device_id, sha256_hash, compression_codec, encrypted_payload,
		       key_version, raw_size_bytes, line_count, lines_added, lines_removed,
		       previous_snapshot_id, compliance_status, created_at
		FROM snapshots
		WHERE device_id = $1
		ORDER BY created_at DESC
		LIMIT 1`

	var out Snapshot
	err := s.pool.QueryRow(ctx, q, deviceID).Scan(
		&out.ID,
		&out.DeviceID,
		&out.SHA256Hash,
		&out.CompressionCodec,
		&out.EncryptedPayload,
		&out.KeyVersion,
		&out.RawSizeBytes,
		&out.LineCount,
		&out.LinesAdded,
		&out.LinesRemoved,
		&out.PreviousSnapshotID,
		&out.ComplianceStatus,
		&out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get latest snapshot for device %s: %w", deviceID, err)
	}
	return &out, nil
}

// ListSnapshotsForDevice returns paginated snapshot metadata for a device (without loading encrypted payloads).
func (s *Store) ListSnapshotsForDevice(ctx context.Context, deviceID uuid.UUID, limit, offset int) ([]Snapshot, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM snapshots WHERE device_id = $1`, deviceID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count snapshots for device %s: %w", deviceID, err)
	}

	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	const q = `
		SELECT id, device_id, sha256_hash, compression_codec,
		       key_version, raw_size_bytes, line_count, lines_added, lines_removed,
		       previous_snapshot_id, compliance_status, created_at
		FROM snapshots
		WHERE device_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := s.pool.Query(ctx, q, deviceID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list snapshots for device %s: %w", deviceID, err)
	}
	defer rows.Close()

	var snaps []Snapshot
	for rows.Next() {
		var snap Snapshot
		if err := rows.Scan(
			&snap.ID,
			&snap.DeviceID,
			&snap.SHA256Hash,
			&snap.CompressionCodec,
			&snap.KeyVersion,
			&snap.RawSizeBytes,
			&snap.LineCount,
			&snap.LinesAdded,
			&snap.LinesRemoved,
			&snap.PreviousSnapshotID,
			&snap.ComplianceStatus,
			&snap.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan snapshot: %w", err)
		}
		snaps = append(snaps, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate snapshots: %w", err)
	}
	return snaps, total, nil
}

// ListLatestSnapshotsForCompliance returns the latest snapshot (with encrypted payload) per device for policy re-evaluation.
func (s *Store) ListLatestSnapshotsForCompliance(ctx context.Context, enabledOnly bool) ([]Snapshot, error) {
	whereClause := ""
	if enabledOnly {
		whereClause = "WHERE d.enabled = true"
	}

	q := fmt.Sprintf(`
		SELECT DISTINCT ON (s.device_id)
		       s.id, s.device_id, s.sha256_hash, s.compression_codec, s.encrypted_payload,
		       s.key_version, s.raw_size_bytes, s.line_count, s.lines_added, s.lines_removed,
		       s.previous_snapshot_id, s.compliance_status, s.created_at
		FROM snapshots s
		JOIN devices d ON d.id = s.device_id
		%s
		ORDER BY s.device_id, s.created_at DESC`, whereClause)

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list latest snapshots for compliance: %w", err)
	}
	defer rows.Close()

	var snaps []Snapshot
	for rows.Next() {
		var snap Snapshot
		if err := rows.Scan(
			&snap.ID,
			&snap.DeviceID,
			&snap.SHA256Hash,
			&snap.CompressionCodec,
			&snap.EncryptedPayload,
			&snap.KeyVersion,
			&snap.RawSizeBytes,
			&snap.LineCount,
			&snap.LinesAdded,
			&snap.LinesRemoved,
			&snap.PreviousSnapshotID,
			&snap.ComplianceStatus,
			&snap.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan latest snapshot: %w", err)
		}
		snaps = append(snaps, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest snapshots: %w", err)
	}
	return snaps, nil
}

// ReplaceComplianceResultsForSnapshot atomically replaces compliance results for a snapshot
// and updates the snapshot (and device, if this is its latest snapshot) compliance status.
func (s *Store) ReplaceComplianceResultsForSnapshot(ctx context.Context, snapshotID uuid.UUID, overallStatus string, results []ComplianceResult) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin replace compliance results tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var deviceID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT device_id FROM snapshots WHERE id = $1 FOR UPDATE`, snapshotID).Scan(&deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lock snapshot %s: %w", snapshotID, err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM compliance_results WHERE snapshot_id = $1`, snapshotID); err != nil {
		return fmt.Errorf("delete old compliance results for snapshot %s: %w", snapshotID, err)
	}

	if err := insertComplianceResultsTx(ctx, tx, snapshotID, results); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE snapshots SET compliance_status = $2 WHERE id = $1`, snapshotID, overallStatus); err != nil {
		return fmt.Errorf("update snapshot compliance status %s: %w", snapshotID, err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE devices SET compliance_status = $2, updated_at = now() WHERE id = $1 AND last_snapshot_id = $3`,
		deviceID, overallStatus, snapshotID,
	); err != nil {
		return fmt.Errorf("update device compliance status %s: %w", deviceID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace compliance results tx: %w", err)
	}
	return nil
}

func insertComplianceResultsTx(ctx context.Context, tx pgx.Tx, snapshotID uuid.UUID, results []ComplianceResult) error {
	const q = `
		INSERT INTO compliance_results (
			id, snapshot_id, rule_id, rule_key, rule_name, severity, passed, details
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	for _, r := range results {
		id := r.ID
		if id == uuid.Nil {
			id = uuid.New()
		}
		details := r.Details
		if details == nil {
			details = []ComplianceCitation{}
		}
		detailsJSON, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("marshal compliance details for %q: %w", r.RuleKey, err)
		}
		if _, err := tx.Exec(ctx, q, id, snapshotID, r.RuleID, r.RuleKey, r.RuleName, r.Severity, r.Passed, detailsJSON); err != nil {
			return fmt.Errorf("insert compliance result %q: %w", r.RuleKey, err)
		}
	}
	return nil
}
