# tauri-plugin-tailscale

Detects and controls the Tailscale client from a Tauri 2 app, with a focus on
**silent** operation for intranet access.

| Platform | Status | Silent connect / disconnect | Notes |
| --- | --- | --- | --- |
| Android | probe + installed check | ✅ via `com.tailscale.ipn.CONNECT_VPN` / `DISCONNECT_VPN` broadcasts | Tailscale must be installed and logged in; the VPN permission must have been granted once |
| iOS | probe + installed check | ❌ | Use Tailscale's **Connect on Demand**; the plugin opens the app for the user |
| Windows / macOS / Linux | `tailscale status --json` + probe | ✅ via `tailscale up` / `down` | CLI is auto-detected, or set `TAILSCALE_BINARY` |

The status check combines the native information with a data-plane probe: a DNS
round-trip to Tailscale's quad100 resolver (`100.100.100.100:53`), which only
answers while the tunnel is up. It needs no credentials and behaves the same on
every platform.

## Commands

| Command | Args | Returns |
| --- | --- | --- |
| `plugin:tailscale\|status` | `timeoutMs?: number` | `TailscaleStatus` (`connected`, `installed`, `canControl`, `platform`, `probe`, and on desktop `backendState`, `nodeName`, `ips`, `peers`) |
| `plugin:tailscale\|probe` | `timeoutMs?: number`, `resolver?: string` | `ProbeResult` (`reachable`, `latencyMs`, `resolver`, `error`) |
| `plugin:tailscale\|connect_vpn` | – | – |
| `plugin:tailscale\|disconnect_vpn` | – | – |
| `plugin:tailscale\|is_installed` | – | `boolean` |
| `plugin:tailscale\|open_app` | – | – |

Errors resolve to `{ message, code }` where `code` is one of `notInstalled`,
`unsupported`, `cli` or `io`.

## Usage

```rust
// src-tauri/Cargo.toml
// tauri-plugin-tailscale = { path = "../plugins/tauri-plugin-tailscale" }

tauri::Builder::default()
    .plugin(tauri_plugin_tailscale::init())
```

```ts
import { invoke } from '@tauri-apps/api/core'

const status = await invoke<TailscaleStatus>('plugin:tailscale|status', { timeoutMs: 1500 })
if (!status.connected && status.canControl) {
  await invoke('plugin:tailscale|connect_vpn')
}
```

Add `tailscale:default` to the app capability to grant these commands.
