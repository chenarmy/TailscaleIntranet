use serde::{Deserialize, Serialize};

/// Another node on the tailnet.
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

/// Snapshot of the embedded Tailscale (`tsnet`) node and local proxy.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct TailscaleStatus {
    /// `true` when the embedded tunnel is connected and ready to proxy traffic.
    pub connected: Option<bool>,
    /// Raw backend state reported by `tsnet` (`Running`, `Stopped`, `Starting`,
    /// `NeedsLogin`...).
    pub backend_state: Option<String>,
    /// Whether the embedded Tailscale node requires interactive login / auth key.
    #[serde(default)]
    pub needs_login: bool,
    /// Interactive OAuth login URL to open inside the in-app WebView when `needs_login` is true.
    #[serde(default)]
    pub auth_url: Option<String>,
    /// Loopback TCP port of the embedded HTTP/CONNECT proxy (`127.0.0.1:<port>`).
    #[serde(default)]
    pub proxy_port: Option<u16>,
    /// Always `true` in embedded mode (no external Tailscale app required).
    pub installed: bool,
    /// Always `true` in embedded mode across iOS, Android, and desktop.
    pub can_control: bool,
    /// `android`, `ios`, `windows`, `linux` or `macos`.
    pub platform: String,
    /// Always `"embedded"`.
    #[serde(default)]
    pub mode: String,
    #[serde(default)]
    pub node_name: Option<String>,
    /// RFC3339 expiration timestamp of the embedded node key (`Self.KeyExpiry`).
    #[serde(default)]
    pub key_expiry: Option<String>,
    /// `true` when key expiry is explicitly disabled for this node in Tailscale admin.
    #[serde(default)]
    pub key_expiry_disabled: bool,
    /// `true` when the node key has already expired and requires re-authentication.
    #[serde(default)]
    pub key_expired: bool,
    #[serde(default)]
    pub ips: Vec<String>,
    #[serde(default)]
    pub peers: Vec<Peer>,
    /// Diagnostic probe snapshot (kept for compatibility).
    pub probe: ProbeResult,
    /// Last error reported by the embedded Tailscale engine, if any.
    #[serde(default)]
    pub error: Option<String>,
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

    pub fn embedded(connected: bool) -> Self {
        Self {
            reachable: connected,
            latency_ms: None,
            resolver: "tsnet-embedded".to_string(),
            error: None,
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

/// Serverless update metadata compatible with ReadCraft's `version.json`.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct UpdateInfo {
    pub current_version: String,
    pub version: String,
    pub tag: String,
    pub release_notes: String,
    pub android_apk_url: String,
    #[serde(default)]
    pub android_apk_sha256: Option<String>,
    #[serde(default)]
    pub android_apk_size: Option<u64>,
    pub ios_ipa_url: String,
    pub alt_store_source_url: String,
    pub release_page_url: String,
    pub has_update: bool,
}

/// Result of launching an in-app update download/install flow.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct InstallUpdateResult {
    pub started: bool,
    pub needs_permission: bool,
    #[serde(default)]
    pub message: Option<String>,
}
