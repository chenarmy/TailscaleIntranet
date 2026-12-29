use serde::{Serialize, ser::Serializer};

/// Alias for a [`Result`](std::result::Result) with the error type [`Error`].
pub type Result<T> = std::result::Result<T, Error>;

/// The error types returned by this plugin.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    /// An I/O error occurred while probing the tailnet or launching a process.
    #[error(transparent)]
    Io(#[from] std::io::Error),
    /// The invocation of the underlying Android or iOS plugin failed.
    #[cfg(mobile)]
    #[error(transparent)]
    PluginInvoke(#[from] tauri::plugin::mobile::PluginInvokeError),
    /// The `tailscale` CLI exited with a non-zero status.
    #[cfg(desktop)]
    #[error("tailscale CLI error: {0}")]
    Cli(String),
    /// The Tailscale app / CLI cannot be found on this device.
    #[error("Tailscale is not installed on this device")]
    NotInstalled,
    /// The current platform does not expose this capability.
    #[error("{0}")]
    Unsupported(String),
}

impl Error {
    /// Stable machine-readable code, useful for the frontend to branch on.
    pub fn code(&self) -> &'static str {
        match self {
            Self::NotInstalled => "notInstalled",
            Self::Unsupported(_) => "unsupported",
            #[cfg(desktop)]
            Self::Cli(_) => "cli",
            _ => "io",
        }
    }
}

impl Serialize for Error {
    fn serialize<S: Serializer>(&self, serializer: S) -> std::result::Result<S::Ok, S::Error> {
        #[derive(Serialize)]
        struct Payload<'a> {
            message: &'a str,
            code: &'static str,
        }
        Payload {
            message: &self.to_string(),
            code: self.code(),
        }
        .serialize(serializer)
    }
}
