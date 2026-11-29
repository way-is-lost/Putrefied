package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

type memStore struct {
	mu           sync.Mutex
	users        map[uuid.UUID]storage.User
	sessions     map[string]storage.Session
	creds        map[uuid.UUID]storage.CredentialProfile
	devices      map[uuid.UUID]storage.Device
	snaps        map[uuid.UUID]storage.Snapshot
	rules        map[uuid.UUID]storage.ComplianceRule
	compResults  map[uuid.UUID][]storage.ComplianceResult
	jobs         map[int64]storage.BackupJob
	nextJobID    int64
	lockedDevice map[uuid.UUID]bool
	audits       []storage.AuditLog
}

func newMemStore() *memStore {
	return &memStore{
		users:        make(map[uuid.UUID]storage.User),
		sessions:     make(map[string]storage.Session),
		creds:        make(map[uuid.UUID]storage.CredentialProfile),
		devices:      make(map[uuid.UUID]storage.Device),
		snaps:        make(map[uuid.UUID]storage.Snapshot),
		rules:        make(map[uuid.UUID]storage.ComplianceRule),
		compResults:  make(map[uuid.UUID][]storage.ComplianceResult),
		jobs:         make(map[int64]storage.BackupJob),
		nextJobID:    1,
		lockedDevice: make(map[uuid.UUID]bool),
	}
}

func (m *memStore) Ping(context.Context) error { return nil }

func (m *memStore) CreateUser(_ context.Context, u storage.User) (*storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.users {
		if existing.Username == u.Username {
			return nil, storage.ErrConflict
		}
	}
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	now := time.Now().UTC()
	u.CreatedAt, u.UpdatedAt = now, now
	m.users[u.ID] = u
	cp := u
	return &cp, nil
}
func (m *memStore) GetUserByUsername(_ context.Context, username string) (*storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.Username == username {
			cp := u
			return &cp, nil
		}
	}
	return nil, storage.ErrNotFound
}
func (m *memStore) GetUserByID(_ context.Context, id uuid.UUID) (*storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := u
	return &cp, nil
}
func (m *memStore) ListUsers(context.Context) ([]storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, nil
}
func (m *memStore) UpdateUser(_ context.Context, id uuid.UUID, role string, isActive bool) (*storage.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	u.Role = role
	u.IsActive = isActive
	u.UpdatedAt = time.Now().UTC()
	m.users[id] = u
	cp := u
	return &cp, nil
}
func (m *memStore) UpdateUserPassword(_ context.Context, id uuid.UUID, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return storage.ErrNotFound
	}
	u.PasswordHash = hash
	m.users[id] = u
	return nil
}
func (m *memStore) DeleteUser(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[id]; !ok {
		return storage.ErrNotFound
	}
	delete(m.users, id)
	return nil
}
func (m *memStore) CountActiveAdmins(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, u := range m.users {
		if u.Role == "admin" && u.IsActive {
			n++
		}
	}
	return n, nil
}
func (m *memStore) CreateSession(_ context.Context, sess storage.Session) (*storage.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[string(sess.TokenHash)] = sess
	cp := sess
	return &cp, nil
}
func (m *memStore) GetSessionByTokenHash(_ context.Context, hash []byte) (*storage.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[string(hash)]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := s
	return &cp, nil
}
func (m *memStore) TouchSession(_ context.Context, id uuid.UUID, t time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.ID == id {
			s.LastSeenAt = t
			m.sessions[k] = s
			return nil
		}
	}
	return storage.ErrNotFound
}
func (m *memStore) DeleteSessionByTokenHash(_ context.Context, hash []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, string(hash))
	return nil
}
func (m *memStore) DeleteUserSessions(_ context.Context, userID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, k)
		}
	}
	return nil
}

func (m *memStore) CreateCredential(_ context.Context, c storage.CredentialProfile) (*storage.CredentialProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ex := range m.creds {
		if ex.Name == c.Name {
			return nil, storage.ErrConflict
		}
	}
	now := time.Now().UTC()
	c.CreatedAt, c.UpdatedAt = now, now
	m.creds[c.ID] = c
	cp := c
	return &cp, nil
}
func (m *memStore) GetCredential(_ context.Context, id uuid.UUID) (*storage.CredentialProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.creds[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := c
	return &cp, nil
}
func (m *memStore) GetCredentialByName(_ context.Context, name string) (*storage.CredentialProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.creds {
		if c.Name == name {
			cp := c
			return &cp, nil
		}
	}
	return nil, storage.ErrNotFound
}
func (m *memStore) ListCredentials(context.Context) ([]storage.CredentialProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.CredentialProfile, 0, len(m.creds))
	for _, c := range m.creds {
		out = append(out, c)
	}
	return out, nil
}
func (m *memStore) UpdateCredential(_ context.Context, c storage.CredentialProfile) (*storage.CredentialProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.creds[c.ID]; !ok {
		return nil, storage.ErrNotFound
	}
	c.UpdatedAt = time.Now().UTC()
	m.creds[c.ID] = c
	cp := c
	return &cp, nil
}
func (m *memStore) DeleteCredential(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.creds[id]; !ok {
		return storage.ErrNotFound
	}
	for _, d := range m.devices {
		if d.CredentialProfileID == id {
			return storage.ErrCredentialInUse
		}
	}
	delete(m.creds, id)
	return nil
}

func (m *memStore) CreateDevice(_ context.Context, d storage.Device) (*storage.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.creds[d.CredentialProfileID]; !ok {
		return nil, storage.ErrNotFound
	}
	for _, ex := range m.devices {
		if ex.Name == d.Name || (ex.Host == d.Host && ex.Port == d.Port) {
			return nil, storage.ErrConflict
		}
	}
	now := time.Now().UTC()
	d.CreatedAt, d.UpdatedAt = now, now
	if d.ComplianceStatus == "" {
		d.ComplianceStatus = "unknown"
	}
	m.devices[d.ID] = d
	cp := d
	return &cp, nil
}
func (m *memStore) GetDevice(_ context.Context, id uuid.UUID) (*storage.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := d
	return &cp, nil
}
func (m *memStore) ListDevices(_ context.Context, _ storage.DeviceFilter) ([]storage.Device, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.Device, 0, len(m.devices))
	for _, d := range m.devices {
		out = append(out, d)
	}
	return out, len(out), nil
}
func (m *memStore) UpdateDevice(_ context.Context, d storage.Device) (*storage.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.devices[d.ID]
	if !ok {
		return nil, storage.ErrNotFound
	}
	d.CreatedAt = ex.CreatedAt
	d.UpdatedAt = time.Now().UTC()
	m.devices[d.ID] = d
	cp := d
	return &cp, nil
}
func (m *memStore) DeleteDevice(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.devices[id]; !ok {
		return storage.ErrNotFound
	}
	delete(m.devices, id)
	return nil
}

func (m *memStore) GetSnapshot(_ context.Context, id uuid.UUID) (*storage.Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.snaps[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := s
	return &cp, nil
}
func (m *memStore) ListSnapshotsForDevice(_ context.Context, deviceID uuid.UUID, _, _ int) ([]storage.Snapshot, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []storage.Snapshot
	for _, s := range m.snaps {
		if s.DeviceID == deviceID {
			out = append(out, s)
		}
	}
	return out, len(out), nil
}
func (m *memStore) ListLatestSnapshotsForCompliance(context.Context, bool) ([]storage.Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []storage.Snapshot
	for _, s := range m.snaps {
		out = append(out, s)
	}
	return out, nil
}
func (m *memStore) ReplaceComplianceResultsForSnapshot(_ context.Context, snapID uuid.UUID, overall string, res []storage.ComplianceResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.snaps[snapID]
	if !ok {
		return storage.ErrNotFound
	}
	s.ComplianceStatus = overall
	m.snaps[snapID] = s
	m.compResults[snapID] = res
	return nil
}

func (m *memStore) ListRules(context.Context) ([]storage.ComplianceRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.ComplianceRule, 0, len(m.rules))
	for _, r := range m.rules {
		out = append(out, r)
	}
	return out, nil
}
func (m *memStore) GetRule(_ context.Context, id uuid.UUID) (*storage.ComplianceRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rules[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	cp := r
	return &cp, nil
}
func (m *memStore) CreateRule(_ context.Context, r storage.ComplianceRule) (*storage.ComplianceRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ex := range m.rules {
		if ex.RuleKey == r.RuleKey {
			return nil, storage.ErrConflict
		}
	}
	m.rules[r.ID] = r
	cp := r
	return &cp, nil
}
func (m *memStore) UpdateRule(_ context.Context, r storage.ComplianceRule) (*storage.ComplianceRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rules[r.ID]; !ok {
		return nil, storage.ErrNotFound
	}
	m.rules[r.ID] = r
	cp := r
	return &cp, nil
}
func (m *memStore) DeleteRule(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rules[id]; !ok {
		return storage.ErrNotFound
	}
	delete(m.rules, id)
	return nil
}
func (m *memStore) ListComplianceResultsForSnapshot(_ context.Context, snapID uuid.UUID) ([]storage.ComplianceResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.compResults[snapID], nil
}
func (m *memStore) GetComplianceSummary(context.Context) (*storage.ComplianceSummary, error) {
	return &storage.ComplianceSummary{OpenViolationsBySeverity: map[string]int{}}, nil
}
func (m *memStore) ListDeviceViolations(context.Context, *uuid.UUID, string) ([]storage.DeviceViolation, error) {
	return nil, nil
}

func (m *memStore) EnqueueManual(_ context.Context, deviceID uuid.UUID, userID *uuid.UUID) (*storage.BackupJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.devices[deviceID]; !ok {
		return nil, storage.ErrNotFound
	}
	id := m.nextJobID
	m.nextJobID++
	if m.lockedDevice[deviceID] {
		job := storage.BackupJob{ID: id, DeviceID: deviceID, TriggerType: "manual", TriggeredBy: userID, Status: "skipped_locked"}
		m.jobs[id] = job
		return &job, storage.ErrDeviceLocked
	}
	job := storage.BackupJob{ID: id, DeviceID: deviceID, TriggerType: "manual", TriggeredBy: userID, Status: "queued"}
	m.jobs[id] = job
	return &job, nil
}
func (m *memStore) EnqueueAllManual(context.Context, *uuid.UUID) (int, int, error) {
	return len(m.devices), 0, nil
}
func (m *memStore) ListJobs(context.Context, storage.JobFilter) ([]storage.BackupJob, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.BackupJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j)
	}
	return out, len(out), nil
}
func (m *memStore) GetJob(_ context.Context, id int64) (*storage.BackupJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return &j, nil
}
func (m *memStore) GetDashboardSummary(context.Context) (*storage.DashboardSummary, error) {
	return &storage.DashboardSummary{TotalDevices: len(m.devices)}, nil
}
func (m *memStore) InsertAuditLog(_ context.Context, entry storage.AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry.ID = int64(len(m.audits) + 1)
	entry.CreatedAt = time.Now().UTC()
	m.audits = append(m.audits, entry)
	return nil
}
func (m *memStore) ListAuditLogs(context.Context, storage.AuditFilter) ([]storage.AuditLog, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]storage.AuditLog, len(m.audits))
	copy(out, m.audits)
	return out, len(out), nil
}

type fakeTestDriver struct {
	err error
}

func (f *fakeTestDriver) TestConnection(context.Context, collector.Target) error { return f.err }
func (f *fakeTestDriver) FetchConfig(context.Context, collector.Target) (collector.Result, error) {
	return collector.Result{}, errors.New("not used")
}

func newTestAPI(t *testing.T) (*Server, *memStore, *crypto.KeyRing) {
	t.Helper()
	kek := make([]byte, crypto.KEKSize)
	dek, _ := crypto.GenerateDEK()
	wrapped, _ := crypto.WrapDEK(kek, dek)
	kr, err := crypto.NewKeyRing(kek, map[int][]byte{1: wrapped}, 1)
	if err != nil {
		t.Fatal(err)
	}
	st := newMemStore()
	for _, role := range []string{"admin", "operator", "auditor"} {
		hash, _ := crypto.HashPassword("SecretPass123!")
		_, _ = st.CreateUser(context.Background(), storage.User{
			ID:           uuid.New(),
			Username:     role + "_user",
			PasswordHash: hash,
			Role:         role,
			IsActive:     true,
		})
	}
	srv := NewServer(ServerConfig{
		Store:        st,
		Driver:       &fakeTestDriver{},
		KeyRing:      kr,
		SSHTimeout:   5 * time.Second,
		SessionTTL:   time.Hour,
		CookieSecure: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return srv, st, kr
}

func loginCookie(t *testing.T, h http.Handler, username, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(LoginRequest{Username: username, Password: password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatalf("missing session cookie for %s", username)
	return nil
}

func doReq(h http.Handler, method, path string, cookie *http.Cookie, body string, contentType string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRBACAndAuditorRedactionAndDownload403(t *testing.T) {
	srv, st, kr := newTestAPI(t)
	h := srv.Handler()

	adminCookie := loginCookie(t, h, "admin_user", "SecretPass123!")
	opCookie := loginCookie(t, h, "operator_user", "SecretPass123!")
	audCookie := loginCookie(t, h, "auditor_user", "SecretPass123!")

	// Admin creates Credential Profile -> response MUST NOT contain secret.
	credBody := `{"name":"corp-ios","username":"netops","auth_type":"password","secret":"SuperSecret!","enable_secret":"EnableSecret!"}`
	rec := doReq(h, http.MethodPost, "/api/v1/credentials", adminCookie, credBody, "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create cred failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SuperSecret!") || strings.Contains(rec.Body.String(), "EnableSecret!") {
		t.Fatalf("credential response leaked secrets: %s", rec.Body.String())
	}
	var credResp CredentialDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &credResp)
	if !credResp.HasEnableSecret {
		t.Fatal("expected has_enable_secret=true")
	}

	// Auditor & Operator cannot access /credentials.
	if rec := doReq(h, http.MethodGet, "/api/v1/credentials", opCookie, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator on /credentials, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/api/v1/credentials", audCookie, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for auditor on /credentials, got %d", rec.Code)
	}

	// Operator creates a device.
	devBody, _ := json.Marshal(DeviceRequest{
		Name:                "edge-r1",
		Host:                "10.0.0.1",
		Port:                22,
		Vendor:              "cisco_ios",
		CredentialProfileID: credResp.ID,
		PollIntervalSeconds: 3600,
	})
	rec = doReq(h, http.MethodPost, "/api/v1/devices", opCookie, string(devBody), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("operator create device failed: %d %s", rec.Code, rec.Body.String())
	}
	var devResp storage.Device
	_ = json.Unmarshal(rec.Body.Bytes(), &devResp)

	// Auditor cannot trigger backup or test-ssh.
	if rec := doReq(h, http.MethodPost, "/api/v1/devices/"+devResp.ID.String()+"/backup", audCookie, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for auditor backup trigger, got %d", rec.Code)
	}

	// Operator triggers backup -> 202 Accepted; when locked -> 409 Conflict.
	if rec := doReq(h, http.MethodPost, "/api/v1/devices/"+devResp.ID.String()+"/backup", opCookie, "", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for operator backup trigger, got %d %s", rec.Code, rec.Body.String())
	}
	st.lockedDevice[devResp.ID] = true
	if rec := doReq(h, http.MethodPost, "/api/v1/devices/"+devResp.ID.String()+"/backup", opCookie, "", ""); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for locked device backup trigger, got %d", rec.Code)
	}

	// Seed two snapshots for view, diff, redaction, and download tests.
	raw1 := "hostname edge-r1\nenable secret 5 $1$secretHash1\nsnmp-server community TopSecretComm RO\nline vty 0 4\n transport input ssh\n"
	raw2 := "hostname edge-r1\nenable secret 5 $1$secretHash1\nsnmp-server community TopSecretComm RO\nline vty 0 4\n transport input telnet\n"
	s1 := seedEncryptedSnapshot(t, st, kr, devResp.ID, raw1)
	s2 := seedEncryptedSnapshot(t, st, kr, devResp.ID, raw2)

	// Auditor views snapshot -> 200 with [REDACTED] and exact same line count!
	rec = doReq(h, http.MethodGet, "/api/v1/snapshots/"+s1.ID.String(), audCookie, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auditor snapshot view failed: %d %s", rec.Code, rec.Body.String())
	}
	var snapDetail SnapshotDetailDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &snapDetail)
	if !snapDetail.Redacted {
		t.Fatal("expected redacted=true for auditor")
	}
	if strings.Contains(snapDetail.ConfigText, "$1$secretHash1") || strings.Contains(snapDetail.ConfigText, "TopSecretComm") {
		t.Fatalf("auditor snapshot view leaked secret: %s", snapDetail.ConfigText)
	}
	if len(strings.Split(snapDetail.ConfigText, "\n")) != len(strings.Split(raw1, "\n")) {
		t.Fatal("auditor redaction changed line count")
	}

	// Auditor views diff -> 200 with redacted=true and scrubbed secrets.
	rec = doReq(h, http.MethodGet, "/api/v1/snapshots/diff?from="+s1.ID.String()+"&to="+s2.ID.String(), audCookie, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auditor diff failed: %d %s", rec.Code, rec.Body.String())
	}
	var diffResp SnapshotDiffResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &diffResp)
	if !diffResp.Redacted || strings.Contains(diffResp.ToText, "TopSecretComm") {
		t.Fatalf("auditor diff leaked secret or missed redacted flag: %+v", diffResp)
	}

	// Operator views snapshot -> unredacted.
	rec = doReq(h, http.MethodGet, "/api/v1/snapshots/"+s1.ID.String(), opCookie, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("operator snapshot view failed: %d", rec.Code)
	}
	var opSnap SnapshotDetailDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &opSnap)
	if opSnap.Redacted || !strings.Contains(opSnap.ConfigText, "TopSecretComm") {
		t.Fatal("expected unredacted config for operator")
	}

	// Auditor MUST get 403 Forbidden on .cfg download; Operator gets 200 attachment.
	if rec := doReq(h, http.MethodGet, "/api/v1/snapshots/"+s1.ID.String()+"/download", audCookie, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for auditor .cfg download, got %d", rec.Code)
	}
	rec = doReq(h, http.MethodGet, "/api/v1/snapshots/"+s1.ID.String()+"/download", opCookie, "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), ".cfg") {
		t.Fatalf("expected 200 .cfg attachment for operator, got %d %v", rec.Code, rec.Header())
	}

	// Verify CSRF blocks cross-origin POST.
	csrfReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices/backup-all", nil)
	csrfReq.Host = "localhost"
	csrfReq.Header.Set("Origin", "https://evil.example.com")
	csrfReq.AddCookie(opCookie)
	csrfRec := httptest.NewRecorder()
	h.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 CSRF rejection, got %d", csrfRec.Code)
	}

	// Verify CSV bulk import reports per-row errors without failing valid rows.
	csvPayload := "name,host,port,vendor,credential_profile_name\ngood-eos,10.0.1.1,22,arista_eos,corp-ios\nbad-vendor,10.0.1.2,22,bogus,corp-ios\nmissing-cred,10.0.1.3,22,cisco_ios,nonexistent\n"
	rec = doReq(h, http.MethodPost, "/api/v1/devices/import", opCookie, csvPayload, "text/csv")
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk import failed: %d %s", rec.Code, rec.Body.String())
	}
	var impResp BulkImportResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &impResp)
	if impResp.Total != 3 || impResp.Created != 1 || impResp.Failed != 2 {
		t.Fatalf("unexpected bulk import summary: %+v", impResp)
	}

	// Verify Live Rule Tester works for Admin.
	testRuleBody, _ := json.Marshal(RuleTestRequest{
		Rule: ComplianceRuleRequest{
			RuleKey:             "vty-no-telnet",
			Name:                "No Telnet",
			Severity:            "critical",
			Vendors:             []string{"cisco_ios"},
			SectionRegex:        "^line vty",
			RequireSectionMatch: true,
			MatchType:           "must_not_contain",
			Pattern:             `transport input.*telnet`,
		},
		SnapshotID: &s2.ID,
	})
	rec = doReq(h, http.MethodPost, "/api/v1/compliance/rules/test", adminCookie, string(testRuleBody), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("live rule test failed: %d %s", rec.Code, rec.Body.String())
	}
	var trResp RuleTestResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &trResp)
	if trResp.Passed || len(trResp.Citations) != 1 || trResp.Citations[0].Line != 5 {
		t.Fatalf("expected failing citation at line 5, got %+v", trResp)
	}

	// Verify audit logs recorded key actions.
	rec = doReq(h, http.MethodGet, "/api/v1/audit-logs", adminCookie, "", "")
	if rec.Code != http.StatusOK || len(st.audits) < 5 {
		t.Fatalf("expected audit logs recorded, status=%d count=%d", rec.Code, len(st.audits))
	}
}

func seedEncryptedSnapshot(t *testing.T, st *memStore, kr *crypto.KeyRing, deviceID uuid.UUID, raw string) storage.Snapshot {
	t.Helper()
	snapID := uuid.New()
	comp, err := crypto.Compress(crypto.DefaultCodec, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	kv := kr.ActiveVersion()
	enc, err := kr.EncryptWithVersion(kv, crypto.SnapshotAAD(deviceID, snapID, crypto.DefaultCodec, kv), comp)
	if err != nil {
		t.Fatal(err)
	}
	snap := storage.Snapshot{
		ID:               snapID,
		DeviceID:         deviceID,
		SHA256Hash:       collector.HashNormalized("cisco_ios", raw),
		CompressionCodec: crypto.DefaultCodec,
		EncryptedPayload: enc,
		KeyVersion:       kv,
		RawSizeBytes:     len(raw),
		LineCount:        len(strings.Split(raw, "\n")),
		ComplianceStatus: "unknown",
		CreatedAt:        time.Now().UTC(),
	}
	st.snaps[snap.ID] = snap
	return snap
}
