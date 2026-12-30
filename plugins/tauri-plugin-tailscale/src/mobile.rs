//! Mobile implementation: runs embedded `tsnet` directly in-process via C FFI
//! (`libtsnetbridge.a`) and delegates ONLY the in-app WebView browser modal to
//! native Kotlin (`TailscalePlugin.kt`) / Swift (`TailscalePlugin.swift`).

use std::{marker::PhantomData, path::PathBuf, time::Duration};

use serde::{Serialize, de::DeserializeOwned};
use tauri::{
    AppHandle, Manager, Runtime,
    plugin::{PluginApi, PluginHandle},
};

use crate::{
    InstallUpdateResult, Result, TailscaleStatus, UpdateInfo,
    embedded::{EmbeddedTsnet, start_embedded},
};

#[cfg(target_os = "android")]
const PLUGIN_IDENTIFIER: &str = "com.tailscaleintranet.tailscale";

#[cfg(target_os = "ios")]
tauri::ios_plugin_binding!(init_plugin_tailscale);

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct OpenBrowserPayload<'a> {
    url: &'a str,
    proxy_port: u16,
    #[serde(skip_serializing_if = "Option::is_none")]
    title: Option<&'a str>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct CheckUpdatePayload<'a> {
    #[serde(skip_serializing_if = "Option::is_none")]
    proxy_prefix: Option<&'a str>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct InstallUpdatePayload<'a> {
    apk_url: &'a str,
    #[serde(skip_serializing_if = "Option::is_none")]
    sha256: Option<&'a str>,
    #[serde(skip_serializing_if = "Option::is_none")]
    proxy_prefix: Option<&'a str>,
}

pub fn init<R: Runtime, C: DeserializeOwned>(
    app: &AppHandle<R>,
    api: PluginApi<R, C>,
) -> Result<Tailscale<R>> {
    #[cfg(target_os = "android")]
    let handle = api.register_android_plugin(PLUGIN_IDENTIFIER, "TailscalePlugin")?;
    #[cfg(target_os = "ios")]
    let handle = api.register_ios_plugin(init_plugin_tailscale)?;

    let state_dir = app
        .path()
        .app_data_dir()
        .unwrap_or_else(|_| std::env::temp_dir())
        .join("tsnet");

    Ok(Tailscale {
        handle,
        tsnet: EmbeddedTsnet::new(),
        state_dir,
        _marker: PhantomData,
    })
}

/// Embedded Tailscale node + native in-app WebView browser on mobile.
pub struct Tailscale<R: Runtime> {
    handle: PluginHandle<R>,
    tsnet: EmbeddedTsnet,
    state_dir: PathBuf,
    _marker: PhantomData<fn() -> R>,
}

impl<R: Runtime> Tailscale<R> {
    pub fn status(&self, _probe_timeout: Duration) -> Result<TailscaleStatus> {
        self.tsnet.status()
    }

    pub fn connect_vpn(&self, auth_key: Option<&str>) -> Result<TailscaleStatus> {
        start_embedded(&self.tsnet, &self.state_dir, auth_key)
    }

    pub fn disconnect_vpn(&self) -> Result<TailscaleStatus> {
        self.tsnet.stop()
    }

    pub fn logout_vpn(&self) -> Result<TailscaleStatus> {
        self.tsnet.logout()
    }

    pub fn open_browser(
        &self,
        _app: &AppHandle<R>,
        url: &str,
        use_proxy: bool,
        title: Option<&str>,
    ) -> Result<()> {
        let proxy_port = if use_proxy {
            self.tsnet.status().ok().and_then(|s| s.proxy_port).unwrap_or(0)
        } else {
            0
        };
        let payload = OpenBrowserPayload {
            url,
            proxy_port,
            title,
        };
        let _: serde_json::Value = self.handle.run_mobile_plugin("openBrowser", payload)?;
        Ok(())
    }

    pub fn close_browser(&self, _app: &AppHandle<R>) -> Result<()> {
        let _: serde_json::Value = self.handle.run_mobile_plugin("closeBrowser", ())?;
        Ok(())
    }

    pub fn check_update(
        &self,
        _app: &AppHandle<R>,
        proxy_prefix: Option<&str>,
    ) -> Result<UpdateInfo> {
        let payload = CheckUpdatePayload { proxy_prefix };
        self.handle
            .run_mobile_plugin("checkUpdate", payload)
            .map_err(Into::into)
    }

    pub fn install_update(
        &self,
        _app: &AppHandle<R>,
        apk_url: &str,
        sha256: Option<&str>,
        proxy_prefix: Option<&str>,
    ) -> Result<InstallUpdateResult> {
        let payload = InstallUpdatePayload {
            apk_url,
            sha256,
            proxy_prefix,
        };
        self.handle
            .run_mobile_plugin("installUpdate", payload)
            .map_err(Into::into)
    }
}
