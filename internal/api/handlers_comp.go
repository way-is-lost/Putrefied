package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/compliance"
	"putrefied/internal/storage"
	"putrefied/internal/worker"
)

func toComplianceRule(req ComplianceRuleRequest) compliance.Rule {
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	return compliance.Rule{
		RuleKey:             strings.TrimSpace(req.RuleKey),
		Name:                strings.TrimSpace(req.Name),
		Description:         strings.TrimSpace(req.Description),
		Severity:            strings.ToLower(strings.TrimSpace(req.Severity)),
		Vendors:             req.Vendors,
		SectionRegex:        req.SectionRegex,
		RequireSectionMatch: req.RequireSectionMatch,
		MatchType:           strings.ToLower(strings.TrimSpace(req.MatchType)),
		Pattern:             req.Pattern,
		Enabled:             enabled,
	}
}

func (s *Server) handleComplianceSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.GetComplianceSummary(r.Context())
	if err != nil {
		s.logger.Error("get compliance summary failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load compliance summary", nil)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleListViolations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var deviceID *uuid.UUID
	if rawDev := strings.TrimSpace(q.Get("device_id")); rawDev != "" {
		id, err := uuid.Parse(rawDev)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device_id", nil)
			return
		}
		deviceID = &id
	}
	severity := strings.ToLower(strings.TrimSpace(q.Get("severity")))

	items, err := s.store.ListDeviceViolations(r.Context(), deviceID, severity)
	if err != nil {
		s.logger.Error("list device violations failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list compliance violations", nil)
		return
	}
	if items == nil {
		items = []storage.DeviceViolation{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[storage.DeviceViolation]{
		Items:  items,
		Total:  len(items),
		Limit:  len(items),
		Offset: 0,
	})
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.store.ListRules(r.Context())
	if err != nil {
		s.logger.Error("list compliance rules failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list compliance rules", nil)
		return
	}
	if rules == nil {
		rules = []storage.ComplianceRule{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[storage.ComplianceRule]{
		Items:  rules,
		Total:  len(rules),
		Limit:  len(rules),
		Offset: 0,
	})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var req ComplianceRuleRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ruleModel := toComplianceRule(req)
	if _, err := compliance.CompileRule(ruleModel); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	created, err := s.store.CreateRule(r.Context(), storage.ComplianceRule{
		ID:                  uuid.New(),
		RuleKey:             ruleModel.RuleKey,
		Name:                ruleModel.Name,
		Description:         ruleModel.Description,
		Severity:            ruleModel.Severity,
		Vendors:             ruleModel.Vendors,
		SectionRegex:        ruleModel.SectionRegex,
		RequireSectionMatch: ruleModel.RequireSectionMatch,
		MatchType:           ruleModel.MatchType,
		Pattern:             ruleModel.Pattern,
		Enabled:             ruleModel.Enabled,
	})
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			writeError(w, http.StatusConflict, "CONFLICT", "rule_key already exists", nil)
			return
		}
		s.logger.Error("create compliance rule failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create compliance rule", nil)
		return
	}

	s.audit(r.Context(), r, "compliance_rule.created", "compliance_rule", created.ID.String(), map[string]any{
		"rule_key": created.RuleKey,
	})
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid rule ID", nil)
		return
	}
	var req ComplianceRuleRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ruleModel := toComplianceRule(req)
	if _, err := compliance.CompileRule(ruleModel); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	updated, err := s.store.UpdateRule(r.Context(), storage.ComplianceRule{
		ID:                  id,
		RuleKey:             ruleModel.RuleKey,
		Name:                ruleModel.Name,
		Description:         ruleModel.Description,
		Severity:            ruleModel.Severity,
		Vendors:             ruleModel.Vendors,
		SectionRegex:        ruleModel.SectionRegex,
		RequireSectionMatch: ruleModel.RequireSectionMatch,
		MatchType:           ruleModel.MatchType,
		Pattern:             ruleModel.Pattern,
		Enabled:             ruleModel.Enabled,
	})
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "compliance rule not found", nil)
		case errors.Is(err, storage.ErrConflict):
			writeError(w, http.StatusConflict, "CONFLICT", "rule_key already exists", nil)
		default:
			s.logger.Error("update compliance rule failed", "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update compliance rule", nil)
		}
		return
	}

	s.audit(r.Context(), r, "compliance_rule.updated", "compliance_rule", updated.ID.String(), map[string]any{
		"rule_key": updated.RuleKey,
		"enabled":  updated.Enabled,
	})
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid rule ID", nil)
		return
	}
	if err := s.store.DeleteRule(r.Context(), id); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "compliance rule not found", nil)
			return
		}
		s.logger.Error("delete compliance rule failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete compliance rule", nil)
		return
	}

	s.audit(r.Context(), r, "compliance_rule.deleted", "compliance_rule", id.String(), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleTestRule(w http.ResponseWriter, r *http.Request) {
	var req RuleTestRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	ruleModel := toComplianceRule(req.Rule)
	if ruleModel.RuleKey == "" {
		ruleModel.RuleKey = "dry-run-preview"
	}
	if ruleModel.Name == "" {
		ruleModel.Name = "Dry-Run Rule"
	}
	if len(ruleModel.Vendors) == 0 && req.Vendor != "" {
		ruleModel.Vendors = []string{req.Vendor}
	}
	ruleModel.Enabled = true

	if _, err := compliance.CompileRule(ruleModel); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	vendor := strings.TrimSpace(req.Vendor)
	configText := req.ConfigText

	if req.SnapshotID != nil {
		snap, err := s.store.GetSnapshot(r.Context(), *req.SnapshotID)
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
		vendor = dev.Vendor
		configText, err = s.decryptSnapshotText(snap)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt snapshot", nil)
			return
		}
	}

	if !collector.IsValidVendor(vendor) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "valid vendor is required", nil)
		return
	}
	if strings.TrimSpace(configText) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "config_text or snapshot_id is required", nil)
		return
	}
	if len(ruleModel.Vendors) == 0 {
		ruleModel.Vendors = []string{vendor}
	}

	results, err := compliance.Evaluate(vendor, configText, []compliance.Rule{ruleModel})
	if err != nil {
		writeError(w, http.StatusBadRequest, "EVALUATION_ERROR", err.Error(), nil)
		return
	}
	if len(results) == 0 {
		writeJSON(w, http.StatusOK, RuleTestResponse{
			Passed:    true,
			Citations: []storage.ComplianceCitation{},
		})
		return
	}

	cits := make([]storage.ComplianceCitation, len(results[0].Citations))
	for i, c := range results[0].Citations {
		cits[i] = storage.ComplianceCitation{
			Section: c.SectionHeader,
			Line:    c.LineNumber,
			Message: c.Reason,
			Snippet: c.Excerpt,
		}
	}
	writeJSON(w, http.StatusOK, RuleTestResponse{
		Passed:    results[0].Passed,
		Citations: cits,
	})
}

func (s *Server) handleImportRules(w http.ResponseWriter, r *http.Request) {
	var req TOMLImportRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	parsedRules, err := compliance.ParseTOML([]byte(req.TOML))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TOML", err.Error(), nil)
		return
	}

	existing, err := s.store.ListRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load existing rules", nil)
		return
	}
	byKey := make(map[string]storage.ComplianceRule, len(existing))
	for _, er := range existing {
		byKey[er.RuleKey] = er
	}

	var resp TOMLImportResponse
	for _, pr := range parsedRules {
		if ex, ok := byKey[pr.RuleKey]; ok {
			if !req.Overwrite {
				resp.Skipped++
				continue
			}
			_, err := s.store.UpdateRule(r.Context(), storage.ComplianceRule{
				ID:                  ex.ID,
				RuleKey:             pr.RuleKey,
				Name:                pr.Name,
				Description:         pr.Description,
				Severity:            pr.Severity,
				Vendors:             pr.Vendors,
				SectionRegex:        pr.SectionRegex,
				RequireSectionMatch: pr.RequireSectionMatch,
				MatchType:           pr.MatchType,
				Pattern:             pr.Pattern,
				Enabled:             pr.Enabled,
			})
			if err != nil {
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update imported rule", nil)
				return
			}
			resp.Updated++
			continue
		}

		_, err := s.store.CreateRule(r.Context(), storage.ComplianceRule{
			ID:                  uuid.New(),
			RuleKey:             pr.RuleKey,
			Name:                pr.Name,
			Description:         pr.Description,
			Severity:            pr.Severity,
			Vendors:             pr.Vendors,
			SectionRegex:        pr.SectionRegex,
			RequireSectionMatch: pr.RequireSectionMatch,
			MatchType:           pr.MatchType,
			Pattern:             pr.Pattern,
			Enabled:             pr.Enabled,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create imported rule", nil)
			return
		}
		resp.Created++
	}

	s.audit(r.Context(), r, "compliance_rules.imported", "compliance_rule", "toml", map[string]any{
		"created":   resp.Created,
		"updated":   resp.Updated,
		"skipped":   resp.Skipped,
		"overwrite": req.Overwrite,
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleExportRules(w http.ResponseWriter, r *http.Request) {
	dbRules, err := s.store.ListRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list rules", nil)
		return
	}
	rules := make([]compliance.Rule, len(dbRules))
	for i, dr := range dbRules {
		rules[i] = compliance.Rule{
			RuleKey:             dr.RuleKey,
			Name:                dr.Name,
			Description:         dr.Description,
			Severity:            dr.Severity,
			Vendors:             dr.Vendors,
			SectionRegex:        dr.SectionRegex,
			RequireSectionMatch: dr.RequireSectionMatch,
			MatchType:           dr.MatchType,
			Pattern:             dr.Pattern,
			Enabled:             dr.Enabled,
		}
	}
	tomlBytes, err := compliance.ExportTOML(rules)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to serialize TOML", nil)
		return
	}

	w.Header().Set("Content-Type", "application/toml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="putrefied-compliance-rules.toml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(tomlBytes)
}

func (s *Server) handleReevaluateCompliance(w http.ResponseWriter, r *http.Request) {
	dbRules, err := s.store.ListRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load compliance rules", nil)
		return
	}
	snaps, err := s.store.ListLatestSnapshotsForCompliance(r.Context(), false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load latest snapshots", nil)
		return
	}

	ruleIDsByKey := make(map[string]uuid.UUID, len(dbRules))
	for _, dr := range dbRules {
		ruleIDsByKey[dr.RuleKey] = dr.ID
	}

	now := time.Now().UTC()
	var resp ReevaluateResponse
	for i := range snaps {
		snap := &snaps[i]
		dev, err := s.store.GetDevice(r.Context(), snap.DeviceID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device", nil)
			return
		}
		rawText, err := s.decryptSnapshotText(snap)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt snapshot", nil)
			return
		}
		evalResults, overall, err := worker.EvaluateRulesAgainstConfig(dev.Vendor, rawText, dbRules)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to evaluate rules", nil)
			return
		}
		storageResults := worker.ToStorageResults(snap.ID, evalResults, ruleIDsByKey, now)
		if err := s.store.ReplaceComplianceResultsForSnapshot(r.Context(), snap.ID, overall, storageResults); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save compliance results", nil)
			return
		}
		resp.Evaluated++
		if overall == "compliant" {
			resp.Compliant++
		} else {
			resp.NonCompliant++
		}
	}

	s.audit(r.Context(), r, "compliance.reevaluated", "compliance", "fleet", map[string]any{
		"evaluated":     resp.Evaluated,
		"compliant":     resp.Compliant,
		"non_compliant": resp.NonCompliant,
	})
	writeJSON(w, http.StatusOK, resp)
}
