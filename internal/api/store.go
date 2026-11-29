package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/storage"
)

// Store defines the persistence contract required by the HTTP API layer.
// *storage.Store satisfies this interface directly.
type Store interface {
	Ping(ctx context.Context) error

	// Users & Sessions
	CreateUser(ctx context.Context, u storage.User) (*storage.User, error)
	GetUserByUsername(ctx context.Context, username string) (*storage.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*storage.User, error)
	ListUsers(ctx context.Context) ([]storage.User, error)
	UpdateUser(ctx context.Context, id uuid.UUID, role string, isActive bool) (*storage.User, error)
	UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error
	DeleteUser(ctx context.Context, id uuid.UUID) error
	CountActiveAdmins(ctx context.Context) (int, error)
	CreateSession(ctx context.Context, sess storage.Session) (*storage.Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*storage.Session, error)
	TouchSession(ctx context.Context, id uuid.UUID, lastSeenAt time.Time) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error
	DeleteUserSessions(ctx context.Context, userID uuid.UUID) error

	// Credentials
	CreateCredential(ctx context.Context, c storage.CredentialProfile) (*storage.CredentialProfile, error)
	GetCredential(ctx context.Context, id uuid.UUID) (*storage.CredentialProfile, error)
	GetCredentialByName(ctx context.Context, name string) (*storage.CredentialProfile, error)
	ListCredentials(ctx context.Context) ([]storage.CredentialProfile, error)
	UpdateCredential(ctx context.Context, c storage.CredentialProfile) (*storage.CredentialProfile, error)
	DeleteCredential(ctx context.Context, id uuid.UUID) error

	// Devices
	CreateDevice(ctx context.Context, d storage.Device) (*storage.Device, error)
	GetDevice(ctx context.Context, id uuid.UUID) (*storage.Device, error)
	ListDevices(ctx context.Context, filter storage.DeviceFilter) ([]storage.Device, int, error)
	UpdateDevice(ctx context.Context, d storage.Device) (*storage.Device, error)
	DeleteDevice(ctx context.Context, id uuid.UUID) error

	// Snapshots
	GetSnapshot(ctx context.Context, id uuid.UUID) (*storage.Snapshot, error)
	ListSnapshotsForDevice(ctx context.Context, deviceID uuid.UUID, limit, offset int) ([]storage.Snapshot, int, error)
	ListLatestSnapshotsForCompliance(ctx context.Context, enabledOnly bool) ([]storage.Snapshot, error)
	ReplaceComplianceResultsForSnapshot(ctx context.Context, snapshotID uuid.UUID, overallStatus string, results []storage.ComplianceResult) error

	// Compliance
	ListRules(ctx context.Context) ([]storage.ComplianceRule, error)
	GetRule(ctx context.Context, id uuid.UUID) (*storage.ComplianceRule, error)
	CreateRule(ctx context.Context, r storage.ComplianceRule) (*storage.ComplianceRule, error)
	UpdateRule(ctx context.Context, r storage.ComplianceRule) (*storage.ComplianceRule, error)
	DeleteRule(ctx context.Context, id uuid.UUID) error
	ListComplianceResultsForSnapshot(ctx context.Context, snapshotID uuid.UUID) ([]storage.ComplianceResult, error)
	GetComplianceSummary(ctx context.Context) (*storage.ComplianceSummary, error)
	ListDeviceViolations(ctx context.Context, deviceID *uuid.UUID, severity string) ([]storage.DeviceViolation, error)

	// Jobs & Dashboard
	EnqueueManual(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) (*storage.BackupJob, error)
	EnqueueAllManual(ctx context.Context, userID *uuid.UUID) (queued int, skipped int, err error)
	ListJobs(ctx context.Context, filter storage.JobFilter) ([]storage.BackupJob, int, error)
	GetJob(ctx context.Context, id int64) (*storage.BackupJob, error)
	GetDashboardSummary(ctx context.Context) (*storage.DashboardSummary, error)

	// Audit Logs (append-only: Insert and List only)
	InsertAuditLog(ctx context.Context, entry storage.AuditLog) error
	ListAuditLogs(ctx context.Context, filter storage.AuditFilter) ([]storage.AuditLog, int, error)
}

var _ Store = (*storage.Store)(nil)
