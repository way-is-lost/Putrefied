package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const starterPoliciesSeededKey = "starter_policies_seeded"

// IsStarterSeeded reports whether starter compliance policies have already been seeded.
func (s *Store) IsStarterSeeded(ctx context.Context) (bool, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM system_state WHERE key = $1`, starterPoliciesSeededKey).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check starter seed state: %w", err)
	}

	var seeded bool
	if err := json.Unmarshal(raw, &seeded); err != nil {
		return false, fmt.Errorf("decode starter seed state: %w", err)
	}
	return seeded, nil
}

// SeedStarterRulesOnce atomically seeds starter compliance rules only if they have never been seeded.
// Returns true if seeding occurred during this call, or false if already seeded.
func (s *Store) SeedStarterRulesOnce(ctx context.Context, rules []ComplianceRule) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin starter rule seed tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx,
		`INSERT INTO system_state (key, value) VALUES ($1, 'false'::jsonb) ON CONFLICT (key) DO NOTHING`,
		starterPoliciesSeededKey,
	); err != nil {
		return false, fmt.Errorf("init starter seed flag: %w", err)
	}

	var raw []byte
	if err := tx.QueryRow(ctx,
		`SELECT value FROM system_state WHERE key = $1 FOR UPDATE`,
		starterPoliciesSeededKey,
	).Scan(&raw); err != nil {
		return false, fmt.Errorf("lock starter seed flag: %w", err)
	}

	var seeded bool
	if err := json.Unmarshal(raw, &seeded); err != nil {
		return false, fmt.Errorf("decode starter seed flag: %w", err)
	}
	if seeded {
		return false, nil
	}

	const insertRuleQ = `
		INSERT INTO compliance_rules (
			id, rule_key, name, description, severity, vendors,
			section_regex, require_section_match, match_type, pattern, enabled
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (rule_key) DO NOTHING`

	for _, r := range rules {
		id := r.ID
		if id == uuid.Nil {
			id = uuid.New()
		}
		vendors := r.Vendors
		if vendors == nil {
			vendors = []string{}
		}
		if _, err := tx.Exec(ctx, insertRuleQ,
			id,
			r.RuleKey,
			r.Name,
			r.Description,
			r.Severity,
			vendors,
			r.SectionRegex,
			r.RequireSectionMatch,
			r.MatchType,
			r.Pattern,
			r.Enabled,
		); err != nil {
			return false, fmt.Errorf("insert starter rule %q: %w", r.RuleKey, err)
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE system_state SET value = 'true'::jsonb, updated_at = now() WHERE key = $1`,
		starterPoliciesSeededKey,
	); err != nil {
		return false, fmt.Errorf("mark starter policies seeded: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit starter rule seed tx: %w", err)
	}
	return true, nil
}

// ListRules returns all compliance rules ordered by rule_key.
func (s *Store) ListRules(ctx context.Context) ([]ComplianceRule, error) {
	const q = `
		SELECT id, rule_key, name, description, severity, vendors,
		       section_regex, require_section_match, match_type, pattern, enabled,
		       created_at, updated_at
		FROM compliance_rules
		ORDER BY rule_key ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list compliance rules: %w", err)
	}
	defer rows.Close()

	var rules []ComplianceRule
	for rows.Next() {
		var r ComplianceRule
		if err := rows.Scan(
			&r.ID,
			&r.RuleKey,
			&r.Name,
			&r.Description,
			&r.Severity,
			&r.Vendors,
			&r.SectionRegex,
			&r.RequireSectionMatch,
			&r.MatchType,
			&r.Pattern,
			&r.Enabled,
			&r.CreatedAt,
			&r.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan compliance rule: %w", err)
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate compliance rules: %w", err)
	}
	return rules, nil
}

// GetRule retrieves a single compliance rule by ID.
func (s *Store) GetRule(ctx context.Context, id uuid.UUID) (*ComplianceRule, error) {
	const q = `
		SELECT id, rule_key, name, description, severity, vendors,
		       section_regex, require_section_match, match_type, pattern, enabled,
		       created_at, updated_at
		FROM compliance_rules
		WHERE id = $1`

	var out ComplianceRule
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&out.ID,
		&out.RuleKey,
		&out.Name,
		&out.Description,
		&out.Severity,
		&out.Vendors,
		&out.SectionRegex,
		&out.RequireSectionMatch,
		&out.MatchType,
		&out.Pattern,
		&out.Enabled,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get compliance rule %s: %w", id, err)
	}
	return &out, nil
}

// CreateRule inserts a new compliance rule.
func (s *Store) CreateRule(ctx context.Context, r ComplianceRule) (*ComplianceRule, error) {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	if r.Vendors == nil {
		r.Vendors = []string{}
	}

	const q = `
		INSERT INTO compliance_rules (
			id, rule_key, name, description, severity, vendors,
			section_regex, require_section_match, match_type, pattern, enabled
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, rule_key, name, description, severity, vendors,
		          section_regex, require_section_match, match_type, pattern, enabled,
		          created_at, updated_at`

	var out ComplianceRule
	err := s.pool.QueryRow(
		ctx, q,
		r.ID,
		r.RuleKey,
		r.Name,
		r.Description,
		r.Severity,
		r.Vendors,
		r.SectionRegex,
		r.RequireSectionMatch,
		r.MatchType,
		r.Pattern,
		r.Enabled,
	).Scan(
		&out.ID,
		&out.RuleKey,
		&out.Name,
		&out.Description,
		&out.Severity,
		&out.Vendors,
		&out.SectionRegex,
		&out.RequireSectionMatch,
		&out.MatchType,
		&out.Pattern,
		&out.Enabled,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("create compliance rule %q: %w", r.RuleKey, ErrConflict)
		}
		return nil, fmt.Errorf("create compliance rule %q: %w", r.RuleKey, err)
	}
	return &out, nil
}

// UpdateRule updates an existing compliance rule.
func (s *Store) UpdateRule(ctx context.Context, r ComplianceRule) (*ComplianceRule, error) {
	if r.Vendors == nil {
		r.Vendors = []string{}
	}

	const q = `
		UPDATE compliance_rules
		SET rule_key = $2,
		    name = $3,
		    description = $4,
		    severity = $5,
		    vendors = $6,
		    section_regex = $7,
		    require_section_match = $8,
		    match_type = $9,
		    pattern = $10,
		    enabled = $11,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, rule_key, name, description, severity, vendors,
		          section_regex, require_section_match, match_type, pattern, enabled,
		          created_at, updated_at`

	var out ComplianceRule
	err := s.pool.QueryRow(
		ctx, q,
		r.ID,
		r.RuleKey,
		r.Name,
		r.Description,
		r.Severity,
		r.Vendors,
		r.SectionRegex,
		r.RequireSectionMatch,
		r.MatchType,
		r.Pattern,
		r.Enabled,
	).Scan(
		&out.ID,
		&out.RuleKey,
		&out.Name,
		&out.Description,
		&out.Severity,
		&out.Vendors,
		&out.SectionRegex,
		&out.RequireSectionMatch,
		&out.MatchType,
		&out.Pattern,
		&out.Enabled,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("update compliance rule %s: %w", r.ID, ErrConflict)
		}
		return nil, fmt.Errorf("update compliance rule %s: %w", r.ID, err)
	}
	return &out, nil
}

// DeleteRule deletes a compliance rule by ID.
func (s *Store) DeleteRule(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM compliance_rules WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete compliance rule %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListComplianceResultsForSnapshot returns all compliance evaluation results recorded for a snapshot.
func (s *Store) ListComplianceResultsForSnapshot(ctx context.Context, snapshotID uuid.UUID) ([]ComplianceResult, error) {
	const q = `
		SELECT id, snapshot_id, rule_id, rule_key, rule_name, severity, passed, details, evaluated_at
		FROM compliance_results
		WHERE snapshot_id = $1
		ORDER BY passed ASC,
		         CASE severity
		             WHEN 'critical' THEN 0
		             WHEN 'high' THEN 1
		             WHEN 'medium' THEN 2
		             WHEN 'low' THEN 3
		             ELSE 4
		         END,
		         rule_key ASC`

	rows, err := s.pool.Query(ctx, q, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list compliance results for snapshot %s: %w", snapshotID, err)
	}
	defer rows.Close()

	var results []ComplianceResult
	for rows.Next() {
		var r ComplianceResult
		var detailsRaw []byte
		if err := rows.Scan(
			&r.ID,
			&r.SnapshotID,
			&r.RuleID,
			&r.RuleKey,
			&r.RuleName,
			&r.Severity,
			&r.Passed,
			&detailsRaw,
			&r.EvaluatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan compliance result: %w", err)
		}
		if len(detailsRaw) > 0 {
			if err := json.Unmarshal(detailsRaw, &r.Details); err != nil {
				return nil, fmt.Errorf("unmarshal compliance result details: %w", err)
			}
		}
		if r.Details == nil {
			r.Details = []ComplianceCitation{}
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate compliance results: %w", err)
	}
	return results, nil
}

// GetComplianceSummary aggregates fleet compliance counts and open violations by severity.
func (s *Store) GetComplianceSummary(ctx context.Context) (*ComplianceSummary, error) {
	summary := &ComplianceSummary{
		OpenViolationsBySeverity: map[string]int{
			"critical": 0,
			"high":     0,
			"medium":   0,
			"low":      0,
			"info":     0,
		},
	}

	const devQ = `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE compliance_status = 'compliant'),
		       COUNT(*) FILTER (WHERE compliance_status = 'non_compliant'),
		       COUNT(*) FILTER (WHERE compliance_status = 'unknown')
		FROM devices`
	if err := s.pool.QueryRow(ctx, devQ).Scan(
		&summary.TotalDevices,
		&summary.CompliantDevices,
		&summary.NonCompliantDevices,
		&summary.UnknownDevices,
	); err != nil {
		return nil, fmt.Errorf("aggregate device compliance summary: %w", err)
	}

	const ruleQ = `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE enabled = true)
		FROM compliance_rules`
	if err := s.pool.QueryRow(ctx, ruleQ).Scan(&summary.TotalRules, &summary.EnabledRules); err != nil {
		return nil, fmt.Errorf("aggregate compliance rule counts: %w", err)
	}

	const sevQ = `
		SELECT cr.severity, COUNT(*)
		FROM devices d
		JOIN compliance_results cr ON cr.snapshot_id = d.last_snapshot_id
		WHERE cr.passed = false
		GROUP BY cr.severity`
	rows, err := s.pool.Query(ctx, sevQ)
	if err != nil {
		return nil, fmt.Errorf("aggregate open violations by severity: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sev string
		var cnt int
		if err := rows.Scan(&sev, &cnt); err != nil {
			return nil, fmt.Errorf("scan severity violation count: %w", err)
		}
		summary.OpenViolationsBySeverity[sev] = cnt
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate severity violation counts: %w", err)
	}

	return summary, nil
}

// ListDeviceViolations returns failing compliance results across each device's latest snapshot.
func (s *Store) ListDeviceViolations(ctx context.Context, deviceID *uuid.UUID, severity string) ([]DeviceViolation, error) {
	where := []string{"cr.passed = false"}
	var args []any
	argIdx := 1

	if deviceID != nil {
		where = append(where, fmt.Sprintf("d.id = $%d", argIdx))
		args = append(args, *deviceID)
		argIdx++
	}
	if severity != "" {
		where = append(where, fmt.Sprintf("cr.severity = $%d", argIdx))
		args = append(args, severity)
	}

	q := fmt.Sprintf(`
		SELECT d.id, d.name, d.vendor, cr.snapshot_id, cr.evaluated_at,
		       cr.id, cr.rule_id, cr.rule_key, cr.rule_name, cr.severity, cr.passed, cr.details
		FROM devices d
		JOIN compliance_results cr ON cr.snapshot_id = d.last_snapshot_id
		WHERE %s
		ORDER BY CASE cr.severity
		             WHEN 'critical' THEN 0
		             WHEN 'high' THEN 1
		             WHEN 'medium' THEN 2
		             WHEN 'low' THEN 3
		             ELSE 4
		         END,
		         d.name ASC,
		         cr.rule_key ASC`, strings.Join(where, " AND "))

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list device violations: %w", err)
	}
	defer rows.Close()

	var violations []DeviceViolation
	for rows.Next() {
		var v DeviceViolation
		var detailsRaw []byte
		if err := rows.Scan(
			&v.DeviceID,
			&v.DeviceName,
			&v.Vendor,
			&v.SnapshotID,
			&v.EvaluatedAt,
			&v.Result.ID,
			&v.Result.RuleID,
			&v.Result.RuleKey,
			&v.Result.RuleName,
			&v.Result.Severity,
			&v.Result.Passed,
			&detailsRaw,
		); err != nil {
			return nil, fmt.Errorf("scan device violation: %w", err)
		}
		v.Result.SnapshotID = v.SnapshotID
		v.Result.EvaluatedAt = v.EvaluatedAt
		if len(detailsRaw) > 0 {
			if err := json.Unmarshal(detailsRaw, &v.Result.Details); err != nil {
				return nil, fmt.Errorf("unmarshal violation details: %w", err)
			}
		}
		if v.Result.Details == nil {
			v.Result.Details = []ComplianceCitation{}
		}
		violations = append(violations, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate device violations: %w", err)
	}
	return violations, nil
}
