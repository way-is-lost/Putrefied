package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CountUsers returns the total number of user accounts.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

// CreateUser inserts a new local user account.
func (s *Store) CreateUser(ctx context.Context, u User) (*User, error) {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}

	const q = `
		INSERT INTO users (id, username, password_hash, role, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, username, password_hash, role, is_active, created_at, updated_at`

	var out User
	err := s.pool.QueryRow(ctx, q, u.ID, u.Username, u.PasswordHash, u.Role, u.IsActive).Scan(
		&out.ID,
		&out.Username,
		&out.PasswordHash,
		&out.Role,
		&out.IsActive,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("create user %q: %w", u.Username, ErrConflict)
		}
		return nil, fmt.Errorf("create user %q: %w", u.Username, err)
	}
	return &out, nil
}

// GetUserByUsername retrieves a user by exact username.
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	const q = `
		SELECT id, username, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE username = $1`

	var out User
	err := s.pool.QueryRow(ctx, q, username).Scan(
		&out.ID,
		&out.Username,
		&out.PasswordHash,
		&out.Role,
		&out.IsActive,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	return &out, nil
}

// GetUserByID retrieves a user by UUID.
func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	const q = `
		SELECT id, username, password_hash, role, is_active, created_at, updated_at
		FROM users
		WHERE id = $1`

	var out User
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&out.ID,
		&out.Username,
		&out.PasswordHash,
		&out.Role,
		&out.IsActive,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return &out, nil
}

// ListUsers returns all users ordered by username.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	const q = `
		SELECT id, username, password_hash, role, is_active, created_at, updated_at
		FROM users
		ORDER BY username ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(
			&u.ID,
			&u.Username,
			&u.PasswordHash,
			&u.Role,
			&u.IsActive,
			&u.CreatedAt,
			&u.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

// UpdateUser updates a user's role and active status.
func (s *Store) UpdateUser(ctx context.Context, id uuid.UUID, role string, isActive bool) (*User, error) {
	const q = `
		UPDATE users
		SET role = $2, is_active = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, username, password_hash, role, is_active, created_at, updated_at`

	var out User
	err := s.pool.QueryRow(ctx, q, id, role, isActive).Scan(
		&out.ID,
		&out.Username,
		&out.PasswordHash,
		&out.Role,
		&out.IsActive,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update user %s: %w", id, err)
	}
	return &out, nil
}

// UpdateUserPassword replaces a user's password hash.
func (s *Store) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	const q = `
		UPDATE users
		SET password_hash = $2, updated_at = now()
		WHERE id = $1`

	tag, err := s.pool.Exec(ctx, q, id, passwordHash)
	if err != nil {
		return fmt.Errorf("update user password %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUser deletes a user account by ID.
func (s *Store) DeleteUser(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete user %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountActiveAdmins returns the number of active administrator accounts.
func (s *Store) CountActiveAdmins(ctx context.Context) (int, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = true`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count active admins: %w", err)
	}
	return count, nil
}

// CreateSession inserts a new server-side session record.
func (s *Store) CreateSession(ctx context.Context, sess Session) (*Session, error) {
	if sess.ID == uuid.Nil {
		sess.ID = uuid.New()
	}
	if sess.LastSeenAt.IsZero() {
		sess.LastSeenAt = time.Now().UTC()
	}

	const q = `
		INSERT INTO sessions (id, user_id, token_hash, expires_at, last_seen_at, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, user_id, token_hash, expires_at, last_seen_at, ip_address, user_agent, created_at`

	var out Session
	err := s.pool.QueryRow(
		ctx, q,
		sess.ID,
		sess.UserID,
		sess.TokenHash,
		sess.ExpiresAt,
		sess.LastSeenAt,
		sess.IPAddress,
		sess.UserAgent,
	).Scan(
		&out.ID,
		&out.UserID,
		&out.TokenHash,
		&out.ExpiresAt,
		&out.LastSeenAt,
		&out.IPAddress,
		&out.UserAgent,
		&out.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("create session: %w", ErrConflict)
		}
		return nil, fmt.Errorf("create session: %w", err)
	}
	return &out, nil
}

// GetSessionByTokenHash looks up a session by the SHA-256 hash of its bearer/cookie token.
func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	const q = `
		SELECT id, user_id, token_hash, expires_at, last_seen_at, ip_address, user_agent, created_at
		FROM sessions
		WHERE token_hash = $1`

	var out Session
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(
		&out.ID,
		&out.UserID,
		&out.TokenHash,
		&out.ExpiresAt,
		&out.LastSeenAt,
		&out.IPAddress,
		&out.UserAgent,
		&out.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get session by token hash: %w", err)
	}
	return &out, nil
}

// TouchSession updates the last_seen_at timestamp for an active session.
func (s *Store) TouchSession(ctx context.Context, id uuid.UUID, lastSeenAt time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, id, lastSeenAt)
	if err != nil {
		return fmt.Errorf("touch session %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSessionByTokenHash deletes a single session by its token hash.
func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session by token hash: %w", err)
	}
	return nil
}

// DeleteUserSessions revokes all sessions belonging to a user.
func (s *Store) DeleteUserSessions(ctx context.Context, userID uuid.UUID) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete user sessions %s: %w", userID, err)
	}
	return nil
}

// DeleteExpiredSessions removes all sessions whose expires_at is at or before now.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}
