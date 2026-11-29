package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CreateDevice registers a new network device.
func (s *Store) CreateDevice(ctx context.Context, d Device) (*Device, error) {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	if d.Port == 0 {
		d.Port = 22
	}
	if d.PollIntervalSeconds == 0 {
		d.PollIntervalSeconds = 3600
	}
	if d.ComplianceStatus == "" {
		d.ComplianceStatus = "unknown"
	}

	const q = `
		INSERT INTO devices (
			id, name, host, port, vendor, credential_profile_id,
			poll_interval_seconds, enabled, allow_legacy_ssh,
			ssh_host_key_fingerprint, next_poll_at, compliance_status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, name, host, port, vendor, credential_profile_id,
		          poll_interval_seconds, enabled, allow_legacy_ssh,
		          ssh_host_key_fingerprint, next_poll_at, last_polled_at,
		          last_snapshot_id, compliance_status, created_at, updated_at`

	var out Device
	err := s.pool.QueryRow(
		ctx, q,
		d.ID,
		d.Name,
		d.Host,
		d.Port,
		d.Vendor,
		d.CredentialProfileID,
		d.PollIntervalSeconds,
		d.Enabled,
		d.AllowLegacySSH,
		d.SSHHostKeyFingerprint,
		d.NextPollAt,
		d.ComplianceStatus,
	).Scan(
		&out.ID,
		&out.Name,
		&out.Host,
		&out.Port,
		&out.Vendor,
		&out.CredentialProfileID,
		&out.PollIntervalSeconds,
		&out.Enabled,
		&out.AllowLegacySSH,
		&out.SSHHostKeyFingerprint,
		&out.NextPollAt,
		&out.LastPolledAt,
		&out.LastSnapshotID,
		&out.ComplianceStatus,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("create device %q: %w", d.Name, ErrConflict)
		}
		if isForeignKeyViolation(err) {
			return nil, fmt.Errorf("create device %q credential profile: %w", d.Name, ErrNotFound)
		}
		return nil, fmt.Errorf("create device %q: %w", d.Name, err)
	}
	return &out, nil
}

// GetDevice retrieves a single device by ID along with its credential profile name.
func (s *Store) GetDevice(ctx context.Context, id uuid.UUID) (*Device, error) {
	const q = `
		SELECT d.id, d.name, d.host, d.port, d.vendor, d.credential_profile_id,
		       cp.name, d.poll_interval_seconds, d.enabled, d.allow_legacy_ssh,
		       d.ssh_host_key_fingerprint, d.next_poll_at, d.last_polled_at,
		       d.last_snapshot_id, d.compliance_status, d.created_at, d.updated_at
		FROM devices d
		JOIN credential_profiles cp ON cp.id = d.credential_profile_id
		WHERE d.id = $1`

	var out Device
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&out.ID,
		&out.Name,
		&out.Host,
		&out.Port,
		&out.Vendor,
		&out.CredentialProfileID,
		&out.CredentialProfileName,
		&out.PollIntervalSeconds,
		&out.Enabled,
		&out.AllowLegacySSH,
		&out.SSHHostKeyFingerprint,
		&out.NextPollAt,
		&out.LastPolledAt,
		&out.LastSnapshotID,
		&out.ComplianceStatus,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get device %s: %w", id, err)
	}
	return &out, nil
}

// ListDevices returns a filtered, paginated slice of devices and the total matching count.
func (s *Store) ListDevices(ctx context.Context, filter DeviceFilter) ([]Device, int, error) {
	var where []string
	var args []any
	argIdx := 1

	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		where = append(where, fmt.Sprintf(`(d.name ILIKE $%d ESCAPE '\' OR d.host ILIKE $%d ESCAPE '\')`, argIdx, argIdx))
		args = append(args, pattern)
		argIdx++
	}
	if filter.Vendor != "" {
		where = append(where, fmt.Sprintf("d.vendor = $%d", argIdx))
		args = append(args, filter.Vendor)
		argIdx++
	}
	if filter.ComplianceStatus != "" {
		where = append(where, fmt.Sprintf("d.compliance_status = $%d", argIdx))
		args = append(args, filter.ComplianceStatus)
		argIdx++
	}
	if filter.Enabled != nil {
		where = append(where, fmt.Sprintf("d.enabled = $%d", argIdx))
		args = append(args, *filter.Enabled)
		argIdx++
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countQ := "SELECT COUNT(*) FROM devices d " + whereSQL
	if err := s.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count devices: %w", err)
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
		SELECT d.id, d.name, d.host, d.port, d.vendor, d.credential_profile_id,
		       cp.name, d.poll_interval_seconds, d.enabled, d.allow_legacy_ssh,
		       d.ssh_host_key_fingerprint, d.next_poll_at, d.last_polled_at,
		       d.last_snapshot_id, d.compliance_status, d.created_at, d.updated_at
		FROM devices d
		JOIN credential_profiles cp ON cp.id = d.credential_profile_id
		%s
		ORDER BY d.name ASC
		LIMIT $%d OFFSET $%d`, whereSQL, argIdx, argIdx+1)

	rows, err := s.pool.Query(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(
			&d.ID,
			&d.Name,
			&d.Host,
			&d.Port,
			&d.Vendor,
			&d.CredentialProfileID,
			&d.CredentialProfileName,
			&d.PollIntervalSeconds,
			&d.Enabled,
			&d.AllowLegacySSH,
			&d.SSHHostKeyFingerprint,
			&d.NextPollAt,
			&d.LastPolledAt,
			&d.LastSnapshotID,
			&d.ComplianceStatus,
			&d.CreatedAt,
			&d.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, total, nil
}

// UpdateDevice updates mutable configuration fields of an existing device.
func (s *Store) UpdateDevice(ctx context.Context, d Device) (*Device, error) {
	const q = `
		UPDATE devices
		SET name = $2,
		    host = $3,
		    port = $4,
		    vendor = $5,
		    credential_profile_id = $6,
		    poll_interval_seconds = $7,
		    enabled = $8,
		    allow_legacy_ssh = $9,
		    ssh_host_key_fingerprint = $10,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, name, host, port, vendor, credential_profile_id,
		          poll_interval_seconds, enabled, allow_legacy_ssh,
		          ssh_host_key_fingerprint, next_poll_at, last_polled_at,
		          last_snapshot_id, compliance_status, created_at, updated_at`

	var out Device
	err := s.pool.QueryRow(
		ctx, q,
		d.ID,
		d.Name,
		d.Host,
		d.Port,
		d.Vendor,
		d.CredentialProfileID,
		d.PollIntervalSeconds,
		d.Enabled,
		d.AllowLegacySSH,
		d.SSHHostKeyFingerprint,
	).Scan(
		&out.ID,
		&out.Name,
		&out.Host,
		&out.Port,
		&out.Vendor,
		&out.CredentialProfileID,
		&out.PollIntervalSeconds,
		&out.Enabled,
		&out.AllowLegacySSH,
		&out.SSHHostKeyFingerprint,
		&out.NextPollAt,
		&out.LastPolledAt,
		&out.LastSnapshotID,
		&out.ComplianceStatus,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("update device %s: %w", d.ID, ErrConflict)
		}
		if isForeignKeyViolation(err) {
			return nil, fmt.Errorf("update device %s credential profile: %w", d.ID, ErrNotFound)
		}
		return nil, fmt.Errorf("update device %s: %w", d.ID, err)
	}
	return &out, nil
}

// DeleteDevice removes a device by ID.
func (s *Store) DeleteDevice(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete device %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListAllDevices returns all devices ordered by name without pagination.
func (s *Store) ListAllDevices(ctx context.Context) ([]Device, error) {
	const q = `
		SELECT d.id, d.name, d.host, d.port, d.vendor, d.credential_profile_id,
		       cp.name, d.poll_interval_seconds, d.enabled, d.allow_legacy_ssh,
		       d.ssh_host_key_fingerprint, d.next_poll_at, d.last_polled_at,
		       d.last_snapshot_id, d.compliance_status, d.created_at, d.updated_at
		FROM devices d
		JOIN credential_profiles cp ON cp.id = d.credential_profile_id
		ORDER BY d.name ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list all devices: %w", err)
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(
			&d.ID,
			&d.Name,
			&d.Host,
			&d.Port,
			&d.Vendor,
			&d.CredentialProfileID,
			&d.CredentialProfileName,
			&d.PollIntervalSeconds,
			&d.Enabled,
			&d.AllowLegacySSH,
			&d.SSHHostKeyFingerprint,
			&d.NextPollAt,
			&d.LastPolledAt,
			&d.LastSnapshotID,
			&d.ComplianceStatus,
			&d.CreatedAt,
			&d.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate all devices: %w", err)
	}
	return devices, nil
}

// SetDeviceComplianceStatus updates a device's cached compliance_status.
func (s *Store) SetDeviceComplianceStatus(ctx context.Context, deviceID uuid.UUID, status string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE devices SET compliance_status = $2, updated_at = now() WHERE id = $1`,
		deviceID, status,
	)
	if err != nil {
		return fmt.Errorf("set device compliance status %s: %w", deviceID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
