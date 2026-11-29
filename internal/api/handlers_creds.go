package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

func toCredentialDTO(c storage.CredentialProfile) CredentialDTO {
	return CredentialDTO{
		ID:              c.ID,
		Name:            c.Name,
		Username:        c.Username,
		AuthType:        c.AuthType,
		HasEnableSecret: len(c.EncryptedEnableSecret) > 0,
		KeyVersion:      c.KeyVersion,
		DeviceCount:     c.DeviceCount,
		CreatedAt:       c.CreatedAt,
		UpdatedAt:       c.UpdatedAt,
	}
}

func (s *Server) handleListCredentials(w http.ResponseWriter, r *http.Request) {
	creds, err := s.store.ListCredentials(r.Context())
	if err != nil {
		s.logger.Error("list credentials failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list credentials", nil)
		return
	}
	items := make([]CredentialDTO, len(creds))
	for i, c := range creds {
		items[i] = toCredentialDTO(c)
	}
	writeJSON(w, http.StatusOK, ListEnvelope[CredentialDTO]{
		Items:  items,
		Total:  len(items),
		Limit:  len(items),
		Offset: 0,
	})
}

func (s *Server) handleGetCredential(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid credential ID", nil)
		return
	}
	cred, err := s.store.GetCredential(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "credential profile not found", nil)
			return
		}
		s.logger.Error("get credential failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to fetch credential", nil)
		return
	}
	writeJSON(w, http.StatusOK, toCredentialDTO(*cred))
}

func (s *Server) handleCreateCredential(w http.ResponseWriter, r *http.Request) {
	var req CredentialRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	username := strings.TrimSpace(req.Username)
	authType := strings.TrimSpace(req.AuthType)
	if name == "" || username == "" || strings.TrimSpace(req.Secret) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "name, username, and secret are required", nil)
		return
	}
	if authType != collector.AuthTypePassword && authType != collector.AuthTypeSSHKey {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "auth_type must be password or ssh_key", nil)
		return
	}

	credID := uuid.New()
	kv := s.keyRing.ActiveVersion()
	usedKV, encSecret, err := s.keyRing.Encrypt(crypto.CredentialAAD(credID, "secret", kv), []byte(req.Secret))
	if err != nil {
		s.logger.Error("encrypt credential secret failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encrypt credential", nil)
		return
	}
	if usedKV != kv {
		kv = usedKV
		_, encSecret, err = s.keyRing.Encrypt(crypto.CredentialAAD(credID, "secret", kv), []byte(req.Secret))
		if err != nil {
			s.logger.Error("re-encrypt credential secret failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encrypt credential", nil)
			return
		}
	}

	var encEnable []byte
	if req.EnableSecret != "" {
		encEnable, err = s.keyRing.EncryptWithVersion(kv, crypto.CredentialAAD(credID, "enable_secret", kv), []byte(req.EnableSecret))
		if err != nil {
			s.logger.Error("encrypt enable secret failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encrypt enable secret", nil)
			return
		}
	}

	created, err := s.store.CreateCredential(r.Context(), storage.CredentialProfile{
		ID:                    credID,
		Name:                  name,
		Username:              username,
		AuthType:              authType,
		EncryptedSecret:       encSecret,
		EncryptedEnableSecret: encEnable,
		KeyVersion:            kv,
	})
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "credential profile name already exists", nil)
			return
		}
		s.logger.Error("create credential failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create credential", nil)
		return
	}

	s.audit(r.Context(), r, "credential.created", "credential", created.ID.String(), map[string]any{
		"name":      created.Name,
		"auth_type": created.AuthType,
	})
	writeJSON(w, http.StatusCreated, toCredentialDTO(*created))
}

func (s *Server) handleUpdateCredential(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid credential ID", nil)
		return
	}
	existing, err := s.store.GetCredential(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "credential profile not found", nil)
			return
		}
		s.logger.Error("get credential for update failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load credential", nil)
		return
	}

	var req CredentialRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	name := strings.TrimSpace(req.Name)
	username := strings.TrimSpace(req.Username)
	authType := strings.TrimSpace(req.AuthType)
	if name == "" || username == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "name and username are required", nil)
		return
	}
	if authType != collector.AuthTypePassword && authType != collector.AuthTypeSSHKey {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "auth_type must be password or ssh_key", nil)
		return
	}

	plainSecret := req.Secret
	if strings.TrimSpace(plainSecret) == "" {
		dec, err := s.keyRing.Decrypt(existing.KeyVersion, crypto.CredentialAAD(existing.ID, "secret", existing.KeyVersion), existing.EncryptedSecret)
		if err != nil {
			s.logger.Error("decrypt existing credential secret failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update credential", nil)
			return
		}
		plainSecret = string(dec)
		zeroBytes(dec)
	}

	var plainEnable string
	switch {
	case req.ClearEnableSecret:
		plainEnable = ""
	case req.EnableSecret != "":
		plainEnable = req.EnableSecret
	case len(existing.EncryptedEnableSecret) > 0:
		dec, err := s.keyRing.Decrypt(existing.KeyVersion, crypto.CredentialAAD(existing.ID, "enable_secret", existing.KeyVersion), existing.EncryptedEnableSecret)
		if err != nil {
			s.logger.Error("decrypt existing enable secret failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update credential", nil)
			return
		}
		plainEnable = string(dec)
		zeroBytes(dec)
	}

	kv := s.keyRing.ActiveVersion()
	encSecret, err := s.keyRing.EncryptWithVersion(kv, crypto.CredentialAAD(existing.ID, "secret", kv), []byte(plainSecret))
	if err != nil {
		s.logger.Error("encrypt updated secret failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encrypt credential", nil)
		return
	}

	var encEnable []byte
	if plainEnable != "" {
		encEnable, err = s.keyRing.EncryptWithVersion(kv, crypto.CredentialAAD(existing.ID, "enable_secret", kv), []byte(plainEnable))
		if err != nil {
			s.logger.Error("encrypt updated enable secret failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to encrypt enable secret", nil)
			return
		}
	}

	updated, err := s.store.UpdateCredential(r.Context(), storage.CredentialProfile{
		ID:                    existing.ID,
		Name:                  name,
		Username:              username,
		AuthType:              authType,
		EncryptedSecret:       encSecret,
		EncryptedEnableSecret: encEnable,
		KeyVersion:            kv,
	})
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "credential profile name already exists", nil)
			return
		}
		s.logger.Error("update credential failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update credential", nil)
		return
	}
	updated.DeviceCount = existing.DeviceCount

	s.audit(r.Context(), r, "credential.updated", "credential", updated.ID.String(), map[string]any{
		"name":            updated.Name,
		"secret_replaced": strings.TrimSpace(req.Secret) != "",
	})
	writeJSON(w, http.StatusOK, toCredentialDTO(*updated))
}

func (s *Server) handleDeleteCredential(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid credential ID", nil)
		return
	}
	if err := s.store.DeleteCredential(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, storage.ErrCredentialInUse):
			writeError(w, http.StatusConflict, "CREDENTIAL_IN_USE", "cannot delete credential profile while referenced by devices", nil)
		case errors.Is(err, storage.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "credential profile not found", nil)
		default:
			s.logger.Error("delete credential failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete credential", nil)
		}
		return
	}

	s.audit(r.Context(), r, "credential.deleted", "credential", id.String(), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
