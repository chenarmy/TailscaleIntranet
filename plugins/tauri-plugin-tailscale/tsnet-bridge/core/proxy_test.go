package core

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestIntranetClassification(t *testing.T) {
	intranetIPs := []string{
		"100.93.224.118",
		"100.64.0.1",
		"100.127.255.254",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.0.106",
		"fd7a:115c:a1e0::1",
		"fe80::1",
	}
	for _, s := range intranetIPs {
		ip := netip.MustParseAddr(s)
		if !IsIntranetIP(ip) {
			t.Errorf("expected intranet IP: %s", s)
		}
	}

	publicOrLoopback := []string{"127.0.0.1", "::1", "8.8.8.8", "93.184.216.34", "2606:4700:4700::1111"}
	for _, s := range publicOrLoopback {
		ip := netip.MustParseAddr(s)
		if IsIntranetIP(ip) {
			t.Errorf("expected non-intranet IP: %s", s)
		}
	}

	if !IsLexicalIntranetHost("nas.tailfce66b.ts.net") {
		t.Error("expected .ts.net to be lexical intranet")
	}
	if !IsLexicalIntranetHost("nas") {
		t.Error("expected single-label host to be lexical intranet")
	}
	if IsLexicalIntranetHost("xy178.top") {
		t.Error("xy178.top should require DNS resolution, not lexical match")
	}
	if IsLexicalIntranetHost("localhost") {
		t.Error("localhost should not be intranet")
	}
}

func TestSmartProxyRoutingAndConnectTunnel(t *testing.T) {
	// Spin up two dummy echo servers: one simulating a Tailscale intranet target, one simulating public internet.
	tsEcho, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tsEcho.Close()
	go func() {
		for {
			c, err := tsEcho.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = conn.Write([]byte("FROM_TSNET"))
			}(c)
		}
	}()

	pubServer := http.NewServeMux()
	pubServer.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "FROM_PUBLIC")
	})
	pubLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pubLn.Close()
	srv := &http.Server{Handler: pubServer}
	go func() { _ = srv.Serve(pubLn) }()
	defer srv.Close()

	var tsDialed []string
	var directDialed []string

	proxy, err := newProxyServerWithDeps(
		func(ctx context.Context, network, addr string) (net.Conn, error) {
			tsDialed = append(tsDialed, addr)
			return net.Dial("tcp", tsEcho.Addr().String())
		},
		func(ctx context.Context, network, addr string) (net.Conn, error) {
			directDialed = append(directDialed, addr)
			return net.Dial("tcp", pubLn.Addr().String())
		},
		func(ctx context.Context, host string) ([]netip.Addr, error) {
			switch host {
			case "xy178.top":
				return []netip.Addr{netip.MustParseAddr("100.93.224.118")}, nil
			case "public.example.com":
				return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
			default:
				return nil, fmt.Errorf("nxdomain: %s", host)
			}
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", proxy.Port())

	// 1. CONNECT to xy178.top:18852 -> resolves to 100.93.224.118 -> dials via tsnet with resolved Tailscale IP.
	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = fmt.Fprintf(conn, "CONNECT xy178.top:18852 HTTP/1.1\r\nHost: xy178.top:18852\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "200") {
		t.Fatalf("unexpected CONNECT status: %q err=%v", statusLine, err)
	}
	// Consume blank line.
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(br)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "FROM_TSNET" {
		t.Fatalf("expected FROM_TSNET, got %q", string(payload))
	}
	if len(tsDialed) != 1 || tsDialed[0] != "100.93.224.118:18852" {
		t.Fatalf("expected tsDialed=[100.93.224.118:18852], got %v", tsDialed)
	}

	// 2. Plain HTTP to public.example.com -> resolves to 93.184.216.34 -> dials directly.
	proxyURL, _ := url.Parse("http://" + proxyAddr)
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	resp, err := client.Get("http://public.example.com/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "FROM_PUBLIC" {
		t.Fatalf("expected FROM_PUBLIC, got %q", string(body))
	}
	if len(directDialed) == 0 || directDialed[0] != "public.example.com:80" {
		t.Fatalf("expected directDialed to contain public.example.com:80, got %v", directDialed)
	}

	// 3. Split DNS domain (nxdomain on public DNS) -> falls back to tsnet dialer.
	conn2, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	_, _ = fmt.Fprintf(conn2, "CONNECT app.corp.internal-domain:443 HTTP/1.1\r\nHost: app.corp.internal-domain:443\r\n\r\n")
	br2 := bufio.NewReader(conn2)
	_, _ = br2.ReadString('\n')
	_, _ = br2.ReadString('\n')
	payload2, _ := io.ReadAll(br2)
	if string(payload2) != "FROM_TSNET" {
		t.Fatalf("expected Split DNS fallback to tsnet, got %q", string(payload2))
	}
}
