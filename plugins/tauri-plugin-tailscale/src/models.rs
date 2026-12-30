use serde::{Deserialize, Serialize};

/// Another node on the tailnet. Only populated on desktop, where the CLI exposes
/// `tailscale status --json`; mobile clients have no equivalent public API.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Peer {
    pub name: String,
    #[serde(default)]
    pub dns_name: String,
    pub ips: Vec<String>,
    #[serde(default)]
    pub os: String,
    pub online: bool,
}

/// Snapshot of the local Tailscale client.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct TailscaleStatus {
    /// `true` when the tunnel is up. `None` when it could not be determined.
    pub connected: Option<bool>,
    /// Raw backend state reported by the CLI (`Running`, `Stopped`, `Starting`,
    /// `NeedsLogin`...). `None` on mobile.
    pub backend_state: Option<String>,
    /// Whether the Tailscale app / CLI is present on this device.
    pub installed: bool,
    /// Whether this platform lets the app silently connect and disconnect the VPN.
    /// `true` on Android and desktop, `false` on iOS.
    pub can_control: bool,
    /// `android`, `ios`, `windows`, `linux` or `macos`.
    pub platform: String,
    #[serde(default)]
    pub node_name: Option<String>,
    #[serde(default)]
    pub ips: Vec<String>,
    #[serde(default)]
    pub peers: Vec<Peer>,
    /// Result of the data-plane probe against Tailscale's quad100 resolver.
    pub probe: ProbeResult,
}

/// Result of a DNS round-trip against Tailscale's `100.100.100.100` resolver.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ProbeResult {
    pub reachable: bool,
    pub latency_ms: Option<u128>,
    /// The resolver that was probed, as `ip:port`.
    pub resolver: String,
    #[serde(default)]
    pub error: Option<String>,
}

impl ProbeResult {
    pub fn fail(resolver: impl Into<String>, error: impl Into<String>) -> Self {
        Self {
            reachable: false,
            latency_ms: None,
            resolver: resolver.into(),
            error: Some(error.into()),
        }
    }
}

/// Result of resolving a hostname to IP addresses.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ResolveResult {
    pub ips: Vec<String>,
    #[serde(default)]
    pub error: Option<String>,
}
