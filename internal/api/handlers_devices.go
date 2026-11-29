package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrified/internal/collector"
	"putrified/internal/crypto"
	"putrified/internal/storage"
)

const maxImportRows = 2000

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	q := r.URL.Query()
	filter := storage.DeviceFilter{
		Search:           strings.TrimSpace(q.Get("search")),
		Vendor:           strings.TrimSpace(q.Get("vendor")),
		ComplianceStatus: strings.TrimSpace(q.Get("compliance_status")),
		Limit:            limit,
		Offset:           offset,
	}
	if rawEnabled := strings.TrimSpace(q.Get("enabled")); rawEnabled != "" {
		if b, err := strconv.ParseBool(rawEnabled); err == nil {
			filter.Enabled = &b
		}
	}

	items, total, err := s.store.ListDevices(r.Context(), filter)
	if err != nil {
		s.logger.Error("list devices failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list devices", nil)
		return
	}
	if items == nil {
		items = []storage.Device{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[storage.Device]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (s *Server) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	dev, err := s.store.GetDevice(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
			return
		}
		s.logger.Error("get device failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device", nil)
		return
	}
	writeJSON(w, http.StatusOK, dev)
}

func validateDeviceRequest(req DeviceRequest) (storage.Device, error) {
	name := strings.TrimSpace(req.Name)
	host := strings.TrimSpace(req.Host)
	vendor := strings.TrimSpace(req.Vendor)
	if name == "" || host == "" {
		return storage.Device{}, errors.New("name and host are required")
	}
	if !collector.IsValidVendor(vendor) {
		return storage.Device{}, fmt.Errorf("unsupported vendor %q", vendor)
	}
	port := req.Port
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return storage.Device{}, errors.New("port must be between 1 and 65535")
	}
	if req.CredentialProfileID == uuid.Nil {
		return storage.Device{}, errors.New("credential_profile_id is required")
	}
	interval := req.PollIntervalSeconds
	if interval == 0 {
		interval = 3600
	}
	if interval < 60 {
		return storage.Device{}, errors.New("poll_interval_seconds must be >= 60")
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	return storage.Device{
		Name:                name,
		Host:                host,
		Port:                port,
		Vendor:              vendor,
		CredentialProfileID: req.CredentialProfileID,
		PollIntervalSeconds: interval,
		Enabled:             enabled,
		AllowLegacySSH:      req.AllowLegacySSH,
	}, nil
}

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var req DeviceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	devModel, err := validateDeviceRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	devModel.ID = uuid.New()

	created, err := s.store.CreateDevice(r.Context(), devModel)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrConflict):
			writeError(w, http.StatusConflict, "CONFLICT", "device name or (host, port) already exists", nil)
		case errors.Is(err, storage.ErrNotFound):
			writeError(w, http.StatusBadRequest, "INVALID_CREDENTIAL", "referenced credential_profile_id does not exist", nil)
		default:
			s.logger.Error("create device failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create device", nil)
		}
		return
	}

	if full, err := s.store.GetDevice(r.Context(), created.ID); err == nil {
		created = full
	}

	s.audit(r.Context(), r, "device.created", "device", created.ID.String(), map[string]any{
		"name":   created.Name,
		"host":   created.Host,
		"port":   created.Port,
		"vendor": created.Vendor,
	})
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	var req DeviceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	devModel, err := validateDeviceRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	devModel.ID = id

	updated, err := s.store.UpdateDevice(r.Context(), devModel)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device or credential profile not found", nil)
		case errors.Is(err, storage.ErrConflict):
			writeError(w, http.StatusConflict, "CONFLICT", "device name or (host, port) already exists", nil)
		default:
			s.logger.Error("update device failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update device", nil)
		}
		return
	}
	if full, err := s.store.GetDevice(r.Context(), updated.ID); err == nil {
		updated = full
	}

	s.audit(r.Context(), r, "device.updated", "device", updated.ID.String(), map[string]any{
		"name":   updated.Name,
		"host":   updated.Host,
		"port":   updated.Port,
		"vendor": updated.Vendor,
	})
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	if err := s.store.DeleteDevice(r.Context(), id); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
			return
		}
		s.logger.Error("delete device failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete device", nil)
		return
	}
	s.audit(r.Context(), r, "device.deleted", "device", id.String(), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

type bulkImportRow struct {
	Name                  string `json:"name"`
	Host                  string `json:"host"`
	Port                  int    `json:"port"`
	Vendor                string `json:"vendor"`
	CredentialProfile     string `json:"credential_profile"`
	CredentialProfileID   string `json:"credential_profile_id"`
	CredentialProfileName string `json:"credential_profile_name"`
	PollIntervalSeconds   int    `json:"poll_interval_seconds"`
	Enabled               *bool  `json:"enabled"`
	AllowLegacySSH        bool   `json:"allow_legacy_ssh"`
}

func (s *Server) handleImportDevices(w http.ResponseWriter, r *http.Request) {
	dryRun := strings.EqualFold(r.URL.Query().Get("dry_run"), "true")

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "import payload exceeds 2 MiB limit", nil)
			return
		}
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "failed to read import body", nil)
		return
	}

	rows, err := parseImportRows(r.Header.Get("Content-Type"), rawBody)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_IMPORT", err.Error(), nil)
		return
	}
	if len(rows) > maxImportRows {
		writeError(w, http.StatusBadRequest, "TOO_MANY_ROWS", fmt.Sprintf("import exceeds %d row maximum", maxImportRows), nil)
		return
	}

	creds, err := s.store.ListCredentials(r.Context())
	if err != nil {
		s.logger.Error("list credentials for import failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load credential profiles", nil)
		return
	}
	credByID := make(map[uuid.UUID]storage.CredentialProfile, len(creds))
	credByName := make(map[string]storage.CredentialProfile, len(creds))
	for _, c := range creds {
		credByID[c.ID] = c
		credByName[strings.ToLower(c.Name)] = c
	}

	resp := BulkImportResponse{
		DryRun:  dryRun,
		Total:   len(rows),
		Results: make([]ImportRowResult, 0, len(rows)),
	}

	for i, row := range rows {
		rowNum := i + 1
		credRef := firstNonEmpty(row.CredentialProfileID, row.CredentialProfileName, row.CredentialProfile)
		var credID uuid.UUID
		if parsedID, err := uuid.Parse(strings.TrimSpace(credRef)); err == nil {
			if _, ok := credByID[parsedID]; ok {
				credID = parsedID
			}
		} else if credRef != "" {
			if c, ok := credByName[strings.ToLower(strings.TrimSpace(credRef))]; ok {
				credID = c.ID
			}
		}

		if credID == uuid.Nil {
			resp.Failed++
			resp.Results = append(resp.Results, ImportRowResult{
				Row:    rowNum,
				Name:   row.Name,
				Host:   row.Host,
				Status: "error",
				Error:  fmt.Sprintf("unknown credential profile %q", credRef),
			})
			continue
		}

		devModel, err := validateDeviceRequest(DeviceRequest{
			Name:                row.Name,
			Host:                row.Host,
			Port:                row.Port,
			Vendor:              row.Vendor,
			CredentialProfileID: credID,
			PollIntervalSeconds: row.PollIntervalSeconds,
			Enabled:             row.Enabled,
			AllowLegacySSH:      row.AllowLegacySSH,
		})
		if err != nil {
			resp.Failed++
			resp.Results = append(resp.Results, ImportRowResult{
				Row:    rowNum,
				Name:   row.Name,
				Host:   row.Host,
				Status: "error",
				Error:  err.Error(),
			})
			continue
		}

		if dryRun {
			resp.Valid++
			resp.Results = append(resp.Results, ImportRowResult{
				Row:    rowNum,
				Name:   devModel.Name,
				Host:   devModel.Host,
				Status: "valid",
			})
			continue
		}

		devModel.ID = uuid.New()
		if _, err := s.store.CreateDevice(r.Context(), devModel); err != nil {
			msg := err.Error()
			if errors.Is(err, storage.ErrConflict) {
				msg = "duplicate device name or (host, port)"
			}
			resp.Failed++
			resp.Results = append(resp.Results, ImportRowResult{
				Row:    rowNum,
				Name:   devModel.Name,
				Host:   devModel.Host,
				Status: "error",
				Error:  msg,
			})
			continue
		}

		resp.Created++
		resp.Results = append(resp.Results, ImportRowResult{
			Row:    rowNum,
			Name:   devModel.Name,
			Host:   devModel.Host,
			Status: "created",
		})
	}

	s.audit(r.Context(), r, "device.bulk_imported", "device", "", map[string]any{
		"dry_run": dryRun,
		"total":   resp.Total,
		"created": resp.Created,
		"valid":   resp.Valid,
		"failed":  resp.Failed,
	})
	writeJSON(w, http.StatusOK, resp)
}

func parseImportRows(contentType string, raw []byte) ([]bulkImportRow, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("empty import payload")
	}

	isJSON := strings.Contains(strings.ToLower(contentType), "application/json") ||
		trimmed[0] == '[' || trimmed[0] == '{'

	if isJSON {
		if trimmed[0] == '[' {
			var rows []bulkImportRow
			if err := json.Unmarshal(trimmed, &rows); err != nil {
				return nil, fmt.Errorf("invalid JSON array: %w", err)
			}
			return rows, nil
		}
		var wrapper struct {
			Devices []bulkImportRow `json:"devices"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, fmt.Errorf("invalid JSON import object: %w", err)
		}
		if len(wrapper.Devices) == 0 {
			return nil, errors.New("JSON import object must contain a non-empty devices array")
		}
		return wrapper.Devices, nil
	}

	reader := csv.NewReader(bytes.NewReader(trimmed))
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("invalid CSV: %w", err)
	}
	if len(records) < 2 {
		return nil, errors.New("CSV must include a header row and at least one device row")
	}

	headers := make(map[string]int, len(records[0]))
	for idx, h := range records[0] {
		headers[strings.ToLower(strings.TrimSpace(h))] = idx
	}

	getCol := func(rec []string, keys ...string) string {
		for _, k := range keys {
			if idx, ok := headers[k]; ok && idx < len(rec) {
				return strings.TrimSpace(rec[idx])
			}
		}
		return ""
	}

	out := make([]bulkImportRow, 0, len(records)-1)
	for _, rec := range records[1:] {
		row := bulkImportRow{
			Name:                  getCol(rec, "name"),
			Host:                  getCol(rec, "host"),
			Vendor:                getCol(rec, "vendor"),
			CredentialProfile:     getCol(rec, "credential_profile"),
			CredentialProfileID:   getCol(rec, "credential_profile_id"),
			CredentialProfileName: getCol(rec, "credential_profile_name"),
		}
		if rawPort := getCol(rec, "port"); rawPort != "" {
			p, err := strconv.Atoi(rawPort)
			if err != nil {
				p = -1
			}
			row.Port = p
		}
		if rawInt := getCol(rec, "poll_interval_seconds"); rawInt != "" {
			v, err := strconv.Atoi(rawInt)
			if err != nil {
				v = -1
			}
			row.PollIntervalSeconds = v
		}
		if rawEnabled := getCol(rec, "enabled"); rawEnabled != "" {
			if b, err := strconv.ParseBool(rawEnabled); err == nil {
				row.Enabled = &b
			}
		}
		if rawLegacy := getCol(rec, "allow_legacy_ssh"); rawLegacy != "" {
			if b, err := strconv.ParseBool(rawLegacy); err == nil {
				row.AllowLegacySSH = b
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (s *Server) handleTestSSH(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	dev, err := s.store.GetDevice(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device", nil)
		return
	}

	cred, err := s.store.GetCredential(r.Context(), dev.CredentialProfileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device credential", nil)
		return
	}

	secretBytes, err := s.keyRing.Decrypt(cred.KeyVersion, crypto.CredentialAAD(cred.ID, "secret", cred.KeyVersion), cred.EncryptedSecret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt device credential", nil)
		return
	}
	defer zeroBytes(secretBytes)

	var enableSecret string
	if len(cred.EncryptedEnableSecret) > 0 {
		enableBytes, err := s.keyRing.Decrypt(cred.KeyVersion, crypto.CredentialAAD(cred.ID, "enable_secret", cred.KeyVersion), cred.EncryptedEnableSecret)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt enable secret", nil)
			return
		}
		enableSecret = string(enableBytes)
		zeroBytes(enableBytes)
	}

	start := time.Now()
	sshCtx, cancel := context.WithTimeout(r.Context(), s.sshTimeout)
	defer cancel()

	err = s.driver.TestConnection(sshCtx, collector.Target{
		Host:           dev.Host,
		Port:           dev.Port,
		Vendor:         dev.Vendor,
		Username:       cred.Username,
		AuthType:       cred.AuthType,
		Secret:         string(secretBytes),
		EnableSecret:   enableSecret,
		AllowLegacySSH: dev.AllowLegacySSH,
		Timeout:        s.sshTimeout,
	})
	durMs := time.Since(start).Milliseconds()

	if err != nil {
		code := "connection_error"
		if collector.IsAuthError(err) {
			code = "auth_failed"
		} else if errors.Is(err, collector.ErrTimeout) {
			code = "timeout"
		}
		s.audit(r.Context(), r, "device.test_ssh", "device", dev.ID.String(), map[string]any{
			"success":    false,
			"error_code": code,
		})
		writeJSON(w, http.StatusOK, TestSSHResponse{
			Success:    false,
			DurationMs: durMs,
			ErrorCode:  code,
			Message:    err.Error(),
		})
		return
	}

	s.audit(r.Context(), r, "device.test_ssh", "device", dev.ID.String(), map[string]any{
		"success":     true,
		"duration_ms": durMs,
	})
	writeJSON(w, http.StatusOK, TestSSHResponse{
		Success:    true,
		DurationMs: durMs,
		Message:    "SSH connection and privilege check succeeded",
	})
}

func (s *Server) handleTriggerBackup(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	u, _ := userFromContext(r.Context())
	var uid *uuid.UUID
	if u != nil {
		copyID := u.ID
		uid = &copyID
	}

	job, err := s.store.EnqueueManual(r.Context(), id, uid)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
		case errors.Is(err, storage.ErrDeviceLocked):
			s.audit(r.Context(), r, "device.backup_skipped_locked", "device", id.String(), nil)
			writeError(w, http.StatusConflict, "DEVICE_LOCKED", "a backup job is already running for this device", job)
		default:
			s.logger.Error("enqueue manual backup failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to enqueue backup", nil)
		}
		return
	}

	s.audit(r.Context(), r, "device.backup_triggered", "device", id.String(), map[string]any{
		"job_id": job.ID,
	})
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleBackupAll(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var uid *uuid.UUID
	if u != nil {
		copyID := u.ID
		uid = &copyID
	}

	queued, skipped, err := s.store.EnqueueAllManual(r.Context(), uid)
	if err != nil {
		s.logger.Error("enqueue all backups failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to enqueue backups", nil)
		return
	}

	s.audit(r.Context(), r, "device.backup_all_triggered", "device", "all", map[string]any{
		"queued":  queued,
		"skipped": skipped,
	})
	writeJSON(w, http.StatusAccepted, BackupAllResponse{
		Queued:  queued,
		Skipped: skipped,
	})
}
