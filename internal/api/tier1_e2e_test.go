//go:build e2e

package api_test

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"putrefied/internal/api"
	"putrefied/internal/storage"
)

type e2eClient struct {
	baseURL string
	http    *http.Client
}

func newE2EClient(t *testing.T, baseURL string) *e2eClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &e2eClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // Caddy internal TLS cert in Tier-1 lab.
			},
		},
	}
}

func (c *e2eClient) do(t *testing.T, method, path string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s body: %v", method, path, err)
	}
	return resp.StatusCode, raw
}

func (c *e2eClient) login(t *testing.T, username, password string) {
	t.Helper()
	code, raw := c.do(t, http.MethodPost, "/api/v1/auth/login", api.LoginRequest{
		Username: username,
		Password: password,
	})
	if code != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", username, code, string(raw))
	}
}

func waitForJob(t *testing.T, c *e2eClient, jobID int64, timeout time.Duration) storage.BackupJob {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		code, raw := c.do(t, http.MethodGet, fmt.Sprintf("/api/v1/jobs/%d", jobID), nil)
		if code != http.StatusOK {
			t.Fatalf("get job %d failed (%d): %s", jobID, code, string(raw))
		}
		var job storage.BackupJob
		if err := json.Unmarshal(raw, &job); err != nil {
			t.Fatal(err)
		}
		if job.Status == "succeeded" || job.Status == "failed" || job.Status == "skipped_locked" {
			return job
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %d", jobID)
	return storage.BackupJob{}
}

func TestTier1LiveStack(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("PUTREFIED_E2E_URL"))
	if baseURL == "" {
		baseURL = "https://localhost"
	}
	adminUser := envOr("INITIAL_ADMIN_USER", "admin")
	adminPass := envOr("INITIAL_ADMIN_PASS", "ChangeMeNow123!")

	adminClient := newE2EClient(t, baseURL)
	adminClient.login(t, adminUser, adminPass)

	// Ensure clean slate for mock-routers lab ports even across repeated test runs.
	if listCode, listRaw := adminClient.do(t, http.MethodGet, "/api/v1/devices?limit=200", nil); listCode == http.StatusOK {
		var listEnv api.ListEnvelope[storage.Device]
		if err := json.Unmarshal(listRaw, &listEnv); err == nil {
			for _, d := range listEnv.Items {
				if d.Host == "mock-routers" {
					_, _ = adminClient.do(t, http.MethodDelete, "/api/v1/devices/"+d.ID.String(), nil)
				}
			}
		}
	}

	// 1. Create valid credential profile & bad credential profile.
	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%100000)
	code, raw := adminClient.do(t, http.MethodPost, "/api/v1/credentials", api.CredentialRequest{
		Name:         "e2e-lab-cred-" + suffix,
		Username:     "admin",
		AuthType:     "password",
		Secret:       "admin123",
		EnableSecret: "enable123",
	})
	if code != http.StatusCreated {
		t.Fatalf("create cred failed (%d): %s", code, string(raw))
	}
	if strings.Contains(string(raw), "admin123") || strings.Contains(string(raw), "enable123") {
		t.Fatalf("credential response leaked secret: %s", string(raw))
	}
	var goodCred api.CredentialDTO
	_ = json.Unmarshal(raw, &goodCred)

	code, raw = adminClient.do(t, http.MethodPost, "/api/v1/credentials", api.CredentialRequest{
		Name:     "e2e-bad-cred-" + suffix,
		Username: "admin",
		AuthType: "password",
		Secret:   "wrong-password",
	})
	if code != http.StatusCreated {
		t.Fatalf("create bad cred failed (%d): %s", code, string(raw))
	}
	var badCred api.CredentialDTO
	_ = json.Unmarshal(raw, &badCred)

	// 2. First test bad-auth fail-fast on :2201, then delete and register good IOS/EOS/Junos devices.
	createDev := func(name, host string, port int, vendor string, credID string) storage.Device {
		c, b := adminClient.do(t, http.MethodPost, "/api/v1/devices", map[string]any{
			"name":                  name,
			"host":                  host,
			"port":                  port,
			"vendor":                vendor,
			"credential_profile_id": credID,
			"poll_interval_seconds": 3600,
			"enabled":               true,
			"allow_legacy_ssh":      false,
		})
		if c != http.StatusCreated {
			t.Fatalf("create device %s failed (%d): %s", name, c, string(b))
		}
		var d storage.Device
		_ = json.Unmarshal(b, &d)
		return d
	}

	badAuthDev := createDev("e2e-badauth-"+suffix, "mock-routers", 2201, "cisco_ios", badCred.ID.String())
	c, b := adminClient.do(t, http.MethodPost, "/api/v1/devices/"+badAuthDev.ID.String()+"/backup", nil)
	if c != http.StatusAccepted {
		t.Fatalf("badAuth backup trigger HTTP %d: %s", c, string(b))
	}
	var badJob storage.BackupJob
	_ = json.Unmarshal(b, &badJob)
	badDone := waitForJob(t, adminClient, badJob.ID, 20*time.Second)
	if badDone.Status != "failed" || badDone.ErrorCode != "auth_failed" || badDone.Attempt != 1 {
		t.Fatalf("expected fail-fast auth_failed at attempt 1, got: %+v", badDone)
	}
	if delCode, delBody := adminClient.do(t, http.MethodDelete, "/api/v1/devices/"+badAuthDev.ID.String(), nil); delCode != http.StatusOK {
		t.Fatalf("delete badAuth device HTTP %d: %s", delCode, string(delBody))
	}

	iosDev := createDev("e2e-ios-"+suffix, "mock-routers", 2201, "cisco_ios", goodCred.ID.String())
	eosDev := createDev("e2e-eos-"+suffix, "mock-routers", 2202, "arista_eos", goodCred.ID.String())
	junosDev := createDev("e2e-junos-"+suffix, "mock-routers", 2203, "juniper_junos", goodCred.ID.String())
	t.Cleanup(func() {
		for _, id := range []string{iosDev.ID.String(), eosDev.ID.String(), junosDev.ID.String()} {
			_, _ = adminClient.do(t, http.MethodDelete, "/api/v1/devices/"+id, nil)
		}
		_, _ = adminClient.do(t, http.MethodDelete, "/api/v1/credentials/"+goodCred.ID.String(), nil)
		_, _ = adminClient.do(t, http.MethodDelete, "/api/v1/credentials/"+badCred.ID.String(), nil)
	})

	// 3. Test SSH across IOS, EOS, Junos.
	for _, dev := range []storage.Device{iosDev, eosDev, junosDev} {
		c, b := adminClient.do(t, http.MethodPost, "/api/v1/devices/"+dev.ID.String()+"/test-ssh", nil)
		if c != http.StatusOK {
			t.Fatalf("test-ssh %s HTTP %d: %s", dev.Name, c, string(b))
		}
		var tr api.TestSSHResponse
		_ = json.Unmarshal(b, &tr)
		if !tr.Success {
			t.Fatalf("test-ssh %s expected success, got: %+v", dev.Name, tr)
		}
	}

	// 4. First backup of Cisco IOS -> Snapshot #1, compliant.
	c, b = adminClient.do(t, http.MethodPost, "/api/v1/devices/"+iosDev.ID.String()+"/backup", nil)
	if c != http.StatusAccepted {
		t.Fatalf("backup #1 HTTP %d: %s", c, string(b))
	}
	var j1 storage.BackupJob
	_ = json.Unmarshal(b, &j1)
	j1Done := waitForJob(t, adminClient, j1.ID, 20*time.Second)
	if j1Done.Status != "succeeded" || j1Done.Changed == nil || !*j1Done.Changed || j1Done.SnapshotID == nil {
		t.Fatalf("expected changed=true snapshot #1, got: %+v", j1Done)
	}
	snap1ID := *j1Done.SnapshotID

	// 5. Second backup with unchanged config -> changed=false, snapshot count remains 1.
	c, b = adminClient.do(t, http.MethodPost, "/api/v1/devices/"+iosDev.ID.String()+"/backup", nil)
	if c != http.StatusAccepted {
		t.Fatalf("backup unchanged HTTP %d: %s", c, string(b))
	}
	var j2 storage.BackupJob
	_ = json.Unmarshal(b, &j2)
	j2Done := waitForJob(t, adminClient, j2.ID, 20*time.Second)
	if j2Done.Status != "succeeded" || j2Done.Changed == nil || *j2Done.Changed {
		t.Fatalf("expected changed=false on unchanged poll, got: %+v", j2Done)
	}
	c, b = adminClient.do(t, http.MethodGet, "/api/v1/devices/"+iosDev.ID.String()+"/snapshots", nil)
	if c != http.StatusOK {
		t.Fatalf("list snapshots HTTP %d: %s", c, string(b))
	}
	var snapList api.ListEnvelope[api.SnapshotMetaDTO]
	_ = json.Unmarshal(b, &snapList)
	if snapList.Total != 1 {
		t.Fatalf("expected 1 snapshot after unchanged poll, got %d", snapList.Total)
	}

	// 6. Mutate bind-mounted cisco_ios.cfg -> backup -> Snapshot #2 with diff stats & compliance flip!
	cfgPath := filepath.Join("..", "..", "testdata", "configs", "cisco_ios.cfg")
	origBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read %s: %v", cfgPath, err)
	}
	t.Cleanup(func() {
		_ = os.WriteFile(cfgPath, origBytes, 0o644)
	})

	origStr := string(origBytes)
	mutated := strings.Replace(origStr, "line vty 5 15\n login local\n transport input ssh", "line vty 5 15\n login local\n transport input telnet", 1)
	if mutated == origStr {
		mutated = strings.Replace(origStr, "line vty 5 15\r\n login local\r\n transport input ssh", "line vty 5 15\r\n login local\r\n transport input telnet", 1)
	}
	if mutated == origStr {
		t.Fatalf("could not locate line vty 5 15 block in %s", cfgPath)
	}
	if err := os.WriteFile(cfgPath, []byte(mutated), 0o644); err != nil {
		t.Fatalf("write mutated %s: %v", cfgPath, err)
	}

	c, b = adminClient.do(t, http.MethodPost, "/api/v1/devices/"+iosDev.ID.String()+"/backup", nil)
	if c != http.StatusAccepted {
		t.Fatalf("backup mutated HTTP %d: %s", c, string(b))
	}
	var j3 storage.BackupJob
	_ = json.Unmarshal(b, &j3)
	j3Done := waitForJob(t, adminClient, j3.ID, 20*time.Second)
	if j3Done.Status != "succeeded" || j3Done.Changed == nil || !*j3Done.Changed || j3Done.SnapshotID == nil {
		t.Fatalf("expected snapshot #2 created after config mutation, got: %+v", j3Done)
	}
	snap2ID := *j3Done.SnapshotID

	c, b = adminClient.do(t, http.MethodGet, "/api/v1/snapshots/"+snap2ID.String(), nil)
	if c != http.StatusOK {
		t.Fatalf("get snap2 HTTP %d: %s", c, string(b))
	}
	var snap2Detail api.SnapshotDetailDTO
	_ = json.Unmarshal(b, &snap2Detail)
	if snap2Detail.Snapshot.LinesAdded < 1 || snap2Detail.Snapshot.LinesRemoved < 1 {
		t.Fatalf("expected non-zero diff stats on snap2, got +%d/-%d", snap2Detail.Snapshot.LinesAdded, snap2Detail.Snapshot.LinesRemoved)
	}
	if snap2Detail.Snapshot.ComplianceStatus != "non_compliant" {
		t.Fatalf("expected snap2 non_compliant, got %q", snap2Detail.Snapshot.ComplianceStatus)
	}

	// Verify exact section + raw line citation for line vty 5 15!
	foundVTY515Citation := false
	for _, res := range snap2Detail.ComplianceResults {
		if !res.Passed {
			for _, cit := range res.Details {
				if cit.Section == "line vty 5 15" && cit.Line > 0 {
					foundVTY515Citation = true
				}
			}
		}
	}
	if !foundVTY515Citation {
		t.Fatalf("expected failing citation on section 'line vty 5 15', got: %+v", snap2Detail.ComplianceResults)
	}

	// 7. Auditor RBAC: redacted view/diff with preserved lines + 403 on .cfg download.
	auditorName := "auditor_e2e_" + suffix
	c, b = adminClient.do(t, http.MethodPost, "/api/v1/users", api.CreateUserRequest{
		Username: auditorName,
		Password: "AuditorPass123!",
		Role:     "auditor",
	})
	if c != http.StatusCreated {
		t.Fatalf("create auditor HTTP %d: %s", c, string(b))
	}

	auditorClient := newE2EClient(t, baseURL)
	auditorClient.login(t, auditorName, "AuditorPass123!")

	c, b = auditorClient.do(t, http.MethodGet, "/api/v1/snapshots/"+snap2ID.String(), nil)
	if c != http.StatusOK {
		t.Fatalf("auditor view snap2 HTTP %d: %s", c, string(b))
	}
	var audSnap api.SnapshotDetailDTO
	_ = json.Unmarshal(b, &audSnap)
	if !audSnap.Redacted || !strings.Contains(audSnap.ConfigText, "[REDACTED]") || strings.Contains(audSnap.ConfigText, "CorpReadOnly") {
		t.Fatalf("auditor snapshot not properly redacted: redacted=%v", audSnap.Redacted)
	}
	if len(strings.Split(audSnap.ConfigText, "\n")) != len(strings.Split(snap2Detail.ConfigText, "\n")) {
		t.Fatal("auditor redaction changed line count")
	}

	c, b = auditorClient.do(t, http.MethodGet, "/api/v1/snapshots/diff?from="+snap1ID.String()+"&to="+snap2ID.String(), nil)
	if c != http.StatusOK {
		t.Fatalf("auditor diff HTTP %d: %s", c, string(b))
	}
	var audDiff api.SnapshotDiffResponse
	_ = json.Unmarshal(b, &audDiff)
	if !audDiff.Redacted || strings.Contains(audDiff.ToText, "CorpReadOnly") {
		t.Fatalf("auditor diff leaked secret or missing redacted flag")
	}

	c, _ = auditorClient.do(t, http.MethodGet, "/api/v1/snapshots/"+snap2ID.String()+"/download", nil)
	if c != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for auditor .cfg download, got %d", c)
	}

	// 8. CLI reset-password immediately revokes active auditor session!
	cmd := exec.Command("docker", "compose", "exec", "-T", "backend", "/usr/local/bin/putrefied", "reset-password", "--user", auditorName, "--password", "NewAuditorPass999!")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cli reset-password failed: %v\n%s", err, string(out))
	}

	c, _ = auditorClient.do(t, http.MethodGet, "/api/v1/auth/me", nil)
	if c != http.StatusUnauthorized {
		t.Fatalf("expected 401 after CLI password reset invalidated sessions, got %d", c)
	}
}

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
