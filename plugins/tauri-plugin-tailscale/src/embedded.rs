//! Bridge to the embedded Go `tsnet` engine (`tsnet-bridge`).
//!
//! - On mobile (`android` / `ios`), calls the statically linked C-archive (`libtsnetbridge.a`).
//! - On desktop (`windows` / `macos` / `linux`), manages a pure-Go helper child process
//!   (`tsnet-helper`) over a loopback HTTP JSON endpoint with a random bearer token, avoiding
//!   CGO / MinGW requirements on Windows MSVC.

use std::path::Path;

use serde::{Deserialize, Serialize};

use crate::{Peer, ProbeResult, Result, TailscaleStatus};

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct StartPayload<'a> {
    state_dir: &'a str,
    hostname: &'a str,
    #[serde(skip_serializing_if = "Option::is_none")]
    auth_key: Option<&'a str>,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub(crate) struct BridgeSnapshot {
    pub connected: bool,
    #[serde(default)]
    pub running: bool,
    #[serde(default)]
    pub needs_login: bool,
    #[serde(default)]
    pub backend_state: String,
    #[serde(default)]
    pub auth_url: Option<String>,
    #[serde(default)]
    pub proxy_port: u16,
    #[serde(default)]
    pub node_name: Option<String>,
    #[serde(default)]
    pub key_expiry: Option<String>,
    #[serde(default)]
    pub key_expiry_disabled: bool,
    #[serde(default)]
    pub key_expired: bool,
    #[serde(default)]
    pub ips: Vec<String>,
    #[serde(default)]
    pub peers: Vec<Peer>,
    #[serde(default)]
    pub error: Option<String>,
}

impl BridgeSnapshot {
    pub(crate) fn into_status(self, platform: &str) -> TailscaleStatus {
        let auth_url = self.auth_url.filter(|s| !s.is_empty());
        let node_name = self.node_name.filter(|s| !s.is_empty());
        let key_expiry = self.key_expiry.filter(|s| !s.is_empty());
        let error = self.error.filter(|s| !s.is_empty());
        let backend_state = if self.backend_state.is_empty() {
            if self.running {
                "Starting".to_string()
            } else {
                "Stopped".to_string()
            }
        } else {
            self.backend_state
        };

        TailscaleStatus {
            connected: Some(self.connected),
            backend_state: Some(backend_state),
            needs_login: self.needs_login,
            auth_url,
            proxy_port: if self.proxy_port > 0 {
                Some(self.proxy_port)
            } else {
                None
            },
            installed: true,
            can_control: true,
            platform: platform.to_string(),
            mode: "embedded".to_string(),
            node_name,
            key_expiry,
            key_expiry_disabled: self.key_expiry_disabled,
            key_expired: self.key_expired,
            ips: self.ips,
            peers: self.peers,
            probe: ProbeResult::embedded(self.connected),
            error,
        }
    }
}

pub(crate) fn platform_name() -> &'static str {
    #[cfg(target_os = "android")]
    {
        "android"
    }
    #[cfg(target_os = "ios")]
    {
        "ios"
    }
    #[cfg(not(any(target_os = "android", target_os = "ios")))]
    {
        std::env::consts::OS
    }
}

#[cfg(mobile)]
mod imp {
    use std::{
        ffi::{CStr, CString, c_char},
        path::Path,
        sync::Mutex,
    };

    use super::{BridgeSnapshot, StartPayload, platform_name};
    use crate::{Error, Result, TailscaleStatus};

    unsafe extern "C" {
        fn tsnet_start(req_json: *const c_char) -> *mut c_char;
        fn tsnet_status() -> *mut c_char;
        fn tsnet_stop() -> *mut c_char;
        fn tsnet_logout() -> *mut c_char;
        fn tsnet_free(ptr: *mut c_char);
    }

    pub struct EmbeddedTsnet {
        lock: Mutex<()>,
    }

    impl EmbeddedTsnet {
        pub fn new() -> Self {
            Self {
                lock: Mutex::new(()),
            }
        }

        fn parse_ptr(ptr: *mut c_char) -> Result<TailscaleStatus> {
            if ptr.is_null() {
                return Err(Error::Bridge("embedded tsnet returned null response".into()));
            }
            let raw = unsafe {
                let text = CStr::from_ptr(ptr).to_string_lossy().into_owned();
                tsnet_free(ptr);
                text
            };
            let snap: BridgeSnapshot = serde_json::from_str(&raw)
                .map_err(|e| Error::Bridge(format!("invalid tsnet JSON: {e}")))?;
            Ok(snap.into_status(platform_name()))
        }

        pub fn start(
            &self,
            state_dir: &Path,
            hostname: &str,
            auth_key: Option<&str>,
        ) -> Result<TailscaleStatus> {
            let _guard = self.lock.lock().unwrap_or_else(|e| e.into_inner());
            let payload = StartPayload {
                state_dir: &state_dir.to_string_lossy(),
                hostname,
                auth_key,
            };
            let json = serde_json::to_string(&payload)
                .map_err(|e| Error::Bridge(format!("serialize start payload: {e}")))?;
            let cstr = CString::new(json)
                .map_err(|e| Error::Bridge(format!("start payload contains NUL: {e}")))?;
            let ptr = unsafe { tsnet_start(cstr.as_ptr()) };
            Self::parse_ptr(ptr)
        }

        pub fn status(&self) -> Result<TailscaleStatus> {
            let _guard = self.lock.lock().unwrap_or_else(|e| e.into_inner());
            let ptr = unsafe { tsnet_status() };
            Self::parse_ptr(ptr)
        }

        pub fn stop(&self) -> Result<TailscaleStatus> {
            let _guard = self.lock.lock().unwrap_or_else(|e| e.into_inner());
            let ptr = unsafe { tsnet_stop() };
            Self::parse_ptr(ptr)
        }

        pub fn logout(&self) -> Result<TailscaleStatus> {
            let _guard = self.lock.lock().unwrap_or_else(|e| e.into_inner());
            let ptr = unsafe { tsnet_logout() };
            Self::parse_ptr(ptr)
        }
    }
}

#[cfg(desktop)]
mod imp {
    use std::{
        io::{BufRead, BufReader, Read, Write},
        net::TcpStream,
        path::{Path, PathBuf},
        process::{Child, ChildStdin, Command, Stdio},
        sync::Mutex,
        time::Duration,
    };

    use serde::Deserialize;

    use super::{BridgeSnapshot, StartPayload, platform_name};
    use crate::{Error, Result, TailscaleStatus};

    #[derive(Deserialize)]
    #[serde(rename_all = "camelCase")]
    struct HelperReady {
        control_port: u16,
        token: String,
    }

    struct HelperProcess {
        _child: Child,
        // Kept open for the lifetime of the helper; closing stdin signals clean shutdown.
        _stdin: ChildStdin,
        port: u16,
        token: String,
    }

    pub struct EmbeddedTsnet {
        helper: Mutex<Option<HelperProcess>>,
    }

    impl EmbeddedTsnet {
        pub fn new() -> Self {
            Self {
                helper: Mutex::new(None),
            }
        }

        fn find_helper_binary() -> Option<PathBuf> {
            if let Some(p) = std::env::var_os("TSNET_HELPER_BINARY") {
                let p = PathBuf::from(p);
                if p.is_file() {
                    return Some(p);
                }
            }

            let bin_name = if cfg!(windows) {
                "tsnet-helper.exe"
            } else {
                "tsnet-helper"
            };

            if let Ok(exe) = std::env::current_exe() {
                if let Some(dir) = exe.parent() {
                    let beside = dir.join(bin_name);
                    if beside.is_file() {
                        return Some(beside);
                    }
                }
            }

            let dev_path = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
                .join("tsnet-bridge")
                .join("bin")
                .join(bin_name);
            if dev_path.is_file() {
                return Some(dev_path);
            }

            None
        }

        fn ensure_helper<'a>(
            guard: &'a mut Option<HelperProcess>,
        ) -> Result<&'a mut HelperProcess> {
            if guard.is_none() {
                let bin = Self::find_helper_binary().ok_or_else(|| {
                    Error::Bridge(
                        "tsnet-helper binary not found; build plugins/tauri-plugin-tailscale/tsnet-bridge/bin/tsnet-helper"
                            .into(),
                    )
                })?;

                let mut cmd = Command::new(&bin);
                cmd.stdin(Stdio::piped())
                    .stdout(Stdio::piped())
                    .stderr(Stdio::null());
                #[cfg(windows)]
                {
                    use std::os::windows::process::CommandExt;
                    const CREATE_NO_WINDOW: u32 = 0x08000000;
                    cmd.creation_flags(CREATE_NO_WINDOW);
                }
                let mut child = cmd.spawn().map_err(Error::Io)?;
                let stdin = child
                    .stdin
                    .take()
                    .ok_or_else(|| Error::Bridge("failed to open helper stdin".into()))?;
                let stdout = child
                    .stdout
                    .take()
                    .ok_or_else(|| Error::Bridge("failed to open helper stdout".into()))?;

                let mut reader = BufReader::new(stdout);
                let mut line = String::new();
                reader.read_line(&mut line).map_err(Error::Io)?;
                let ready: HelperReady = serde_json::from_str(line.trim()).map_err(|e| {
                    Error::Bridge(format!("unexpected tsnet-helper startup output: {e}"))
                })?;

                *guard = Some(HelperProcess {
                    _child: child,
                    _stdin: stdin,
                    port: ready.control_port,
                    token: ready.token,
                });
            }
            Ok(guard.as_mut().expect("helper initialized"))
        }

        fn request(&self, path: &str, body: Option<&str>) -> Result<TailscaleStatus> {
            let mut guard = self.helper.lock().unwrap_or_else(|e| e.into_inner());
            let (port, token) = {
                let h = Self::ensure_helper(&mut guard)?;
                (h.port, h.token.clone())
            };

            let resp = http_post_json(port, &token, path, body.unwrap_or(""));
            match resp {
                Ok(raw) => {
                    let snap: BridgeSnapshot = serde_json::from_str(&raw)
                        .map_err(|e| Error::Bridge(format!("invalid tsnet JSON: {e}")))?;
                    Ok(snap.into_status(platform_name()))
                }
                Err(e) => {
                    // Drop dead helper so next call restarts cleanly.
                    *guard = None;
                    Err(e)
                }
            }
        }

        pub fn start(
            &self,
            state_dir: &Path,
            hostname: &str,
            auth_key: Option<&str>,
        ) -> Result<TailscaleStatus> {
            let payload = StartPayload {
                state_dir: &state_dir.to_string_lossy(),
                hostname,
                auth_key,
            };
            let json = serde_json::to_string(&payload)
                .map_err(|e| Error::Bridge(format!("serialize start payload: {e}")))?;
            self.request("/start", Some(&json))
        }

        pub fn status(&self) -> Result<TailscaleStatus> {
            self.request("/status", None)
        }

        pub fn stop(&self) -> Result<TailscaleStatus> {
            self.request("/stop", None)
        }

        pub fn logout(&self) -> Result<TailscaleStatus> {
            self.request("/logout", None)
        }

        pub fn check_update(
            &self,
            current_version: &str,
            proxy_prefix: Option<&str>,
        ) -> Result<crate::UpdateInfo> {
            let mut guard = self.helper.lock().unwrap_or_else(|e| e.into_inner());
            let (port, token) = {
                let h = Self::ensure_helper(&mut guard)?;
                (h.port, h.token.clone())
            };

            let payload = serde_json::json!({
                "currentVersion": current_version,
                "proxyPrefix": proxy_prefix.unwrap_or(""),
            })
            .to_string();

            let raw = http_post_json(port, &token, "/check-update", &payload)?;
            if let Ok(err_obj) = serde_json::from_str::<serde_json::Value>(&raw) {
                if let Some(msg) = err_obj.get("error").and_then(|v| v.as_str()) {
                    if !msg.is_empty() && err_obj.get("version").is_none() {
                        return Err(Error::Bridge(msg.to_string()));
                    }
                }
            }
            serde_json::from_str(&raw)
                .map_err(|e| Error::Bridge(format!("invalid update info JSON: {e}")))
        }
    }

    fn http_post_json(port: u16, token: &str, path: &str, body: &str) -> Result<String> {
        let mut stream = TcpStream::connect(("127.0.0.1", port)).map_err(Error::Io)?;
        stream
            .set_read_timeout(Some(Duration::from_secs(20)))
            .map_err(Error::Io)?;
        stream
            .set_write_timeout(Some(Duration::from_secs(5)))
            .map_err(Error::Io)?;

        let req = format!(
            "POST {path} HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nX-Tsnet-Token: {token}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        stream.write_all(req.as_bytes()).map_err(Error::Io)?;

        let mut buf = Vec::new();
        stream.read_to_end(&mut buf).map_err(Error::Io)?;
        let text = String::from_utf8_lossy(&buf);
        let Some((_, resp_body)) = text.split_once("\r\n\r\n") else {
            return Err(Error::Bridge("malformed HTTP response from tsnet-helper".into()));
        };
        Ok(resp_body.to_string())
    }
}

pub use imp::EmbeddedTsnet;

/// Helper to sanitize a hostname for `tsnet.Server`.
pub(crate) fn default_hostname() -> String {
    format!("intranet-{}", platform_name())
}

pub(crate) fn start_embedded(
    tsnet: &EmbeddedTsnet,
    state_dir: &Path,
    auth_key: Option<&str>,
) -> Result<TailscaleStatus> {
    tsnet.start(state_dir, &default_hostname(), auth_key)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_bridge_snapshot_into_status() {
        let raw = r#"{
            "connected": true,
            "running": true,
            "needsLogin": false,
            "backendState": "Running",
            "authUrl": "",
            "proxyPort": 54321,
            "nodeName": "intranet-ios",
            "keyExpiry": "2027-06-28T00:00:00Z",
            "keyExpiryDisabled": false,
            "keyExpired": false,
            "ips": ["100.84.240.99"],
            "peers": [{"name":"raspberrypi","dnsName":"raspberrypi.ts.net.","ips":["100.93.224.118"],"os":"linux","online":true}],
            "error": ""
        }"#;
        let snap: BridgeSnapshot = serde_json::from_str(raw).unwrap();
        let status = snap.into_status("ios");
        assert_eq!(status.connected, Some(true));
        assert_eq!(status.can_control, true);
        assert_eq!(status.installed, true);
        assert_eq!(status.mode, "embedded");
        assert_eq!(status.proxy_port, Some(54321));
        assert_eq!(status.auth_url, None);
        assert_eq!(status.node_name.as_deref(), Some("intranet-ios"));
        assert_eq!(status.key_expiry.as_deref(), Some("2027-06-28T00:00:00Z"));
        assert_eq!(status.key_expiry_disabled, false);
        assert_eq!(status.key_expired, false);
        assert_eq!(status.peers.len(), 1);
    }
}
