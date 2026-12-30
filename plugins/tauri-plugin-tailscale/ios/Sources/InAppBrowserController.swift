import Foundation
import Network
import UIKit
import WebKit

/// Full-screen in-app browser backed by WKWebView.
///
/// On iOS 17+, when `proxyPort > 0`, routes all WebView connections through the
/// embedded Go `tsnet` loopback HTTP CONNECT proxy (`127.0.0.1:<proxyPort>`) using
/// a dedicated persistent `WKWebsiteDataStore` so cookies/sessions persist and the
/// main Tauri UI WebView is never affected.
///
/// Clears HTTP disk/memory cache (preserving cookies/localStorage) before initial
/// navigation and displays a loading overlay until fresh content commits, so a
/// newly connected tunnel never flashes stale cached pages.
final class InAppBrowserController: UIViewController, WKNavigationDelegate, WKUIDelegate {
  private static let intranetStoreUUID = UUID(uuidString: "9D6F2C14-8B4A-4D7E-A9F0-6E4C1B2D8A01")!

  private let initialURL: URL
  private let proxyPort: Int
  private let customTitle: String?

  private var webView: WKWebView!
  private var didInitialCommit = false
  private var didRetryInitial = false
  private var progressObservation: NSKeyValueObservation?
  private var titleObservation: NSKeyValueObservation?
  private var canGoBackObservation: NSKeyValueObservation?
  private var canGoForwardObservation: NSKeyValueObservation?

  private let backButton = UIButton(type: .system)
  private let forwardButton = UIButton(type: .system)
  private let reloadButton = UIButton(type: .system)
  private let closeButton = UIButton(type: .system)
  private let titleLabel = UILabel()
  private let progressView = UIProgressView(progressViewStyle: .bar)
  private let loadingOverlay = UIView()
  private let loadingSpinner = UIActivityIndicatorView(style: .medium)
  private let loadingLabel = UILabel()

  init(url: URL, proxyPort: Int, title: String?) {
    self.initialURL = url
    self.proxyPort = proxyPort
    self.customTitle = title
    super.init(nibName: nil, bundle: nil)
    self.modalPresentationStyle = .fullScreen
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) {
    fatalError("init(coder:) has not been implemented")
  }

  deinit {
    progressObservation?.invalidate()
    titleObservation?.invalidate()
    canGoBackObservation?.invalidate()
    canGoForwardObservation?.invalidate()
  }

  override func viewDidLoad() {
    super.viewDidLoad()
    view.backgroundColor = .systemBackground

    let config = buildWebViewConfiguration()
    webView = WKWebView(frame: .zero, configuration: config)
    webView.navigationDelegate = self
    webView.uiDelegate = self
    webView.allowsBackForwardNavigationGestures = true
    webView.translatesAutoresizingMaskIntoConstraints = false

    let toolbar = buildToolbar()
    progressView.translatesAutoresizingMaskIntoConstraints = false
    progressView.progress = 0
    progressView.isHidden = true

    configureLoadingOverlay()

    view.addSubview(toolbar)
    view.addSubview(progressView)
    view.addSubview(webView)
    view.addSubview(loadingOverlay)

    let safe = view.safeAreaLayoutGuide
    NSLayoutConstraint.activate([
      toolbar.topAnchor.constraint(equalTo: safe.topAnchor),
      toolbar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      toolbar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      toolbar.heightAnchor.constraint(equalToConstant: 46),

      progressView.topAnchor.constraint(equalTo: toolbar.bottomAnchor),
      progressView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      progressView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      progressView.heightAnchor.constraint(equalToConstant: 2),

      webView.topAnchor.constraint(equalTo: progressView.bottomAnchor),
      webView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      webView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      webView.bottomAnchor.constraint(equalTo: view.bottomAnchor),

      loadingOverlay.topAnchor.constraint(equalTo: progressView.bottomAnchor),
      loadingOverlay.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      loadingOverlay.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      loadingOverlay.bottomAnchor.constraint(equalTo: view.bottomAnchor),
    ])

    bindObservers()
    clearHttpCacheAndLoadInitial()
  }

  private func configureLoadingOverlay() {
    loadingOverlay.translatesAutoresizingMaskIntoConstraints = false
    loadingOverlay.backgroundColor = .systemBackground

    loadingSpinner.translatesAutoresizingMaskIntoConstraints = false
    loadingSpinner.startAnimating()

    loadingLabel.translatesAutoresizingMaskIntoConstraints = false
    loadingLabel.text = "正在加载内网页面…"
    loadingLabel.font = .systemFont(ofSize: 14, weight: .medium)
    loadingLabel.textColor = .secondaryLabel
    loadingLabel.textAlignment = .center

    let stack = UIStackView(arrangedSubviews: [loadingSpinner, loadingLabel])
    stack.translatesAutoresizingMaskIntoConstraints = false
    stack.axis = .vertical
    stack.alignment = .center
    stack.spacing = 10
    loadingOverlay.addSubview(stack)

    NSLayoutConstraint.activate([
      stack.centerXAnchor.constraint(equalTo: loadingOverlay.centerXAnchor),
      stack.centerYAnchor.constraint(equalTo: loadingOverlay.centerYAnchor),
    ])
  }

  private func hideLoadingOverlay() {
    guard !loadingOverlay.isHidden else { return }
    loadingSpinner.stopAnimating()
    loadingOverlay.isHidden = true
  }

  private func clearHttpCacheAndLoadInitial() {
    didInitialCommit = false
    didRetryInitial = false
    loadingOverlay.isHidden = false
    loadingSpinner.startAnimating()
    loadingLabel.text = "正在加载内网页面…"

    let dataTypes: Set<String> = [WKWebsiteDataTypeDiskCache, WKWebsiteDataTypeMemoryCache]
    webView.configuration.websiteDataStore.removeData(ofTypes: dataTypes, modifiedSince: .distantPast) { [weak self] in
      DispatchQueue.main.async {
        guard let self = self else { return }
        let req = URLRequest(
          url: self.initialURL,
          cachePolicy: .reloadIgnoringLocalCacheData,
          timeoutInterval: 30
        )
        self.webView.load(req)
      }
    }
  }

  private func buildWebViewConfiguration() -> WKWebViewConfiguration {
    let config = WKWebViewConfiguration()
    config.allowsInlineMediaPlayback = true

    if #available(iOS 17.0, *) {
      if proxyPort > 0, let port = NWEndpoint.Port(rawValue: UInt16(proxyPort)) {
        let store = WKWebsiteDataStore(forIdentifier: Self.intranetStoreUUID)
        let endpoint = NWEndpoint.hostPort(host: NWEndpoint.Host("127.0.0.1"), port: port)
        store.proxyConfigurations = [ProxyConfiguration(httpCONNECTProxy: endpoint)]
        config.websiteDataStore = store
      } else {
        config.websiteDataStore = .default()
      }
    }

    return config
  }

  private func buildToolbar() -> UIView {
    let bar = UIView()
    bar.translatesAutoresizingMaskIntoConstraints = false
    bar.backgroundColor = .secondarySystemBackground

    let divider = UIView()
    divider.translatesAutoresizingMaskIntoConstraints = false
    divider.backgroundColor = .separator
    bar.addSubview(divider)

    configureIconButton(backButton, symbol: "chevron.left", fallback: "‹", action: #selector(onBack))
    configureIconButton(forwardButton, symbol: "chevron.right", fallback: "›", action: #selector(onForward))
    configureIconButton(reloadButton, symbol: "arrow.clockwise", fallback: "↻", action: #selector(onReload))
    configureIconButton(closeButton, symbol: "xmark", fallback: "✕", action: #selector(onClose))

    backButton.isEnabled = false
    forwardButton.isEnabled = false

    titleLabel.text = customTitle ?? initialURL.host ?? initialURL.absoluteString
    titleLabel.font = .systemFont(ofSize: 15, weight: .semibold)
    titleLabel.textColor = .label
    titleLabel.textAlignment = .center
    titleLabel.lineBreakMode = .byTruncatingTail
    titleLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

    let stack = UIStackView(arrangedSubviews: [backButton, forwardButton, titleLabel, reloadButton, closeButton])
    stack.translatesAutoresizingMaskIntoConstraints = false
    stack.axis = .horizontal
    stack.alignment = .center
    stack.spacing = 4
    bar.addSubview(stack)

    NSLayoutConstraint.activate([
      stack.leadingAnchor.constraint(equalTo: bar.leadingAnchor, constant: 8),
      stack.trailingAnchor.constraint(equalTo: bar.trailingAnchor, constant: -8),
      stack.topAnchor.constraint(equalTo: bar.topAnchor),
      stack.bottomAnchor.constraint(equalTo: bar.bottomAnchor),

      backButton.widthAnchor.constraint(equalToConstant: 36),
      forwardButton.widthAnchor.constraint(equalToConstant: 36),
      reloadButton.widthAnchor.constraint(equalToConstant: 36),
      closeButton.widthAnchor.constraint(equalToConstant: 36),

      divider.leadingAnchor.constraint(equalTo: bar.leadingAnchor),
      divider.trailingAnchor.constraint(equalTo: bar.trailingAnchor),
      divider.bottomAnchor.constraint(equalTo: bar.bottomAnchor),
      divider.heightAnchor.constraint(equalToConstant: 0.5),
    ])

    return bar
  }

  private func configureIconButton(_ btn: UIButton, symbol: String, fallback: String, action: Selector) {
    if let img = UIImage(systemName: symbol) {
      btn.setImage(img, for: .normal)
    } else {
      btn.setTitle(fallback, for: .normal)
      btn.titleLabel?.font = .systemFont(ofSize: 18, weight: .medium)
    }
    btn.tintColor = .label
    btn.addTarget(self, action: action, for: .touchUpInside)
  }

  private func bindObservers() {
    progressObservation = webView.observe(\.estimatedProgress, options: [.new]) { [weak self] wv, _ in
      guard let self = self else { return }
      let p = Float(wv.estimatedProgress)
      self.progressView.isHidden = p >= 1.0
      self.progressView.setProgress(p >= 1.0 ? 0 : p, animated: true)
    }
    titleObservation = webView.observe(\.title, options: [.new]) { [weak self] wv, _ in
      guard let self = self else { return }
      let title = wv.title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
      if !title.isEmpty {
        self.titleLabel.text = title
      } else if let host = wv.url?.host {
        self.titleLabel.text = host
      }
    }
    canGoBackObservation = webView.observe(\.canGoBack, options: [.new]) { [weak self] wv, _ in
      self?.backButton.isEnabled = wv.canGoBack
    }
    canGoForwardObservation = webView.observe(\.canGoForward, options: [.new]) { [weak self] wv, _ in
      self?.forwardButton.isEnabled = wv.canGoForward
    }
  }

  @objc private func onBack() {
    if webView.canGoBack {
      webView.goBack()
    }
  }

  @objc private func onForward() {
    if webView.canGoForward {
      webView.goForward()
    }
  }

  @objc private func onReload() {
    webView.reloadFromOrigin()
  }

  @objc private func onClose() {
    dismiss(animated: true)
  }

  func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
    didInitialCommit = true
    hideLoadingOverlay()
  }

  func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
    didInitialCommit = true
    hideLoadingOverlay()
  }

  func webView(
    _ webView: WKWebView,
    didFailProvisionalNavigation navigation: WKNavigation!,
    withError error: Error
  ) {
    let nsErr = error as NSError
    if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled {
      return
    }
    // Retry once when a freshly established Tailscale tunnel is still completing handshake.
    if !didInitialCommit && !didRetryInitial {
      didRetryInitial = true
      loadingLabel.text = "隧道预热中，正在重试…"
      DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) { [weak self] in
        guard let self = self else { return }
        let req = URLRequest(
          url: self.initialURL,
          cachePolicy: .reloadIgnoringLocalCacheData,
          timeoutInterval: 30
        )
        self.webView.load(req)
      }
      return
    }
    hideLoadingOverlay()
  }

  func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
    hideLoadingOverlay()
  }

  // Keep target="_blank" links inside the same in-app WebView (never escape to Safari).
  func webView(
    _ webView: WKWebView,
    createWebViewWith configuration: WKWebViewConfiguration,
    for navigationAction: WKNavigationAction,
    windowFeatures: WKWindowFeatures
  ) -> WKWebView? {
    if navigationAction.targetFrame == nil, let url = navigationAction.request.url {
      webView.load(URLRequest(url: url))
    }
    return nil
  }

  // Allow self-signed HTTPS certificates for private/Tailscale intranet hosts (e.g. NAS :5001).
  func webView(
    _ webView: WKWebView,
    didReceive challenge: URLAuthenticationChallenge,
    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
  ) {
    let space = challenge.protectionSpace
    if space.authenticationMethod == NSURLAuthenticationMethodServerTrust,
       let trust = space.serverTrust,
       Self.isPrivateIntranetHost(space.host)
    {
      completionHandler(.useCredential, URLCredential(trust: trust))
      return
    }
    completionHandler(.performDefaultHandling, nil)
  }

  private static func isPrivateIntranetHost(_ host: String) -> Bool {
    let h = host.lowercased()
    if h.hasSuffix(".ts.net") || h.hasSuffix(".local") || h.hasSuffix(".lan") || h.hasSuffix(".internal") {
      return true
    }
    let parts = h.split(separator: ".").compactMap { Int($0) }
    if parts.count == 4 {
      let (a, b) = (parts[0], parts[1])
      if a == 100 && b >= 64 && b <= 127 { return true }
      if a == 10 { return true }
      if a == 172 && b >= 16 && b <= 31 { return true }
      if a == 192 && b == 168 { return true }
    }
    return !h.contains(".")
  }
}
