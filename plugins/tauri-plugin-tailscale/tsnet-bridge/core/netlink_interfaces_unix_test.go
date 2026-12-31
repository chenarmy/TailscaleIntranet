//go:build linux || android

package core

import (
	"net"
	"testing"
)

func TestAndroidNetlinkInterfaces(t *testing.T) {
	ifaces, err := androidNetlinkInterfaces()
	if err != nil {
		t.Fatalf("androidNetlinkInterfaces() failed: %v", err)
	}
	if len(ifaces) == 0 {
		t.Fatal("expected at least one interface")
	}

	foundLoopback := false
	for _, iface := range ifaces {
		if iface.Interface == nil {
			t.Fatal("expected non-nil *net.Interface")
		}
		if iface.Name == "" {
			t.Fatalf("expected non-empty interface name for index %d", iface.Index)
		}
		if iface.MTU <= 0 {
			t.Fatalf("expected positive MTU for %s, got %d", iface.Name, iface.MTU)
		}
		if iface.AltAddrs == nil {
			t.Fatalf("expected non-nil AltAddrs for %s", iface.Name)
		}
		for _, a := range iface.AltAddrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.Equal(net.IPv4(127, 0, 0, 1)) {
				foundLoopback = true
			}
		}
	}
	if !foundLoopback {
		t.Fatal("expected to find loopback address 127.0.0.1 in returned interfaces")
	}
}
