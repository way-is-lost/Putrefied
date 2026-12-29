package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"putrefied/internal/storage"
	"putrefied/internal/topology"
)

const (
	probeCount   = 3
	probeTimeout = 2 * time.Second
	labIOSConfig = "cisco_ios.cfg"
	secureVTY    = "transport input ssh"
	insecureVTY  = "transport input telnet"
)

// handleTopology builds a Layer 3 map from the latest stored snapshot of every device.
// It returns interface names and addresses only, so it is safe for the auditor role.
func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	devs, _, err := s.store.ListDevices(r.Context(), storage.DeviceFilter{Limit: 5000})
	if err != nil {
		s.logger.Error("topology: list devices failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load devices", nil)
		return
	}
	snaps, err := s.store.ListLatestSnapshotsForCompliance(r.Context(), false)
	if err != nil {
		s.logger.Error("topology: list snapshots failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load snapshots", nil)
		return
	}
	configs := make(map[uuid.UUID]string, len(snaps))
	for i := range snaps {
		text, err := s.decryptSnapshotText(&snaps[i])
		if err != nil {
			s.logger.Error("topology: decrypt snapshot failed", "snapshot_id", snaps[i].ID, "error", err)
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to decrypt snapshot", nil)
			return
		}
		configs[snaps[i].DeviceID] = text
	}
	input := make([]topology.Device, len(devs))
	for i, d := range devs {
		input[i] = topology.Device{ID: d.ID.String(), Name: d.Name, Vendor: d.Vendor, Config: configs[d.ID]}
	}
	writeJSON(w, http.StatusOK, topology.Build(input))
}

// ReachabilityResponse reports TCP handshake probes against a device's SSH port.
type ReachabilityResponse struct {
	Reachable   bool      `json:"reachable"`
	Sent        int       `json:"sent"`
	Received    int       `json:"received"`
	LossPercent float64   `json:"loss_percent"`
	RTTMs       []float64 `json:"rtt_ms"`
	AvgRTTMs    float64   `json:"avg_rtt_ms"`
	SSHBanner   string    `json:"ssh_banner,omitempty"`
	Error       string    `json:"error,omitempty"`
}

// handleReachability times TCP three-way handshakes to separate network faults from SSH login faults.
func (s *Server) handleReachability(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid device ID", nil)
		return
	}
	dev, err := s.store.GetDevice(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load device", nil)
		return
	}
	res := probeTCP(r.Context(), net.JoinHostPort(dev.Host, strconv.Itoa(dev.Port)))
	s.audit(r.Context(), r, "device.reachability", "device", id.String(), map[string]any{"reachable": res.Reachable})
	writeJSON(w, http.StatusOK, res)
}

func probeTCP(ctx context.Context, addr string) ReachabilityResponse {
	res := ReachabilityResponse{Sent: probeCount, RTTMs: []float64{}}
	dialer := net.Dialer{Timeout: probeTimeout}
	var sum float64
	for range probeCount {
		start := time.Now()
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			res.Error = err.Error()
			continue
		}
		ms := float64(time.Since(start).Microseconds()) / 1000
		res.RTTMs = append(res.RTTMs, ms)
		sum += ms
		if res.SSHBanner == "" {
			_ = conn.SetReadDeadline(time.Now().Add(probeTimeout))
			buf := make([]byte, 255)
			n, _ := conn.Read(buf)
			line, _, _ := strings.Cut(string(buf[:n]), "\n")
			if strings.HasPrefix(line, "SSH-") {
				res.SSHBanner = strings.ToValidUTF8(strings.TrimSpace(line), "")
			}
		}
		_ = conn.Close()
	}
	res.Received = len(res.RTTMs)
	res.LossPercent = float64(res.Sent-res.Received) / float64(res.Sent) * 100
	if res.Received > 0 {
		res.Reachable = true
		res.AvgRTTMs = sum / float64(res.Received)
	}
	return res
}

func (s *Server) handleLabStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": s.labConfigDir != ""})
}

// handleLabScenario edits the simulated Cisco router's own config file. It never touches a
// real device, and is unavailable unless the server runs in demo mode.
func (s *Server) handleLabScenario(w http.ResponseWriter, r *http.Request) {
	if s.labConfigDir == "" {
		writeError(w, http.StatusNotFound, "LAB_DISABLED", "lab scenarios are only available in demo mode", nil)
		return
	}
	var req struct {
		Scenario string `json:"scenario"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	from, to := secureVTY, insecureVTY
	switch req.Scenario {
	case "telnet":
	case "restore":
		from, to = insecureVTY, secureVTY
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "scenario must be telnet or restore", nil)
		return
	}
	if err := replaceInFile(filepath.Join(s.labConfigDir, labIOSConfig), from, to); err != nil {
		s.logger.Error("lab scenario failed", "error", err)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to change simulated router", nil)
		return
	}
	s.audit(r.Context(), r, "lab.scenario", "lab", req.Scenario, nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Scenario})
}

func replaceInFile(path, from, to string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // Path is built from server configuration, not user input.
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.ReplaceAll(string(raw), from, to)), 0o600); err != nil {
		return err
	}
	// Rename is atomic, so a router session never reads a half-written file.
	return os.Rename(tmp, path)
}
