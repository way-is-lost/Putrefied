package storage

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// User represents a local application user account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session represents a server-side authenticated user session.
type Session struct {
	ID         uuid.UUID `json:"id"`
	UserID     uuid.UUID `json:"user_id"`
	TokenHash  []byte    `json:"-"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	IPAddress  string    `json:"ip_address"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
}

// EncryptionKey represents a versioned wrapped DEK stored in PostgreSQL.
type EncryptionKey struct {
	KeyVersion   int       `json:"key_version"`
	EncryptedDEK []byte    `json:"-"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

// CredentialProfile stores encrypted SSH credentials reusable across devices.
type CredentialProfile struct {
	ID                    uuid.UUID `json:"id"`
	Name                  string    `json:"name"`
	Username              string    `json:"username"`
	AuthType              string    `json:"auth_type"`
	EncryptedSecret       []byte    `json:"-"`
	EncryptedEnableSecret []byte    `json:"-"`
	KeyVersion            int       `json:"key_version"`
	DeviceCount           int       `json:"device_count"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// String redacts encrypted credential material if logged.
func (c CredentialProfile) String() string {
	return fmt.Sprintf("CredentialProfile{ID:%s, Name:%q, Username:%q, AuthType:%q, KeyVersion:%d}", c.ID, c.Name, c.Username, c.AuthType, c.KeyVersion)
}

// Device represents a registered network device target.
type Device struct {
	ID                    uuid.UUID  `json:"id"`
	Name                  string     `json:"name"`
	Host                  string     `json:"host"`
	Port                  int        `json:"port"`
	Vendor                string     `json:"vendor"`
	CredentialProfileID   uuid.UUID  `json:"credential_profile_id"`
	CredentialProfileName string     `json:"credential_profile_name,omitempty"`
	PollIntervalSeconds   int        `json:"poll_interval_seconds"`
	Enabled               bool       `json:"enabled"`
	AllowLegacySSH        bool       `json:"allow_legacy_ssh"`
	SSHHostKeyFingerprint *string    `json:"ssh_host_key_fingerprint,omitempty"`
	NextPollAt            *time.Time `json:"next_poll_at,omitempty"`
	LastPolledAt          *time.Time `json:"last_polled_at,omitempty"`
	LastSnapshotID        *uuid.UUID `json:"last_snapshot_id,omitempty"`
	ComplianceStatus      string     `json:"compliance_status"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// Snapshot represents an immutable encrypted configuration backup.
type Snapshot struct {
	ID                 uuid.UUID  `json:"id"`
	DeviceID           uuid.UUID  `json:"device_id"`
	SHA256Hash         string     `json:"sha256_hash"`
	CompressionCodec   string     `json:"compression_codec"`
	EncryptedPayload   []byte     `json:"-"`
	KeyVersion         int        `json:"key_version"`
	RawSizeBytes       int        `json:"raw_size_bytes"`
	LineCount          int        `json:"line_count"`
	LinesAdded         int        `json:"lines_added"`
	LinesRemoved       int        `json:"lines_removed"`
	PreviousSnapshotID *uuid.UUID `json:"previous_snapshot_id,omitempty"`
	ComplianceStatus   string     `json:"compliance_status"`
	CreatedAt          time.Time  `json:"created_at"`
}

// ComplianceRule defines a section-aware or whole-file configuration rule.
type ComplianceRule struct {
	ID                  uuid.UUID `json:"id"`
	RuleKey             string    `json:"rule_key"`
	Name                string    `json:"name"`
	Description         string    `json:"description"`
	Severity            string    `json:"severity"`
	Vendors             []string  `json:"vendors"`
	SectionRegex        string    `json:"section_regex"`
	RequireSectionMatch bool      `json:"require_section_match"`
	MatchType           string    `json:"match_type"`
	Pattern             string    `json:"pattern"`
	Enabled             bool      `json:"enabled"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// ComplianceCitation identifies a section and line number involved in a compliance result.
type ComplianceCitation struct {
	Section string `json:"section,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
	Snippet string `json:"snippet,omitempty"`
}

// ComplianceResult records the evaluation outcome of one rule against one snapshot.
type ComplianceResult struct {
	ID          uuid.UUID            `json:"id"`
	SnapshotID  uuid.UUID            `json:"snapshot_id"`
	RuleID      *uuid.UUID           `json:"rule_id,omitempty"`
	RuleKey     string               `json:"rule_key"`
	RuleName    string               `json:"rule_name"`
	Severity    string               `json:"severity"`
	Passed      bool                 `json:"passed"`
	Details     []ComplianceCitation `json:"details"`
	EvaluatedAt time.Time            `json:"evaluated_at"`
}

// BackupJob represents a queued, running, or completed device backup job.
type BackupJob struct {
	ID             int64      `json:"id"`
	DeviceID       uuid.UUID  `json:"device_id"`
	DeviceName     string     `json:"device_name,omitempty"`
	TriggerType    string     `json:"trigger_type"`
	TriggeredBy    *uuid.UUID `json:"triggered_by,omitempty"`
	Status         string     `json:"status"`
	Attempt        int        `json:"attempt"`
	MaxAttempts    int        `json:"max_attempts"`
	RunAfter       time.Time  `json:"run_after"`
	WorkerID       string     `json:"worker_id,omitempty"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
	Changed        *bool      `json:"changed,omitempty"`
	SnapshotID     *uuid.UUID `json:"snapshot_id,omitempty"`
	ErrorCode      string     `json:"error_code,omitempty"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// AuditLog represents an append-only security/operational audit record.
type AuditLog struct {
	ID            int64          `json:"id"`
	ActorUserID   *uuid.UUID     `json:"actor_user_id,omitempty"`
	ActorUsername string         `json:"actor_username"`
	Action        string         `json:"action"`
	ResourceType  string         `json:"resource_type"`
	ResourceID    string         `json:"resource_id"`
	Metadata      map[string]any `json:"metadata"`
	SourceIP      string         `json:"source_ip"`
	CreatedAt     time.Time      `json:"created_at"`
}

// DeviceFilter filters paginated device queries.
type DeviceFilter struct {
	Search           string
	Vendor           string
	ComplianceStatus string
	Enabled          *bool
	Limit            int
	Offset           int
}

// JobFilter filters paginated backup job queries.
type JobFilter struct {
	DeviceID    *uuid.UUID
	Status      string
	TriggerType string
	Limit       int
	Offset      int
}

// AuditFilter filters paginated audit log queries.
type AuditFilter struct {
	ActorUsername string
	Action        string
	ResourceType  string
	ResourceID    string
	From          *time.Time
	To            *time.Time
	Limit         int
	Offset        int
}

// DashboardSummary aggregates fleet health, compliance counts, and recent job activity.
type DashboardSummary struct {
	TotalDevices        int         `json:"total_devices"`
	EnabledDevices      int         `json:"enabled_devices"`
	CompliantDevices    int         `json:"compliant_devices"`
	NonCompliantDevices int         `json:"non_compliant_devices"`
	UnknownDevices      int         `json:"unknown_devices"`
	FailedJobs24h       int         `json:"failed_jobs_24h"`
	RunningJobs         int         `json:"running_jobs"`
	QueuedJobs          int         `json:"queued_jobs"`
	RecentJobs          []BackupJob `json:"recent_jobs"`
}

// ComplianceSummary aggregates fleet compliance counts and open violations by severity.
type ComplianceSummary struct {
	TotalDevices             int            `json:"total_devices"`
	CompliantDevices         int            `json:"compliant_devices"`
	NonCompliantDevices      int            `json:"non_compliant_devices"`
	UnknownDevices           int            `json:"unknown_devices"`
	TotalRules               int            `json:"total_rules"`
	EnabledRules             int            `json:"enabled_rules"`
	OpenViolationsBySeverity map[string]int `json:"open_violations_by_severity"`
}

// DeviceViolation associates a failing compliance result with its device and latest snapshot.
type DeviceViolation struct {
	DeviceID    uuid.UUID        `json:"device_id"`
	DeviceName  string           `json:"device_name"`
	Vendor      string           `json:"vendor"`
	SnapshotID  uuid.UUID        `json:"snapshot_id"`
	EvaluatedAt time.Time        `json:"evaluated_at"`
	Result      ComplianceResult `json:"result"`
}
