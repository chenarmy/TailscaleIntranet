use tauri::{AppHandle, Runtime, async_runtime::spawn_blocking};

use crate::{
    Error, InstallUpdateResult, ProbeResult, ResolveResult, Result, TailscaleExt, TailscaleStatus,
    UpdateInfo, probe, timeout_from_ms,
};

/// `spawn_blocking` tasks cannot fail unless they panic or the runtime shuts down;
/// surface that as an error instead of unwrapping.
fn join_error(e: tauri::Error) -> Error {
    Error::Unsupported(format!("background task failed: {e}"))
}

/// Returns a snapshot of the embedded Tailscale (`tsnet`) node and local proxy.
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

/// Checks whether Tailscale's quad100 resolver answers. Kept for diagnostics/tests.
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

/// Starts the embedded Tailscale (`tsnet`) node (optionally with an auth key) and local proxy.
#[tauri::command]
pub async fn connect_vpn<R: Runtime>(
    app: AppHandle<R>,
    auth_key: Option<String>,
) -> Result<TailscaleStatus> {
    spawn_blocking(move || app.tailscale().connect_vpn(auth_key.as_deref()))
        .await
        .map_err(join_error)?
}

/// Stops the embedded Tailscale node while preserving saved login credentials.
#[tauri::command]
pub async fn disconnect_vpn<R: Runtime>(app: AppHandle<R>) -> Result<TailscaleStatus> {
    spawn_blocking(move || app.tailscale().disconnect_vpn())
        .await
        .map_err(join_error)?
}

/// Logs out the embedded Tailscale node and wipes saved credentials.
#[tauri::command]
pub async fn logout_vpn<R: Runtime>(app: AppHandle<R>) -> Result<TailscaleStatus> {
    spawn_blocking(move || app.tailscale().logout_vpn())
        .await
        .map_err(join_error)?
}

/// Opens a web URL inside the app's own built-in WebView (routed through the embedded
/// Tailscale proxy when `useProxy` is true). Never leaves the app for Safari/Chrome.
#[tauri::command]
pub async fn open_browser<R: Runtime>(
    app: AppHandle<R>,
    url: String,
    use_proxy: Option<bool>,
    title: Option<String>,
) -> Result<()> {
    let use_proxy = use_proxy.unwrap_or(true);
    let app_clone = app.clone();
    spawn_blocking(move || {
        app_clone
            .tailscale()
            .open_browser(&app_clone, &url, use_proxy, title.as_deref())
    })
    .await
    .map_err(join_error)?
}

/// Closes the currently open in-app browser WebView (if any).
#[tauri::command]
pub async fn close_browser<R: Runtime>(app: AppHandle<R>) -> Result<()> {
    let app_clone = app.clone();
    spawn_blocking(move || app_clone.tailscale().close_browser(&app_clone))
        .await
        .map_err(join_error)?
}

/// Checks GitHub Releases static `version.json` (with fallback to GitHub Releases API).
#[tauri::command]
pub async fn check_update<R: Runtime>(
    app: AppHandle<R>,
    proxy_prefix: Option<String>,
) -> Result<UpdateInfo> {
    let app_clone = app.clone();
    spawn_blocking(move || {
        app_clone
            .tailscale()
            .check_update(&app_clone, proxy_prefix.as_deref())
    })
    .await
    .map_err(join_error)?
}

/// Downloads and launches installation of an Android APK update (or guides iOS/Desktop).
#[tauri::command]
pub async fn install_update<R: Runtime>(
    app: AppHandle<R>,
    apk_url: String,
    sha256: Option<String>,
    proxy_prefix: Option<String>,
) -> Result<InstallUpdateResult> {
    let app_clone = app.clone();
    spawn_blocking(move || {
        app_clone.tailscale().install_update(
            &app_clone,
            &apk_url,
            sha256.as_deref(),
            proxy_prefix.as_deref(),
        )
    })
    .await
    .map_err(join_error)?
}
