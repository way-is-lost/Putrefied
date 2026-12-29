package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

type fakeDriver struct {
	fetchFn func(ctx context.Context, target collector.Target) (collector.Result, error)
}

func (f *fakeDriver) TestConnection(context.Context, collector.Target) error { return nil }
func (f *fakeDriver) FetchConfig(ctx context.Context, target collector.Target) (collector.Result, error) {
	return f.fetchFn(ctx, target)
}

type fakeJobStore struct {
	mu           sync.Mutex
	device       *storage.Device
	cred         *storage.CredentialProfile
	latestSnap   *storage.Snapshot
	rules        []storage.ComplianceRule
	unchangedCnt int
	savedSnap    *storage.Snapshot
	savedResults []storage.ComplianceResult
	failCalls    []struct {
		code       string
		authFailed bool
	}
}

func (s *fakeJobStore) GetDevice(context.Context, uuid.UUID) (*storage.Device, error) {
	return s.device, nil
}
func (s *fakeJobStore) GetCredential(context.Context, uuid.UUID) (*storage.CredentialProfile, error) {
	return s.cred, nil
}
func (s *fakeJobStore) GetLatestSnapshotForDevice(context.Context, uuid.UUID) (*storage.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.latestSnap == nil {
		return nil, storage.ErrNotFound
	}
	return s.latestSnap, nil
}
func (s *fakeJobStore) ListRules(context.Context) ([]storage.ComplianceRule, error) {
	return s.rules, nil
}
func (s *fakeJobStore) ClaimNext(context.Context, string, time.Duration) (*storage.BackupJob, error) {
	return nil, nil
}
func (s *fakeJobStore) RenewLease(context.Context, int64, string, time.Duration) error { return nil }
func (s *fakeJobStore) ReapExpiredLeases(context.Context, time.Time, time.Duration) (int, int, error) {
	return 0, 0, nil
}
func (s *fakeJobStore) EnqueueScheduledDue(context.Context, time.Time, int) (int, error) {
	return 0, nil
}
func (s *fakeJobStore) CompleteUnchanged(context.Context, int64, uuid.UUID, time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unchangedCnt++
	return nil
}
func (s *fakeJobStore) CompleteWithSnapshot(_ context.Context, _ int64, snap storage.Snapshot, results []storage.ComplianceResult, _ time.Time) (*storage.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latestSnap = &snap
	s.savedSnap = &snap
	s.savedResults = results
	return &snap, nil
}
func (s *fakeJobStore) FailOrRetry(_ context.Context, _ int64, code, _ string, authFailed bool, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failCalls = append(s.failCalls, struct {
		code       string
		authFailed bool
	}{code: code, authFailed: authFailed})
	return nil
}
func (s *fakeJobStore) DeleteExpiredSessions(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func TestExecutorWorkflowDedupDiffComplianceAndAuthFailFast(t *testing.T) {
	kek := make([]byte, crypto.KEKSize)
	dek, err := crypto.GenerateDEK()
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := crypto.WrapDEK(kek, dek)
	if err != nil {
		t.Fatal(err)
	}
	kr, err := crypto.NewKeyRing(kek, map[int][]byte{1: wrapped}, 1)
	if err != nil {
		t.Fatal(err)
	}

	credID := uuid.New()
	_, encSecret, err := kr.Encrypt(crypto.CredentialAAD(credID, "secret", 1), []byte("admin123"))
	if err != nil {
		t.Fatal(err)
	}
	_, encEnable, err := kr.Encrypt(crypto.CredentialAAD(credID, "enable_secret", 1), []byte("enable123"))
	if err != nil {
		t.Fatal(err)
	}

	devID := uuid.New()
	store := &fakeJobStore{
		device: &storage.Device{
			ID:                  devID,
			Name:                "mock-ios",
			Host:                "mock-routers",
			Port:                2201,
			Vendor:              collector.VendorCiscoIOS,
			CredentialProfileID: credID,
			Enabled:             true,
		},
		cred: &storage.CredentialProfile{
			ID:                    credID,
			Username:              "admin",
			AuthType:              collector.AuthTypePassword,
			EncryptedSecret:       encSecret,
			EncryptedEnableSecret: encEnable,
			KeyVersion:            1,
		},
		rules: []storage.ComplianceRule{
			{
				ID:                  uuid.New(),
				RuleKey:             "ios-no-telnet-vty",
				Name:                "No Telnet on VTY",
				Severity:            "critical",
				Vendors:             []string{"cisco_ios"},
				SectionRegex:        "^line vty",
				RequireSectionMatch: false,
				MatchType:           "must_not_contain",
				Pattern:             `transport input.*telnet`,
				Enabled:             true,
			},
		},
	}

	cfg1 := "! Last configuration change at 10:00:00 UTC\nhostname r1\n!\nline vty 0 4\n transport input ssh\n!\n"
	cfg1VolatileChanged := "! Last configuration change at 11:22:33 UTC\nhostname r1\n!\nline vty 0 4\n transport input ssh\n!\n"
	cfg2 := "! Last configuration change at 12:00:00 UTC\nhostname r1\n!\nline vty 0 4\n transport input telnet\n!\n"

	currentCfg := cfg1
	driver := &fakeDriver{
		fetchFn: func(context.Context, collector.Target) (collector.Result, error) {
			return collector.Result{RawConfig: currentCfg}, nil
		},
	}

	exec := NewExecutor(store, driver, kr, 10*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	job := &storage.BackupJob{ID: 1, DeviceID: devID, Attempt: 1, MaxAttempts: 3}

	// 1. Initial backup -> creates snapshot #1, compliant.
	if err := exec.ExecuteJob(context.Background(), job); err != nil {
		t.Fatalf("first backup failed: %v", err)
	}
	if store.savedSnap == nil || store.savedSnap.ComplianceStatus != "compliant" {
		t.Fatalf("expected compliant snapshot #1, got %+v", store.savedSnap)
	}
	snap1ID := store.savedSnap.ID

	// 2. Volatile header changes only -> skipped duplicate snapshot.
	currentCfg = cfg1VolatileChanged
	if err := exec.ExecuteJob(context.Background(), &storage.BackupJob{ID: 2, DeviceID: devID, Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("unchanged backup failed: %v", err)
	}
	if store.unchangedCnt != 1 || store.savedSnap.ID != snap1ID {
		t.Fatalf("expected unchanged skip without new snapshot, cnt=%d snap=%s", store.unchangedCnt, store.savedSnap.ID)
	}

	// 3. Meaningful config change -> snapshot #2 with diff stats + raw line citation alignment.
	currentCfg = cfg2
	if err := exec.ExecuteJob(context.Background(), &storage.BackupJob{ID: 3, DeviceID: devID, Attempt: 1, MaxAttempts: 3}); err != nil {
		t.Fatalf("second backup failed: %v", err)
	}
	if store.savedSnap.ID == snap1ID {
		t.Fatal("expected new snapshot #2 to be created")
	}
	if store.savedSnap.LinesAdded == 0 || store.savedSnap.LinesRemoved == 0 {
		t.Fatalf("expected non-zero diff stats, got +%d/-%d", store.savedSnap.LinesAdded, store.savedSnap.LinesRemoved)
	}
	if store.savedSnap.ComplianceStatus != "non_compliant" {
		t.Fatalf("expected non_compliant status, got %q", store.savedSnap.ComplianceStatus)
	}
	if len(store.savedResults) != 1 || len(store.savedResults[0].Details) != 1 {
		t.Fatalf("expected 1 compliance citation, got %+v", store.savedResults)
	}
	cit := store.savedResults[0].Details[0]
	if cit.Section != "line vty 0 4" || cit.Line != 5 {
		t.Fatalf("expected citation at line vty 0 4 line 5 (raw config line), got %+v", cit)
	}

	// 4. Auth failure -> FailOrRetry called with authFailed = true.
	driver.fetchFn = func(context.Context, collector.Target) (collector.Result, error) {
		return collector.Result{}, fmt.Errorf("%w: bad credentials", collector.ErrAuthFailed)
	}
	err = exec.ExecuteJob(context.Background(), &storage.BackupJob{ID: 4, DeviceID: devID, Attempt: 1, MaxAttempts: 3})
	if !errors.Is(err, collector.ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed, got %v", err)
	}
	if len(store.failCalls) != 1 || !store.failCalls[0].authFailed || store.failCalls[0].code != "auth_failed" {
		t.Fatalf("expected fail-fast auth_failed call, got %+v", store.failCalls)
	}

	// 5. Empty output -> rejected without replacing the last good snapshot.
	goodID := store.savedSnap.ID
	driver.fetchFn = func(context.Context, collector.Target) (collector.Result, error) {
		return collector.Result{RawConfig: "Building configuration...\n\n"}, nil
	}
	err = exec.ExecuteJob(context.Background(), &storage.BackupJob{ID: 5, DeviceID: devID, Attempt: 1, MaxAttempts: 3})
	if !errors.Is(err, errEmptyConfig) || store.savedSnap.ID != goodID {
		t.Fatalf("expected empty config rejection, got err=%v", err)
	}
	if last := store.failCalls[len(store.failCalls)-1]; last.code != "empty_config" || last.authFailed {
		t.Fatalf("expected retryable empty_config failure, got %+v", last)
	}

	// Verify decrypted raw payload matches cfg2 verbatim (including volatile line!).
	plain, err := exec.decryptSnapshot(store.savedSnap)
	if err != nil {
		t.Fatalf("decrypt saved snapshot: %v", err)
	}
	if !strings.Contains(plain, "! Last configuration change at 12:00:00 UTC") {
		t.Fatalf("expected untouched raw config stored, got %q", plain)
	}
}
