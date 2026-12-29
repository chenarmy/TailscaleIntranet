use std::{
    net::{IpAddr, SocketAddr, TcpStream, ToSocketAddrs},
    thread,
    time::{Duration, Instant},
};

use super::PortProbe;

/// Probes every port in parallel and returns one result per port, in the same order.
pub fn probe_ports(host: &str, ports: &[u16], timeout: Duration) -> Vec<PortProbe> {
    let Some(ip) = resolve(host) else {
        return ports.iter().map(|&port| PortProbe::closed(host, port)).collect();
    };

    thread::scope(|scope| {
        let handles: Vec<(u16, thread::ScopedJoinHandle<'_, PortProbe>)> = ports
            .iter()
            .map(|&port| {
                let addr = SocketAddr::new(ip, port);
                (port, scope.spawn(move || probe_one(host, port, addr, timeout)))
            })
            .collect();

        handles
            .into_iter()
            .map(|(port, handle)| handle.join().unwrap_or_else(|_| PortProbe::closed(host, port)))
            .collect()
    })
}

/// Resolves `host` to a single IP. Literal IPs skip DNS entirely; names go through
/// the system resolver, which is Tailscale's MagicDNS while the tunnel is up.
fn resolve(host: &str) -> Option<IpAddr> {
    if let Ok(ip) = host.parse::<IpAddr>() {
        return Some(ip);
    }
    let addrs: Vec<SocketAddr> = (host, 0u16).to_socket_addrs().ok()?.collect();
    addrs
        .iter()
        .find(|a| a.is_ipv4())
        .or_else(|| addrs.first())
        .map(|a| a.ip())
}

fn probe_one(host: &str, port: u16, addr: SocketAddr, timeout: Duration) -> PortProbe {
    let started = Instant::now();
    let open = TcpStream::connect_timeout(&addr, timeout).is_ok();
    PortProbe {
        host: host.to_string(),
        port,
        open,
        latency_ms: open.then(|| started.elapsed().as_millis()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn literal_ip_skips_dns() {
        assert_eq!(
            resolve("100.100.100.100"),
            Some("100.100.100.100".parse::<IpAddr>().unwrap())
        );
    }

    #[test]
    fn refuses_local_closed_port() {
        // Bind and drop a listener to obtain a port that is (very likely) closed.
        let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        drop(listener);
        let r = probe_ports("127.0.0.1", &[port], Duration::from_millis(500));
        assert!(!r[0].open);
    }
}
