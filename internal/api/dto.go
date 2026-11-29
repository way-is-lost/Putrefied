package api

import (
	"time"

	"github.com/google/uuid"

	"putrefied/internal/storage"
)

// APIError represents a structured JSON error payload.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// ErrorEnvelope wraps all API error responses.
type ErrorEnvelope struct {
	Error APIError `json:"error"`
}

// ListEnvelope wraps paginated list responses.
type ListEnvelope[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// HealthResponse represents /healthz or /readyz status.
type HealthResponse struct {
	Status  string `json:"status"`
	App     string `json:"app,omitempty"`
	Version string `json:"version,omitempty"`
}

// LoginRequest is the payload for POST /api/v1/auth/login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// UserDTO represents a user account returned by auth and admin endpoints.
type UserDTO struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateUserRequest creates a local user account.
type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
	IsActive *bool  `json:"is_active,omitempty"`
}

// UpdateUserRequest updates a user's role or active status.
type UpdateUserRequest struct {
	Role     string `json:"role"`
	IsActive bool   `json:"is_active"`
}

// ResetPasswordRequest updates a user's password via admin action.
type ResetPasswordRequest struct {
	Password string `json:"password"`
}

// CredentialDTO represents a credential profile without exposing secret material.
type CredentialDTO struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Username        string    `json:"username"`
	AuthType        string    `json:"auth_type"`
	HasEnableSecret bool      `json:"has_enable_secret"`
	KeyVersion      int       `json:"key_version"`
	DeviceCount     int       `json:"device_count"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// CredentialRequest creates or updates a credential profile.
type CredentialRequest struct {
	Name              string `json:"name"`
	Username          string `json:"username"`
	AuthType          string `json:"auth_type"`
	Secret            string `json:"secret,omitempty"`
	EnableSecret      string `json:"enable_secret,omitempty"`
	ClearEnableSecret bool   `json:"clear_enable_secret,omitempty"`
}

// DeviceRequest creates or updates a network device.
type DeviceRequest struct {
	Name                string    `json:"name"`
	Host                string    `json:"host"`
	Port                int       `json:"port"`
	Vendor              string    `json:"vendor"`
	CredentialProfileID uuid.UUID `json:"credential_profile_id"`
	PollIntervalSeconds int       `json:"poll_interval_seconds"`
	Enabled             *bool     `json:"enabled,omitempty"`
	AllowLegacySSH      bool      `json:"allow_legacy_ssh"`
}

// ImportRowResult reports per-row bulk import status.
type ImportRowResult struct {
	Row    int    `json:"row"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	Status string `json:"status"` // "created" | "valid" | "error"
	Error  string `json:"error,omitempty"`
}

// BulkImportResponse summarizes CSV/JSON device bulk import results.
type BulkImportResponse struct {
	DryRun  bool              `json:"dry_run"`
	Total   int               `json:"total"`
	Created int               `json:"created"`
	Valid   int               `json:"valid"`
	Failed  int               `json:"failed"`
	Results []ImportRowResult `json:"results"`
}

// TestSSHResponse reports the result of a bounded synchronous SSH check.
type TestSSHResponse struct {
	Success    bool   `json:"success"`
	DurationMs int64  `json:"duration_ms"`
	ErrorCode  string `json:"error_code,omitempty"`
	Message    string `json:"message"`
}

// BackupAllResponse reports the counts of enqueued vs locked-skipped devices.
type BackupAllResponse struct {
	Queued  int `json:"queued"`
	Skipped int `json:"skipped"`
}

// SnapshotMetaDTO represents snapshot metadata in list responses.
type SnapshotMetaDTO struct {
	ID                 uuid.UUID  `json:"id"`
	DeviceID           uuid.UUID  `json:"device_id"`
	SHA256Hash         string     `json:"sha256_hash"`
	CompressionCodec   string     `json:"compression_codec"`
	KeyVersion         int        `json:"key_version"`
	RawSizeBytes       int        `json:"raw_size_bytes"`
	LineCount          int        `json:"line_count"`
	LinesAdded         int        `json:"lines_added"`
	LinesRemoved       int        `json:"lines_removed"`
	PreviousSnapshotID *uuid.UUID `json:"previous_snapshot_id,omitempty"`
	ComplianceStatus   string     `json:"compliance_status"`
	CreatedAt          time.Time  `json:"created_at"`
}

// SnapshotDetailDTO represents a single snapshot with decrypted (or redacted for auditors) config text.
type SnapshotDetailDTO struct {
	Snapshot          SnapshotMetaDTO            `json:"snapshot"`
	DeviceName        string                     `json:"device_name"`
	Vendor            string                     `json:"vendor"`
	ConfigText        string                     `json:"config_text"`
	Redacted          bool                       `json:"redacted"`
	ComplianceResults []storage.ComplianceResult `json:"compliance_results"`
}

// SnapshotDiffResponse compares two snapshots with line stats and unified diff.
type SnapshotDiffResponse struct {
	FromSnapshot SnapshotMetaDTO `json:"from_snapshot"`
	ToSnapshot   SnapshotMetaDTO `json:"to_snapshot"`
	FromText     string          `json:"from_text"`
	ToText       string          `json:"to_text"`
	Redacted     bool            `json:"redacted"`
	LinesAdded   int             `json:"lines_added"`
	LinesRemoved int             `json:"lines_removed"`
	UnifiedDiff  string          `json:"unified_diff"`
}

// ComplianceRuleRequest creates or updates a compliance rule.
type ComplianceRuleRequest struct {
	RuleKey             string   `json:"rule_key"`
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	Severity            string   `json:"severity"`
	Vendors             []string `json:"vendors"`
	SectionRegex        string   `json:"section_regex"`
	RequireSectionMatch bool     `json:"require_section_match"`
	MatchType           string   `json:"match_type"`
	Pattern             string   `json:"pattern"`
	Enabled             *bool    `json:"enabled,omitempty"`
}

// RuleTestRequest dry-runs an unsaved rule against pasted config text or an existing snapshot.
type RuleTestRequest struct {
	Rule       ComplianceRuleRequest `json:"rule"`
	Vendor     string                `json:"vendor"`
	ConfigText string                `json:"config_text,omitempty"`
	SnapshotID *uuid.UUID            `json:"snapshot_id,omitempty"`
}

// RuleTestResponse returns the dry-run evaluation result with section and line citations.
type RuleTestResponse struct {
	Passed    bool                         `json:"passed"`
	Citations []storage.ComplianceCitation `json:"citations"`
}

// TOMLImportRequest imports compliance rules from TOML text.
type TOMLImportRequest struct {
	TOML      string `json:"toml"`
	Overwrite bool   `json:"overwrite"`
}

// TOMLImportResponse summarizes TOML rule import outcomes.
type TOMLImportResponse struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// ReevaluateResponse reports compliance re-evaluation counts across latest snapshots.
type ReevaluateResponse struct {
	Evaluated    int `json:"evaluated"`
	Compliant    int `json:"compliant"`
	NonCompliant int `json:"non_compliant"`
}
