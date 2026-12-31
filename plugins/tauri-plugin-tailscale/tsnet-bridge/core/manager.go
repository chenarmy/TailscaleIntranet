package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/tsnet"
)

// StartRequest configures the embedded tsnet node.
type StartRequest struct {
	StateDir string `json:"stateDir"`
	Hostname string `json:"hostname"`
	AuthKey  string `json:"authKey,omitempty"`
}

// PeerInfo is a simplified Tailscale peer summary returned to the app UI.
type PeerInfo struct {
	Name    string   `json:"name"`
	DNSName string   `json:"dnsName"`
	IPs     []string `json:"ips"`
	OS      string   `json:"os"`
	Online  bool     `json:"online"`
}

// StatusSnapshot is the JSON payload returned across FFI / localhost HTTP.
type StatusSnapshot struct {
	Connected         bool       `json:"connected"`
	Running           bool       `json:"running"`
	NeedsLogin        bool       `json:"needsLogin"`
	BackendState      string     `json:"backendState"`
	AuthURL           string     `json:"authUrl,omitempty"`
	ProxyPort         int        `json:"proxyPort"`
	NodeName          string     `json:"nodeName,omitempty"`
	KeyExpiry         string     `json:"keyExpiry,omitempty"`
	KeyExpiryDisabled bool       `json:"keyExpiryDisabled,omitempty"`
	KeyExpired        bool       `json:"keyExpired,omitempty"`
	IPs               []string   `json:"ips"`
	Peers             []PeerInfo `json:"peers"`
	Error             string     `json:"error,omitempty"`
}

// Manager owns the singleton embedded tsnet.Server and its persistent loopback proxy.
type Manager struct {
	mu                sync.Mutex
	srv               *tsnet.Server
	lc                *local.Client
	proxy             *ProxyServer
	cancelWatch       context.CancelFunc
	stateDir          string
	hostname          string
	backendState      string
	authURL           string
	nodeName          string
	keyExpiry         string
	keyExpiryDisabled bool
	keyExpired        bool
	ips               []string
	peers             []PeerInfo
	lastErr           string
	loginStarted      bool
	notifyCh          chan struct{}
}

// DefaultManager is the process-wide embedded Tailscale manager.
var DefaultManager = NewManager()

func NewManager() *Manager {
	return &Manager{
		backendState: "Stopped",
		ips:          []string{},
		peers:        []PeerInfo{},
		notifyCh:     make(chan struct{}, 1),
	}
}

func (m *Manager) signalLocked() {
	select {
	case m.notifyCh <- struct{}{}:
	default:
	}
}

// ensureProxyLocked keeps a single loopback proxy port alive across disconnect/reconnect
// cycles so WKWebView/WebView proxy pools never point at a closed ephemeral port.
func (m *Manager) ensureProxyLocked() error {
	if m.proxy != nil {
		return nil
	}
	proxy, err := NewProxyServer(func(ctx context.Context, network, addr string) (net.Conn, error) {
		return m.dialViaTsnet(ctx, network, addr)
	})
	if err != nil {
		return err
	}
	m.proxy = proxy
	return nil
}

func (m *Manager) dialViaTsnet(ctx context.Context, network, addr string) (net.Conn, error) {
	m.mu.Lock()
	srv := m.srv
	m.mu.Unlock()
	if srv == nil {
		return nil, errors.New("embedded Tailscale is not running")
	}
	return srv.Dial(ctx, network, addr)
}

// Start brings up the embedded tsnet server and ensures the stable loopback proxy is running.
func (m *Manager) Start(req StartRequest) StatusSnapshot {
	m.mu.Lock()

	stateDir := strings.TrimSpace(req.StateDir)
	if stateDir == "" {
		stateDir = m.stateDir
	}
	if stateDir == "" {
		stateDir = filepath.Join(os.TempDir(), "tailscale-intranet-tsnet")
	}
	hostname := strings.TrimSpace(req.Hostname)
	if hostname == "" {
		hostname = m.hostname
	}
	if hostname == "" {
		hostname = "tailscale-intranet"
	}
	authKey := strings.TrimSpace(req.AuthKey)

	// If already running with no new authKey, return current status (or re-trigger login URL if needed).
	if m.srv != nil && authKey == "" {
		needTrigger := m.backendState == "NeedsLogin" && m.authURL == "" && !m.loginStarted
		srv := m.srv
		lc := m.lc
		if needTrigger {
			m.loginStarted = true
		}
		m.mu.Unlock()
		if needTrigger && lc != nil {
			go func() {
				defer m.recoverGoroutine(srv, "start login")
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_ = lc.StartLoginInteractive(ctx)
			}()
		}
		m.waitForInitialState(4000 * time.Millisecond)
		return m.Status()
	}

	// If restarting (e.g. user supplied a fresh authKey), close previous tsnet instance first.
	if m.srv != nil {
		m.stopLocked()
	}

	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		m.lastErr = fmt.Sprintf("create state dir: %v", err)
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap
	}
	prepareProcessDirs(stateDir)

	if err := m.ensureProxyLocked(); err != nil {
		m.backendState = "Stopped"
		m.lastErr = fmt.Sprintf("local proxy start: %v", err)
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap
	}

	m.stateDir = stateDir
	m.hostname = hostname
	m.lastErr = ""
	m.authURL = ""
	m.loginStarted = false
	m.keyExpiry = ""
	m.keyExpiryDisabled = false
	m.keyExpired = false
	m.backendState = "Starting"

	srv := &tsnet.Server{
		Dir:       stateDir,
		Hostname:  hostname,
		AuthKey:   authKey,
		Ephemeral: false,
		Logf:      func(string, ...any) {},
		UserLogf:  func(string, ...any) {},
	}

	if err := startServerSafe(srv); err != nil {
		m.backendState = "Stopped"
		m.lastErr = fmt.Sprintf("tsnet start: %v", err)
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap
	}

	lc, err := srv.LocalClient()
	if err != nil {
		_ = srv.Close()
		m.backendState = "Stopped"
		m.lastErr = fmt.Sprintf("tsnet local client: %v", err)
		snap := m.snapshotLocked()
		m.mu.Unlock()
		return snap
	}

	watchCtx, cancelWatch := context.WithCancel(context.Background())
	m.srv = srv
	m.lc = lc
	m.cancelWatch = cancelWatch
	m.mu.Unlock()

	// Enable subnet routes (RouteAll) so LAN devices behind Tailscale subnet routers work.
	go func() {
		defer m.recoverGoroutine(srv, "edit prefs")
		ctx, cancel := context.WithTimeout(watchCtx, 10*time.Second)
		defer cancel()
		_, _ = lc.EditPrefs(ctx, &ipn.MaskedPrefs{
			Prefs: ipn.Prefs{
				RouteAll: true,
			},
			RouteAllSet: true,
		})
	}()

	go m.watchBus(watchCtx, srv, lc, authKey != "")

	m.waitForInitialState(4000 * time.Millisecond)
	return m.Status()
}

func (m *Manager) waitForInitialState(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		ready := (m.backendState == "Running" && len(m.ips) > 0) || m.keyExpired || m.authURL != "" || m.lastErr != ""
		ch := m.notifyCh
		m.mu.Unlock()
		if ready {
			return
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return
		}
		select {
		case <-ch:
		case <-time.After(minDuration(rem, 150*time.Millisecond)):
		}
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func prepareProcessDirs(stateDir string) {
	logsDir := filepath.Join(stateDir, "logs")
	cacheDir := filepath.Join(stateDir, "cache")
	configDir := filepath.Join(stateDir, "config")
	tmpDir := filepath.Join(stateDir, "tmp")

	for _, dir := range []string{logsDir, cacheDir, configDir, tmpDir} {
		_ = os.MkdirAll(dir, 0o700)
	}

	// Tailscale's logpolicy.LogsDir panics with "no safe place found to store log state"
	// on Android when TS_LOGS_DIR, HOME/XDG_CACHE_HOME, and TMPDIR are unset or unwritable.
	_ = os.Setenv("TS_LOGS_DIR", logsDir)

	envDirs := []struct {
		key string
		val string
	}{
		{"HOME", stateDir},
		{"XDG_CACHE_HOME", cacheDir},
		{"XDG_CONFIG_HOME", configDir},
		{"TMPDIR", tmpDir},
	}
	for _, entry := range envDirs {
		if runtime.GOOS == "android" || os.Getenv(entry.key) == "" {
			_ = os.Setenv(entry.key, entry.val)
		}
	}
}

func startServerSafe(srv *tsnet.Server) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return srv.Start()
}

func (m *Manager) recoverGoroutine(srv *tsnet.Server, label string) {
	if r := recover(); r != nil {
		m.mu.Lock()
		if srv == nil || m.srv == srv {
			m.lastErr = fmt.Sprintf("%s panic: %v", label, r)
			m.signalLocked()
		}
		m.mu.Unlock()
	}
}

func (m *Manager) watchBus(ctx context.Context, srv *tsnet.Server, lc *local.Client, hasAuthKey bool) {
	defer m.recoverGoroutine(srv, "watch ipn bus")
	watcher, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState|ipn.NotifyInitialStatus|ipn.NotifyPeerChanges)
	if err != nil {
		m.mu.Lock()
		if m.srv == srv && ctx.Err() == nil {
			m.lastErr = fmt.Sprintf("watch ipn bus: %v", err)
			m.signalLocked()
		}
		m.mu.Unlock()
		return
	}
	defer watcher.Close()

	for {
		n, err := watcher.Next()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			m.mu.Lock()
			if m.srv == srv {
				m.lastErr = fmt.Sprintf("ipn bus error: %v", err)
				m.signalLocked()
			}
			m.mu.Unlock()
			return
		}

		var triggerLogin bool
		var refreshPeers bool

		m.mu.Lock()
		if m.srv != srv {
			m.mu.Unlock()
			return
		}
		if n.State != nil {
			m.backendState = n.State.String()
			if *n.State == ipn.Running {
				m.authURL = ""
				m.lastErr = ""
				m.loginStarted = false
				refreshPeers = true
			} else if *n.State == ipn.NeedsLogin && !hasAuthKey && m.authURL == "" && !m.loginStarted {
				m.loginStarted = true
				triggerLogin = true
			}
			m.signalLocked()
		}
		if n.BrowseToURL != nil && *n.BrowseToURL != "" {
			m.authURL = *n.BrowseToURL
			m.signalLocked()
		}
		if n.ErrMessage != nil && *n.ErrMessage != "" {
			m.lastErr = *n.ErrMessage
			m.signalLocked()
		}
		if n.InitialStatus != nil || n.SelfChange != nil || len(n.PeersChanged) > 0 || len(n.PeersRemoved) > 0 {
			refreshPeers = true
		}
		m.mu.Unlock()

		if triggerLogin {
			go func() {
				defer m.recoverGoroutine(srv, "start login")
				lctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				if err := lc.StartLoginInteractive(lctx); err != nil && !errors.Is(err, context.Canceled) {
					m.mu.Lock()
					if m.srv == srv {
						m.lastErr = fmt.Sprintf("start login: %v", err)
						m.signalLocked()
					}
					m.mu.Unlock()
				}
			}()
		}

		if refreshPeers {
			m.refreshNodeSnapshot(ctx, srv, lc)
		}
	}
}

func (m *Manager) refreshNodeSnapshot(ctx context.Context, srv *tsnet.Server, lc *local.Client) {
	sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	st, err := lc.Status(sctx)
	if err != nil || st == nil {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.srv != srv {
		return
	}
	if st.BackendState != "" {
		m.backendState = st.BackendState
	}
	if st.AuthURL != "" && st.BackendState != "Running" {
		m.authURL = st.AuthURL
	}
	if st.Self != nil {
		m.nodeName = st.Self.HostName
		ips := make([]string, 0, len(st.Self.TailscaleIPs))
		for _, ip := range st.Self.TailscaleIPs {
			ips = append(ips, ip.String())
		}
		m.ips = ips
		m.keyExpired = st.Self.Expired
		if st.Self.KeyExpiry != nil && !st.Self.KeyExpiry.IsZero() {
			m.keyExpiry = st.Self.KeyExpiry.UTC().Format(time.RFC3339)
			m.keyExpiryDisabled = false
		} else {
			m.keyExpiry = ""
			m.keyExpiryDisabled = true
		}
	}
	peers := make([]PeerInfo, 0, len(st.Peer))
	for _, p := range st.Peer {
		pips := make([]string, 0, len(p.TailscaleIPs))
		for _, ip := range p.TailscaleIPs {
			pips = append(pips, ip.String())
		}
		peers = append(peers, PeerInfo{
			Name:    p.HostName,
			DNSName: p.DNSName,
			IPs:     pips,
			OS:      p.OS,
			Online:  p.Online,
		})
	}
	m.peers = peers
	m.signalLocked()
}

// Status returns the current node and proxy status, eagerly refreshing node metadata
// (IPs and KeyExpiry) once if the node is Running but metadata hasn't landed yet.
func (m *Manager) Status() StatusSnapshot {
	m.mu.Lock()
	srv := m.srv
	lc := m.lc
	needRefresh := srv != nil && m.backendState == "Running" && (len(m.ips) == 0 || (m.keyExpiry == "" && !m.keyExpiryDisabled))
	m.mu.Unlock()

	if needRefresh && lc != nil {
		m.refreshNodeSnapshot(context.Background(), srv, lc)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

// Stop shuts down tsnet while preserving saved login state and keeping the loopback proxy port stable.
func (m *Manager) Stop() StatusSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	return m.snapshotLocked()
}

// Shutdown permanently closes both tsnet and the local loopback proxy (called on process exit).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	if m.proxy != nil {
		_ = m.proxy.Close()
		m.proxy = nil
	}
}

// Logout logs out the node, shuts down tsnet, and wipes persisted credentials.
func (m *Manager) Logout() StatusSnapshot {
	m.mu.Lock()
	lc := m.lc
	stateDir := m.stateDir
	m.mu.Unlock()

	if lc != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = lc.Logout(ctx)
		cancel()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	if stateDir != "" {
		_ = os.RemoveAll(stateDir)
	}
	m.backendState = "NeedsLogin"
	return m.snapshotLocked()
}

func (m *Manager) stopLocked() {
	if m.cancelWatch != nil {
		m.cancelWatch()
		m.cancelWatch = nil
	}
	if m.srv != nil {
		_ = m.srv.Close()
		m.srv = nil
	}
	m.lc = nil
	m.backendState = "Stopped"
	m.authURL = ""
	m.loginStarted = false
	m.keyExpiry = ""
	m.keyExpiryDisabled = false
	m.keyExpired = false
	m.ips = []string{}
	m.peers = []PeerInfo{}
	m.lastErr = ""
}

func (m *Manager) snapshotLocked() StatusSnapshot {
	connected := m.srv != nil && m.backendState == "Running" && len(m.ips) > 0 && !m.keyExpired
	needsLogin := m.backendState == "NeedsLogin" || m.keyExpired || (m.authURL != "" && !connected)
	proxyPort := 0
	if m.proxy != nil {
		proxyPort = m.proxy.Port()
	}
	ips := make([]string, len(m.ips))
	copy(ips, m.ips)
	peers := make([]PeerInfo, len(m.peers))
	copy(peers, m.peers)
	return StatusSnapshot{
		Connected:         connected,
		Running:           m.srv != nil,
		NeedsLogin:        needsLogin,
		BackendState:      m.backendState,
		AuthURL:           m.authURL,
		ProxyPort:         proxyPort,
		NodeName:          m.nodeName,
		KeyExpiry:         m.keyExpiry,
		KeyExpiryDisabled: m.keyExpiryDisabled,
		KeyExpired:        m.keyExpired,
		IPs:               ips,
		Peers:             peers,
		Error:             m.lastErr,
	}
}

// MarshalJSONString serializes any StatusSnapshot cleanly for C FFI / HTTP.
func (s StatusSnapshot) MarshalJSONString() string {
	b, err := json.Marshal(s)
	if err != nil {
		return `{"connected":false,"running":false,"needsLogin":false,"backendState":"Stopped","proxyPort":0,"ips":[],"peers":[],"error":"marshal failed"}`
	}
	return string(b)
}
