use std::{
    io,
    net::{IpAddr, ToSocketAddrs, UdpSocket},
    sync::mpsc,
    thread,
    time::{Duration, Instant, SystemTime, UNIX_EPOCH},
};

use crate::models::{ProbeResult, ResolveResult};

/// Tailscale's "quad100" DNS resolver. It only answers while the local node is
/// connected, which makes a successful round-trip a reliable, authorization-free
/// "is the tunnel up?" check that works identically on desktop, Android and iOS.
pub const QUAD100: &str = "100.100.100.100:53";

/// Name used in the probe query. Any name works: we only care whether the
/// resolver answers at all, not what it says.
const PROBE_NAME: &str = "tailscale.com.";

/// Sends a DNS query to a Tailscale resolver and waits for the matching reply.
///
/// No reply within `timeout` means the tunnel is down (or the device is offline).
pub fn probe_quad100(resolver: &str, timeout: Duration) -> ProbeResult {
    let started = Instant::now();
    match exchange(resolver, timeout) {
        Ok(()) => ProbeResult {
            reachable: true,
            latency_ms: Some(started.elapsed().as_millis()),
            resolver: resolver.to_string(),
            error: None,
        },
        Err(e) => ProbeResult::fail(resolver, e.to_string()),
    }
}

fn exchange(resolver: &str, timeout: Duration) -> io::Result<()> {
    let socket = UdpSocket::bind("0.0.0.0:0")?;
    socket.connect(resolver)?;

    let id = next_id();
    let query = build_query(id, PROBE_NAME);
    let deadline = Instant::now() + timeout;

    // Two attempts sharing one deadline: a quick first try, then a retransmit
    // that waits for whatever time is left. UDP is lossy on fresh tunnels.
    let first_wait = timeout / 2;
    let waits = [first_wait, timeout.saturating_sub(first_wait)];
    let mut last_err = io::Error::new(io::ErrorKind::TimedOut, "no reply from Tailscale resolver");

    for wait in waits {
        let remaining = deadline.saturating_duration_since(Instant::now());
        if remaining.is_zero() {
            break;
        }
        socket.set_write_timeout(Some(remaining))?;
        socket.send(&query)?;

        socket.set_read_timeout(Some(wait.min(remaining)))?;
        let mut buf = [0u8; 512];
        match socket.recv_from(&mut buf) {
            Ok((n, _)) if n >= 2 && u16::from_be_bytes([buf[0], buf[1]]) == id => return Ok(()),
            // Mismatched transaction id: stale or unrelated packet, try again.
            Ok(_) => continue,
            Err(e) => last_err = e,
        }
    }
    Err(last_err)
}

fn next_id() -> u16 {
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.subsec_nanos())
        .unwrap_or(0);
    ((nanos & 0xffff) ^ (nanos >> 16)) as u16
}

/// Builds a minimal standard DNS query (RD=1, one question: A `<name>` IN).
fn build_query(id: u16, name: &str) -> Vec<u8> {
    let mut pkt = Vec::with_capacity(17 + name.len());
    pkt.extend_from_slice(&id.to_be_bytes());
    pkt.extend_from_slice(&[0x01, 0x00]); // flags: standard query, recursion desired
    pkt.extend_from_slice(&[0, 1, 0, 0, 0, 0, 0, 0]); // QDCOUNT = 1, all others 0
    for label in name.trim_end_matches('.').split('.') {
        pkt.push(label.len() as u8);
        pkt.extend_from_slice(label.as_bytes());
    }
    pkt.push(0);
    pkt.extend_from_slice(&[0, 1]); // QTYPE A
    pkt.extend_from_slice(&[0, 1]); // QCLASS IN
    pkt
}

/// Resolves a hostname to IP addresses using the system resolver, bounded by `timeout`.
pub fn resolve_host(host: &str, timeout: Duration) -> ResolveResult {
    let host = host.trim();
    if host.is_empty() {
        return ResolveResult {
            ips: Vec::new(),
            error: Some("empty host".into()),
        };
    }

    let host_owned = host.to_string();
    let (tx, rx) = mpsc::channel();
    thread::spawn(move || {
        let res = (host_owned.as_str(), 0u16).to_socket_addrs().map(|addrs| {
            let mut ips = Vec::new();
            for addr in addrs {
                let ip = match addr.ip() {
                    IpAddr::V6(v6) => match v6.to_ipv4_mapped() {
                        Some(v4) => v4.to_string(),
                        None => v6.to_string(),
                    },
                    IpAddr::V4(v4) => v4.to_string(),
                };
                if !ips.contains(&ip) {
                    ips.push(ip);
                }
            }
            ips
        });
        let _ = tx.send(res);
    });

    match rx.recv_timeout(timeout) {
        Ok(Ok(ips)) => ResolveResult { ips, error: None },
        Ok(Err(e)) => ResolveResult {
            ips: Vec::new(),
            error: Some(e.to_string()),
        },
        Err(_) => ResolveResult {
            ips: Vec::new(),
            error: Some("DNS resolution timed out".into()),
        },
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn query_has_header_question_and_terminator() {
        let pkt = build_query(0x1234, "a.b.");
        assert_eq!(&pkt[..2], &[0x12, 0x34]);
        assert_eq!(pkt[2..4], [0x01, 0x00]);
        // 12-byte header, then "a" (1+1) + "b" (1+1) + root (1) + QTYPE/QCLASS (4)
        assert_eq!(pkt.len(), 12 + 2 + 2 + 1 + 4);
        assert_eq!(*pkt.last().unwrap(), 1);
    }

    #[test]
    fn unreachable_resolver_reports_failure() {
        // 192.0.2.1 is TEST-NET-1 and is guaranteed not to answer; keep the wait short.
        let r = probe_quad100("192.0.2.1:53", Duration::from_millis(300));
        assert!(!r.reachable);
        assert!(r.error.is_some());
    }

    #[test]
    fn resolve_host_returns_ip_for_literal() {
        let r = resolve_host("100.93.224.118", Duration::from_secs(1));
        assert_eq!(r.ips, vec!["100.93.224.118"]);
        assert!(r.error.is_none());
    }

    #[test]
    fn resolve_host_handles_empty_and_invalid() {
        let empty = resolve_host("   ", Duration::from_secs(1));
        assert!(empty.ips.is_empty());
        assert!(empty.error.is_some());

        let invalid = resolve_host("nonexistent.invalid", Duration::from_secs(2));
        assert!(invalid.ips.is_empty());
        assert!(invalid.error.is_some());
    }

    /// Exercises the real resolver on a machine that is connected to a tailnet.
    /// Run explicitly with: `cargo test live_quad100 -- --ignored --nocapture`
    #[test]
    #[ignore = "requires a live tailnet connection"]
    fn live_quad100_round_trips_when_connected() {
        let r = probe_quad100(QUAD100, Duration::from_millis(1500));
        eprintln!("quad100 -> {r:?}");
        assert!(r.reachable, "quad100 did not answer: {:?}", r.error);
    }

    /// Resolves xy178.top via system DNS and checks it maps to the expected Tailscale IP.
    #[test]
    #[ignore = "requires network DNS"]
    fn live_resolve_xy178_top() {
        let r = resolve_host("xy178.top", Duration::from_secs(3));
        eprintln!("xy178.top -> {r:?}");
        assert!(
            r.ips.iter().any(|ip| ip == "100.93.224.118"),
            "expected 100.93.224.118 in {:?} (error: {:?})",
            r.ips,
            r.error
        );
    }
}
