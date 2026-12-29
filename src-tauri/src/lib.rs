mod net;

use std::time::Duration;

use serde::Serialize;
use tauri::async_runtime::spawn_blocking;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_tailscale::init())
        .plugin(tauri_plugin_http::init())
        .plugin(tauri_plugin_opener::init())
        .invoke_handler(tauri::generate_handler![probe_ports])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}

/// Result of one TCP connect attempt against an intranet system.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PortProbe {
    pub host: String,
    pub port: u16,
    pub open: bool,
    pub latency_ms: Option<u128>,
}

impl PortProbe {
    fn closed(host: &str, port: u16) -> Self {
        Self {
            host: host.to_string(),
            port,
            open: false,
            latency_ms: None,
        }
    }
}

/// Checks which TCP ports answer on `host` (a Tailscale IP or a MagicDNS name).
/// Ports are probed in parallel so the whole call finishes within `timeoutMs`.
#[tauri::command]
async fn probe_ports(
    host: String,
    ports: Vec<u16>,
    timeout_ms: Option<u64>,
) -> Result<Vec<PortProbe>, String> {
    let timeout = Duration::from_millis(timeout_ms.unwrap_or(1500));
    spawn_blocking(move || net::probe_ports(&host, &ports, timeout))
        .await
        .map_err(|e| e.to_string())
}
