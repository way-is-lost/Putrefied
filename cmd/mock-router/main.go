package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/crypto/ssh"
)

type routerKind int

const (
	kindIOS routerKind = iota
	kindEOS
	kindJunos
	kindSlow
)

type serverConfig struct {
	user          string
	loginAuth     string
	enableAuth    string
	configDir     string
	authorizedEnv string
	iosPort       string
	eosPort       string
	junosPort     string
	slowPort      string
}

type routerSpec struct {
	name       string
	addr       string
	kind       routerKind
	hostname   string
	configFile string
	morePrompt string
	banner     string
}

func loadConfig() serverConfig {
	return serverConfig{
		user:          envOrDefault("MOCK_USER", "admin"),
		loginAuth:     envOrDefault("MOCK_PASS", "admin123"),
		enableAuth:    envOrDefault("MOCK_ENABLE_PASS", "enable123"),
		configDir:     envOrDefault("MOCK_CONFIG_DIR", "/configs"),
		authorizedEnv: os.Getenv("MOCK_AUTHORIZED_KEY"),
		iosPort:       normalizeListenAddr(envOrDefault("MOCK_IOS_PORT", "2201")),
		eosPort:       normalizeListenAddr(envOrDefault("MOCK_EOS_PORT", "2202")),
		junosPort:     normalizeListenAddr(envOrDefault("MOCK_JUNOS_PORT", "2203")),
		slowPort:      normalizeListenAddr(envOrDefault("MOCK_SLOW_PORT", "2204")),
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func normalizeListenAddr(portOrAddr string) string {
	if strings.Contains(portOrAddr, ":") {
		return portOrAddr
	}
	return ":" + portOrAddr
}

func generateHostSigners() ([]ssh.Signer, error) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate rsa host key: %w", err)
	}
	rsaSigner, err := ssh.NewSignerFromKey(rsaKey)
	if err != nil {
		return nil, fmt.Errorf("create rsa signer: %w", err)
	}

	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ed25519 host key: %w", err)
	}
	edSigner, err := ssh.NewSignerFromKey(edKey)
	if err != nil {
		return nil, fmt.Errorf("create ed25519 signer: %w", err)
	}

	return []ssh.Signer{rsaSigner, edSigner}, nil
}

func loadAuthorizedKeys(cfg serverConfig) []ssh.PublicKey {
	var keys []ssh.PublicKey

	parseBlob := func(blob []byte) {
		for _, rawLine := range bytes.Split(blob, []byte("\n")) {
			line := bytes.TrimSpace(rawLine)
			if len(line) == 0 || bytes.HasPrefix(line, []byte("#")) {
				continue
			}
			pub, _, _, _, err := ssh.ParseAuthorizedKey(line)
			if err == nil {
				keys = append(keys, pub)
			}
		}
	}

	if strings.TrimSpace(cfg.authorizedEnv) != "" {
		parseBlob([]byte(cfg.authorizedEnv))
	}

	candidatePaths := []string{filepath.Join(cfg.configDir, "authorized_keys")}
	if cfg.configDir != "/configs" {
		candidatePaths = append(candidatePaths, "/configs/authorized_keys")
	}

	for _, p := range candidatePaths {
		data, err := os.ReadFile(p)
		if err == nil {
			parseBlob(data)
		}
	}

	return keys
}

func buildSSHServerConfig(cfg serverConfig, signers []ssh.Signer) *ssh.ServerConfig {
	sshCfg := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, secret []byte) (*ssh.Permissions, error) {
			userMatch := subtle.ConstantTimeCompare([]byte(conn.User()), []byte(cfg.user)) == 1
			passMatch := subtle.ConstantTimeCompare(secret, []byte(cfg.loginAuth)) == 1
			if !userMatch || !passMatch {
				return nil, errors.New("authentication failed")
			}
			return &ssh.Permissions{}, nil
		},
		PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if subtle.ConstantTimeCompare([]byte(conn.User()), []byte(cfg.user)) != 1 {
				return nil, errors.New("authentication failed")
			}
			clientBytes := key.Marshal()
			for _, allowed := range loadAuthorizedKeys(cfg) {
				if key.Type() == allowed.Type() && subtle.ConstantTimeCompare(clientBytes, allowed.Marshal()) == 1 {
					return &ssh.Permissions{}, nil
				}
			}
			return nil, errors.New("public key rejected")
		},
	}

	for _, s := range signers {
		sshCfg.AddHostKey(s)
	}
	return sshCfg
}

func main() {
	cfg := loadConfig()

	signers, err := generateHostSigners()
	if err != nil {
		log.Fatalf("mock-router: failed to generate host keys: %v", err)
	}

	specs := []routerSpec{
		{
			name:       "cisco-ios",
			addr:       cfg.iosPort,
			kind:       kindIOS,
			hostname:   "mock-ios",
			configFile: "cisco_ios.cfg",
			morePrompt: " --More-- ",
			banner:     "\r\nMock Cisco IOS Device\r\nAuthorized access only!\r\n",
		},
		{
			name:       "arista-eos",
			addr:       cfg.eosPort,
			kind:       kindEOS,
			hostname:   "mock-eos",
			configFile: "arista_eos.cfg",
			morePrompt: " --More-- ",
			banner:     "\r\nMock Arista EOS Device\r\n",
		},
		{
			name:       "juniper-junos",
			addr:       cfg.junosPort,
			kind:       kindJunos,
			hostname:   "admin@mock-junos",
			configFile: "juniper_junos.cfg",
			morePrompt: "---(more)--- ",
			banner:     "\r\n--- JUNOS 22.4R3.25 Mock Router ---\r\n",
		},
		{
			name:       "cisco-ios-slow",
			addr:       cfg.slowPort,
			kind:       kindSlow,
			hostname:   "mock-slow",
			configFile: "cisco_ios.cfg",
			morePrompt: " --More-- ",
			banner:     "\r\nMock Slow Cisco IOS Device\r\n",
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	listeners := make([]net.Listener, 0, len(specs))

	for _, spec := range specs {
		ln, err := net.Listen("tcp", spec.addr)
		if err != nil {
			for _, openLn := range listeners {
				_ = openLn.Close()
			}
			log.Fatalf("mock-router: listen %s (%s): %v", spec.name, spec.addr, err)
		}
		listeners = append(listeners, ln)
		log.Printf("mock-router: %s listening on %s", spec.name, ln.Addr().String())

		wg.Add(1)
		go func(s routerSpec, l net.Listener) {
			defer wg.Done()
			serveListener(ctx, l, cfg, signers, s)
		}(spec, ln)
	}

	<-ctx.Done()
	log.Printf("mock-router: shutting down")
	for _, ln := range listeners {
		_ = ln.Close()
	}
	wg.Wait()
}

func serveListener(ctx context.Context, ln net.Listener, cfg serverConfig, signers []ssh.Signer, spec routerSpec) {
	sshCfg := buildSSHServerConfig(cfg, signers)
	for {
		tcpConn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("mock-router: %s accept error: %v", spec.name, err)
			continue
		}

		go handleConnection(ctx, tcpConn, sshCfg, cfg, spec)
	}
}

func handleConnection(ctx context.Context, tcpConn net.Conn, sshCfg *ssh.ServerConfig, cfg serverConfig, spec routerSpec) {
	sshConn, chans, reqs, err := ssh.NewServerConn(tcpConn, sshCfg)
	if err != nil {
		_ = tcpConn.Close()
		return
	}
	defer func() {
		_ = sshConn.Close()
	}()

	connCtx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()

	go func() {
		<-connCtx.Done()
		_ = sshConn.Close()
	}()

	go ssh.DiscardRequests(reqs)

	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		ch, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go handleSessionChannel(connCtx, ch, requests, cfg, spec)
	}
}

func handleSessionChannel(ctx context.Context, ch ssh.Channel, requests <-chan *ssh.Request, cfg serverConfig, spec routerSpec) {
	defer func() {
		_ = ch.Close()
	}()

	shellStarted := false
	shellDone := make(chan struct{})

	for {
		select {
		case <-ctx.Done():
			return
		case <-shellDone:
			return
		case req, ok := <-requests:
			if !ok {
				return
			}
			switch req.Type {
			case "pty-req", "env", "window-change":
				if req.WantReply {
					_ = req.Reply(true, nil)
				}
			case "shell":
				if shellStarted {
					if req.WantReply {
						_ = req.Reply(false, nil)
					}
					continue
				}
				shellStarted = true
				if req.WantReply {
					_ = req.Reply(true, nil)
				}
				go func() {
					defer close(shellDone)
					runRouterShell(ctx, ch, cfg, spec)
				}()
			default:
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}
	}
}

type routerSession struct {
	ctx        context.Context
	ch         ssh.Channel
	cfg        serverConfig
	spec       routerSpec
	privileged bool
	pageLength int
	prevCR     bool
	bytesCh    <-chan byte
	eofCh      <-chan struct{}
}

func runRouterShell(ctx context.Context, ch ssh.Channel, cfg serverConfig, spec routerSpec) {
	bytesCh := make(chan byte, 256)
	eofCh := make(chan struct{})

	go func() {
		defer close(eofCh)
		buf := make([]byte, 1024)
		for {
			n, err := ch.Read(buf)
			for i := 0; i < n; i++ {
				select {
				case bytesCh <- buf[i]:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	sess := &routerSession{
		ctx:        ctx,
		ch:         ch,
		cfg:        cfg,
		spec:       spec,
		privileged: spec.kind == kindEOS || spec.kind == kindSlow,
		pageLength: 20,
		bytesCh:    bytesCh,
		eofCh:      eofCh,
	}

	sess.writeString(spec.banner)
	sess.writeString(sess.prompt())

	for {
		line, interrupted, err := sess.readLine(true)
		if err != nil {
			return
		}
		if interrupted {
			sess.writeString(sess.prompt())
			continue
		}

		cmd := strings.TrimSpace(line)
		if cmd == "" {
			sess.writeString(sess.prompt())
			continue
		}

		if shouldExit := sess.executeCommand(cmd); shouldExit {
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: 0}))
			return
		}
	}
}

func (s *routerSession) prompt() string {
	switch s.spec.kind {
	case kindJunos:
		return s.spec.hostname + ">"
	default:
		if s.privileged {
			return s.spec.hostname + "#"
		}
		return s.spec.hostname + ">"
	}
}

func (s *routerSession) writeString(str string) {
	_, _ = io.WriteString(s.ch, str)
}

func (s *routerSession) nextByte() (byte, error) {
	select {
	case b := <-s.bytesCh:
		return b, nil
	case <-s.eofCh:
		return 0, io.EOF
	case <-s.ctx.Done():
		return 0, s.ctx.Err()
	}
}

func (s *routerSession) readLine(echo bool) (string, bool, error) {
	var buf []byte
	for {
		b, err := s.nextByte()
		if err != nil {
			return "", false, err
		}

		switch b {
		case '\r':
			s.prevCR = true
			s.writeString("\r\n")
			return string(buf), false, nil
		case '\n':
			if s.prevCR {
				s.prevCR = false
				continue
			}
			s.writeString("\r\n")
			return string(buf), false, nil
		case 0x03: // Ctrl+C
			s.prevCR = false
			if echo {
				s.writeString("^C\r\n")
			} else {
				s.writeString("\r\n")
			}
			return "", true, nil
		case 0x04: // Ctrl+D
			s.prevCR = false
			if len(buf) == 0 {
				return "", false, io.EOF
			}
		case 0x08, 0x7f: // Backspace / DEL
			s.prevCR = false
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
				if echo {
					s.writeString("\b \b")
				}
			}
		default:
			s.prevCR = false
			if b >= 0x20 && b < 0x7f {
				buf = append(buf, b)
				if echo {
					_, _ = s.ch.Write([]byte{b})
				}
			}
		}
	}
}

func (s *routerSession) executeCommand(rawCmd string) bool {
	fields := strings.Fields(rawCmd)
	if len(fields) == 0 {
		s.writeString(s.prompt())
		return false
	}

	normalized := strings.ToLower(strings.Join(fields, " "))

	if normalized == "exit" || normalized == "quit" {
		return true
	}

	if s.spec.kind == kindJunos {
		s.executeJunosCommand(normalized)
		return false
	}

	s.executeCiscoLikeCommand(normalized, fields)
	return false
}

func (s *routerSession) executeCiscoLikeCommand(normalized string, fields []string) {
	switch {
	case normalized == "enable":
		if s.privileged {
			s.writeString(s.prompt())
			return
		}
		s.writeString("Password:")
		secret, interrupted, err := s.readLine(false)
		if err != nil {
			return
		}
		if interrupted {
			s.writeString(s.prompt())
			return
		}
		if subtle.ConstantTimeCompare([]byte(secret), []byte(s.cfg.enableAuth)) == 1 {
			s.privileged = true
			s.writeString(s.prompt())
			return
		}
		s.writeString("% Bad secrets\r\n")
		s.writeString(s.prompt())

	case normalized == "disable":
		s.privileged = false
		s.writeString(s.prompt())

	case isTerminalLengthCmd(fields):
		n, err := strconv.Atoi(fields[2])
		if err != nil || n < 0 {
			s.writeString("% Invalid input detected at '^' marker.\r\n")
			s.writeString(s.prompt())
			return
		}
		s.pageLength = n
		s.writeString(s.prompt())

	case isTerminalWidthCmd(fields):
		if _, err := strconv.Atoi(fields[2]); err != nil {
			s.writeString("% Invalid input detected at '^' marker.\r\n")
			s.writeString(s.prompt())
			return
		}
		s.writeString(s.prompt())

	case normalized == "show running-config" || normalized == "show run":
		if s.spec.kind == kindSlow {
			// Intentionally hang until SSH channel or connection closes.
			select {
			case <-s.eofCh:
			case <-s.ctx.Done():
			}
			return
		}
		s.serveConfigOutput()

	default:
		s.writeString("% Invalid input detected at '^' marker.\r\n")
		s.writeString(s.prompt())
	}
}

func (s *routerSession) executeJunosCommand(normalized string) {
	fields := strings.Fields(normalized)
	switch {
	case normalized == "show configuration | display set":
		s.serveConfigOutput()

	case len(fields) == 4 && fields[0] == "set" && fields[1] == "cli" && fields[2] == "screen-length":
		n, err := strconv.Atoi(fields[3])
		if err != nil || n < 0 {
			s.writeString("error: invalid numeric value\r\n")
			s.writeString(s.prompt())
			return
		}
		s.pageLength = n
		s.writeString(s.prompt())

	case len(fields) == 4 && fields[0] == "set" && fields[1] == "cli" && fields[2] == "screen-width":
		if _, err := strconv.Atoi(fields[3]); err != nil {
			s.writeString("error: invalid numeric value\r\n")
			s.writeString(s.prompt())
			return
		}
		s.writeString(s.prompt())

	case len(fields) == 4 && fields[0] == "set" && fields[1] == "cli" && fields[2] == "complete-on-space":
		s.writeString(s.prompt())

	default:
		s.writeString("error: unknown command: " + normalized + "\r\n")
		s.writeString(s.prompt())
	}
}

func isTerminalLengthCmd(fields []string) bool {
	if len(fields) != 3 {
		return false
	}
	f0 := strings.ToLower(fields[0])
	f1 := strings.ToLower(fields[1])
	return (f0 == "term" || f0 == "terminal") && (f1 == "len" || f1 == "length")
}

func isTerminalWidthCmd(fields []string) bool {
	if len(fields) != 3 {
		return false
	}
	f0 := strings.ToLower(fields[0])
	f1 := strings.ToLower(fields[1])
	return (f0 == "term" || f0 == "terminal") && (f1 == "wid" || f1 == "width")
}

func (s *routerSession) serveConfigOutput() {
	cfgPath := filepath.Join(s.cfg.configDir, s.spec.configFile)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		s.writeString(fmt.Sprintf("%% Error reading config %s: %v\r\n", s.spec.configFile, err))
		s.writeString(s.prompt())
		return
	}

	normalized := strings.ReplaceAll(string(raw), "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	lines := strings.Split(normalized, "\n")

	if s.pageLength == 0 || len(lines) <= s.pageLength {
		for _, l := range lines {
			s.writeString(l + "\r\n")
		}
		s.writeString(s.prompt())
		return
	}

	clearMore := "\r" + strings.Repeat(" ", len(s.spec.morePrompt)) + "\r"
	idx := 0
	linesRemainingInPage := s.pageLength

	for idx < len(lines) {
		s.writeString(lines[idx] + "\r\n")
		idx++
		linesRemainingInPage--

		if idx >= len(lines) {
			break
		}
		if linesRemainingInPage > 0 {
			continue
		}

		s.writeString(s.spec.morePrompt)
		for {
			b, err := s.nextByte()
			if err != nil {
				return
			}
			switch b {
			case ' ':
				s.writeString(clearMore)
				linesRemainingInPage = s.pageLength
				goto nextChunk
			case '\r', '\n':
				s.writeString(clearMore)
				linesRemainingInPage = 1
				goto nextChunk
			case 'q', 'Q', 0x03:
				s.writeString(clearMore)
				s.writeString("\r\n")
				s.writeString(s.prompt())
				return
			}
		}
	nextChunk:
	}

	s.writeString(s.prompt())
}
