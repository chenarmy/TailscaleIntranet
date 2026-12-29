//! Desktop implementation: drives the `tailscale` CLI shipped with the Tauri app.

use std::{
    collections::HashMap,
    io::{self, Read},
    marker::PhantomData,
    path::{Path, PathBuf},
    process::{Command, ExitStatus, Stdio},
    thread,
    time::{Duration, Instant},
};

use serde::Deserialize;
use tauri::{AppHandle, Runtime, plugin::PluginApi};

use crate::{Error, Peer, Result, TailscaleStatus, probe};

pub fn init<R: Runtime, C: serde::de::DeserializeOwned>(
    _app: &AppHandle<R>,
    _api: PluginApi<R, C>,
) -> Result<Tailscale<R>> {
    Ok(Tailscale {
        _marker: PhantomData,
    })
}

/// Access to the local Tailscale client through its CLI.
pub struct Tailscale<R: Runtime> {
    // `fn() -> R` keeps the struct `Send + Sync` without requiring `R` to be,
    // matching how the official plugins manage their state.
    _marker: PhantomData<fn() -> R>,
}

/// Upper bound for a single CLI invocation. `tailscale up` can legitimately take a
/// few seconds while the daemon negotiates the tunnel.
const CLI_TIMEOUT: Duration = Duration::from_secs(20);

/// Subset of `tailscale status --json` that we rely on. Field names are the
/// upstream Go JSON names, so they are matched case-sensitively.
#[derive(Deserialize)]
struct CliStatus {
    #[serde(rename = "BackendState")]
    backend_state: String,
    #[serde(rename = "Self", default)]
    self_node: Option<CliNode>,
    #[serde(rename = "Peer", default)]
    peers: HashMap<String, CliPeer>,
}

#[derive(Deserialize)]
struct CliNode {
    #[serde(rename = "HostName", default)]
    host_name: String,
    #[serde(rename = "TailscaleIPs", default)]
    ips: Vec<String>,
}

#[derive(Deserialize)]
struct CliPeer {
    #[serde(rename = "HostName", default)]
    host_name: String,
    #[serde(rename = "DNSName", default)]
    dns_name: String,
    #[serde(rename = "TailscaleIPs", default)]
    ips: Vec<String>,
    #[serde(rename = "OS", default)]
    os: String,
    #[serde(rename = "Online", default)]
    online: bool,
}

struct CliOutput {
    status: Option<ExitStatus>,
    stdout: Vec<u8>,
    stderr: Vec<u8>,
    timed_out: bool,
}

impl CliOutput {
    fn is_success(&self) -> bool {
        !self.timed_out && self.status.map(|s| s.success()).unwrap_or(false)
    }

    fn stderr_text(&self) -> String {
        String::from_utf8_lossy(&self.stderr).trim().to_string()
    }
}

impl<R: Runtime> Tailscale<R> {
    /// Locates the `tailscale` CLI: `$TAILSCALE_BINARY`, the default install
    /// location, then every directory on `PATH`.
    fn binary(&self) -> Option<PathBuf> {
        if let Some(p) = std::env::var_os("TAILSCALE_BINARY") {
            let p = PathBuf::from(p);
            if p.is_file() {
                return Some(p);
            }
        }

        #[cfg(windows)]
        {
            let p = PathBuf::from(r"C:\Program Files\Tailscale\tailscale.exe");
            if p.is_file() {
                return Some(p);
            }
        }
        #[cfg(target_os = "macos")]
        {
            for p in [
                "/Applications/Tailscale.app/Contents/MacOS/Tailscale",
                "/usr/local/bin/tailscale",
                "/opt/homebrew/bin/tailscale",
            ] {
                let p = PathBuf::from(p);
                if p.is_file() {
                    return Some(p);
                }
            }
        }

        let path = std::env::var_os("PATH").unwrap_or_default();
        for dir in std::env::split_paths(&path) {
            for name in ["tailscale", "tailscale.exe"] {
                let candidate = dir.join(name);
                if candidate.is_file() {
                    return Some(candidate);
                }
            }
        }
        None
    }

    fn run_cli(&self, args: &[&str], timeout: Duration) -> Result<CliOutput> {
        let bin = self.binary().ok_or(Error::NotInstalled)?;
        run_process(&bin, args, timeout)
    }

    pub fn status(&self, probe_timeout: Duration) -> Result<TailscaleStatus> {
        let probe = probe::probe_quad100(probe::QUAD100, probe_timeout);
        if self.binary().is_none() {
            return Ok(TailscaleStatus {
                connected: Some(false),
                backend_state: None,
                installed: false,
                can_control: true,
                platform: platform_name(),
                node_name: None,
                ips: Vec::new(),
                peers: Vec::new(),
                probe,
            });
        };

        let out = self.run_cli(&["status", "--json"], CLI_TIMEOUT)?;
        if !out.is_success() {
            return Err(Error::Cli(format!(
                "`tailscale status --json` failed: {}",
                out.stderr_text()
            )));
        }
        let cli: CliStatus = serde_json::from_slice(&out.stdout)
            .map_err(|e| Error::Cli(format!("unable to parse `tailscale status --json`: {e}")))?;

        let (node_name, ips) = match cli.self_node {
            Some(node) => (
                Some(node.host_name).filter(|s| !s.is_empty()),
                node.ips,
            ),
            None => (None, Vec::new()),
        };

        let connected = cli.backend_state == "Running" && probe.reachable;
        Ok(TailscaleStatus {
            connected: Some(connected),
            backend_state: Some(cli.backend_state),
            installed: true,
            can_control: true,
            platform: platform_name(),
            node_name,
            ips,
            peers: cli
                .peers
                .into_values()
                .map(|p| Peer {
                    name: p.host_name,
                    dns_name: p.dns_name,
                    ips: p.ips,
                    os: p.os,
                    online: p.online,
                })
                .collect(),
            probe,
        })
    }

    pub fn connect_vpn(&self) -> Result<()> {
        let out = self.run_cli(&["up"], CLI_TIMEOUT)?;
        if out.is_success() {
            Ok(())
        } else if out.timed_out {
            Err(Error::Cli("`tailscale up` timed out".into()))
        } else {
            Err(Error::Cli(format!("`tailscale up` failed: {}", out.stderr_text())))
        }
    }

    pub fn disconnect_vpn(&self) -> Result<()> {
        let out = self.run_cli(&["down"], CLI_TIMEOUT)?;
        if out.is_success() {
            Ok(())
        } else {
            Err(Error::Cli(format!(
                "`tailscale down` failed: {}",
                out.stderr_text()
            )))
        }
    }

    pub fn is_installed(&self) -> Result<bool> {
        Ok(self.binary().is_some())
    }

    pub fn open_app(&self) -> Result<()> {
        #[cfg(windows)]
        {
            let Some(cli) = self.binary() else {
                return Err(Error::NotInstalled);
            };
            let gui = cli.with_file_name("tailscale-ipn.exe");
            if !gui.is_file() {
                return Err(Error::Unsupported(
                    "Tailscale GUI client (tailscale-ipn.exe) not found".into(),
                ));
            }
            return Command::new(gui)
                .spawn()
                .map(|_| ())
                .map_err(Error::Io);
        }
        #[cfg(target_os = "macos")]
        {
            return Command::new("open")
                .args(["-a", "Tailscale"])
                .spawn()
                .map(|_| ())
                .map_err(Error::Io);
        }
        #[cfg(not(any(windows, target_os = "macos")))]
        {
            Err(Error::Unsupported(
                "opening the Tailscale GUI is not implemented on this platform".into(),
            ))
        }
    }
}

fn platform_name() -> String {
    match std::env::consts::OS {
        "macos" => "macos".to_string(),
        other => other.to_string(),
    }
}

/// Runs a process to completion, reading both pipes concurrently so a chatty
/// child cannot deadlock on a full pipe, and killing it after `timeout`.
fn run_process(bin: &Path, args: &[&str], timeout: Duration) -> Result<CliOutput> {
    let mut child = Command::new(bin)
        .args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(Error::Io)?;

    let mut stdout = child
        .stdout
        .take()
        .ok_or_else(|| io::Error::other("failed to capture stdout"))?;
    let mut stderr = child
        .stderr
        .take()
        .ok_or_else(|| io::Error::other("failed to capture stderr"))?;
    let stdout_reader = thread::spawn(move || {
        let mut buf = Vec::new();
        let _ = stdout.read_to_end(&mut buf);
        buf
    });
    let stderr_reader = thread::spawn(move || {
        let mut buf = Vec::new();
        let _ = stderr.read_to_end(&mut buf);
        buf
    });

    let deadline = Instant::now() + timeout;
    let mut timed_out = false;
    let status = loop {
        match child.try_wait().map_err(Error::Io)? {
            Some(status) => break Some(status),
            None if Instant::now() >= deadline => {
                let _ = child.kill();
                let _ = child.wait();
                timed_out = true;
                break None;
            }
            None => thread::sleep(Duration::from_millis(50)),
        }
    };

    let stdout = stdout_reader.join().unwrap_or_default();
    let stderr = stderr_reader.join().unwrap_or_default();

    Ok(CliOutput {
        status,
        stdout,
        stderr,
        timed_out,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_upstream_status_shape() {
        let json = r#"{
          "Version": "1.106.4",
          "BackendState": "Running",
          "Self": {"HostName": "XTZJ", "TailscaleIPs": ["100.100.203.18"]},
          "Peer": {
            "nodekey:abc": {"HostName": "nas", "DNSName": "nas.example.ts.net.", "TailscaleIPs": ["100.81.168.112"], "OS": "linux", "Online": true}
          }
        }"#;
        let cli: CliStatus = serde_json::from_str(json).unwrap();
        assert_eq!(cli.backend_state, "Running");
        assert_eq!(cli.self_node.unwrap().host_name, "XTZJ");
        let peer = cli.peers.into_values().next().unwrap();
        assert_eq!(peer.dns_name, "nas.example.ts.net.");
        assert!(peer.online);
    }
}
