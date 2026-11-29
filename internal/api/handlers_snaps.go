package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrified/internal/collector"
	"putrified/internal/crypto"
	"putrified/internal/diff"
	"putrified/internal/storage"
)

func toSnapshotMetaDTO(s storage.Snapshot) SnapshotMetaDTO {
	return SnapshotMetaDTO{
		ID:                 s.ID,
		DeviceID:           s.DeviceID,
		SHA256Hash:         s.SHA256Hash,
		CompressionCodec:   s.CompressionCodec,
		KeyVersion:         s.KeyVersion,
		RawSizeBytes:       s.RawSizeBytes,
		LineCount:          s.LineCount,
		LinesAdded:         s.LinesAdded,
		LinesRemoved:       s.LinesRemoved,
		PreviousSnapshotID: s.PreviousSnapshotID,
		ComplianceStatus:   s.ComplianceStatus,
		CreatedAt:          s.CreatedAt,
	}
}

func (s *Server) decryptSnapshotText(snap *storage.Snapshot) (string, error) {
	compressed, err := s.keyRing.Decrypt(
		snap.KeyVersion,
		crypto.SnapshotAAD(snap.DeviceID, snap.ID, snap.CompressionCodec, snap.KeyVersion),
		snap.EncryptedPayload,
	)
	if err != nil {
		return "", err
	}
	raw, err := crypto.Decompress(snap.CompressionCodec, compressed, crypto.MaxDecompressedBytes)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Server) handleListDeviceSnapshots(w http.ResponseWriter, r *http.Request) {
	deviceID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	if _, err := s.store.GetDevice(r.Context(), deviceID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device", nil)
		return
	}

	limit, offset := parseLimitOffset(r)
	snaps, total, err := s.store.ListSnapshotsForDevice(r.Context(), deviceID, limit, offset)
	if err != nil {
		s.logger.Error("list device snapshots failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list snapshots", nil)
		return
	}
	items := make([]SnapshotMetaDTO, len(snaps))
	for i, snap := range snaps {
		items[i] = toSnapshotMetaDTO(snap)
	}
	writeJSON(w, http.StatusOK, ListEnvelope[SnapshotMetaDTO]{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

func (s *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid snapshot ID", nil)
		return
	}
	snap, err := s.store.GetSnapshot(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "snapshot not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load snapshot", nil)
		return
	}

	dev, err := s.store.GetDevice(r.Context(), snap.DeviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load snapshot device", nil)
		return
	}

	plain, err := s.decryptSnapshotText(snap)
	if err != nil {
		s.logger.Error("decrypt snapshot failed", "snapshot_id", snap.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt snapshot", nil)
		return
	}

	results, err := s.store.ListComplianceResultsForSnapshot(r.Context(), snap.ID)
	if err != nil {
		s.logger.Error("list compliance results failed", "snapshot_id", snap.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load compliance results", nil)
		return
	}
	if results == nil {
		results = []storage.ComplianceResult{}
	}

	redacted := false
	if u, ok := userFromContext(r.Context()); ok && u.Role == "auditor" {
		plain = collector.RedactSecrets(dev.Vendor, plain)
		redacted = true
	}

	writeJSON(w, http.StatusOK, SnapshotDetailDTO{
		Snapshot:          toSnapshotMetaDTO(*snap),
		DeviceName:        dev.Name,
		Vendor:            dev.Vendor,
		ConfigText:        plain,
		Redacted:          redacted,
		ComplianceResults: results,
	})
}

func (s *Server) handleDiffSnapshots(w http.ResponseWriter, r *http.Request) {
	fromID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("from")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "valid 'from' snapshot ID is required", nil)
		return
	}
	toID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("to")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "valid 'to' snapshot ID is required", nil)
		return
	}

	fromSnap, err := s.store.GetSnapshot(r.Context(), fromID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "source snapshot not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load source snapshot", nil)
		return
	}

	toSnap, err := s.store.GetSnapshot(r.Context(), toID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "target snapshot not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load target snapshot", nil)
		return
	}

	fromDev, err := s.store.GetDevice(r.Context(), fromSnap.DeviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load source device", nil)
		return
	}
	toDev, err := s.store.GetDevice(r.Context(), toSnap.DeviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load target device", nil)
		return
	}

	fromText, err := s.decryptSnapshotText(fromSnap)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt source snapshot", nil)
		return
	}
	toText, err := s.decryptSnapshotText(toSnap)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt target snapshot", nil)
		return
	}

	redacted := false
	if u, ok := userFromContext(r.Context()); ok && u.Role == "auditor" {
		fromText = collector.RedactSecrets(fromDev.Vendor, fromText)
		toText = collector.RedactSecrets(toDev.Vendor, toText)
		redacted = true
	}

	d := diff.Compute(fromSnap.ID.String(), toSnap.ID.String(), fromText, toText)
	writeJSON(w, http.StatusOK, SnapshotDiffResponse{
		FromSnapshot: toSnapshotMetaDTO(*fromSnap),
		ToSnapshot:   toSnapshotMetaDTO(*toSnap),
		FromText:     fromText,
		ToText:       toText,
		Redacted:     redacted,
		LinesAdded:   d.Stats.Added,
		LinesRemoved: d.Stats.Removed,
		UnifiedDiff:  d.Unified,
	})
}

func (s *Server) handleDownloadSnapshot(w http.ResponseWriter, r *http.Request) {
	if u, ok := userFromContext(r.Context()); !ok || u.Role == "auditor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "auditors are not permitted to download raw .cfg files", nil)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid snapshot ID", nil)
		return
	}
	snap, err := s.store.GetSnapshot(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "snapshot not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load snapshot", nil)
		return
	}
	dev, err := s.store.GetDevice(r.Context(), snap.DeviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load snapshot device", nil)
		return
	}

	plain, err := s.decryptSnapshotText(snap)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt snapshot", nil)
		return
	}

	s.audit(r.Context(), r, "snapshot.downloaded", "snapshot", snap.ID.String(), map[string]any{
		"device_id":   dev.ID.String(),
		"device_name": dev.Name,
	})

	safeName := sanitizeFilename(dev.Name)
	filename := fmt.Sprintf("%s-%s.cfg", safeName, snap.CreatedAt.UTC().Format("20060102T150405Z"))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(plain)) //nolint:gosec // Intentional raw plaintext .cfg download served as attachment.
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return "device"
	}
	return out
}
