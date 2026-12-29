package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/compliance"
	"putrefied/internal/crypto"
	"putrefied/internal/diff"
	"putrefied/internal/storage"
)

// JobStore abstracts the persistence operations required by the backup worker and scheduler.
type JobStore interface {
	GetDevice(ctx context.Context, id uuid.UUID) (*storage.Device, error)
	GetCredential(ctx context.Context, id uuid.UUID) (*storage.CredentialProfile, error)
	GetLatestSnapshotForDevice(ctx context.Context, deviceID uuid.UUID) (*storage.Snapshot, error)
	ListRules(ctx context.Context) ([]storage.ComplianceRule, error)
	ClaimNext(ctx context.Context, workerID string, leaseDuration time.Duration) (*storage.BackupJob, error)
	RenewLease(ctx context.Context, jobID int64, workerID string, leaseDuration time.Duration) error
	ReapExpiredLeases(ctx context.Context, now time.Time, backoff time.Duration) (int, int, error)
	EnqueueScheduledDue(ctx context.Context, now time.Time, jitterSeconds int) (int, error)
	CompleteUnchanged(ctx context.Context, jobID int64, deviceID uuid.UUID, polledAt time.Time) error
	CompleteWithSnapshot(ctx context.Context, jobID int64, snap storage.Snapshot, results []storage.ComplianceResult, polledAt time.Time) (*storage.Snapshot, error)
	FailOrRetry(ctx context.Context, jobID int64, errorCode, errorMessage string, authFailed bool, retryDelay time.Duration) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error)
}

// Executor runs a single claimed backup job end-to-end.
type Executor struct {
	store      JobStore
	driver     collector.Driver
	keyRing    *crypto.KeyRing
	sshTimeout time.Duration
	logger     *slog.Logger
}

var errEmptyConfig = errors.New("device returned an empty configuration; previous backup kept")

// NewExecutor constructs an Executor with its required dependencies.
func NewExecutor(store JobStore, driver collector.Driver, keyRing *crypto.KeyRing, sshTimeout time.Duration, logger *slog.Logger) *Executor {
	if sshTimeout <= 0 {
		sshTimeout = 45 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Executor{
		store:      store,
		driver:     driver,
		keyRing:    keyRing,
		sshTimeout: sshTimeout,
		logger:     logger,
	}
}

// ExecuteJob runs one backup job: decrypt creds -> SSH collect -> normalize/hash -> dedup or diff/encrypt/compliance -> commit.
func (e *Executor) ExecuteJob(ctx context.Context, job *storage.BackupJob) error {
	device, err := e.store.GetDevice(ctx, job.DeviceID)
	if err != nil {
		return e.failJob(ctx, job, err, false)
	}

	cred, err := e.store.GetCredential(ctx, device.CredentialProfileID)
	if err != nil {
		return e.failJob(ctx, job, err, false)
	}

	secretBytes, err := e.keyRing.Decrypt(cred.KeyVersion, crypto.CredentialAAD(cred.ID, "secret", cred.KeyVersion), cred.EncryptedSecret)
	if err != nil {
		return e.failJob(ctx, job, fmt.Errorf("decrypt credential secret: %w", err), false)
	}
	defer zeroBytes(secretBytes)

	var enableSecret string
	if len(cred.EncryptedEnableSecret) > 0 {
		enableBytes, err := e.keyRing.Decrypt(cred.KeyVersion, crypto.CredentialAAD(cred.ID, "enable_secret", cred.KeyVersion), cred.EncryptedEnableSecret)
		if err != nil {
			return e.failJob(ctx, job, fmt.Errorf("decrypt enable secret: %w", err), false)
		}
		enableSecret = string(enableBytes)
		zeroBytes(enableBytes)
	}

	sshCtx, cancel := context.WithTimeout(ctx, e.sshTimeout)
	defer cancel()

	res, err := e.driver.FetchConfig(sshCtx, collector.Target{
		Host:           device.Host,
		Port:           device.Port,
		Vendor:         device.Vendor,
		Username:       cred.Username,
		AuthType:       cred.AuthType,
		Secret:         string(secretBytes),
		EnableSecret:   enableSecret,
		AllowLegacySSH: device.AllowLegacySSH,
		Timeout:        e.sshTimeout,
	})
	if err != nil {
		return e.failJob(ctx, job, err, collector.IsAuthError(err))
	}

	// A dropped session or a device error can yield empty output. Storing it would record a
	// false "everything was deleted" change and hide the last good backup.
	if strings.TrimSpace(collector.Normalize(device.Vendor, res.RawConfig)) == "" {
		return e.failJob(ctx, job, errEmptyConfig, false)
	}

	now := time.Now().UTC()
	hash := collector.HashNormalized(device.Vendor, res.RawConfig)

	prevSnap, err := e.store.GetLatestSnapshotForDevice(ctx, device.ID)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return e.failJob(ctx, job, err, false)
	}
	if err == nil && prevSnap.SHA256Hash == hash {
		if err := e.store.CompleteUnchanged(ctx, job.ID, device.ID, now); err != nil {
			return fmt.Errorf("complete unchanged job %d: %w", job.ID, err)
		}
		return nil
	}

	var prevRaw string
	var prevSnapID *uuid.UUID
	if prevSnap != nil {
		prevSnapID = &prevSnap.ID
		prevRaw, err = e.decryptSnapshot(prevSnap)
		if err != nil {
			return e.failJob(ctx, job, fmt.Errorf("decrypt previous snapshot %s: %w", prevSnap.ID, err), false)
		}
	}

	diffRes := diff.Compute("previous", "current", prevRaw, res.RawConfig)

	snapID := uuid.New()
	codec := crypto.DefaultCodec
	compressed, err := crypto.Compress(codec, []byte(res.RawConfig))
	if err != nil {
		return e.failJob(ctx, job, fmt.Errorf("compress snapshot: %w", err), false)
	}
	keyVersion, encryptedPayload, err := e.keyRing.Encrypt(
		crypto.SnapshotAAD(device.ID, snapID, codec, e.keyRing.ActiveVersion()),
		compressed,
	)
	if err != nil {
		return e.failJob(ctx, job, fmt.Errorf("encrypt snapshot: %w", err), false)
	}
	// If keyVersion changed concurrently during active rotation, re-encrypt with the exact keyVersion AAD.
	if keyVersion != e.keyRing.ActiveVersion() {
		keyVersion, encryptedPayload, err = e.keyRing.Encrypt(
			crypto.SnapshotAAD(device.ID, snapID, codec, keyVersion),
			compressed,
		)
		if err != nil {
			return e.failJob(ctx, job, fmt.Errorf("re-encrypt snapshot: %w", err), false)
		}
	}

	dbRules, err := e.store.ListRules(ctx)
	if err != nil {
		return e.failJob(ctx, job, fmt.Errorf("load compliance rules: %w", err), false)
	}

	evalResults, overallStatus, err := EvaluateRulesAgainstConfig(device.Vendor, res.RawConfig, dbRules)
	if err != nil {
		return e.failJob(ctx, job, fmt.Errorf("evaluate compliance rules: %w", err), false)
	}

	ruleIDsByKey := make(map[string]uuid.UUID, len(dbRules))
	for _, r := range dbRules {
		ruleIDsByKey[r.RuleKey] = r.ID
	}

	storageResults := ToStorageResults(snapID, evalResults, ruleIDsByKey, now)
	newSnap := storage.Snapshot{
		ID:                 snapID,
		DeviceID:           device.ID,
		SHA256Hash:         hash,
		CompressionCodec:   codec,
		EncryptedPayload:   encryptedPayload,
		KeyVersion:         keyVersion,
		RawSizeBytes:       len(res.RawConfig),
		LineCount:          countLines(res.RawConfig),
		LinesAdded:         diffRes.Stats.Added,
		LinesRemoved:       diffRes.Stats.Removed,
		PreviousSnapshotID: prevSnapID,
		ComplianceStatus:   overallStatus,
	}

	if _, err := e.store.CompleteWithSnapshot(ctx, job.ID, newSnap, storageResults, now); err != nil {
		return fmt.Errorf("commit snapshot for job %d: %w", job.ID, err)
	}
	return nil
}

func (e *Executor) decryptSnapshot(snap *storage.Snapshot) (string, error) {
	compressed, err := e.keyRing.Decrypt(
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

func (e *Executor) failJob(ctx context.Context, job *storage.BackupJob, err error, authFailed bool) error {
	errCode := classifyErrorCode(err, authFailed)
	retryDelay := retryBackoff(job.Attempt)
	msg := sanitizeErrorMessage(err)

	// Record the failure even while shutting down, otherwise the job stays "running" until its lease expires.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if failErr := e.store.FailOrRetry(recordCtx, job.ID, errCode, msg, authFailed, retryDelay); failErr != nil {
		return fmt.Errorf("record failure for job %d (%s): %w", job.ID, errCode, failErr)
	}
	return err
}

// EvaluateRulesAgainstConfig converts stored rules and evaluates them purely against rawConfig.
func EvaluateRulesAgainstConfig(vendor, rawConfig string, dbRules []storage.ComplianceRule) ([]compliance.EvalResult, string, error) {
	rules := make([]compliance.Rule, len(dbRules))
	for i, r := range dbRules {
		rules[i] = compliance.Rule{
			RuleKey:             r.RuleKey,
			Name:                r.Name,
			Description:         r.Description,
			Severity:            r.Severity,
			Vendors:             r.Vendors,
			SectionRegex:        r.SectionRegex,
			RequireSectionMatch: r.RequireSectionMatch,
			MatchType:           r.MatchType,
			Pattern:             r.Pattern,
			Enabled:             r.Enabled,
		}
	}
	results, err := compliance.Evaluate(vendor, rawConfig, rules)
	if err != nil {
		return nil, "", err
	}
	return results, compliance.OverallStatus(results), nil
}

// ToStorageResults maps pure compliance evaluation outcomes into persistent storage records.
func ToStorageResults(snapshotID uuid.UUID, evals []compliance.EvalResult, ruleIDsByKey map[string]uuid.UUID, evaluatedAt time.Time) []storage.ComplianceResult {
	out := make([]storage.ComplianceResult, len(evals))
	for i, ev := range evals {
		var ruleID *uuid.UUID
		if id, ok := ruleIDsByKey[ev.RuleKey]; ok {
			copyID := id
			ruleID = &copyID
		}
		citations := make([]storage.ComplianceCitation, len(ev.Citations))
		for j, c := range ev.Citations {
			citations[j] = storage.ComplianceCitation{
				Section: c.SectionHeader,
				Line:    c.LineNumber,
				Message: c.Reason,
				Snippet: c.Excerpt,
			}
		}
		out[i] = storage.ComplianceResult{
			ID:          uuid.New(),
			SnapshotID:  snapshotID,
			RuleID:      ruleID,
			RuleKey:     ev.RuleKey,
			RuleName:    ev.RuleName,
			Severity:    ev.Severity,
			Passed:      ev.Passed,
			Details:     citations,
			EvaluatedAt: evaluatedAt,
		}
	}
	return out
}

func classifyErrorCode(err error, authFailed bool) string {
	switch {
	case authFailed || collector.IsAuthError(err):
		return "auth_failed"
	case errors.Is(err, collector.ErrTimeout) || errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, errEmptyConfig):
		return "empty_config"
	case errors.Is(err, collector.ErrUnsupportedVendor):
		return "unsupported_vendor"
	default:
		return "collection_error"
	}
}

func retryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 5 {
		shift = 5
	}
	return time.Duration(15<<shift) * time.Second
}

func sanitizeErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 512 {
		msg = msg[:512]
	}
	// PostgreSQL text rejects NUL bytes and invalid UTF-8, both possible in raw device output.
	return strings.ReplaceAll(strings.ToValidUTF8(msg, ""), "\x00", "")
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	return len(strings.Split(normalized, "\n"))
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
