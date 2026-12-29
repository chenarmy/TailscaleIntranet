//! Mobile implementation. Commands are forwarded to the native plugin:
//! `android/src/main/java/com/tailscaleintranet/tailscale/TailscalePlugin.kt` on
//! Android and `ios/Sources/TailscalePlugin.swift` on iOS.

use std::{marker::PhantomData, time::Duration};

use serde::{Deserialize, de::DeserializeOwned};
use tauri::{
    AppHandle, Runtime,
    plugin::{PluginApi, PluginHandle},
};

use crate::{Result, TailscaleStatus, probe};

#[cfg(target_os = "android")]
const PLUGIN_IDENTIFIER: &str = "com.tailscaleintranet.tailscale";

#[cfg(target_os = "ios")]
tauri::ios_plugin_binding!(init_plugin_tailscale);

/// Payload returned by the native `status` command.
#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct NativeStatus {
    installed: bool,
    can_control: bool,
    platform: String,
    #[serde(default)]
    version: Option<String>,
}

pub fn init<R: Runtime, C: DeserializeOwned>(
    _app: &AppHandle<R>,
    api: PluginApi<R, C>,
) -> Result<Tailscale<R>> {
    #[cfg(target_os = "android")]
    let handle = api.register_android_plugin(PLUGIN_IDENTIFIER, "TailscalePlugin")?;
    #[cfg(target_os = "ios")]
    let handle = api.register_ios_plugin(init_plugin_tailscale)?;
    Ok(Tailscale(handle, PhantomData))
}

/// Access to the Tailscale app on mobile.
pub struct Tailscale<R: Runtime>(PluginHandle<R>, PhantomData<fn() -> R>);

impl<R: Runtime> Tailscale<R> {
    /// Asks the native layer whether Tailscale is installed and controllable, then
    /// probes the tailnet: mobile clients expose no status API, so the data-plane
    /// check against quad100 is the only reliable "is the tunnel up?" signal.
    pub fn status(&self, probe_timeout: Duration) -> Result<TailscaleStatus> {
        let native: NativeStatus = self.0.run_mobile_plugin("status", ())?;
        let probe = probe::probe_quad100(probe::QUAD100, probe_timeout);
        Ok(TailscaleStatus {
            connected: Some(probe.reachable),
            backend_state: None,
            installed: native.installed,
            can_control: native.can_control,
            platform: native.platform,
            node_name: native.version.map(|v| format!("Tailscale {v}")),
            ips: Vec::new(),
            peers: Vec::new(),
            probe,
        })
    }

    pub fn connect_vpn(&self) -> Result<()> {
        self.ignore(self.0.run_mobile_plugin("connectVpn", ())?)
    }

    pub fn disconnect_vpn(&self) -> Result<()> {
        self.ignore(self.0.run_mobile_plugin("disconnectVpn", ())?)
    }

    pub fn is_installed(&self) -> Result<bool> {
        #[derive(Deserialize)]
        struct Installed {
            installed: bool,
        }
        let r: Installed = self.0.run_mobile_plugin("isInstalled", ())?;
        Ok(r.installed)
    }

    pub fn open_app(&self) -> Result<()> {
        self.ignore(self.0.run_mobile_plugin("openApp", ())?)
    }

    fn ignore(&self, _: serde_json::Value) -> Result<()> {
        Ok(())
    }
}
