use serde::{Serialize, ser::Serializer};

/// Alias for a [`Result`](std::result::Result) with the error type [`Error`].
pub type Result<T> = std::result::Result<T, Error>;

/// The error types returned by this plugin.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    /// An I/O error occurred while probing or talking to the embedded helper.
    #[error(transparent)]
    Io(#[from] std::io::Error),
    /// The invocation of the underlying Android or iOS native browser plugin failed.
    #[cfg(mobile)]
    #[error(transparent)]
    PluginInvoke(#[from] tauri::plugin::mobile::PluginInvokeError),
    /// The embedded Tailscale (`tsnet`) bridge returned an error.
    #[error("embedded Tailscale error: {0}")]
    Bridge(String),
    /// Opening or closing the in-app browser failed.
    #[error("in-app browser error: {0}")]
    Browser(String),
    /// The current platform does not expose this capability.
    #[error("{0}")]
    Unsupported(String),
}

impl Error {
    /// Stable machine-readable code, useful for the frontend to branch on.
    pub fn code(&self) -> &'static str {
        match self {
            Self::Bridge(_) => "bridge",
            Self::Browser(_) => "browser",
            Self::Unsupported(_) => "unsupported",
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
