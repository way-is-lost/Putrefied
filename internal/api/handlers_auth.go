package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

func toUserDTO(u *storage.User) UserDTO {
	return UserDTO{
		ID:        u.ID,
		Username:  u.Username,
		Role:      u.Role,
		IsActive:  u.IsActive,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "username and password are required", nil)
		return
	}

	limitKey, ip := strings.ToLower(username), clientIP(r)
	if wait := s.logins.retryAfter(limitKey, ip); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", "too many failed logins; try again in a few minutes", nil)
		return
	}

	user, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil || !user.IsActive {
		s.logins.fail(limitKey, ip)
		_ = s.store.InsertAuditLog(r.Context(), storage.AuditLog{
			ActorUsername: username,
			Action:        "auth.login_failed",
			ResourceType:  "session",
			Metadata:      map[string]any{"reason": "invalid_credentials_or_inactive"},
			SourceIP:      clientIP(r),
		})
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid username or password", nil)
		return
	}

	ok, err := crypto.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		s.logins.fail(limitKey, ip)
		uid := user.ID
		_ = s.store.InsertAuditLog(r.Context(), storage.AuditLog{
			ActorUserID:   &uid,
			ActorUsername: user.Username,
			Action:        "auth.login_failed",
			ResourceType:  "session",
			Metadata:      map[string]any{"reason": "password_mismatch"},
			SourceIP:      clientIP(r),
		})
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid username or password", nil)
		return
	}

	s.logins.succeed(limitKey, ip)

	rawToken, tokenHash, err := crypto.GenerateSessionToken()
	if err != nil {
		s.logger.Error("generate session token failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create session", nil)
		return
	}

	now := time.Now().UTC()
	expiresAt := now.Add(s.sessionTTL)
	sess, err := s.store.CreateSession(r.Context(), storage.Session{
		ID:         uuid.New(),
		UserID:     user.ID,
		TokenHash:  tokenHash,
		ExpiresAt:  expiresAt,
		LastSeenAt: now,
		IPAddress:  clientIP(r),
		UserAgent:  truncate(r.UserAgent(), 256),
	})
	if err != nil {
		s.logger.Error("store session failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to persist session", nil)
		return
	}

	s.setSessionCookie(w, rawToken, expiresAt)
	uid := user.ID
	_ = s.store.InsertAuditLog(r.Context(), storage.AuditLog{
		ActorUserID:   &uid,
		ActorUsername: user.Username,
		Action:        "auth.login_succeeded",
		ResourceType:  "session",
		ResourceID:    sess.ID.String(),
		Metadata:      map[string]any{"role": user.Role},
		SourceIP:      clientIP(r),
	})

	writeJSON(w, http.StatusOK, toUserDTO(user))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if tokenHash, ok := tokenHashFromContext(r.Context()); ok {
		_ = s.store.DeleteSessionByTokenHash(r.Context(), tokenHash)
	}
	s.audit(r.Context(), r, "auth.logout", "session", "", nil)
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required", nil)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
