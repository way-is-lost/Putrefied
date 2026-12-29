package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"putrefied/internal/storage"
	"putrefied/internal/topology"
)

func TestLoginLimiterBlocksThenExpires(t *testing.T) {
	l := newLoginLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }
	for range maxFailuresPerPair {
		if l.retryAfter("admin", "1.1.1.1") != 0 {
			t.Fatal("blocked too early")
		}
		l.fail("admin", "1.1.1.1")
	}
	if l.retryAfter("admin", "1.1.1.1") == 0 {
		t.Fatal("expected block after repeated failures")
	}
	if l.retryAfter("admin", "2.2.2.2") != 0 {
		t.Fatal("another address must not be blocked")
	}
	now = now.Add(loginWindow + time.Second)
	if l.retryAfter("admin", "1.1.1.1") != 0 {
		t.Fatal("block must expire")
	}
}

func TestLoginReturns429(t *testing.T) {
	srv, _, _ := newTestAPI(t)
	body := `{"username":"admin_user","password":"wrong"}`
	for range maxFailuresPerPair {
		if rec := doReq(srv.Handler(), http.MethodPost, "/api/v1/auth/login", nil, body, "application/json"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", rec.Code)
		}
	}
	rec := doReq(srv.Handler(), http.MethodPost, "/api/v1/auth/login", nil, body, "application/json")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", rec.Code)
	}
}

func TestTopologyEndpointIsAuditorSafe(t *testing.T) {
	srv, st, kr := newTestAPI(t)
	cred, err := st.CreateCredential(context.Background(), storage.CredentialProfile{ID: uuid.New(), Name: "c"})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := st.CreateDevice(context.Background(), storage.Device{ID: uuid.New(), CredentialProfileID: cred.ID, Name: "r1", Host: "h", Port: 22, Vendor: "cisco_ios"})
	if err != nil {
		t.Fatal(err)
	}
	seedEncryptedSnapshot(t, st, kr, dev.ID, "enable secret 5 TOPSECRET\ninterface Gi0/0\n ip address 10.0.0.1 255.255.255.0\n")
	rec := doReq(srv.Handler(), http.MethodGet, "/api/v1/network/topology", loginCookie(t, srv.Handler(), "auditor_user", "SecretPass123!"), "", "")
	var m topology.Map
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d err %v", rec.Code, err)
	}
	if len(m.Subnets) != 1 || m.Subnets[0].Network != "10.0.0.0/24" || strings.Contains(rec.Body.String(), "TOPSECRET") {
		t.Fatalf("unexpected topology: %s", rec.Body.String())
	}
}

func TestProbeTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("SSH-2.0-Test\r\n"))
			_ = c.Close()
		}
	}()
	up := probeTCP(context.Background(), ln.Addr().String())
	if !up.Reachable || up.Received != probeCount || up.SSHBanner != "SSH-2.0-Test" {
		t.Fatalf("unexpected: %+v", up)
	}
	_ = ln.Close()
	if down := probeTCP(context.Background(), ln.Addr().String()); down.Reachable || down.LossPercent != 100 {
		t.Fatalf("unexpected: %+v", down)
	}
}

func TestLabScenarioGuards(t *testing.T) {
	srv, _, _ := newTestAPI(t)
	h := srv.Handler()
	admin := loginCookie(t, h, "admin_user", "SecretPass123!")
	body := `{"scenario":"telnet"}`
	if rec := doReq(h, http.MethodPost, "/api/v1/lab/scenario", admin, body, "application/json"); rec.Code != http.StatusNotFound {
		t.Fatalf("lab must be off by default, got %d", rec.Code)
	}
	srv.labConfigDir = t.TempDir()
	file := filepath.Join(srv.labConfigDir, labIOSConfig)
	if err := os.WriteFile(file, []byte("line vty 0 4\n transport input ssh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	op := loginCookie(t, h, "operator_user", "SecretPass123!")
	if rec := doReq(h, http.MethodPost, "/api/v1/lab/scenario", op, body, "application/json"); rec.Code != http.StatusForbidden {
		t.Fatalf("operator must be refused, got %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/v1/lab/scenario", admin, body, "application/json"); rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
	if raw, _ := os.ReadFile(file); !strings.Contains(string(raw), insecureVTY) {
		t.Fatalf("config unchanged: %s", raw)
	}
}

func TestSPAFallbackAndUnknownAPI(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := NewServer(ServerConfig{Store: newMemStore(), WebDir: dir}).Handler()
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/", 200}, {http.MethodHead, "/", 200}, {http.MethodGet, "/devices/abc", 200},
		{http.MethodGet, "/../../etc/passwd", 400}, {http.MethodGet, "/api/v1/nope", 404},
	} {
		if rec := doReq(h, tc.method, tc.path, nil, "", ""); rec.Code != tc.want || strings.Contains(rec.Body.String(), "root:") {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestCSRFBehindHostRewritingProxy(t *testing.T) {
	srv, _, _ := newTestAPI(t)
	for site, want := range map[string]int{"same-origin": 200, "cross-site": 403, "": 403} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/api/v1/auth/login",
			strings.NewReader(`{"username":"admin_user","password":"SecretPass123!"}`))
		req.Header.Set("Origin", "https://demo-8080.app.github.dev")
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Sec-Fetch-Site %q: got %d want %d", site, rec.Code, want)
		}
	}
}
