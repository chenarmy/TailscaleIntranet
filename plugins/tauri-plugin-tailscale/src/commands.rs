use tauri::{AppHandle, Runtime, async_runtime::spawn_blocking};

use crate::{
    Error, ProbeResult, ResolveResult, Result, TailscaleExt, TailscaleStatus, probe,
    timeout_from_ms,
};

/// `spawn_blocking` tasks cannot fail unless they panic or the runtime shuts down;
/// surface that as an error instead of unwrapping.
fn join_error(e: tauri::Error) -> Error {
    Error::Unsupported(format!("background task failed: {e}"))
}

/// Returns a snapshot of the local Tailscale client, including a data-plane probe
/// against the quad100 resolver so `connected` reflects the actual tunnel state.
///
/// `timeoutMs` bounds the probe (default 1500 ms).
#[tauri::command]
pub async fn status<R: Runtime>(
    app: AppHandle<R>,
    timeout_ms: Option<u64>,
) -> Result<TailscaleStatus> {
    let timeout = timeout_from_ms(timeout_ms);
    spawn_blocking(move || app.tailscale().status(timeout))
        .await
        .map_err(join_error)?
}

/// Checks whether Tailscale's quad100 resolver answers, i.e. whether this device
/// can currently reach the tailnet. `resolver` may override `100.100.100.100:53`.
#[tauri::command]
pub async fn probe(timeout_ms: Option<u64>, resolver: Option<String>) -> Result<ProbeResult> {
    let timeout = timeout_from_ms(timeout_ms);
    let resolver = resolver.unwrap_or_else(|| probe::QUAD100.to_string());
    spawn_blocking(move || probe::probe_quad100(&resolver, timeout))
        .await
        .map_err(join_error)
}

/// Resolves a hostname to IP addresses using the system resolver, bounded by `timeoutMs`.
#[tauri::command]
pub async fn resolve_host(host: String, timeout_ms: Option<u64>) -> Result<ResolveResult> {
    let timeout = timeout_from_ms(timeout_ms);
    spawn_blocking(move || probe::resolve_host(&host, timeout))
        .await
        .map_err(join_error)
}

/// Silently connects the VPN. On Android this broadcasts `com.tailscale.ipn.CONNECT_VPN`
/// to the Tailscale app; on desktop it runs `tailscale up`. Rejected on iOS.
#[tauri::command]
pub async fn connect_vpn<R: Runtime>(app: AppHandle<R>) -> Result<()> {
    spawn_blocking(move || app.tailscale().connect_vpn())
        .await
        .map_err(join_error)?
}

/// Silently disconnects the VPN (`tailscale down` on desktop). Rejected on iOS.
#[tauri::command]
pub async fn disconnect_vpn<R: Runtime>(app: AppHandle<R>) -> Result<()> {
    spawn_blocking(move || app.tailscale().disconnect_vpn())
        .await
        .map_err(join_error)?
}

/// Whether the Tailscale app (mobile) or CLI (desktop) is present on this device.
#[tauri::command]
pub async fn is_installed<R: Runtime>(app: AppHandle<R>) -> Result<bool> {
    spawn_blocking(move || app.tailscale().is_installed())
        .await
        .map_err(join_error)?
}

/// Brings the Tailscale app to the foreground so the user can log in or change settings.
#[tauri::command]
pub async fn open_app<R: Runtime>(app: AppHandle<R>) -> Result<()> {
    spawn_blocking(move || app.tailscale().open_app())
        .await
        .map_err(join_error)?
}
