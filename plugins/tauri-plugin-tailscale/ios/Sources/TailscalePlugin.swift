import SwiftRs
import Tauri
import UIKit
import WebKit

struct OpenBrowserArgs: Decodable {
  let url: String
  let proxyPort: Int?
  let title: String?
}

struct CheckUpdateArgs: Decodable {
  let proxyPrefix: String?
}

/// iOS native layer for `tauri-plugin-tailscale`.
///
/// - Manages the native in-app `WKWebView` browser modal routed through the embedded
///   Go `tsnet` local proxy (never launches external Safari or the official Tailscale app).
/// - Checks GitHub Releases `version.json` (ReadCraft-style) for serverless updates.
class TailscalePlugin: Plugin {
  private weak var browserController: InAppBrowserController?

  private func topViewController() -> UIViewController? {
    let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
    let keyWindow = scenes
      .flatMap { $0.windows }
      .first { $0.isKeyWindow } ?? scenes.first?.windows.first

    var top = keyWindow?.rootViewController
    while let presented = top?.presentedViewController {
      top = presented
    }
    return top
  }

  @objc func openBrowser(_ invoke: Invoke) {
    let args: OpenBrowserArgs
    do {
      args = try invoke.parseArgs(OpenBrowserArgs.self)
    } catch {
      invoke.reject("invalid openBrowser arguments: \(error.localizedDescription)")
      return
    }

    guard let targetURL = URL(string: args.url) else {
      invoke.reject("invalid URL: \(args.url)")
      return
    }
    let proxyPort = args.proxyPort ?? 0

    DispatchQueue.main.async { [weak self] in
      guard let self = self else { return }

      let presentFresh = {
        guard let presenter = self.topViewController() else {
          invoke.reject("unable to find active iOS view controller")
          return
        }
        let vc = InAppBrowserController(url: targetURL, proxyPort: proxyPort, title: args.title)
        self.browserController = vc
        presenter.present(vc, animated: true) {
          invoke.resolve()
        }
      }

      if let existing = self.browserController, existing.presentingViewController != nil {
        existing.dismiss(animated: false) {
          self.browserController = nil
          presentFresh()
        }
      } else {
        presentFresh()
      }
    }
  }

  @objc func closeBrowser(_ invoke: Invoke) {
    DispatchQueue.main.async { [weak self] in
      guard let self = self else {
        invoke.resolve()
        return
      }
      if let existing = self.browserController, existing.presentingViewController != nil {
        existing.dismiss(animated: true) {
          self.browserController = nil
          invoke.resolve()
        }
      } else {
        self.browserController = nil
        invoke.resolve()
      }
    }
  }

  @objc func checkUpdate(_ invoke: Invoke) {
    let args = try? invoke.parseArgs(CheckUpdateArgs.self)
    let proxyPrefix = args?.proxyPrefix ?? ""
    AppUpdater.checkForUpdate(proxyPrefix: proxyPrefix) { result in
      switch result {
      case .success(let info):
        invoke.resolve(info)
      case .failure(let err):
        invoke.reject(err.localizedDescription)
      }
    }
  }

  @objc func installUpdate(_ invoke: Invoke) {
    invoke.resolve([
      "started": false,
      "needsPermission": false,
      "message": "iOS 请使用 AltStore / SideStore 一键添源、TrollStore 安装或下载 IPA 自签更新",
    ])
  }
}

@_cdecl("init_plugin_tailscale")
public func initPlugin() -> Plugin {
  return TailscalePlugin()
}
