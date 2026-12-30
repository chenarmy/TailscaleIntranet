//! Desktop implementation: runs embedded `tsnet` via the pure-Go `tsnet-helper`
//! process and opens intranet web URLs in a dedicated proxied Tauri WebView window
//! instead of launching an external browser.

use std::{marker::PhantomData, path::PathBuf, time::Duration};

use tauri::{AppHandle, Manager, Runtime, WebviewUrl, WebviewWindowBuilder, plugin::PluginApi};
use url::Url;

use crate::{
    Error, InstallUpdateResult, Result, TailscaleStatus, UpdateInfo,
    embedded::{EmbeddedTsnet, start_embedded},
};

const BROWSER_WINDOW_LABEL: &str = "intranet-browser";

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
    app: &AppHandle<R>,
    _api: PluginApi<R, C>,
) -> Result<Tailscale<R>> {
    let state_dir = app
        .path()
        .app_data_dir()
        .unwrap_or_else(|_| std::env::temp_dir())
        .join("tsnet");

    Ok(Tailscale {
        tsnet: EmbeddedTsnet::new(),
        state_dir,
        _marker: PhantomData,
    })
}

/// Embedded Tailscale node + in-app proxied Tauri WebView window on desktop.
pub struct Tailscale<R: Runtime> {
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
        app: &AppHandle<R>,
        raw_url: &str,
        use_proxy: bool,
        title: Option<&str>,
    ) -> Result<()> {
        let parsed = Url::parse(raw_url)
            .map_err(|e| Error::Browser(format!("invalid URL `{raw_url}`: {e}")))?;

        let proxy_url = if use_proxy {
            self.tsnet
                .status()
                .ok()
                .and_then(|s| s.proxy_port)
                .and_then(|port| Url::parse(&format!("http://127.0.0.1:{port}")).ok())
        } else {
            None
        };

        // Close any existing browser window so updated proxy settings take effect cleanly.
        if let Some(existing) = app.get_webview_window(BROWSER_WINDOW_LABEL) {
            let _ = existing.close();
        }

        let win_title = title
            .map(ToString::to_string)
            .unwrap_or_else(|| parsed.host_str().unwrap_or("内网浏览器").to_string());
        let mut builder =
            WebviewWindowBuilder::new(app, BROWSER_WINDOW_LABEL, WebviewUrl::External(parsed))
                .title(win_title)
                .inner_size(1100.0, 780.0)
                .center();

        if let Some(proxy) = proxy_url {
            builder = builder.proxy_url(proxy);
        }

        builder
            .build()
            .map_err(|e| Error::Browser(format!("failed to open in-app browser window: {e}")))?;
        Ok(())
    }

    pub fn close_browser(&self, app: &AppHandle<R>) -> Result<()> {
        if let Some(existing) = app.get_webview_window(BROWSER_WINDOW_LABEL) {
            let _ = existing.close();
        }
        Ok(())
    }

    pub fn check_update(
        &self,
        app: &AppHandle<R>,
        proxy_prefix: Option<&str>,
    ) -> Result<UpdateInfo> {
        let current = app.package_info().version.to_string();
        self.tsnet.check_update(&current, proxy_prefix)
    }

    pub fn install_update(
        &self,
        _app: &AppHandle<R>,
        _apk_url: &str,
        _sha256: Option<&str>,
        _proxy_prefix: Option<&str>,
    ) -> Result<InstallUpdateResult> {
        Ok(InstallUpdateResult {
            started: false,
            needs_permission: false,
            message: Some("桌面端请前往 Release 页面下载安装包".into()),
        })
    }
}
