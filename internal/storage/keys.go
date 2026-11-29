package storage

import (
	"context"
	"fmt"
)

// ListEncryptionKeys returns all stored wrapped DEKs ordered by key_version ascending.
func (s *Store) ListEncryptionKeys(ctx context.Context) ([]EncryptionKey, error) {
	const q = `
		SELECT key_version, encrypted_dek, status, created_at
		FROM encryption_keys
		ORDER BY key_version ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list encryption keys: %w", err)
	}
	defer rows.Close()

	var keys []EncryptionKey
	for rows.Next() {
		var k EncryptionKey
		if err := rows.Scan(&k.KeyVersion, &k.EncryptedDEK, &k.Status, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan encryption key: %w", err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate encryption keys: %w", err)
	}
	return keys, nil
}

// InsertEncryptionKey inserts a new encryption key record.
func (s *Store) InsertEncryptionKey(ctx context.Context, key EncryptionKey) error {
	const q = `
		INSERT INTO encryption_keys (key_version, encrypted_dek, status)
		VALUES ($1, $2, $3)`

	if _, err := s.pool.Exec(ctx, q, key.KeyVersion, key.EncryptedDEK, key.Status); err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("insert encryption key v%d: %w", key.KeyVersion, ErrConflict)
		}
		return fmt.Errorf("insert encryption key v%d: %w", key.KeyVersion, err)
	}
	return nil
}

// RotateEncryptionKey atomically demotes the current active key to decrypt_only and inserts the new active key.
func (s *Store) RotateEncryptionKey(ctx context.Context, newKey EncryptionKey) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin key rotation tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `UPDATE encryption_keys SET status = 'decrypt_only' WHERE status = 'active'`); err != nil {
		return fmt.Errorf("demote active encryption key: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO encryption_keys (key_version, encrypted_dek, status) VALUES ($1, $2, 'active')`,
		newKey.KeyVersion,
		newKey.EncryptedDEK,
	); err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("insert rotated encryption key v%d: %w", newKey.KeyVersion, ErrConflict)
		}
		return fmt.Errorf("insert rotated encryption key v%d: %w", newKey.KeyVersion, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit key rotation tx: %w", err)
	}
	return nil
}
