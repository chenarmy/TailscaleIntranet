//! Control and probe the Tailscale client from Tauri.
//!
//! - **Android**: silently connect / disconnect through the official
//!   `com.tailscale.ipn.CONNECT_VPN` / `DISCONNECT_VPN` broadcast intents.
//! - **desktop**: drives the `tailscale` CLI (`status --json`, `up`, `down`).
//! - **iOS**: status probing and opening the Tailscale app only; iOS does not let
//!   third-party apps control the VPN (use Tailscale's "Connect on Demand").
//! - **all platforms**: [`probe`] performs a DNS round-trip against Tailscale's
//!   quad100 resolver, which only answers while the tunnel is up.

use std::time::Duration;

use tauri::{
    Manager, Runtime,
    plugin::{Builder, TauriPlugin},
};

mod commands;
#[cfg(desktop)]
mod desktop;
mod error;
#[cfg(mobile)]
mod mobile;
mod models;
mod probe;

pub use error::{Error, Result};
pub use models::*;

#[cfg(desktop)]
pub use desktop::Tailscale;
#[cfg(mobile)]
pub use mobile::Tailscale;

/// Default time budget for network probes, in milliseconds.
pub const DEFAULT_TIMEOUT_MS: u64 = 1500;

/// Builds the [`Duration`] used for probes from a millisecond value.
pub fn timeout_from_ms(ms: Option<u64>) -> Duration {
    Duration::from_millis(ms.unwrap_or(DEFAULT_TIMEOUT_MS))
}

/// Extensions to [`tauri::App`], [`tauri::AppHandle`], [`tauri::WebviewWindow`], [`tauri::Webview`] and [`tauri::Window`] to access the Tailscale APIs.
pub trait TailscaleExt<R: Runtime> {
    /// Returns the [`Tailscale`] instance managed by the app.
    fn tailscale(&self) -> &Tailscale<R>;
}

impl<R: Runtime, T: Manager<R>> TailscaleExt<R> for T {
    fn tailscale(&self) -> &Tailscale<R> {
        self.state::<Tailscale<R>>().inner()
    }
}

/// Initializes the plugin.
pub fn init<R: Runtime>() -> TauriPlugin<R> {
    Builder::new("tailscale")
        .invoke_handler(tauri::generate_handler![
            commands::status,
            commands::probe,
            commands::resolve_host,
            commands::connect_vpn,
            commands::disconnect_vpn,
            commands::is_installed,
            commands::open_app,
        ])
        .setup(|app, api| {
            #[cfg(mobile)]
            let tailscale = mobile::init(app, api)?;
            #[cfg(desktop)]
            let tailscale = desktop::init(app, api)?;
            app.manage(tailscale);
            Ok(())
        })
        .build()
}
