package core

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// DialFunc matches tsnet.Server.Dial and net.Dialer.DialContext.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// ResolveFunc resolves a hostname to IP addresses.
type ResolveFunc func(ctx context.Context, host string) ([]netip.Addr, error)

// ProxyServer is a loopback-only HTTP + HTTPS CONNECT proxy that routes
// intranet / Tailscale traffic through tsnet while sending public traffic
// directly over the device's normal network.
type ProxyServer struct {
	listener net.Listener
	server   *http.Server
	port     int

	tsDial  DialFunc
	direct  DialFunc
	resolve ResolveFunc
}

var (
	cgnatPrefix     = netip.MustParsePrefix("100.64.0.0/10")
	rfc1918A        = netip.MustParsePrefix("10.0.0.0/8")
	rfc1918B        = netip.MustParsePrefix("172.16.0.0/12")
	rfc1918C        = netip.MustParsePrefix("192.168.0.0/16")
	ulaPrefix       = netip.MustParsePrefix("fc00::/7")
	linkLocalPrefix = netip.MustParsePrefix("fe80::/10")
)

var internalSuffixes = []string{".ts.net", ".local", ".lan", ".internal"}

// IsIntranetIP reports whether addr belongs to Tailscale CGNAT, RFC1918 private
// space, IPv6 ULA, or IPv6 link-local. Loopback returns false.
func IsIntranetIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() {
		return false
	}
	return cgnatPrefix.Contains(addr) ||
		rfc1918A.Contains(addr) ||
		rfc1918B.Contains(addr) ||
		rfc1918C.Contains(addr) ||
		ulaPrefix.Contains(addr) ||
		linkLocalPrefix.Contains(addr)
}

// IsLoopbackHost reports whether host is localhost or a loopback IP literal.
func IsLoopbackHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		return addr.Unmap().IsLoopback()
	}
	return false
}

// IsLexicalIntranetHost checks lexical intranet rules matching src/lib/address.ts.
func IsLexicalIntranetHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if h == "" || IsLoopbackHost(h) {
		return false
	}
	for _, s := range internalSuffixes {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		return IsIntranetIP(addr)
	}
	// Single-label hostnames (e.g. "nas") are typically Tailscale MagicDNS short names.
	return !strings.Contains(h, ".")
}

// NewProxyServer starts a loopback HTTP/CONNECT proxy on 127.0.0.1:0.
func NewProxyServer(tsDial DialFunc) (*ProxyServer, error) {
	return newProxyServerWithDeps(tsDial, nil, nil)
}

func newProxyServerWithDeps(tsDial, directDial DialFunc, resolve ResolveFunc) (*ProxyServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if directDial == nil {
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		directDial = d.DialContext
	}
	if resolve == nil {
		resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
			rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			ips, err := net.DefaultResolver.LookupNetIP(rctx, "ip", host)
			return ips, err
		}
	}

	p := &ProxyServer{
		listener: ln,
		port:     ln.Addr().(*net.TCPAddr).Port,
		tsDial:   tsDial,
		direct:   directDial,
		resolve:  resolve,
	}

	transport := &http.Transport{
		DialContext:           p.dialSmart,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          64,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	p.server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect {
				p.handleConnect(w, r)
				return
			}
			p.handleHTTP(w, r, transport)
		}),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		_ = p.server.Serve(ln)
	}()

	return p, nil
}

// Port returns the ephemeral loopback TCP port the proxy is listening on.
func (p *ProxyServer) Port() int {
	if p == nil {
		return 0
	}
	return p.port
}

// Close stops the proxy server and closes its listener.
func (p *ProxyServer) Close() error {
	if p == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return p.server.Shutdown(ctx)
}

func (p *ProxyServer) dialSmart(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return p.direct(ctx, network, addr)
	}
	cleanHost := strings.Trim(host, "[]")

	if IsLoopbackHost(cleanHost) || p.tsDial == nil {
		return p.direct(ctx, network, addr)
	}
	if IsLexicalIntranetHost(cleanHost) {
		return p.tsDial(ctx, network, addr)
	}
	// If it's a public IP literal, dial directly without DNS.
	if ip, err := netip.ParseAddr(cleanHost); err == nil {
		if IsIntranetIP(ip) {
			return p.tsDial(ctx, network, addr)
		}
		return p.direct(ctx, network, addr)
	}

	// Multi-label domain (e.g. xy178.top or public CDN): check system DNS.
	ips, err := p.resolve(ctx, cleanHost)
	if err != nil || len(ips) == 0 {
		// Unresolvable on public DNS: could be a Tailscale Split DNS domain.
		return p.tsDial(ctx, network, addr)
	}
	for _, ip := range ips {
		ip = ip.Unmap()
		if IsIntranetIP(ip) {
			// Dial the resolved Tailscale/private IP directly through tsnet while
			// preserving the browser's original TLS SNI & Host header.
			return p.tsDial(ctx, network, net.JoinHostPort(ip.String(), port))
		}
	}
	return p.direct(ctx, network, addr)
}

func (p *ProxyServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	target := r.Host
	if _, _, err := net.SplitHostPort(target); err != nil {
		target = net.JoinHostPort(target, "443")
	}

	dialCtx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	upstream, err := p.dialSmart(dialCtx, "tcp", target)
	if err != nil {
		http.Error(w, "proxy dial failed: "+err.Error(), http.StatusBadGateway)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = upstream.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}

	clientConn, bufRW, err := hj.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}

	if _, err := clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		_ = clientConn.Close()
		_ = upstream.Close()
		return
	}

	// Flush any bytes already buffered by http.Server before streaming raw TCP.
	go func() {
		defer upstream.Close()
		defer clientConn.Close()
		if bufRW.Reader.Buffered() > 0 {
			if _, err := io.CopyN(upstream, bufRW.Reader, int64(bufRW.Reader.Buffered())); err != nil {
				return
			}
		}
		_, _ = io.Copy(upstream, clientConn)
	}()

	_, _ = io.Copy(clientConn, upstream)
	_ = clientConn.Close()
	_ = upstream.Close()
}

var hopByHopHeaders = []string{
	"Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Proxy-Connection",
	"Te",
	"Trailers",
	"Transfer-Encoding",
	"Upgrade",
}

func (p *ProxyServer) handleHTTP(w http.ResponseWriter, r *http.Request, tr *http.Transport) {
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	if outReq.URL.Scheme == "" {
		outReq.URL.Scheme = "http"
	}
	if outReq.URL.Host == "" {
		outReq.URL.Host = r.Host
	}
	for _, h := range hopByHopHeaders {
		outReq.Header.Del(h)
	}

	resp, err := tr.RoundTrip(outReq)
	if err != nil {
		http.Error(w, "proxy request failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	dst := w.Header()
	for k, vv := range resp.Header {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
	for _, h := range hopByHopHeaders {
		dst.Del(h)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
