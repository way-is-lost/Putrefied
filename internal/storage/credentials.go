package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CreateCredential inserts a new encrypted credential profile.
func (s *Store) CreateCredential(ctx context.Context, c CredentialProfile) (*CredentialProfile, error) {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}

	const q = `
		INSERT INTO credential_profiles (id, name, username, auth_type, encrypted_secret, encrypted_enable_secret, key_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, name, username, auth_type, encrypted_secret, encrypted_enable_secret, key_version, created_at, updated_at`

	var out CredentialProfile
	err := s.pool.QueryRow(
		ctx, q,
		c.ID,
		c.Name,
		c.Username,
		c.AuthType,
		c.EncryptedSecret,
		c.EncryptedEnableSecret,
		c.KeyVersion,
	).Scan(
		&out.ID,
		&out.Name,
		&out.Username,
		&out.AuthType,
		&out.EncryptedSecret,
		&out.EncryptedEnableSecret,
		&out.KeyVersion,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("create credential %q: %w", c.Name, ErrConflict)
		}
		return nil, fmt.Errorf("create credential %q: %w", c.Name, err)
	}
	return &out, nil
}

// GetCredential retrieves a credential profile by ID along with its referencing device count.
func (s *Store) GetCredential(ctx context.Context, id uuid.UUID) (*CredentialProfile, error) {
	const q = `
		SELECT cp.id, cp.name, cp.username, cp.auth_type, cp.encrypted_secret, cp.encrypted_enable_secret,
		       cp.key_version, COUNT(d.id)::int AS device_count, cp.created_at, cp.updated_at
		FROM credential_profiles cp
		LEFT JOIN devices d ON d.credential_profile_id = cp.id
		WHERE cp.id = $1
		GROUP BY cp.id`

	var out CredentialProfile
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&out.ID,
		&out.Name,
		&out.Username,
		&out.AuthType,
		&out.EncryptedSecret,
		&out.EncryptedEnableSecret,
		&out.KeyVersion,
		&out.DeviceCount,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get credential %s: %w", id, err)
	}
	return &out, nil
}

// GetCredentialByName retrieves a credential profile by exact name.
func (s *Store) GetCredentialByName(ctx context.Context, name string) (*CredentialProfile, error) {
	const q = `
		SELECT cp.id, cp.name, cp.username, cp.auth_type, cp.encrypted_secret, cp.encrypted_enable_secret,
		       cp.key_version, COUNT(d.id)::int AS device_count, cp.created_at, cp.updated_at
		FROM credential_profiles cp
		LEFT JOIN devices d ON d.credential_profile_id = cp.id
		WHERE cp.name = $1
		GROUP BY cp.id`

	var out CredentialProfile
	err := s.pool.QueryRow(ctx, q, name).Scan(
		&out.ID,
		&out.Name,
		&out.Username,
		&out.AuthType,
		&out.EncryptedSecret,
		&out.EncryptedEnableSecret,
		&out.KeyVersion,
		&out.DeviceCount,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get credential by name %q: %w", name, err)
	}
	return &out, nil
}

// ListCredentials returns all credential profiles with their referencing device counts.
func (s *Store) ListCredentials(ctx context.Context) ([]CredentialProfile, error) {
	const q = `
		SELECT cp.id, cp.name, cp.username, cp.auth_type, cp.encrypted_secret, cp.encrypted_enable_secret,
		       cp.key_version, COUNT(d.id)::int AS device_count, cp.created_at, cp.updated_at
		FROM credential_profiles cp
		LEFT JOIN devices d ON d.credential_profile_id = cp.id
		GROUP BY cp.id
		ORDER BY cp.name ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	defer rows.Close()

	var creds []CredentialProfile
	for rows.Next() {
		var c CredentialProfile
		if err := rows.Scan(
			&c.ID,
			&c.Name,
			&c.Username,
			&c.AuthType,
			&c.EncryptedSecret,
			&c.EncryptedEnableSecret,
			&c.KeyVersion,
			&c.DeviceCount,
			&c.CreatedAt,
			&c.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan credential: %w", err)
		}
		creds = append(creds, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate credentials: %w", err)
	}
	return creds, nil
}

// UpdateCredential updates a credential profile's attributes and encrypted secret fields.
func (s *Store) UpdateCredential(ctx context.Context, c CredentialProfile) (*CredentialProfile, error) {
	const q = `
		UPDATE credential_profiles
		SET name = $2,
		    username = $3,
		    auth_type = $4,
		    encrypted_secret = $5,
		    encrypted_enable_secret = $6,
		    key_version = $7,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, name, username, auth_type, encrypted_secret, encrypted_enable_secret, key_version, created_at, updated_at`

	var out CredentialProfile
	err := s.pool.QueryRow(
		ctx, q,
		c.ID,
		c.Name,
		c.Username,
		c.AuthType,
		c.EncryptedSecret,
		c.EncryptedEnableSecret,
		c.KeyVersion,
	).Scan(
		&out.ID,
		&out.Name,
		&out.Username,
		&out.AuthType,
		&out.EncryptedSecret,
		&out.EncryptedEnableSecret,
		&out.KeyVersion,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("update credential %s: %w", c.ID, ErrConflict)
		}
		return nil, fmt.Errorf("update credential %s: %w", c.ID, err)
	}
	return &out, nil
}

// DeleteCredential deletes a credential profile, returning ErrCredentialInUse if referenced by any device.
func (s *Store) DeleteCredential(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM credential_profiles WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return ErrCredentialInUse
		}
		return fmt.Errorf("delete credential %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
