package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tailscale.com/tsnet"
)

func TestConnectedRequiresNetmapIPsAndUnexpiredKey(t *testing.T) {
	m := NewManager()
	m.srv = &tsnet.Server{}
	m.backendState = "Running"

	// Running without assigned Tailscale IPs yet must NOT be considered connected.
	snap := m.snapshotLocked()
	if snap.Connected {
		t.Fatal("expected connected=false while ips are empty")
	}

	// Once IP lands and key is unexpired, connected becomes true.
	m.ips = []string{"100.84.240.99"}
	m.keyExpiry = "2027-06-28T00:00:00Z"
	snap = m.snapshotLocked()
	if !snap.Connected || snap.KeyExpiry != "2027-06-28T00:00:00Z" || snap.KeyExpired {
		t.Fatalf("unexpected ready snapshot: %+v", snap)
	}

	// Expired key flips connected=false and needsLogin=true.
	m.keyExpired = true
	snap = m.snapshotLocked()
	if snap.Connected || !snap.NeedsLogin || !snap.KeyExpired {
		t.Fatalf("unexpected expired snapshot: %+v", snap)
	}

	// Verify JSON serialization carries expiry fields cleanly.
	raw := snap.MarshalJSONString()
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["keyExpiry"] != "2027-06-28T00:00:00Z" || parsed["keyExpired"] != true {
		t.Fatalf("expected keyExpiry/keyExpired in JSON, got %s", raw)
	}
}

func TestProxyPortStableAcrossStopCycles(t *testing.T) {
	m := NewManager()
	defer m.Shutdown()

	m.mu.Lock()
	if err := m.ensureProxyLocked(); err != nil {
		m.mu.Unlock()
		t.Fatal(err)
	}
	firstPort := m.proxy.Port()
	m.mu.Unlock()

	if firstPort <= 0 {
		t.Fatalf("expected positive proxy port, got %d", firstPort)
	}

	snap := m.Stop()
	if snap.ProxyPort != firstPort {
		t.Fatalf("expected proxy port %d to stay stable after Stop, got %d", firstPort, snap.ProxyPort)
	}

	m.mu.Lock()
	if err := m.ensureProxyLocked(); err != nil {
		m.mu.Unlock()
		t.Fatal(err)
	}
	secondPort := m.proxy.Port()
	m.mu.Unlock()
	if secondPort != firstPort {
		t.Fatalf("expected proxy port %d == %d after restart", secondPort, firstPort)
	}
}

func TestPrepareProcessDirsSetsWritableLogAndTempDirs(t *testing.T) {
	stateDir := t.TempDir()
	for _, key := range []string{"TS_LOGS_DIR", "HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "TMPDIR"} {
		t.Setenv(key, "")
	}

	prepareProcessDirs(stateDir)

	want := map[string]string{
		"TS_LOGS_DIR":     filepath.Join(stateDir, "logs"),
		"HOME":            stateDir,
		"XDG_CACHE_HOME":  filepath.Join(stateDir, "cache"),
		"XDG_CONFIG_HOME": filepath.Join(stateDir, "config"),
		"TMPDIR":          filepath.Join(stateDir, "tmp"),
	}
	for _, sub := range []string{"logs", "cache", "config", "tmp"} {
		p := filepath.Join(stateDir, sub)
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("expected subdir %s to exist: %v", p, err)
		}
		if !info.IsDir() {
			t.Fatalf("expected %s to be a directory", p)
		}
	}
	for key, expected := range want {
		if got := os.Getenv(key); got != expected {
			t.Fatalf("expected %s=%q, got %q", key, expected, got)
		}
	}
}
