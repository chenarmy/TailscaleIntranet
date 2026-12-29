import SwiftRs
import Tauri
import UIKit
import WebKit

/// iOS implementation of the Tailscale plugin.
///
/// iOS keeps VPN configuration inside each app's Network Extension, so third-party
/// apps cannot connect or disconnect Tailscale programmatically. The equivalent of
/// "silent auto-connect" on iOS is Tailscale's own **Connect on Demand** setting,
/// which this plugin can only detect (via the Rust quad100 probe) and guide the
/// user towards.
class TailscalePlugin: Plugin {
  static let appStoreUrl = "https://apps.apple.com/app/tailscale/id1475387142"

  private func isInstalled() -> Bool {
    guard let url = URL(string: "tailscale://") else { return false }
    return UIApplication.shared.canOpenURL(url)
  }

  @objc func status(_ invoke: Invoke) {
    invoke.resolve([
      "installed": isInstalled(),
      "canControl": false,
      "platform": "ios",
      "version": "",
    ])
  }

  @objc func isInstalled(_ invoke: Invoke) {
    invoke.resolve(["installed": isInstalled()])
  }

  @objc func connectVpn(_ invoke: Invoke) {
    invoke.reject(
      "iOS does not allow apps to control the Tailscale VPN. Enable \"Connect on Demand\" in the Tailscale app instead.",
      code: "unsupported")
  }

  @objc func disconnectVpn(_ invoke: Invoke) {
    invoke.reject(
      "iOS does not allow apps to control the Tailscale VPN.",
      code: "unsupported")
  }

  @objc func openApp(_ invoke: Invoke) {
    if let url = URL(string: "tailscale://"), UIApplication.shared.canOpenURL(url) {
      UIApplication.shared.open(url)
      invoke.resolve()
      return
    }
    guard let url = URL(string: Self.appStoreUrl) else {
      invoke.reject("Unable to build the Tailscale App Store URL", code: "launchFailed")
      return
    }
    UIApplication.shared.open(url)
    invoke.resolve()
  }
}

@_cdecl("init_plugin_tailscale")
public func initPlugin() -> Plugin {
  return TailscalePlugin()
}
