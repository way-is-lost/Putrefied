package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrefied/internal/branding"
	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{
		Status:  "ok",
		App:     branding.AppName,
		Version: branding.Version,
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, HealthResponse{
			Status:  "unavailable",
			App:     branding.AppName,
			Version: branding.Version,
		})
		return
	}
	writeJSON(w, http.StatusOK, HealthResponse{
		Status:  "ready",
		App:     branding.AppName,
		Version: branding.Version,
	})
}

func (s *Server) handleDashboardSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.GetDashboardSummary(r.Context())
	if err != nil {
		s.logger.Error("get dashboard summary failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load dashboard summary", nil)
		return
	}
	if summary.RecentJobs == nil {
		summary.RecentJobs = []storage.BackupJob{}
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	q := r.URL.Query()
	filter := storage.JobFilter{
		Status:      strings.TrimSpace(q.Get("status")),
		TriggerType: strings.TrimSpace(q.Get("trigger_type")),
		Limit:       limit,
		Offset:      offset,
	}
	if rawDev := strings.TrimSpace(q.Get("device_id")); rawDev != "" {
		id, err := uuid.Parse(rawDev)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device_id", nil)
			return
		}
		filter.DeviceID = &id
	}

	items, total, err := s.store.ListJobs(r.Context(), filter)
	if err != nil {
		s.logger.Error("list jobs failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list jobs", nil)
		return
	}
	if items == nil {
		items = []storage.BackupJob{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[storage.BackupJob]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid job ID", nil)
		return
	}
	job, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "job not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load job", nil)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func isValidRole(role string) bool {
	switch role {
	case "admin", "operator", "auditor":
		return true
	default:
		return false
	}
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list users", nil)
		return
	}
	items := make([]UserDTO, len(users))
	for i := range users {
		items[i] = toUserDTO(&users[i])
	}
	writeJSON(w, http.StatusOK, ListEnvelope[UserDTO]{
		Items:  items,
		Total:  len(items),
		Limit:  len(items),
		Offset: 0,
	})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if username == "" || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "username and password (min 8 chars) are required", nil)
		return
	}
	if !isValidRole(role) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "role must be admin, operator, or auditor", nil)
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}

	hash, err := crypto.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", nil)
		return
	}

	created, err := s.store.CreateUser(r.Context(), storage.User{
		ID:           uuid.New(),
		Username:     username,
		PasswordHash: hash,
		Role:         role,
		IsActive:     active,
	})
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "username already exists", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create user", nil)
		return
	}

	s.audit(r.Context(), r, "user.created", "user", created.ID.String(), map[string]any{
		"username": created.Username,
		"role":     created.Role,
	})
	writeJSON(w, http.StatusCreated, toUserDTO(created))
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid user ID", nil)
		return
	}
	var req UpdateUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if !isValidRole(role) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "role must be admin, operator, or auditor", nil)
		return
	}

	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load user", nil)
		return
	}

	if target.Role == "admin" && target.IsActive && (role != "admin" || !req.IsActive) {
		admins, err := s.store.CountActiveAdmins(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to verify admin count", nil)
			return
		}
		if admins <= 1 {
			writeError(w, http.StatusConflict, "LAST_ADMIN", "cannot demote or disable the last active administrator", nil)
			return
		}
	}

	updated, err := s.store.UpdateUser(r.Context(), id, role, req.IsActive)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update user", nil)
		return
	}

	if !updated.IsActive {
		_ = s.store.DeleteUserSessions(r.Context(), updated.ID)
	}

	s.audit(r.Context(), r, "user.updated", "user", updated.ID.String(), map[string]any{
		"username":  updated.Username,
		"role":      updated.Role,
		"is_active": updated.IsActive,
	})
	writeJSON(w, http.StatusOK, toUserDTO(updated))
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid user ID", nil)
		return
	}
	if actor, ok := userFromContext(r.Context()); ok && actor.ID == id {
		writeError(w, http.StatusConflict, "SELF_DELETE_FORBIDDEN", "cannot delete your own account", nil)
		return
	}
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load user", nil)
		return
	}
	if target.Role == "admin" && target.IsActive {
		admins, err := s.store.CountActiveAdmins(r.Context())
		if err == nil && admins <= 1 {
			writeError(w, http.StatusConflict, "LAST_ADMIN", "cannot delete the last active administrator", nil)
			return
		}
	}

	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete user", nil)
		return
	}
	s.audit(r.Context(), r, "user.deleted", "user", id.String(), map[string]any{
		"username": target.Username,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid user ID", nil)
		return
	}
	var req ResetPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "password must be at least 8 characters", nil)
		return
	}

	hash, err := crypto.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", nil)
		return
	}
	if err := s.store.UpdateUserPassword(r.Context(), id, hash); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to reset password", nil)
		return
	}
	_ = s.store.DeleteUserSessions(r.Context(), id)

	s.audit(r.Context(), r, "user.password_reset", "user", id.String(), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	q := r.URL.Query()
	filter := storage.AuditFilter{
		ActorUsername: strings.TrimSpace(q.Get("actor_username")),
		Action:        strings.TrimSpace(q.Get("action")),
		ResourceType:  strings.TrimSpace(q.Get("resource_type")),
		ResourceID:    strings.TrimSpace(q.Get("resource_id")),
		Limit:         limit,
		Offset:        offset,
	}
	if rawFrom := strings.TrimSpace(q.Get("from")); rawFrom != "" {
		if t, err := time.Parse(time.RFC3339, rawFrom); err == nil {
			filter.From = &t
		}
	}
	if rawTo := strings.TrimSpace(q.Get("to")); rawTo != "" {
		if t, err := time.Parse(time.RFC3339, rawTo); err == nil {
			filter.To = &t
		}
	}

	items, total, err := s.store.ListAuditLogs(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list audit logs", nil)
		return
	}
	if items == nil {
		items = []storage.AuditLog{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[storage.AuditLog]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}
